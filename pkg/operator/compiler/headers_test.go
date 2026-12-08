package compiler

import (
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func cspMode(mode string) func(*entities.Settings) {
	return func(s *entities.Settings) { s.Prd.CSP = mode }
}

func headersSite() map[string]string {
	return siteWith(`.x{margin:1px}`, "<script>\n let n = 1;\n function f(){ n++; }\n</script><p class=x>${n}</p><button @click={f}>+</button>", map[string]string{
		"src/pages/about/index.pierrot":     "<p>sobre</p>",
		"src/pages/blog/[id]/index.pierrot": "<p>post</p>",
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
</script><Page />`,
		"src/pages/errors/index.pierrot": "<p>404</p>",
	})
}

func outputNamed(res *entities.BuildResult, name string) (string, bool) {
	for _, o := range res.Outputs {
		if o.Name == name && o.Path == "" {
			return string(o.Document), true
		}
	}
	return "", false
}

func TestCSPInHeadersFile(t *testing.T) {
	meta, diags := projectWith(t, headersSite(), cspMode("meta"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	hdr, diags := projectWith(t, headersSite(), cspMode("headers"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}

	metaDoc, hdrDoc := page(t, meta, "index.html"), page(t, hdr, "index.html")
	if strings.Contains(hdrDoc, "Content-Security-Policy") || len(hdrDoc) >= len(metaDoc) {
		t.Errorf("in headers mode the HTML does not carry the policy: %d >= %d", len(hdrDoc), len(metaDoc))
	}
	if _, ok := outputNamed(meta, "_headers"); ok {
		t.Error("in meta mode there is no _headers")
	}

	file, ok := outputNamed(hdr, "_headers")
	if !ok {
		t.Fatal("missing the _headers file")
	}
	policy := reCSPMeta.FindStringSubmatch(metaDoc)[1]
	if !strings.Contains(file, "/\n  Content-Security-Policy: "+policy+"\n") {
		t.Errorf("the _headers policy should be the same one that would go in the <meta> (with the same hashes):\n%s\n%s", file, policy)
	}
	for _, path := range []string{"\n/index.html\n", "\n/404.html\n", "\n/about\n", "\n/about/\n", "\n/blog/:id\n"} {
		if !strings.Contains("\n"+file, path) {
			t.Errorf("missing the address %q in _headers:\n%s", strings.TrimSpace(path), file)
		}
	}
	warned := false
	for _, w := range hdr.Warnings {
		warned = warned || strings.Contains(w, "_headers")
	}
	if !warned {
		t.Errorf("should warn that it depends on the host: %v", hdr.Warnings)
	}

	if m := reInlineJS.FindStringSubmatch(hdrDoc); m != nil && !strings.Contains(file, sha256Source(m[1])) {
		t.Errorf("the hash of the inline script is not in _headers")
	}
}

func TestCSPModeDefaultsToMetaAndWarnsOnUnknown(t *testing.T) {
	res, diags := projectWith(t, headersSite(), nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(page(t, res, "index.html"), "Content-Security-Policy") {
		t.Error("the default is <meta>")
	}
	res, _ = projectWith(t, headersSite(), cspMode("quaisquer"))
	if !strings.Contains(page(t, res, "index.html"), "Content-Security-Policy") {
		t.Error("an unknown value uses <meta>")
	}
	warned := false
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, "prd.csp")
	}
	if !warned {
		t.Errorf("should warn about the unknown value: %v", res.Warnings)
	}
}

func TestHeaderPaths(t *testing.T) {
	for route, want := range map[string]string{
		"/":            "/ /index.html",
		"404":          "/404.html",
		"/about":       "/about /about/",
		"/blog/[id]":   "/blog/:id /blog/:id/",
		"/a/[x]/b/[y]": "/a/:x/b/:y /a/:x/b/:y/",
	} {
		if got := strings.Join(headerPaths(route), " "); got != want {
			t.Errorf("%s: %s, want %s", route, got, want)
		}
	}
}

func TestAsyncDefineRemovesPromiseHandlingWhenUnused(t *testing.T) {
	sync := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><button @click={f}>${n}</button>", nil)
	js := scriptOf(sync, page(t, sync, "index.html"))
	if strings.Contains(js, ".then") || strings.Contains(js, "__ASYNC__") {
		t.Errorf("without async code the Promise handling leaves the runtime: %s", js)
	}
	async := build(t, "<script>\n let n = 1;\n async function f(){ await Promise.resolve(); n++; }\n</script><button @click={f}>${n}</button>", nil)
	js = scriptOf(async, page(t, async, "index.html"))
	if !strings.Contains(js, ".then") || strings.Contains(js, "__ASYNC__") {
		t.Errorf("with async code the runtime waits for the Promise: %s", js)
	}
}
