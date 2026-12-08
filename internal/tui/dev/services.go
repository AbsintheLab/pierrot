package dev

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	osexec "os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/output"
)

//go:embed client.js
var clientJS []byte

const clientTag = `<script src=/__pierrot/client.js></script>`

func listen(host, port string, strict bool) (net.Listener, error) {
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "3000"
	}
	var n int
	if _, err := fmt.Sscanf(port, "%d", &n); err != nil || n < 0 || n > 65535 {
		return nil, errors.InvalidPort(port)
	}
	tries := 21
	if strict || n == 0 {
		tries = 1
	}
	var lastErr error
	for i := range tries {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(n+i)))
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}
	if strict {
		return nil, errors.PortInUse(port, lastErr)
	}
	return nil, lastErr
}

// serve runs the dev server on ln until ctx ends. It serves the current build
// of d from memory, pushes events to open pages over Server-Sent Events,
// forwards the dev.proxy prefixes and watches the project, rebuilding when
// files change. When ctx ends (Ctrl+C) the event streams are closed first, so
// open pages do not hold the shutdown, and the server gets two seconds to
// stop; a watcher error stops it the same way. The URL shows localhost when
// no host was configured, and the browser opens when dev.open asks for it.
func serve(ctx context.Context, ln net.Listener, d *devServer) error {
	srv := &http.Server{Handler: d.handler(), ReadHeaderTimeout: 10 * time.Second}
	addr := "http://" + ln.Addr().String()
	if d.settings.Load().Dev.Host == "" {
		addr = "http://localhost:" + fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	}
	d.logf("Pierrot dev at %s", addr)
	if d.settings.Load().Dev.Open {
		if err := openBrowser(addr); err != nil {
			d.warn(errors.OpenBrowser(err))
		}
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	watchErr := make(chan error, 1)
	wctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { watchErr <- watch(wctx, d) }()

	select {
	case err := <-errc:
		return err
	case err := <-watchErr:
		if err != nil {
			shutdown(srv, d)
			return err
		}
	case <-ctx.Done():
	}
	shutdown(srv, d)
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func shutdown(srv *http.Server, d *devServer) {
	d.hub.close()
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(c)
}

var openBrowser = func(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return osexec.Command("open", url).Start()
	case "windows":
		return osexec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return osexec.Command("xdg-open", url).Start()
	}
}

type state struct {
	site *output.Site
	err  string
}

type compileFunc func(progress bubbletea.Progress) (*operator.Result, error)

type devServer struct {
	root     string
	compile  compileFunc
	settings atomic.Pointer[entities.Settings]
	state    atomic.Pointer[state]
	hub      *hub
	logf     func(format string, a ...any)

	mu       sync.Mutex
	lastWarn map[string]bool

	selfMu   sync.Mutex
	selfPath string
	selfData []byte
}

func newDevServer(root string, cfg *entities.Settings, compile compileFunc, logf func(string, ...any)) *devServer {
	d := &devServer{root: root, compile: compile, hub: newHub(), logf: logf, lastWarn: map[string]bool{}}
	d.settings.Store(cfg)
	return d
}

func (d *devServer) warn(err error) { d.logf("warning: %v", err) }

func (d *devServer) firstBuild() error {
	start := time.Now()
	var res *operator.Result
	var buildErr error
	err := bubbletea.Loading(func(progress bubbletea.Progress) error {
		res, buildErr = d.compile(progress)
		return nil
	})
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.apply(res, buildErr, start)
	return nil
}

func (d *devServer) rebuild() {
	d.mu.Lock()
	defer d.mu.Unlock()
	start := time.Now()
	res, err := d.compile(nil)
	d.apply(res, err, start)
}

func (d *devServer) apply(res *operator.Result, err error, start time.Time) {
	old := d.state.Load()
	if err != nil {
		next := &state{err: err.Error()}
		if old != nil {
			next.site = old.site
		}
		d.state.Store(next)
		d.logf("build failed:\n%s", err)
		d.hub.broadcast(event{"build-error", jsonMsg(err.Error())})
		return
	}

	cur := &state{site: output.NewSite(res.Outputs)}
	d.state.Store(cur)
	d.writeSourceSitemap(res.SourceSitemap)
	d.logWarnings(res.Warnings)
	d.logf("rebuilt in %s", time.Since(start).Round(time.Millisecond))
	if old != nil {
		d.notify(old, cur)
	}
}

func (d *devServer) logWarnings(warnings []string) {
	now := map[string]bool{}
	for _, w := range warnings {
		if !d.lastWarn[w] {
			d.logf("warning: %s", w)
		}
		now[w] = true
	}
	d.lastWarn = now
}

func (d *devServer) notify(old, cur *state) {
	kind, pairs := classifyChange(old.site, cur.site)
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

type changeKind int

const (
	changeNone changeKind = iota
	changeCSS
	changeReload
)

var reCSSLink = regexp.MustCompile(`(<link rel=stylesheet href=)("?)(/_pierrot/[^\s">]+\.css)`)

// classifyChange tells open pages what to do after a rebuild. When nothing
// changed there is nothing to send. When the only differences are CSS files,
// and the href of their <link> tags in pages that are otherwise the same, the
// pages swap the stylesheets in place (the pairs map each old URL to its new
// one) and keep their scroll position and form state. Anything else, including
// a page that disappeared, needs a full reload, and so does the first build.
func classifyChange(old, cur *output.Site) (changeKind, [][2]string) {
	if old == nil {
		return changeReload, nil
	}
	var cssPairs [][2]string
	changed := false
	for key, now := range cur.Files {
		before, existed := old.Files[key]
		if existed && bytes.Equal(before, now) {
			continue
		}
		changed = true
		if strings.HasSuffix(key, ".css") {
			continue
		}
		if !existed || !strings.HasSuffix(key, ".html") {
			return changeReload, nil
		}
		pairs, ok := cssSwaps(before, now)
		if !ok {
			return changeReload, nil
		}
		cssPairs = append(cssPairs, pairs...)
	}
	if lostFiles(old, cur) {
		return changeReload, nil
	}
	switch {
	case !changed:
		return changeNone, nil
	case len(cssPairs) == 0:
		return changeReload, nil
	}
	return changeCSS, dedupePairs(cssPairs)
}

func lostFiles(old, cur *output.Site) bool {
	for key := range old.Files {
		if _, ok := cur.Files[key]; !ok && !strings.HasSuffix(key, ".css") {
			return true
		}
	}
	return false
}

func cssSwaps(before, now []byte) ([][2]string, bool) {
	from, to := reCSSLink.FindAllStringSubmatch(string(before), -1), reCSSLink.FindAllStringSubmatch(string(now), -1)
	norm := func(b []byte) string { return reCSSLink.ReplaceAllString(string(b), "${1}${2}CSS") }
	if len(from) != len(to) || norm(before) != norm(now) {
		return nil, false
	}
	var pairs [][2]string
	for i := range from {
		if from[i][3] != to[i][3] {
			pairs = append(pairs, [2]string{from[i][3], to[i][3]})
		}
	}
	return pairs, true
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
		dirs = allowSelf(dirs, "script-src")
		dirs = allowSelf(dirs, "connect-src")
		return parts[1] + strings.Join(dirs, ";") + parts[3]
	})
}

