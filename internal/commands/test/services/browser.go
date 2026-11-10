package commands_test_services

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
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

// findBrowser acha um navegador baseado em Chromium. Ordem: --browser, a
// variável PIERROT_BROWSER, o PATH e os lugares de instalação conhecidos.
func findBrowser(override string) (string, error) {
	if override == "" {
		override = os.Getenv("PIERROT_BROWSER")
	}
	if override != "" {
		path, err := exec.LookPath(override)
		if err != nil {
			return "", fmt.Errorf("navegador %q não encontrado", override)
		}
		return path, nil
	}
	for _, name := range browserNames {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	for _, path := range browserPaths[runtime.GOOS] {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("não achei um navegador baseado em Chromium (Chrome, Chromium, Edge, Brave). Instale um ou aponte para ele com --browser ou PIERROT_BROWSER")
}

type browser struct {
	cmd     *exec.Cmd
	profile string
	stderr  *bytes.Buffer
	exited  chan struct{}

	cdpMu  sync.Mutex
	cdpc   *cdp
	cdpErr error
}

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
		// porta aleatória só em 127.0.0.1; o hover e o screenshot usam (cdp.go)
		"--remote-debugging-port=0",
		"--remote-allow-origins=http://127.0.0.1",
		// renderização estável entre máquinas: sem hinting, sem LCD e com perfil sRGB fixo
		// (os screenshots não podem depender do sistema do desenvolvedor)
		"--font-render-hinting=none", "--disable-lcd-text", "--force-color-profile=srgb",
	}
	if !headed {
		args = append(args, "--headless=new", "--disable-gpu")
	}
	if os.Geteuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	args = append(args, url)

	b := &browser{cmd: exec.Command(path, args...), profile: profile, stderr: &bytes.Buffer{}, exited: make(chan struct{})}
	b.cmd.Stderr = &limitedBuffer{buf: b.stderr, max: 4096}
	if err := b.cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return nil, fmt.Errorf("não consegui abrir %s: %w", path, err)
	}
	go func() {
		b.cmd.Wait()
		close(b.exited)
	}()
	return b, nil
}

// cdp conecta ao protocolo de depuração na primeira vez que alguém pede; o
// resultado (inclusive o erro) fica guardado.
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
