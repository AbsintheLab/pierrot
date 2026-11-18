package commands_dev_services

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func mk(files map[string]string) *site {
	s := &site{files: map[string][]byte{}}
	for k, v := range files {
		s.files[k] = []byte(v)
		if dir, ok := strings.CutSuffix(k, "/index.html"); ok && strings.Contains(dir, "[") {
			s.dyn = append(s.dyn, dynRoute{segs: strings.Split(dir, "/"), key: k})
		}
	}
	return s
}

func TestLookup(t *testing.T) {
	s := mk(map[string]string{
		"index.html": "h", "404.html": "n", "about/index.html": "a",
		"blog/[id]/index.html": "b", "_pierrot/x.css": "c",
	})
	cases := []struct {
		url, key string
		status   int
	}{
		{"/", "index.html", 200},
		{"/about", "about/index.html", 200},
		{"/about/", "about/index.html", 200},
		{"/blog/42", "blog/[id]/index.html", 200},
		{"/blog", "404.html", 404},
		{"/blog/1/2", "404.html", 404},
		{"/nada", "404.html", 404},
		{"/_pierrot/x.css", "_pierrot/x.css", 200},
		{"/../../etc/passwd", "404.html", 404},
	}
	for _, c := range cases {
		k, st := s.lookup(c.url)
		if k != c.key || st != c.status {
			t.Errorf("%s: %q %d, esperava %q %d", c.url, k, st, c.key, c.status)
		}
	}
	if k, st := mk(map[string]string{"index.html": "h"}).lookup("/x"); k != "" || st != 404 {
		t.Errorf("sem 404.html: %q %d", k, st)
	}
}

func TestPatchCSP(t *testing.T) {
	in := `<meta http-equiv=Content-Security-Policy content="default-src 'none';script-src 'sha256-abc';style-src 'self'">`
	out := patchCSP(in)
	for _, want := range []string{"script-src 'sha256-abc' 'self'", "connect-src 'self'", "default-src 'none'", "style-src 'self'"} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em %s", want, out)
		}
	}
	if strings.Contains(out, "unsafe-inline") {
		t.Error("não pode liberar inline")
	}
	if patchCSP("<p>x</p>") != "<p>x</p>" {
		t.Error("sem meta, nada muda")
	}
}

func page(css string) string {
	return `<meta http-equiv=Content-Security-Policy content="default-src 'none'"><link rel=stylesheet href=/_pierrot/` + css + `.css><p>oi`
}

func TestClassifyChange(t *testing.T) {
	base := mk(map[string]string{"index.html": page("aaaa1111"), "_pierrot/aaaa1111.css": "a{}"})
	same := mk(map[string]string{"index.html": page("aaaa1111"), "_pierrot/aaaa1111.css": "a{}"})
	css := mk(map[string]string{"index.html": page("bbbb2222"), "_pierrot/bbbb2222.css": "b{}"})
	html := mk(map[string]string{"index.html": page("aaaa1111") + "!", "_pierrot/aaaa1111.css": "a{}"})
	both := mk(map[string]string{"index.html": page("bbbb2222") + "!", "_pierrot/bbbb2222.css": "b{}"})
	newPage := mk(map[string]string{"index.html": page("aaaa1111"), "x/index.html": "x", "_pierrot/aaaa1111.css": "a{}"})

	if k, _ := classifyChange(base, same); k != changeNone {
		t.Errorf("igual: %v", k)
	}
	k, pairs := classifyChange(base, css)
	if k != changeCSS || len(pairs) != 1 || pairs[0] != [2]string{"/_pierrot/aaaa1111.css", "/_pierrot/bbbb2222.css"} {
		t.Errorf("css: %v %v", k, pairs)
	}
	for name, s := range map[string]*site{"html": html, "css+html": both, "página nova": newPage} {
		if k, _ := classifyChange(base, s); k != changeReload {
			t.Errorf("%s: %v", name, k)
		}
	}
	if k, _ := classifyChange(nil, base); k != changeReload {
		t.Error("primeira compilação recarrega")
	}
}