func allowSelf(dirs []string, name string) []string {
	for i, d := range dirs {
		if strings.HasPrefix(d, name+" ") {
			if !strings.Contains(d, "'self'") {
				dirs[i] = d + " 'self'"
			}
			return dirs
		}
	}
	return append(dirs, name+" 'self'")
}

func injectDev(doc []byte) []byte { return []byte(patchCSP(string(doc)) + clientTag) }

func (d *devServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__pierrot/events", d.events)
	mux.HandleFunc("/__pierrot/client.js", func(w http.ResponseWriter, r *http.Request) {
		noStore(w, contentType(".js"))
		_, _ = w.Write(clientJS)
	})
	d.proxies(mux)
	mux.HandleFunc("/", d.page)
	return mux
}

// proxies mounts dev.proxy: each prefix becomes a reverse proxy to its target,
// and the prefix is removed before forwarding, so /api/identity/v1/x reaches
// http://localhost:8080/v1/x. The front end calls its own origin, which means
// the dev CSP (connect-src 'self') is enough and the API needs no CORS setup
// for development. An entry with an invalid target, or a prefix that does not
// start with / or ends with /, is logged and skipped.
func (d *devServer) proxies(mux *http.ServeMux) {
	for prefix, target := range d.settings.Load().Dev.Proxy {
		u, err := url.Parse(target)
		if err != nil || u.Scheme == "" || u.Host == "" {
			d.warn(errors.ProxyTarget(prefix, target))
			continue
		}
		if !strings.HasPrefix(prefix, "/") || strings.HasSuffix(prefix, "/") {
			d.warn(errors.ProxyPrefix(prefix))
			continue
		}
		mux.Handle(prefix+"/", http.StripPrefix(prefix, httputil.NewSingleHostReverseProxy(u)))
	}
}

