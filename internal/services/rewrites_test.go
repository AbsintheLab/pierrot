package services

import (
	"github.com/ViitoJooj/pierrot/internal/entities"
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
	nginx, ok := outputNamed(res, "nginx.conf")
	if !ok {
		t.Fatal("nginx.conf não foi gerado")
	}
	for _, want := range []string{
		"location ~ ^/blog/[^/]+/?$ {",
		"try_files $uri $uri/index.html /blog/[id]/index.html;",
	} {
		if !strings.Contains(nginx, want) {
			t.Errorf("nginx.conf sem %q:\n%s", want, nginx)
		}
	}
}

func TestNoRewritesWithoutDynamicRoutes(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<p class=x>oi</p>", nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	for _, name := range []string{"_redirects", "nginx.conf"} {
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

func TestFallbackScriptIn404(t *testing.T) {
	res, diags := projectWith(t, headersSite(), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	doc, ok := outputNamed(res, "404.html")
	if !ok {
		t.Fatal("404.html não foi gerado")
	}
	script := fallbackScript(res404Pages(), nil, false)
	if script == "" || !strings.Contains(doc, "<script>"+script+"</script>") {
		t.Fatalf("404.html sem o script de fallback:\n%s", doc)
	}
	if !strings.Contains(doc, sha256Source(script)) {
		t.Errorf("a CSP do 404.html não libera o hash do script de fallback:\n%s", doc)
	}
	if !strings.Contains(script, `/^\/blog\/[^\/]+\/?$/,"/blog/[id]/"`) {
		t.Errorf("regra da rota ausente: %s", script)
	}
}

func TestFallbackScriptOnlyWithDynamicRoutes(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<p class=x>oi</p>", nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if doc, _ := outputNamed(res, "404.html"); strings.Contains(doc, "?_p=") {
		t.Errorf("404.html não deveria ter fallback sem rota dinâmica:\n%s", doc)
	}
}

func TestDynamicRoutesMostSpecificFirst(t *testing.T) {
	pages := []entities.Page{{Route: "/a/[x]/[y]"}, {Route: "/a/[x]/b"}, {Route: "/"}, {Route: "404"}}
	got := dynamicRoutes(pages)
	if len(got) != 2 || got[0] != "/a/[x]/b" || got[1] != "/a/[x]/[y]" {
		t.Errorf("ordem = %v", got)
	}
}

func res404Pages() []entities.Page { return []entities.Page{{Route: "/blog/[id]"}} }
