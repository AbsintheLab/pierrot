package commands_dev_services

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// dev.proxy tira o prefixo e encaminha: o front chama a própria origem e o
// serviço recebe o caminho real, sem CORS.
func TestDevProxyStripsPrefix(t *testing.T) {
	var gotPath, gotMethod string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()

	settings := &entities.Settings{Dev: entities.Dev{Proxy: map[string]string{"/api/identity": upstream.URL}}}
	d := newDevServer(t.TempDir(), settings, func(string, ...any) {})
	front := httptest.NewServer(d.handler())
	defer front.Close()

	res, err := http.Post(front.URL+"/api/identity/v1/signup", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()

	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusAccepted)
	}
	if gotPath != "/v1/signup" || gotMethod != http.MethodPost {
		t.Fatalf("upstream got %s %s, want POST /v1/signup", gotMethod, gotPath)
	}
}

// Destino inválido ou prefixo malformado é ignorado (log, sem rota).
func TestDevProxySkipsInvalidEntries(t *testing.T) {
	var logs []string
	settings := &entities.Settings{Dev: entities.Dev{Proxy: map[string]string{
		"/api/bad":    "not a url",
		"api/nope":    "http://localhost:9",
		"/api/trail/": "http://localhost:9",
	}}}
	d := newDevServer(t.TempDir(), settings, func(format string, a ...any) {
		logs = append(logs, format)
	})
	front := httptest.NewServer(d.handler())
	defer front.Close()

	if len(logs) != 3 {
		t.Fatalf("logs = %d, want 3 (um por entrada inválida): %v", len(logs), logs)
	}
}
