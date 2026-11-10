package commands_test_services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// cdp fala o protocolo de depuração do Chromium com a página do runner. Serve
// ao que o DOM sozinho não faz: mover o mouse de verdade (:hover) e capturar a
// tela. A conexão só abre quando um teste pede.
type cdp struct {
	ws      *websocket.Conn
	mu      sync.Mutex // escrita no websocket e pending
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

// connectCDP acha a página do runner no navegador (cuja porta o Chromium
// escreve em <perfil>/DevToolsActivePort) e conecta nela.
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
		return nil, fmt.Errorf("não consegui conectar ao protocolo de depuração do navegador: %w", err)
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
			return "", fmt.Errorf("o navegador não abriu a porta de depuração (hover e screenshot precisam dela)")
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
		return "", fmt.Errorf("não consegui listar as abas do navegador: %w", err)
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
	return "", fmt.Errorf("não achei a aba do runner no navegador")
}

func (c *cdp) read() {
	defer close(c.done)
	for {
		var raw string
		if err := websocket.Message.Receive(c.ws, &raw); err != nil {
			c.mu.Lock()
			c.err = err
			for id, ch := range c.pending {
				ch <- cdpReply{Err: fmt.Errorf("a conexão com o navegador caiu: %w", err)}
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		var m cdpMessage
		if json.Unmarshal([]byte(raw), &m) != nil || m.ID == 0 {
			continue // evento, não resposta
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Error != nil {
			ch <- cdpReply{Err: fmt.Errorf("%s", m.Error.Message)}
		} else {
			ch <- cdpReply{Result: m.Result}
		}
	}
}

// Call manda um comando e espera a resposta.
func (c *cdp) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ch := make(chan cdpReply, 1)
	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return nil, fmt.Errorf("a conexão com o navegador caiu: %w", err)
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
		return nil, fmt.Errorf("%s: o navegador não respondeu a tempo", method)
	}
}

func (c *cdp) Close() {
	c.ws.Close()
	<-c.done
}

// MoveMouse leva o ponteiro até (x, y), em pixels da janela: o navegador
// aplica :hover e dispara mouseover/mouseenter como com um mouse de verdade.
func (c *cdp) MoveMouse(ctx context.Context, x, y float64) error {
	_, err := c.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": x, "y": y})
	return err
}

// Click move o ponteiro até (x, y) e clica com o botão esquerdo, como um mouse:
// o navegador faz o hit-test, foca o elemento e dispara os eventos (isTrusted).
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

// keySpec descreve uma tecla como o protocolo a entende.
type keySpec struct {
	Key       string `json:"key"`
	Code      string `json:"code"`
	VK        int    `json:"vk"`
	Text      string `json:"text"`
	Modifiers int    `json:"modifiers"` // 1 Alt, 2 Ctrl, 4 Meta, 8 Shift
}

// PressKey aperta e solta uma tecla de verdade: o navegador a entrega ao
// elemento focado como um teclado entregaria (eventos com isTrusted, Tab
// seguindo a ordem real de foco, Enter e Espaço ativando botões...).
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

// Screenshot devolve o PNG de uma região da janela. Se viewport não for nil, a
// janela é ampliada para esse tamanho só durante a captura (elementos maiores
// que a janela).
func (c *cdp) Screenshot(ctx context.Context, clip clipRect, viewport *[2]int) ([]byte, error) {
	if viewport != nil {
		if _, err := c.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
			"width": viewport[0], "height": viewport[1], "deviceScaleFactor": 1, "mobile": false,
		}); err != nil {
			return nil, err
		}
		defer c.Call(context.Background(), "Emulation.clearDeviceMetricsOverride", map[string]any{})
		time.Sleep(120 * time.Millisecond) // o layout se acerta no novo tamanho
	}
	res, err := c.Call(ctx, "Page.captureScreenshot", map[string]any{
		"format": "png",
		"clip":   map[string]any{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height, "scale": 1},
	})
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []byte `json:"data"` // base64 → []byte pelo encoding/json
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}
