package commands_test_services

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// hover e screenshot só aceitam pedidos do runner, no endereço do servidor de
// teste: uma página qualquer aberta no navegador do usuário não pode mandar
// comandos ao navegador de teste.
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
		{"outro host (DNS rebinding)", http.MethodPost, "evil.example:5555", "", http.StatusForbidden},
		{"outra origem (CSRF)", http.MethodPost, "127.0.0.1:5555", "https://evil.example", http.StatusForbidden},
		{"origem com outra porta", http.MethodPost, "127.0.0.1:5555", "http://127.0.0.1:9999", http.StatusForbidden},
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
				t.Errorf("%s %s: HTTP %d, queria %d", path, c.name, rec.Code, c.want)
			}
		}
	}

	// o runner (mesma origem) passa da checagem; sem navegador o erro é outro
	req := httptest.NewRequest(http.MethodPost, "/__test/hover", strings.NewReader(`{"x":1,"y":1}`))
	req.Host = "127.0.0.1:5555"
	req.Header.Set("Origin", "http://127.0.0.1:5555")
	rec := httptest.NewRecorder()
	srv.hover(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("mesma origem sem navegador: HTTP %d, queria 503", rec.Code)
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
			t.Errorf("%s, queria %s", got, want)
		}
	}

	// sem --keep-screenshots não há pasta de falhas: só o baseline tem caminho
	b, a, d, err = snapshotPaths("/c/shots/proj", "", "x_test.pierrot", "n")
	if err != nil || a != "" || d != "" || filepath.ToSlash(b) != "/c/shots/proj/x_test/n.png" {
		t.Errorf("sem pasta de falhas: %q %q %q %v", b, a, d, err)
	}

	// um caminho de teste fora do projeto (absoluto) ou com .. nunca escapa da pasta do cache
	for _, rel := range []string{"/etc/passwd_test.pierrot", "../../fora_test.pierrot", "a/../../../fora_test.pierrot"} {
		b, a, d, err := snapshotPaths("/c/shots/proj", "/c/fail/proj", rel, "n")
		if err != nil {
			continue
		}
		for _, p := range []string{b, a, d} {
			if !strings.HasPrefix(filepath.ToSlash(p), "/c/shots/proj/") && !strings.HasPrefix(filepath.ToSlash(p), "/c/fail/proj/") {
				t.Errorf("%q escapou do cache: %s", rel, p)
			}
		}
	}

	for _, bad := range []string{"../fora", "a/b", ".oculto", "", "x y", strings.Repeat("a", 81), "a\x00b"} {
		if snapshotName.MatchString(bad) {
			t.Errorf("nome %q não devia ser aceito", bad)
		}
	}
	for _, ok := range []string{"hero", "hero-dark", "card_1", "a.b", "A1"} {
		if !snapshotName.MatchString(ok) {
			t.Errorf("nome %q devia ser aceito", ok)
		}
	}
}
