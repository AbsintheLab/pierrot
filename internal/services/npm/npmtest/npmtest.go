package npmtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services/npm"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

type File struct {
	Name, Body string
	Typ        byte
	Link       string
}

func Tgz(t *testing.T, files []File) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		typ := f.Typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: f.Name, Typeflag: typ, Mode: 0o644, Size: int64(len(f.Body)), Linkname: f.Link}
		if typ != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			tw.Write([]byte(f.Body))
		}
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

type FakeVer struct {
	Deps  map[string]string
	Files []File
	Evil  bool
}

type Registry struct {
	Pkgs    map[string]map[string]FakeVer
	Tags    map[string]string
	GH      map[string]string
	TarGets atomic.Int32
	Srv     *httptest.Server
	t       *testing.T
}

func New(t *testing.T) *Registry {
	f := &Registry{Pkgs: map[string]map[string]FakeVer{}, Tags: map[string]string{}, GH: map[string]string{}, t: t}
	f.Srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Srv.Close)
	t.Setenv("PIERROT_REGISTRY", f.Srv.URL)
	t.Setenv("PIERROT_GITHUB_RAW", f.Srv.URL+"/GH")
	t.Setenv("PIERROT_HOME", t.TempDir())
	return f
}

func (f *Registry) Add(name, ver string, deps map[string]string, extra ...File) {
	if f.Pkgs[name] == nil {
		f.Pkgs[name] = map[string]FakeVer{}
	}
	files := append([]File{{Name: "package/package.json", Body: fmt.Sprintf(`{"name":%q,"version":%q}`, name, ver)}}, extra...)
	f.Pkgs[name][ver] = FakeVer{Deps: deps, Files: files}
	f.Tags[name] = ver
}

func (f *Registry) serve(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if rest, ok := strings.CutPrefix(p, "/GH/"); ok {
		if body, ok := f.GH[strings.TrimSuffix(rest, "/package.json")]; ok {
			w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
		return
	}
	if rest, ok := strings.CutPrefix(p, "/tarballs/"); ok {
		f.TarGets.Add(1)
		rest = strings.TrimSuffix(rest, ".tgz")
		i := strings.LastIndex(rest, "@")
		v := f.Pkgs[rest[:i]][rest[i+1:]]
		w.Write(Tgz(f.t, v.Files))
		return
	}
	name := strings.TrimPrefix(p, "/")
	vers, ok := f.Pkgs[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	doc := map[string]any{"name": name, "dist-Tags": map[string]string{"latest": f.Tags[name]}}
	vm := map[string]any{}
	for ver, d := range vers {
		integ := npm.Integrity(Tgz(f.t, d.Files))
		if d.Evil {
			integ = npm.Integrity([]byte("outra coisa"))
		}
		vm[ver] = map[string]any{
			"dependencies": d.Deps,
			"dist":         map[string]string{"tarball": fmt.Sprintf("%s/tarballs/%s@%s.tgz", f.Srv.URL, name, ver), "integrity": integ},
		}
	}
	doc["versions"] = vm
	json.NewEncoder(w).Encode(doc)
}

func Project(t *testing.T, lock ...string) (string, *entities.Settings) {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"dev":{"entry":"./src/main.pierrot"}}`), 0o644)
	s, err := utils.LoadSettingsFrom(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(lock); i += 2 {
		s.Lib = append(s.Lib, lock[i]+"@"+lock[i+1])
	}
	return dir, s
}

func (f *Registry) LibLine(name, ver string, indirect bool) string {
	e := entities.LockEntry{Name: name, Version: ver, Integrity: npm.Integrity(Tgz(f.t, f.Pkgs[name][ver].Files)), Indirect: indirect}
	return e.String()
}
