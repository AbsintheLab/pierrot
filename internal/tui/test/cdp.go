package test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"golang.org/x/net/websocket"
)

// cdp talks the Chromium DevTools protocol with the runner page. It covers
// what the DOM alone cannot do in a test: a real mouse pointer, so :hover
// applies, real clicks and key presses, which produce trusted events and move
// focus with Tab as a keyboard would, and screenshots. The connection only
// opens when a test asks for one of those.
type cdp struct {
	ws *websocket.Conn
	// guards writes to the websocket and pending
	mu      sync.Mutex
	nextID  int
	pending map[int]chan cdpReply
	done    chan struct{}
	err     error
}

type cdpReply struct {
	Result json.RawMessage
	Err    error
}

type cdpMessage struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func connectCDP(ctx context.Context, profile string) (*cdp, error) {
	port, err := waitDevToolsPort(ctx, profile)
	if err != nil {
		return nil, err
	}
	wsURL, err := findRunnerTarget(ctx, port)
	if err != nil {
		return nil, err
	}
	cfg, err := websocket.NewConfig(wsURL, "http://127.0.0.1")
	if err != nil {
		return nil, err
	}
	ws, err := websocket.DialConfig(cfg)
	if err != nil {
		return nil, errors.DevToolsConnect(err)
	}
	ws.MaxPayloadBytes = 64 << 20
	c := &cdp{ws: ws, pending: map[int]chan cdpReply{}, done: make(chan struct{})}
	go c.read()
	return c, nil
}

func waitDevToolsPort(ctx context.Context, profile string) (string, error) {
	file := filepath.Join(profile, "DevToolsActivePort")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if data, err := os.ReadFile(file); err == nil {
			if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
				return strings.TrimSpace(lines[0]), nil
			}
		}
		if time.Now().After(deadline) {
			return "", errors.DevToolsPort()
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func findRunnerTarget(ctx context.Context, port string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/json/list", nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", errors.DevToolsTabs(err)
	}
	defer resp.Body.Close()
	var targets []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return "", err
	}
	for _, t := range targets {
		if t.Type == "page" && strings.Contains(t.URL, "/__test/runner.html") && t.WS != "" {
			return t.WS, nil
		}
	}
	return "", errors.RunnerTabMissing()
}

func (c *cdp) read() {
	defer close(c.done)
	for {
		var raw string
		if err := websocket.Message.Receive(c.ws, &raw); err != nil {
			c.mu.Lock()
			c.err = err
			for id, ch := range c.pending {
				ch <- cdpReply{Err: errors.BrowserDisconnected(err)}
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		var m cdpMessage
		// an event, not the reply to a call
		if json.Unmarshal([]byte(raw), &m) != nil || m.ID == 0 {
			continue
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Error != nil {
			ch <- cdpReply{Err: errors.DevToolsCall(m.Error.Message)}
		} else {
			ch <- cdpReply{Result: m.Result}
		}
	}
}

func (c *cdp) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ch := make(chan cdpReply, 1)
	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return nil, errors.BrowserDisconnected(err)
	}
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	payload, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err == nil {
		err = websocket.Message.Send(c.ws, string(payload))
	}
	if err != nil {
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	select {
	case r := <-ch:
		return r.Result, r.Err
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, errors.BrowserTimeout(method)
	}
}

func (c *cdp) Close() {
	c.ws.Close()
	<-c.done
}

func (c *cdp) MoveMouse(ctx context.Context, x, y float64) error {
	_, err := c.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": x, "y": y})
	return err
}

func (c *cdp) Click(ctx context.Context, x, y float64) error {
	if err := c.MoveMouse(ctx, x, y); err != nil {
		return err
	}
	for _, typ := range []string{"mousePressed", "mouseReleased"} {
		buttons := 1
		if typ == "mouseReleased" {
			buttons = 0
		}
		if _, err := c.Call(ctx, "Input.dispatchMouseEvent", map[string]any{
			"type": typ, "x": x, "y": y, "button": "left", "buttons": buttons, "clickCount": 1,
		}); err != nil {
			return err
		}
	}
	return nil
}

type keySpec struct {
	Key  string `json:"key"`
	Code string `json:"code"`
	VK   int    `json:"vk"`
	Text string `json:"text"`
	// bits: 1 Alt, 2 Ctrl, 4 Meta, 8 Shift
	Modifiers int `json:"modifiers"`
}

func (c *cdp) PressKey(ctx context.Context, k keySpec) error {
	down := "rawKeyDown"
	if k.Text != "" {
		down = "keyDown"
	}
	for _, typ := range []string{down, "keyUp"} {
		p := map[string]any{
			"type": typ, "modifiers": k.Modifiers, "key": k.Key, "code": k.Code,
			"windowsVirtualKeyCode": k.VK, "nativeVirtualKeyCode": k.VK,
		}
		if typ == down && k.Text != "" {
			p["text"], p["unmodifiedText"] = k.Text, k.Text
		}
		if _, err := c.Call(ctx, "Input.dispatchKeyEvent", p); err != nil {
			return err
		}
	}
	return nil
}

type clipRect struct{ X, Y, Width, Height float64 }

func (c *cdp) Screenshot(ctx context.Context, clip clipRect, viewport *[2]int) ([]byte, error) {
	if viewport != nil {
		if _, err := c.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
			"width": viewport[0], "height": viewport[1], "deviceScaleFactor": 1, "mobile": false,
		}); err != nil {
			return nil, err
		}
		defer c.Call(context.Background(), "Emulation.clearDeviceMetricsOverride", map[string]any{})
		// let the layout settle at the new size
		time.Sleep(120 * time.Millisecond)
	}
	res, err := c.Call(ctx, "Page.captureScreenshot", map[string]any{
		"format": "png",
		"clip":   map[string]any{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height, "scale": 1},
	})
	if err != nil {
		return nil, err
	}
	var out struct {
		// encoding/json decodes the base64 into these bytes
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}