type fixture struct {
	root string
	url  string
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const mainSrc = `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Title("t");
    set.Default(Home);
</script>
<Page />`

const homeSrc = `<h1>ola</h1>`

func start(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	write(t, root, "settings.json", `{"dev":{"entry":"./src/main.pierrot"},"prd":{"build":"./build"}}`)
	write(t, root, "src/main.pierrot", mainSrc)
	write(t, root, "src/styles.css", "h1{color:red}")
	write(t, root, "src/pages/home/index.pierrot", homeSrc)

	s := &entities.Settings{}
	s.Dev.Entry = "./src/main.pierrot"
	s.Prd.Build = "./build"
	s.Prd.SetSelfHostFonts(false)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	svc := &DevService{logf: func(string, ...any) {}}
	go func() { defer wg.Done(); svc.serveOn(ctx, ln, root, s) }()
	t.Cleanup(func() { cancel(); wg.Wait() })
	return &fixture{root: root, url: "http://" + ln.Addr().String()}
}

func get(t *testing.T, url string) (int, string, http.Header) {
	t.Helper()
	var resp *http.Response
	var err error
	for i := 0; i < 50; i++ {
		if resp, err = http.Get(url); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func events(t *testing.T, url string) <-chan [2]string {
	t.Helper()
	resp, err := http.Get(url + "/__pierrot/events")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	out := make(chan [2]string, 32)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		var name string
		for sc.Scan() {
			l := sc.Text()
			if v, ok := strings.CutPrefix(l, "event: "); ok {
				name = v
			} else if v, ok := strings.CutPrefix(l, "data: "); ok && name != "" {
				out <- [2]string{name, v}
				name = ""
			}
		}
	}()
	time.Sleep(50 * time.Millisecond)
	return out
}

func next(t *testing.T, ch <-chan [2]string) [2]string {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("nenhum evento")
		return [2]string{}
	}
}

func TestDevServe(t *testing.T) {
	f := start(t)

	st, body, h := get(t, f.url+"/")
	if st != 200 || !strings.Contains(body, "ola") || !strings.Contains(body, "/__pierrot/client.js") {
		t.Fatalf("home: %d %s", st, body)
	}
	if h.Get("Cache-Control") != "no-store" {
		t.Error("sem no-store")
	}
	if strings.Contains(body, "<h1>ola") == false || strings.Contains(body, "\n") == false && len(body) < 10 {
		t.Error("saída deveria ser legível")
	}
	if st, _, _ := get(t, f.url+"/nao-existe"); st != 404 && st != 200 {
		t.Errorf("rota inexistente: %d", st)
	}
	if st, js, _ := get(t, f.url+"/__pierrot/client.js"); st != 200 || !strings.Contains(js, "EventSource") {
		t.Error("client.js não servido")
	}
	if _, _, hh := get(t, f.url+"/__pierrot/client.js"); !strings.HasPrefix(hh.Get("Content-Type"), "text/javascript") {
		t.Error("mime do client.js")
	}

	ev := events(t, f.url)

	write(t, f.root, "src/styles.css", "h1{color:blue}")
	if e := next(t, ev); e[0] != "css" || !strings.Contains(e[1], "/_pierrot/") {
		t.Fatalf("esperava css, veio %v", e)
	}
	_, body, _ = get(t, f.url+"/")
	if !strings.Contains(body, "/_pierrot/") {
		t.Errorf("CSS deveria ser externo no dev: %s", body)
	}

	write(t, f.root, "src/pages/home/index.pierrot", `<h1>tchau</h1>`)
	if e := next(t, ev); e[0] != "reload" {
		t.Fatalf("esperava reload, veio %v", e)
	}
	if _, body, _ = get(t, f.url+"/"); !strings.Contains(body, "tchau") {
		t.Error("conteúdo não atualizou")
	}

	write(t, f.root, "src/pages/home/index.pierrot", `<div><h1>quebrado</div>${`)
	if e := next(t, ev); e[0] != "build-error" {
		t.Fatalf("esperava build-error, veio %v", e)
	}
	if _, body, _ = get(t, f.url+"/"); !strings.Contains(body, "tchau") {
		t.Error("deveria seguir servindo a última versão boa")
	}

	if e := next(t, events(t, f.url)); e[0] != "build-error" {
		t.Errorf("cliente novo: %v", e)
	}

	write(t, f.root, "src/pages/home/index.pierrot", `<h1>de volta</h1>`)
	if e := next(t, ev); e[0] != "reload" {
		t.Fatalf("esperava reload, veio %v", e)
	}
	if _, body, _ = get(t, f.url+"/"); !strings.Contains(body, "de volta") {
		t.Error("não voltou")
	}
}

func TestListenPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port
	p := func() string { return strings.TrimPrefix(busy.Addr().String(), "127.0.0.1:") }

	if _, err := listen("127.0.0.1", p(), true); err == nil {
		t.Error("strictPort deveria falhar")
	}
	ln, err := listen("127.0.0.1", p(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got == port || got > port+20 {
		t.Errorf("porta %d", got)
	}
	if _, err := listen("127.0.0.1", "abc", false); err == nil {
		t.Error("porta inválida")
	}
}

func TestWriteSourceSitemap(t *testing.T) {
	root := t.TempDir()
	var logs []string
	d := newDevServer(root, &entities.Settings{}, func(f string, a ...any) { logs = append(logs, f) })
	path := filepath.Join(root, "src", "assets", "sitemap.xml")
	out := &entities.CodeOutput{Name: "sitemap.xml", Path: path, Document: entities.Document("<urlset/>")}

	d.writeSourceSitemap(out)
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "<urlset/>" {
		t.Fatalf("o dev devia gravar o sitemap no src: %q %v", got, err)
	}
	if !d.isSelfWrite(path) {
		t.Error("a gravação do próprio dev não pode disparar outro rebuild")
	}

	n := len(logs)
	d.writeSourceSitemap(out)
	if len(logs) != n {
		t.Error("conteúdo igual não deve regravar nem logar de novo")
	}

	os.WriteFile(path, []byte("<urlset>editado</urlset>"), 0o644)
	if d.isSelfWrite(path) {
		t.Error("edição do autor tem que disparar rebuild")
	}
	d.writeSourceSitemap(nil)
}
