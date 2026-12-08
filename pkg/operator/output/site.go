package output

import (
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// Site is a build kept in memory and served by `pierrot dev` and
// `pierrot test`. Files maps each path inside the build folder
// ("blog/index.html", "_pierrot/1a2b3c4d.css") to its content. Routes with
// [param] segments are indexed apart, because a request for /post/42 has to
// find post/[id]/index.html the same way a host would after applying the
// rewrite rules the build emits.
type Site struct {
	Files map[string][]byte
	dyn   []dynRoute
}

type dynRoute struct {
	segs []string
	key  string
}

func NewSite(outputs []entities.CodeOutput) *Site {
	s := &Site{Files: map[string][]byte{}}
	for _, o := range outputs {
		key := path.Join(filepath.ToSlash(o.Path), o.Name)
		s.Files[key] = o.Document
		if dir, ok := strings.CutSuffix(key, "/index.html"); ok && strings.Contains(dir, "[") {
			s.dyn = append(s.dyn, dynRoute{segs: strings.Split(dir, "/"), key: key})
		}
	}
	return s
}

// Lookup finds the file that answers urlPath and the status to send with it.
// It tries, in order: the exact file, the index.html of that folder, a dynamic
// route whose [param] segments accept any value, the 404.html of the first path
// segment (the per-language 404 of an i18n site) and finally the root
// 404.html. The path is cleaned first, so "/../.." cannot escape the site. An
// empty key means there is nothing to serve, not even a 404 page.
func (s *Site) Lookup(urlPath string) (key string, status int) {
	p := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	for _, c := range []string{p, path.Join(p, "index.html")} {
		if c != "" && s.has(c) {
			return c, http.StatusOK
		}
	}
	for _, r := range s.dyn {
		if r.matches(p) {
			return r.key, http.StatusOK
		}
	}
	if first, _, _ := strings.Cut(p, "/"); first != "" && s.has(first+"/404.html") {
		return first + "/404.html", http.StatusNotFound
	}
	if s.has("404.html") {
		return "404.html", http.StatusNotFound
	}
	return "", http.StatusNotFound
}

func (s *Site) has(key string) bool {
	_, ok := s.Files[key]
	return ok
}

func (r dynRoute) matches(p string) bool {
	segs := strings.Split(p, "/")
	if len(segs) != len(r.segs) {
		return false
	}
	for i, want := range r.segs {
		param := strings.HasPrefix(want, "[") && strings.HasSuffix(want, "]")
		if !param && want != segs[i] {
			return false
		}
	}
	return true
}
