package test

import (
	_ "embed"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/output"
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

// static is a target served from a folder; mem holds generated files, such as
// the page that loads a target .css or .js.
type static struct {
	dir string
	mem map[string][]byte
}

type server struct {
	manifest manifest
	bundles  [][]byte
	site     *output.Site
	statics  []*static
	events   chan map[string]any

	// project root, to resolve the file of each suite
	root string
	// host:port of the server, to refuse requests from other origins
	host   string
	update bool

	// baselines in the Pierrot cache; empty when it could not be resolved
	shotDir string
	shotErr error
	// capture and diff of failures, only used with --keep-screenshots
	failDir  string
	keepFail bool

	mu sync.Mutex
	br *browser
}

func (s *server) setBrowser(b *browser) {
	s.mu.Lock()
	s.br = b
	s.mu.Unlock()
}

func newServer(m manifest, suites []*entities.TestSuite, s *output.Site, statics []*static) *server {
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
		http.Error(w, errors.MethodNotAllowed(r.Method, "GET or HEAD").Error(), http.StatusMethodNotAllowed)
		return
	}
	if s.site != nil {
		if key, status := s.site.Lookup(r.URL.Path); key != "" {

			// the site's 404 only counts when no folder target has the file
			if status == http.StatusOK || !s.anyStatic(r.URL.Path) {
				serve(w, path.Ext(key), s.site.Files[key], status)
				return
			}
		}
	}

	// an html target that links /style.css, /img.png...: try the folder of each target
	for _, st := range s.statics {
		if b, ok := s.fromStatic(st, r.URL.Path); ok {
			serve(w, path.Ext(r.URL.Path), b, http.StatusOK)
			return
		}
	}
	http.Error(w, errors.PathNotFound(r.URL.Path).Error(), http.StatusNotFound)
}

func (s *server) anyStatic(urlPath string) bool {
	for _, st := range s.statics {
		if _, ok := s.fromStatic(st, urlPath); ok {
			return true
		}
	}
	return false
}