func (d *devServer) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, errors.MethodNotAllowed(r.Method, "GET or HEAD").Error(), http.StatusMethodNotAllowed)
		return
	}
	st := d.state.Load()
	if st == nil || st.site == nil || len(st.site.Files) == 0 {
		msg := errors.NotCompiledYet().Error()
		if st != nil && st.err != "" {
			msg = st.err
		}
		writeErrorPage(w, msg)
		return
	}

	key, status := st.site.Lookup(r.URL.Path)
	if key == "" {
		http.Error(w, errors.PathNotFound(r.URL.Path).Error(), http.StatusNotFound)
		return
	}
	body := st.site.Files[key]
	if path.Ext(key) == ".html" {
		body = injectDev(body)
	}
	noStore(w, contentType(path.Ext(key)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func noStore(w http.ResponseWriter, ctype string) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
}

func contentType(ext string) string {
	switch ext {
	case ".woff2":
		return "font/woff2"
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	}
	if ctype := mime.TypeByExtension(ext); ctype != "" {
		return ctype
	}
	return "application/octet-stream"
}

func (d *devServer) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, errors.NoStreaming().Error(), http.StatusInternalServerError)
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
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		case <-r.Context().Done():
			return
		}
		fl.Flush()
	}
}

// writeSourceSitemap writes the generated sitemap to the path set.Sitemap
// names in src/ and remembers what it wrote. That write is a change inside the
// project, which would make the watcher rebuild, and the rebuild would write
// the file again. isSelfWrite breaks the loop: the watcher compares the file
// with what was written and ignores the event when they match, while a later
// edit by the author still triggers a rebuild.
func (d *devServer) writeSourceSitemap(out *entities.CodeOutput) {
	if out == nil || out.Path == "" {
		return
	}
	d.selfMu.Lock()
	d.selfPath, d.selfData = out.Path, out.Document
	d.selfMu.Unlock()
	wrote, err := output.WriteSourceSitemap(out)
	if err != nil {
		d.warn(errors.WriteSitemap(err))
		return
	}
	if wrote {
		rel, err := filepath.Rel(d.root, out.Path)
		if err != nil {
			rel = out.Path
		}
		d.logf("sitemap updated: %s", rel)
	}
}

func (d *devServer) isSelfWrite(file string) bool {
	d.selfMu.Lock()
	p, want := d.selfPath, d.selfData
	d.selfMu.Unlock()
	if p == "" || filepath.Clean(file) != filepath.Clean(p) {
		return false
	}
	got, err := os.ReadFile(p)
	return err == nil && bytes.Equal(got, want)
}

type event struct{ name, data string }

type hub struct {
	mu      sync.Mutex
	clients map[chan event]struct{}
	closed  bool
}

func newHub() *hub { return &hub{clients: map[chan event]struct{}{}} }

func (h *hub) subscribe() chan event {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan event, 16)
	if h.closed {
		close(ch)
		return ch
	}
	h.clients[ch] = struct{}{}
	return ch
}

func (h *hub) unsubscribe(ch chan event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(ch)
	}
}

func (h *hub) broadcast(ev event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- ev:
		// a slow browser misses this event; the next build sends another one
		default:
		}
	}
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.clients {
		delete(h.clients, ch)
		close(ch)
	}
}
