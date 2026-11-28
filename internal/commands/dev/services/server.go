package commands_dev_services

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services"
)

//go:embed client.js
var clientJS []byte

type site struct {
	files map[string][]byte
	dyn   []dynRoute
	err   string
}

type dynRoute struct {
	segs []string
	key  string
}

func newSite(outputs []entities.CodeOutput) *site {
	s := &site{files: map[string][]byte{}}
	for _, o := range outputs {
		key := path.Join(filepath.ToSlash(o.Path), o.Name)
		s.files[key] = o.Document
		if dir, ok := strings.CutSuffix(key, "/index.html"); ok && strings.Contains(dir, "[") {
			s.dyn = append(s.dyn, dynRoute{segs: strings.Split(dir, "/"), key: key})
		}
	}
	return s
}

func (s *site) lookup(urlPath string) (key string, status int) {
	p := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	candidates := []string{p, path.Join(p, "index.html")}
	if p == "" {
		candidates = []string{"index.html"}
	}
	for _, c := range candidates {
		if _, ok := s.files[c]; ok {
			return c, http.StatusOK
		}
	}
	segs := strings.Split(p, "/")
	for _, r := range s.dyn {
		if len(r.segs) != len(segs) {
			continue
		}
		match := true
		for i, want := range r.segs {
			if !(strings.HasPrefix(want, "[") && strings.HasSuffix(want, "]")) && want != segs[i] {
				match = false
				break
			}
		}
		if match {
			return r.key, http.StatusOK
		}
	}
	if first, _, _ := strings.Cut(p, "/"); first != "" {
		if _, ok := s.files[first+"/404.html"]; ok {
			return first + "/404.html", http.StatusNotFound
		}
	}
	if _, ok := s.files["404.html"]; ok {
		return "404.html", http.StatusNotFound
	}
	return "", http.StatusNotFound
}

type changeKind int

const (
	changeNone changeKind = iota
	changeCSS
	changeReload
)

var reCSSLink = regexp.MustCompile(`(<link rel=stylesheet href=)("?)(/_pierrot/[^\s">]+\.css)`)

func classifyChange(old, cur *site) (changeKind, [][2]string) {
	if old == nil {
		return changeReload, nil
	}
	var cssPairs [][2]string
	changed := false
	for key, now := range cur.files {
		before, existed := old.files[key]
		if existed && string(before) == string(now) {
			continue
		}
		changed = true
		switch {
		case strings.HasSuffix(key, ".css"):

		case strings.HasSuffix(key, ".html") && existed:
			from, to := reCSSLink.FindAllStringSubmatch(string(before), -1), reCSSLink.FindAllStringSubmatch(string(now), -1)
			norm := func(b []byte) string { return reCSSLink.ReplaceAllString(string(b), "${1}${2}CSS") }
			if len(from) != len(to) || norm(before) != norm(now) {
				return changeReload, nil
			}
			for i := range from {
				if from[i][3] != to[i][3] {
					cssPairs = append(cssPairs, [2]string{from[i][3], to[i][3]})
				}
			}
		default:
			return changeReload, nil
		}
	}
	for key := range old.files {
		if _, ok := cur.files[key]; !ok && !strings.HasSuffix(key, ".css") {
			return changeReload, nil
		}
	}
	switch {
	case !changed:
		return changeNone, nil
	case len(cssPairs) == 0:
		return changeReload, nil
	}
	return changeCSS, dedupePairs(cssPairs)
}

