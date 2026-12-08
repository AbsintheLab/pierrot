package npm

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostsAreRestricted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	if _, err := httpGet("https://evil.example/x", srv.URL, "", 10); err == nil {
		t.Error("host outside the registry")
	}
	if _, err := httpGet(srv.URL+"/chart.js", "https://registry.npmjs.org", "", 10); err == nil {
		t.Error("different scheme/host")
	}
}
