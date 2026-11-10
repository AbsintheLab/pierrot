package commands_test_services

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

//go:embed runner.html
var runnerHTML []byte

//go:embed runner.js
var runnerJS []byte

type manifestTarget struct {
	File    string `json:"file"`
	Kind    string `json:"kind"`
	URL     string `json:"url"`
	Dynamic bool   `json:"dynamic"`
}

type manifestTest struct {
	Name   string `json:"name"`
	Target bool   `json:"target"`
}

type manifestSuite struct {
	File   string          `json:"file"`
	Bundle string          `json:"bundle"`
	Tests  []manifestTest  `json:"tests"`
	Target *manifestTarget `json:"target"`
}

type manifest struct {
	Wait    int             `json:"wait"`
	Timeout int             `json:"timeout"`
	Seed    int64           `json:"seed"`
	Filter  string          `json:"filter"`
	Origins []string        `json:"origins"`
	Suites  []manifestSuite `json:"suites"`
}

// static é um alvo servido de uma pasta; mem tem arquivos gerados (a página
// que carrega um .css ou .js alvo).
type static struct {
	dir string
	mem map[string][]byte
}

type server struct {
	manifest manifest
	bundles  [][]byte
	site     *site
	statics  []*static
	events   chan map[string]any

	root   string // raiz do projeto (resolve o arquivo de cada suíte)
	host   string // host:porta do servidor, para recusar pedidos de outras origens
	update bool   // --update-snapshots

	shotDir  string // baselines (cache do pierrot); vazio se não deu para resolver
	shotErr  error
	failDir  string // captura e diff das falhas; só usado com --keep-screenshots
	keepFail bool

	mu sync.Mutex
	br *browser
}

func (s *server) setBrowser(b *browser) {
	s.mu.Lock()
	s.br = b
	s.mu.Unlock()
}

func newServer(m manifest, suites []*entities.TestSuite, s *site, statics []*static) *server {
	srv := &server{manifest: m, site: s, statics: statics, events: make(chan map[string]any, 256)}
	for _, su := range suites {
		srv.bundles = append(srv.bundles, su.Bundle)
	}
	return srv
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__test/runner.html", func(w http.ResponseWriter, r *http.Request) {
		serve(w, ".html", runnerHTML, http.StatusOK)
	})
	mux.HandleFunc("/__test/runner.js", func(w http.ResponseWriter, r *http.Request) {
		serve(w, ".js", runnerJS, http.StatusOK)
	})
	mux.HandleFunc("/__test/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(s.manifest)
		serve(w, ".json", b, http.StatusOK)
	})
	mux.HandleFunc("/__test/suite/", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/__test/suite/"), ".js"))
		if err != nil || n < 0 || n >= len(s.bundles) {
			http.NotFound(w, r)
			return
		}
		serve(w, ".js", s.bundles[n], http.StatusOK)
	})
	mux.HandleFunc("/__test/event", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var ev map[string]any
		if json.Unmarshal(body, &ev) == nil {
			s.events <- ev
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__test/hover", s.hover)
	mux.HandleFunc("/__test/snapshot", s.snapshot)
	mux.HandleFunc("/__test/key", s.key)
	mux.HandleFunc("/__test/click", s.click)
	mux.HandleFunc("/__test/f/", s.staticTarget)
	mux.HandleFunc("/", s.page)
	return mux
}

func serve(w http.ResponseWriter, ext string, body []byte, status int) {
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".html":
		ctype = "text/html; charset=utf-8"
	case ".js", ".mjs":
		ctype = "text/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	case ".json":
		ctype = "application/json"
	case ".woff2":
		ctype = "font/woff2"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(body)
}

func (s *server) staticTarget(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/__test/f/")
	num, file, _ := strings.Cut(rest, "/")
	n, err := strconv.Atoi(num)
	if err != nil || n < 0 || n >= len(s.statics) {
		http.NotFound(w, r)
		return
	}
	if body, ok := s.fromStatic(s.statics[n], file); ok {
		serve(w, path.Ext(file), body, http.StatusOK)
		return
	}
	http.NotFound(w, r)
}

func (s *server) fromStatic(st *static, rel string) ([]byte, bool) {
	rel = strings.TrimPrefix(path.Clean("/"+rel), "/")
	if b, ok := st.mem[rel]; ok {
		return b, true
	}
	full := filepath.Join(st.dir, filepath.FromSlash(rel))
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		full = filepath.Join(full, "index.html")
	}
	b, err := os.ReadFile(full)
	return b, err == nil
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	if s.site != nil {
		if key, status := s.site.lookup(r.URL.Path); key != "" {
			// o 404 do site só vale se nenhum alvo de pasta tem o arquivo
			if status == http.StatusOK || !s.anyStatic(r.URL.Path) {
				serve(w, path.Ext(key), s.site.files[key], status)
				return
			}
		}
	}
	// html alvo que referencia /style.css, /img.png...: tenta a pasta de cada um
	for _, st := range s.statics {
		if b, ok := s.fromStatic(st, r.URL.Path); ok {
			serve(w, path.Ext(r.URL.Path), b, http.StatusOK)
			return
		}
	}
	http.Error(w, fmt.Sprintf("404 %s não encontrado", r.URL.Path), http.StatusNotFound)
}

func (s *server) anyStatic(urlPath string) bool {
	for _, st := range s.statics {
		if _, ok := s.fromStatic(st, urlPath); ok {
			return true
		}
	}
	return false
}

// site é o build em memória; lookup segue as mesmas regras do `pierrot dev`
// (pasta com index.html, rota dinâmica [param], 404.html).
type site struct {
	files map[string][]byte
	dyn   []dynRoute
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
