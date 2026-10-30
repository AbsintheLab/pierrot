package services

import (
	"strings"
	"testing"
)

func TestDynamicRoutesGenerateRewrites(t *testing.T) {
	res, diags := projectWith(t, headersSite(), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	redirects, ok := outputNamed(res, "_redirects")
	if !ok {
		t.Fatal("_redirects não foi gerado")
	}
	if want := "/blog/:id  /blog/[id]/index.html  200\n"; redirects != want {
		t.Errorf("_redirects = %q, quer %q", redirects, want)
	}
	nginx, ok := outputNamed(res, "nginx.pierrot.conf")
	if !ok {
		t.Fatal("nginx.pierrot.conf não foi gerado")
	}
	for _, want := range []string{
		"location ~ ^/blog/[^/]+/?$ {",
		"try_files $uri $uri/index.html /blog/[id]/index.html;",
	} {
		if !strings.Contains(nginx, want) {
			t.Errorf("nginx.pierrot.conf sem %q:\n%s", want, nginx)
		}
	}
}

func TestNoRewritesWithoutDynamicRoutes(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<p class=x>oi</p>", nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	for _, name := range []string{"_redirects", "nginx.pierrot.conf"} {
		if _, ok := outputNamed(res, name); ok {
			t.Errorf("%s não deveria existir sem rota dinâmica", name)
		}
	}
}

func TestNginxPattern(t *testing.T) {
	for route, want := range map[string]string{
		"/post/[id]":                "/post/[^/]+",
		"/post/[id]/comments/[cid]": "/post/[^/]+/comments/[^/]+",
		"/v1.0/[id]":                `/v1\.0/[^/]+`,
	} {
		if got := nginxPattern(route); got != want {
			t.Errorf("nginxPattern(%q) = %q, quer %q", route, got, want)
		}
	}
}
