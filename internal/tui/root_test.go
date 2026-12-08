package tui

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInterruptContextCancelsAndForcesExit(t *testing.T) {
	code := make(chan int, 1)
	oldExit, oldGrace := exit, InterruptGrace
	exit, InterruptGrace = func(c int) { code <- c }, 50*time.Millisecond
	defer func() { exit, InterruptGrace = oldExit, oldGrace }()

	ctx, stop := InterruptContext()
	defer stop()
	select {
	case <-ctx.Done():
		t.Fatal("the context should not be canceled before the signal")
	default:
	}

	p, err := os.FindProcess(os.Getpid())
	if err == nil {
		err = p.Signal(os.Interrupt)
	}
	if err != nil {
		t.Skipf("this system cannot send Ctrl+C to its own process: %v", err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Ctrl+C did not cancel the context")
	}
	select {
	case c := <-code:
		if c != 130 {
			t.Errorf("exit code %d, expected 130", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("with the program not exiting, the grace limit should force the exit")
	}
}

func TestInterruptContextStopWithoutSignal(t *testing.T) {
	code := make(chan int, 1)
	oldExit, oldGrace := exit, InterruptGrace
	exit, InterruptGrace = func(c int) { code <- c }, 20*time.Millisecond
	defer func() { exit, InterruptGrace = oldExit, oldGrace }()

	ctx, stop := InterruptContext()
	stop()
	<-ctx.Done()
	select {
	case <-code:
		t.Fatal("a normal stop cannot force the exit")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{
		{"0.0.1", "v0.1.0", true},
		{"0.1.0", "v0.1.0", false},
		{"0.2.0", "v0.1.0", false},
		{"0.0.1", "v0.0.0-20261127225200-cf28707aaaaa", false},
		{"0.0.1", "", false},
	} {
		if got := newer(c.cur, c.latest); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.cur, c.latest, got)
		}
	}
}

func TestHuman(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KB", 5 << 20: "5.0 MB", 2362232012: "2.2 GB"} {
		if got := HumanSize(n); got != want {
			t.Errorf("HumanSize(%d) = %q, expected %q", n, got, want)
		}
	}
}

func withLatest(t *testing.T, url string) {
	t.Helper()
	old := latestURL
	latestURL = url
	t.Cleanup(func() { latestURL = old })
}

func TestInfoShowsVersionUpdateAndWhatIsInstalled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PIERROT_HOME", dir)
	for _, d := range []string{"pkg/mod/chart.js@4.5.0", "pkg/mod/@kurkle/color@0.3.4", "pkg/mod/.tmp-1", "cache/fonts"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "cache", "fonts", "a.woff2"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Version":"v0.1.0","Time":"2026-12-01T00:00:00Z"}`))
	}))
	defer srv.Close()
	withLatest(t, srv.URL)

	var reports []string
	lines, err := facts("0.0.1", func(done, total int) { reports = append(reports, fmt.Sprintf("%d/%d", done, total)) })
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Join(lines, "\n")
	for _, want := range []string{"Pierrot 0.0.1", "new version: v0.1.0", "  libs: 2 (", "  cache/fonts: 2.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Join(reports, " ") != "1/3 2/3 3/3" {
		t.Errorf("progress: %v", reports)
	}

	var buf bytes.Buffer
	printBeside(&buf, logo, lines)
	if first, _, _ := strings.Cut(buf.String(), "\n"); !strings.HasPrefix(first, "⠀⠀⢸⣦⡀") || !strings.HasSuffix(first, "   Pierrot 0.0.1") {
		t.Errorf("the version goes next to the image: %q", first)
	}
}

func TestInfoWithoutNetwork(t *testing.T) {
	t.Setenv("PIERROT_HOME", t.TempDir())
	withLatest(t, "http://127.0.0.1:1")
	lines, err := facts("0.0.1", nil)
	if err != nil || lines[1] != "could not check for a newer version" || lines[4] != "  libs: 0 (0 B)" {
		t.Fatalf("without network and with nothing installed: %q %v", lines, err)
	}
}
