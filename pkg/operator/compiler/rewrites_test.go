package compiler

import (
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestDynamicRoutesGenerateRewrites(t *testing.T) {
	res, diags := projectWith(t, headersSite(), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	redirects, ok := outputNamed(res, "_redirects")
	if !ok {
		t.Fatal("_redirects was not generated")
	}
	if want := "/blog/:id  /blog/[id]/index.html  200\n"; redirects != want {
		t.Errorf("_redirects = %q, want %q", redirects, want)
	}
	nginx, ok := outputNamed(res, "nginx.conf")
	if !ok {
		t.Fatal("nginx.conf was not generated")
	}
	for _, want := range []string{
		"location ~ ^/blog/[^/]+/?$ {",
		"try_files $uri $uri/index.html /blog/[id]/index.html;",
	} {
		if !strings.Contains(nginx, want) {
			t.Errorf("nginx.conf without %q:\n%s", want, nginx)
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
			t.Errorf("%s should not exist without a dynamic route", name)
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
			t.Errorf("nginxPattern(%q) = %q, want %q", route, got, want)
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
		t.Fatal("404.html was not generated")
	}
	script := fallbackScript(res404Pages(), nil)
	if script == "" || !strings.Contains(doc, "<script>"+script+"</script>") {
		t.Fatalf("404.html without the fallback script:\n%s", doc)
	}
	if !strings.Contains(doc, sha256Source(script)) {
		t.Errorf("the CSP of 404.html does not allow the hash of the fallback script:\n%s", doc)
	}
	if !strings.Contains(script, `/^\/blog\/[^\/]+\/?$/,"/blog/[id]/"`) {
		t.Errorf("missing route rule: %s", script)
	}
}

func TestFallbackScriptOnlyWithDynamicRoutes(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<p class=x>oi</p>", nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if doc, _ := outputNamed(res, "404.html"); strings.Contains(doc, "?_p=") {
		t.Errorf("404.html should not have a fallback without a dynamic route:\n%s", doc)
	}
}

func TestDynamicRoutesMostSpecificFirst(t *testing.T) {
	pages := []entities.Page{{Route: "/a/[x]/[y]"}, {Route: "/a/[x]/b"}, {Route: "/"}, {Route: "404"}}
	got := dynamicRoutes(pages)
	if len(got) != 2 || got[0] != "/a/[x]/b" || got[1] != "/a/[x]/[y]" {
		t.Errorf("order = %v", got)
	}
}

func res404Pages() []entities.Page { return []entities.Page{{Route: "/blog/[id]"}} }
