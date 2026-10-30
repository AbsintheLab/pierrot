package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func cspMode(mode string) func(*entities.Settings) {
	return func(s *entities.Settings) { s.Prd.SetCSP(mode) }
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
		t.Errorf("no modo headers o HTML não leva a política: %d >= %d", len(hdrDoc), len(metaDoc))
	}
	if _, ok := outputNamed(meta, "_headers"); ok {
		t.Error("no modo meta não existe _headers")
	}

	file, ok := outputNamed(hdr, "_headers")
	if !ok {
		t.Fatal("faltou o arquivo _headers")
	}
	policy := reCSPMeta.FindStringSubmatch(metaDoc)[1]
	if !strings.Contains(file, "/\n  Content-Security-Policy: "+policy+"\n") {
		t.Errorf("a política do _headers deve ser a mesma que iria no <meta> (com os mesmos hashes):\n%s\n%s", file, policy)
	}
	for _, path := range []string{"\n/index.html\n", "\n/404.html\n", "\n/about\n", "\n/about/\n", "\n/blog/:id\n"} {
		if !strings.Contains("\n"+file, path) {
			t.Errorf("faltou o endereço %q no _headers:\n%s", strings.TrimSpace(path), file)
		}
	}
	warned := false
	for _, w := range hdr.Warnings {
		warned = warned || strings.Contains(w, "_headers")
	}
	if !warned {
		t.Errorf("devia avisar que depende da hospedagem: %v", hdr.Warnings)
	}

	if m := reInlineJS.FindStringSubmatch(hdrDoc); m != nil && !strings.Contains(file, sha256Source(m[1])) {
		t.Errorf("o hash do script inline não está no _headers")
	}
}

func TestCSPModeDefaultsToMetaAndWarnsOnUnknown(t *testing.T) {
	res, diags := projectWith(t, headersSite(), nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(page(t, res, "index.html"), "Content-Security-Policy") {
		t.Error("o padrão é <meta>")
	}
	res, _ = projectWith(t, headersSite(), cspMode("quaisquer"))
	if !strings.Contains(page(t, res, "index.html"), "Content-Security-Policy") {
		t.Error("valor desconhecido usa <meta>")
	}
	warned := false
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, "prd.csp")
	}
	if !warned {
		t.Errorf("devia avisar do valor desconhecido: %v", res.Warnings)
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
			t.Errorf("%s: %s, quer %s", route, got, want)
		}
	}
}

func TestAsyncDefineRemovesPromiseHandlingWhenUnused(t *testing.T) {
	sync := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><button @click={f}>${n}</button>", nil)
	js := scriptOf(sync, page(t, sync, "index.html"))
	if strings.Contains(js, ".then") || strings.Contains(js, "__ASYNC__") {
		t.Errorf("sem código assíncrono o tratamento de Promise sai do runtime: %s", js)
	}
	async := build(t, "<script>\n let n = 1;\n async function f(){ await Promise.resolve(); n++; }\n</script><button @click={f}>${n}</button>", nil)
	js = scriptOf(async, page(t, async, "index.html"))
	if !strings.Contains(js, ".then") || strings.Contains(js, "__ASYNC__") {
		t.Errorf("com código assíncrono o runtime espera a Promise: %s", js)
	}
}
