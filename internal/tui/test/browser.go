package test

import (
	"bytes"
	"context"
	"os"
	osexec "os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

var browserNames = []string{
	"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome",
	"brave-browser", "brave", "microsoft-edge", "microsoft-edge-stable", "msedge",
}

var browserPaths = map[string][]string{
	"darwin": {
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	},
	"windows": {
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	},
}

func findBrowser(override string) (string, error) {
	if override == "" {
		override = os.Getenv("PIERROT_BROWSER")
	}
	if override != "" {
		path, err := osexec.LookPath(override)
		if err != nil {
			return "", errors.BrowserNotFound(override)
		}
		return path, nil
	}
	for _, name := range browserNames {
		if path, err := osexec.LookPath(name); err == nil {
			return path, nil
		}
	}
	for _, path := range browserPaths[runtime.GOOS] {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.NoChromium()
}

type browser struct {
	cmd     *osexec.Cmd
	profile string
	stderr  *bytes.Buffer
	exited  chan struct{}

	cdpMu  sync.Mutex
	cdpc   *cdp
	cdpErr error
}

// launchBrowser starts Chromium with a throwaway profile, pointed at the
// runner page. The flags keep it quiet and reproducible: no first-run screens,
// extensions or sync, a fixed 1280x800 window at scale 1, and fonts rendered
// without hinting or LCD smoothing in a fixed sRGB profile, so screenshots
// match from one machine to another. The DevTools port is random and only
// listens on 127.0.0.1; the cdp client uses it for real hover, clicks, keys and
// screenshots. --no-sandbox is added when running as root, where Chromium
// refuses to start otherwise.
func launchBrowser(path, url string, headed bool) (*browser, error) {
	profile, err := os.MkdirTemp("", "pierrot-test-")
	if err != nil {
		return nil, err
	}
	args := []string{
		"--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
		"--disable-background-networking", "--disable-default-apps", "--disable-popup-blocking",
		"--disable-dev-shm-usage", "--mute-audio", "--hide-scrollbars", "--force-device-scale-factor=1",
		"--window-size=1280,800",

		"--remote-debugging-port=0",
		"--remote-allow-origins=http://127.0.0.1",

		"--font-render-hinting=none", "--disable-lcd-text", "--force-color-profile=srgb",
	}
	if !headed {
		args = append(args, "--headless=new", "--disable-gpu")
	}
	if os.Geteuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	args = append(args, url)

	b := &browser{cmd: osexec.Command(path, args...), profile: profile, stderr: &bytes.Buffer{}, exited: make(chan struct{})}
	b.cmd.Stderr = &limitedBuffer{buf: b.stderr, max: 4096}
	if err := b.cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return nil, errors.BrowserStart(path, err)
	}
	go func() {
		b.cmd.Wait()
		close(b.exited)
	}()
	return b, nil
}

func (b *browser) cdp(ctx context.Context) (*cdp, error) {
	b.cdpMu.Lock()
	defer b.cdpMu.Unlock()
	if b.cdpc == nil && b.cdpErr == nil {
		b.cdpc, b.cdpErr = connectCDP(ctx, b.profile)
	}
	return b.cdpc, b.cdpErr
}

func (b *browser) close() {
	b.cdpMu.Lock()
	if b.cdpc != nil {
		b.cdpc.Close()
		b.cdpc = nil
	}
	b.cdpMu.Unlock()
	if b.cmd.Process != nil {
		b.cmd.Process.Kill()
	}
	<-b.exited
	os.RemoveAll(b.profile)
}

func (b *browser) errorTail() string {
	lines := strings.Split(strings.TrimSpace(b.stderr.String()), "\n")
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		if len(p) > room {
			l.buf.Write(p[:room])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}
