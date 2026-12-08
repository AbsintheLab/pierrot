package test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestBridgeRejectsForeignRequests(t *testing.T) {
	srv := &server{host: "127.0.0.1:5555", root: t.TempDir()}
	handlers := map[string]http.HandlerFunc{"/__test/hover": srv.hover, "/__test/snapshot": srv.snapshot}

	cases := []struct {
		name   string
		method string
		host   string
		origin string
		want   int
	}{
		{"GET", http.MethodGet, "127.0.0.1:5555", "", http.StatusMethodNotAllowed},
		{"another host (DNS rebinding)", http.MethodPost, "evil.example:5555", "", http.StatusForbidden},
		{"another origin (CSRF)", http.MethodPost, "127.0.0.1:5555", "https://evil.example", http.StatusForbidden},
		{"origin with another port", http.MethodPost, "127.0.0.1:5555", "http://127.0.0.1:9999", http.StatusForbidden},
	}
	for path, h := range handlers {
		for _, c := range cases {
			req := httptest.NewRequest(c.method, path, strings.NewReader(`{"x":1,"y":1}`))
			req.Host = c.host
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			rec := httptest.NewRecorder()
			h(rec, req)
			if rec.Code != c.want {
				t.Errorf("%s %s: HTTP %d, want %d", path, c.name, rec.Code, c.want)
			}
		}
	}

	// the runner itself (same origin) passes the check; with no browser the error is a different one
	req := httptest.NewRequest(http.MethodPost, "/__test/hover", strings.NewReader(`{"x":1,"y":1}`))
	req.Host = "127.0.0.1:5555"
	req.Header.Set("Origin", "http://127.0.0.1:5555")
	rec := httptest.NewRecorder()
	srv.hover(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("same origin without a browser: HTTP %d, want 503", rec.Code)
	}
}

func TestSnapshotPathsLiveInTheCacheNotInTheProject(t *testing.T) {
	b, a, d, err := snapshotPaths("/c/shots/proj", "/c/fail/proj", "src/pages/home/index_test.pierrot", "hero")
	if err != nil {
		t.Fatal(err)
	}
	for got, want := range map[string]string{
		b: "/c/shots/proj/src/pages/home/index_test/hero.png",
		a: "/c/fail/proj/src/pages/home/index_test/hero.actual.png",
		d: "/c/fail/proj/src/pages/home/index_test/hero.diff.png",
	} {
		if filepath.ToSlash(got) != want {
			t.Errorf("%s, want %s", got, want)
		}
	}

	// without --keep-screenshots there is no failure folder: only the baseline gets a path
	b, a, d, err = snapshotPaths("/c/shots/proj", "", "x_test.pierrot", "n")
	if err != nil || a != "" || d != "" || filepath.ToSlash(b) != "/c/shots/proj/x_test/n.png" {
		t.Errorf("no failures folder: %q %q %q %v", b, a, d, err)
	}

	// a test path outside the project (absolute) or with .. never escapes the cache folder
	for _, rel := range []string{"/etc/passwd_test.pierrot", "../../fora_test.pierrot", "a/../../../fora_test.pierrot"} {
		b, a, d, err := snapshotPaths("/c/shots/proj", "/c/fail/proj", rel, "n")
		if err != nil {
			continue
		}
		for _, p := range []string{b, a, d} {
			if !strings.HasPrefix(filepath.ToSlash(p), "/c/shots/proj/") && !strings.HasPrefix(filepath.ToSlash(p), "/c/fail/proj/") {
				t.Errorf("%q escaped the cache: %s", rel, p)
			}
		}
	}
}

func TestSnapshotNames(t *testing.T) {
	for _, bad := range []string{"../outside", "a/b", ".oculto", "", "x y", strings.Repeat("a", 81), "a\x00b"} {
		if snapshotName.MatchString(bad) {
			t.Errorf("name %q should not be accepted", bad)
		}
	}
	for _, ok := range []string{"hero", "hero-dark", "card_1", "a.b", "A1"} {
		if !snapshotName.MatchString(ok) {
			t.Errorf("name %q should be accepted", ok)
		}
	}
}