func dedupePairs(p [][2]string) [][2]string {
	seen := map[[2]string]bool{}
	var out [][2]string
	for _, x := range p {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

var reCSPMeta = regexp.MustCompile(`(<meta http-equiv=Content-Security-Policy content=")([^"]*)(")`)

func patchCSP(doc string) string {
	return reCSPMeta.ReplaceAllStringFunc(doc, func(m string) string {
		parts := reCSPMeta.FindStringSubmatch(m)
		dirs := strings.Split(parts[2], ";")
		add := func(name string) {
			for i, d := range dirs {
				if strings.HasPrefix(d, name+" ") {
					if !strings.Contains(d, "'self'") {
						dirs[i] = d + " 'self'"
					}
					return
				}
			}
			dirs = append(dirs, name+" 'self'")
		}
		add("script-src")
		add("connect-src")
		return parts[1] + strings.Join(dirs, ";") + parts[3]
	})
}

const clientTag = `<script src=/__pierrot/client.js></script>`

func injectDev(doc []byte) []byte { return []byte(patchCSP(string(doc)) + clientTag) }

type devServer struct {
	root     string
	settings atomic.Pointer[entities.Settings]
	state    atomic.Pointer[site]
	hub      *hub
	logf     func(format string, a ...any)

	mu       sync.Mutex
	lastWarn map[string]bool

	selfMu   sync.Mutex
	selfPath string
	selfData []byte
}

func newDevServer(root string, settings *entities.Settings, logf func(string, ...any)) *devServer {
	d := &devServer{root: root, hub: newHub(), logf: logf, lastWarn: map[string]bool{}}
	d.settings.Store(settings)
	return d
}

func (d *devServer) devSettings() *entities.Settings {
	s := *d.settings.Load()
	s.Prd.Minify = false
	s.Prd.InlineLimit = -1
	s.Prd.Compress = false
	s.Prd.CSP = "meta"
	s.Prd.Dev = true
	// Em dev a API vai pelo dev.proxy (mesma origem): as origens de produção não entram na CSP.
	s.Prd.ConnectSrc = nil
	return &s
}

func (d *devServer) rebuild() {
	d.mu.Lock()
	defer d.mu.Unlock()
	start := time.Now()

	old := d.state.Load()
	res, err := services.CompileProject(d.root, d.devSettings())
	if err != nil {
		next := &site{files: map[string][]byte{}, err: err.Error()}
		if old != nil {
			next.files, next.dyn = old.files, old.dyn
		}
		next.err = err.Error()
		d.state.Store(next)
		d.logf("erro de compilação:\n%s", err)
		d.hub.broadcast(event{"build-error", jsonMsg(err.Error())})
		return
	}

	cur := newSite(res.Outputs)
	d.state.Store(cur)
	d.writeSourceSitemap(res.SourceSitemap)
	for _, w := range res.Warnings {
		if !d.lastWarn[w] {
			d.logf("aviso: %s", w)
		}
	}
	d.lastWarn = map[string]bool{}
	for _, w := range res.Warnings {
		d.lastWarn[w] = true
	}
	d.logf("reconstruído em %s", time.Since(start).Round(time.Millisecond))

	if old == nil {
		return
	}
	kind, pairs := classifyChange(old, cur)
	switch {
	case kind == changeReload:
		d.hub.broadcast(event{"reload", "{}"})
	case kind == changeCSS:
		b, _ := json.Marshal(pairs)
		d.hub.broadcast(event{"css", string(b)})
	case old.err != "":
		d.hub.broadcast(event{"ok", "{}"})
	}
}

func jsonMsg(msg string) string {
	b, _ := json.Marshal(map[string]string{"message": msg})
	return string(b)
}

func (d *devServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__pierrot/events", d.events)
	mux.HandleFunc("/__pierrot/client.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(clientJS)
	})
	d.proxies(mux)
	mux.HandleFunc("/", d.page)
	return mux
}

// proxies monta o dev.proxy: cada prefixo vira um reverse proxy para o destino e
// o prefixo sai antes de encaminhar (/api/identity/v1/x vai para
// http://localhost:8080/v1/x). O front chama a própria origem, então a CSP de dev
// (connect-src 'self') basta e a API não precisa de CORS em dev.
func (d *devServer) proxies(mux *http.ServeMux) {
	for prefix, target := range d.settings.Load().Dev.Proxy {
		u, err := url.Parse(target)
		if err != nil || u.Scheme == "" || u.Host == "" {
			d.logf("dev.proxy %q: destino inválido %q", prefix, target)
			continue
		}
		if !strings.HasPrefix(prefix, "/") || strings.HasSuffix(prefix, "/") || prefix == "/" {
			d.logf("dev.proxy %q: o prefixo tem que começar com / e não pode terminar com /", prefix)
			continue
		}
		mux.Handle(prefix+"/", http.StripPrefix(prefix, httputil.NewSingleHostReverseProxy(u)))
	}
}

func (d *devServer) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	st := d.state.Load()
	if st == nil || len(st.files) == 0 {
		msg := "o projeto ainda não compilou"
		if st != nil && st.err != "" {
			msg = st.err
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprintf(w, `<!doctype html><meta charset=UTF-8><title>Pierrot: erro</title><pre style="font:14px/1.5 monospace;white-space:pre-wrap">%s</pre>%s`, html.EscapeString(msg), clientTag)
		return
	}

	key, status := st.lookup(r.URL.Path)
	if key == "" {
		http.Error(w, "404 página não encontrada", http.StatusNotFound)
		return
	}
	body := st.files[key]
	ctype := mime.TypeByExtension(path.Ext(key))
	switch path.Ext(key) {
	case ".woff2":
		ctype = "font/woff2"
	case ".html":
		ctype = "text/html; charset=utf-8"
		body = injectDev(body)
	case ".js":
		ctype = "text/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

func (d *devServer) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "sem suporte a streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch := d.hub.subscribe()
	defer d.hub.unsubscribe(ch)

	fmt.Fprint(w, "retry: 500\n\n")
	if st := d.state.Load(); st != nil && st.err != "" {
		fmt.Fprintf(w, "event: build-error\ndata: %s\n\n", jsonMsg(st.err))
	}
	fl.Flush()

	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, ev.data)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// writeSourceSitemap grava o sitemap gerado em set.Sitemap (dentro do src),
// para o autor ver o arquivo sem rodar o build. Só escreve quando o conteúdo
// muda e nunca toca num arquivo do autor (o builder já separa os dois casos).
func (d *devServer) writeSourceSitemap(out *entities.CodeOutput) {
	if out == nil || out.Path == "" {
		return
	}
	if cur, err := os.ReadFile(out.Path); err == nil && bytes.Equal(cur, out.Document) {
		return
	}
	d.selfMu.Lock()
	d.selfPath, d.selfData = out.Path, out.Document
	d.selfMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(out.Path), 0o755); err != nil {
		d.logf("aviso: não consegui gravar o sitemap: %v", err)
		return
	}
	if err := os.WriteFile(out.Path, out.Document, 0o644); err != nil {
		d.logf("aviso: não consegui gravar o sitemap: %v", err)
		return
	}
	rel, err := filepath.Rel(d.root, out.Path)
	if err != nil {
		rel = out.Path
	}
	d.logf("sitemap atualizado em %s", rel)
}

// isSelfWrite diz se o evento é a gravação do próprio dev no sitemap do src,
// para o watcher não refazer o build por causa dela.
func (d *devServer) isSelfWrite(path string) bool {
	d.selfMu.Lock()
	p, want := d.selfPath, d.selfData
	d.selfMu.Unlock()
	if p == "" || filepath.Clean(path) != filepath.Clean(p) {
		return false
	}
	got, err := os.ReadFile(p)
	return err == nil && bytes.Equal(got, want)
}
