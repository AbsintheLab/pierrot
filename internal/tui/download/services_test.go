package download

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/npm"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
	"github.com/spf13/cobra"
)

type fakeVer struct {
	deps  map[string]string
	files map[string]string
	// the registry announces a hash that does not match the tarball
	evil bool
}

type registry struct {
	pkgs map[string]map[string]*fakeVer
	// name to latest version
	tags map[string]string
	// "owner/repo/ref" to the content of package.json
	gh      map[string]string
	tarGets atomic.Int32
	srv     *httptest.Server
	t       *testing.T
}

func newRegistry(t *testing.T) *registry {
	r := &registry{pkgs: map[string]map[string]*fakeVer{}, tags: map[string]string{}, gh: map[string]string{}, t: t}
	r.srv = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.srv.Close)
	t.Setenv("PIERROT_REGISTRY", r.srv.URL)
	t.Setenv("PIERROT_GITHUB_RAW", r.srv.URL+"/GH")
	t.Setenv("PIERROT_HOME", t.TempDir())
	return r
}

func (r *registry) add(name, ver string, deps, files map[string]string) {
	if r.pkgs[name] == nil {
		r.pkgs[name] = map[string]*fakeVer{}
	}
	all := map[string]string{"package/package.json": fmt.Sprintf(`{"name":%q,"version":%q}`, name, ver)}
	maps.Copy(all, files)
	r.pkgs[name][ver] = &fakeVer{deps: deps, files: all}
	r.tags[name] = ver
}

func (r *registry) tgz(name, ver string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	files := r.pkgs[name][ver].files
	// the same tarball on every request, so its hash does not change
	for _, file := range slices.Sorted(maps.Keys(files)) {
		body := files[file]
		if err := tw.WriteHeader(&tar.Header{Name: file, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
			r.t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			r.t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		r.t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		r.t.Fatal(err)
	}
	return buf.Bytes()
}

func (r *registry) lib(name, ver string, indirect bool) string {
	return entities.LockEntry{Name: name, Version: ver, Integrity: npm.Integrity(r.tgz(name, ver)), Indirect: indirect}.String()
}

func (r *registry) serve(w http.ResponseWriter, req *http.Request) {
	if rest, ok := strings.CutPrefix(req.URL.Path, "/GH/"); ok {
		if body, ok := r.gh[strings.TrimSuffix(rest, "/package.json")]; ok {
			_, _ = w.Write([]byte(body))
			return
		}
		http.NotFound(w, req)
		return
	}
	if rest, ok := strings.CutPrefix(req.URL.Path, "/tarballs/"); ok {
		r.tarGets.Add(1)
		rest = strings.TrimSuffix(rest, ".tgz")
		i := strings.LastIndex(rest, "@")
		_, _ = w.Write(r.tgz(rest[:i], rest[i+1:]))
		return
	}
	name := strings.TrimPrefix(req.URL.Path, "/")
	vers, ok := r.pkgs[name]
	if !ok {
		http.NotFound(w, req)
		return
	}
	versions := map[string]any{}
	for ver, v := range vers {
		integrity := npm.Integrity(r.tgz(name, ver))
		if v.evil {
			integrity = npm.Integrity([]byte("something else"))
		}
		versions[ver] = map[string]any{"dependencies": v.deps, "dist": map[string]string{
			"tarball":   fmt.Sprintf("%s/tarballs/%s@%s.tgz", r.srv.URL, name, ver),
			"integrity": integrity,
		}}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "dist-tags": map[string]string{"latest": r.tags[name]}, "versions": versions})
}

func project(t *testing.T, lib ...string) string {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(map[string]any{"dev": map[string]string{"entry": "./src/main.pierrot"}, "lib": lib})
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func runCmd(links ...string) (string, error) {
	var out bytes.Buffer
	c := &cobra.Command{}
	c.SetOut(&out)
	err := exec(c, links)
	return out.String(), err
}

func lockIn(t *testing.T, dir string) entities.Lib {
	t.Helper()
	s, err := settings.LoadFrom(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s.Lib
}

func directs(l entities.Lib) string {
	es, _ := l.Entries()
	var out []string
	for _, e := range es {
		if !e.Indirect {
			out = append(out, e.Name+"@"+e.Version)
		}
	}
	return strings.Join(out, ",")
}

func TestDownloadInstallsTheLockAndThenUsesTheCache(t *testing.T) {
	r := newRegistry(t)
	r.add("dep", "1.0.0", nil, map[string]string{"package/d.js": "export const d = 1"})
	r.add("app", "1.0.0", nil, map[string]string{"package/a.js": "export const a = 1"})
	lib := entities.Lib{r.lib("app", "1.0.0", false), r.lib("dep", "1.0.0", true)}
	r.add("dep", "1.5.0", nil, nil)

	pkgs, err := download(lib, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pkgs {
		got = append(got, fmt.Sprintf("%s@%s:%v:%v", p.Name, p.Version, p.Downloaded, p.Direct))
	}
	if strings.Join(got, ",") != "app@1.0.0:true:true,dep@1.0.0:true:false" {
		t.Errorf("packages: %v", got)
	}
	home := os.Getenv("PIERROT_HOME")
	for _, p := range []string{"pkg/mod/app@1.0.0/a.js", "pkg/mod/dep@1.0.0/d.js"} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(p))); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "pkg", "mod", "dep@1.5.0")); err == nil {
		t.Error("download does not resolve new versions")
	}

	gets := r.tarGets.Load()
	r.srv.Close()
	if pkgs, err = download(lib, nil); err != nil {
		t.Fatalf("offline: %v", err)
	}
	for _, p := range pkgs {
		if p.Downloaded {
			t.Errorf("%s downloaded again", p.Name)
		}
	}
	if r.tarGets.Load() != gets {
		t.Error("should not have downloaded a tarball")
	}
}

func TestDownloadRejectsBadLines(t *testing.T) {
	r := newRegistry(t)
	r.add("lib", "1.0.0", nil, nil)
	if _, err := download(entities.Lib{"lib@1.0.0[sha512-wrong-hash]"}, nil); err == nil || !strings.Contains(err.Error(), "integrity") {
		t.Errorf("wrong hash: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "pkg", "mod", "lib@1.0.0")); err == nil {
		t.Error("cannot install with a hash that does not match")
	}
	if _, err := download(entities.Lib{"lib@1.0.0"}, nil); err == nil {
		t.Error("line without a hash")
	}
	if pkgs, err := download(nil, nil); err != nil || len(pkgs) != 0 {
		t.Errorf("empty lib: %v %v", pkgs, err)
	}
}

func TestDownloadLinkInstallsWithDepsAndSavesTheLock(t *testing.T) {
	r := newRegistry(t)
	r.add("@kurkle/color", "0.3.0", nil, nil)
	r.add("@kurkle/color", "0.3.4", nil, map[string]string{"package/dist/color.js": "export default 1"})
	r.add("@kurkle/color", "0.4.0", nil, nil)
	r.add("chart.js", "4.5.0", map[string]string{"@kurkle/color": "^0.3.0"}, map[string]string{"package/dist/chart.js": "export {}"})
	dir := project(t)

	out, err := runCmd("chart.js@latest")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "* chart.js@4.5.0  downloaded") || !strings.Contains(out, "  @kurkle/color@0.3.4  downloaded") {
		t.Errorf("output:\n%s", out)
	}
	home := os.Getenv("PIERROT_HOME")
	for _, f := range []string{"pkg/mod/chart.js@4.5.0/dist/chart.js", "pkg/mod/@kurkle/color@0.3.4/dist/color.js", "pkg/mod/chart.js@4.5.0/.pierrot-sum"} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(f))); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules")); err == nil {
		t.Error("the project should not have node_modules")
	}
	es, _ := lockIn(t, dir).Entries()
	if len(es) != 2 || es[0].Name != "chart.js" || es[0].Indirect || !strings.HasPrefix(es[0].Integrity, "sha512-") || es[1].Name != "@kurkle/color" || es[1].Version != "0.3.4" || !es[1].Indirect {
		t.Errorf("lock: %+v", es)
	}

	gets := r.tarGets.Load()
	if out, err = runCmd(); err != nil || strings.Contains(out, "downloaded") {
		t.Errorf("should use the cache: %v\n%s", err, out)
	}
	if r.tarGets.Load() != gets {
		t.Error("should not have downloaded a tarball")
	}
}

func TestDownloadGithubLink(t *testing.T) {
	r := newRegistry(t)
	r.add("chart.js", "4.4.0", nil, nil)
	r.add("chart.js", "4.5.0", nil, nil)
	r.gh["chartjs/Chart.js/HEAD"] = `{"name":"chart.js"}`
	r.gh["chartjs/Chart.js/v4.4.0"] = `{"name":"chart.js"}`
	dir := project(t)

	if _, err := runCmd("github.com/chartjs/Chart.js@latest"); err != nil || directs(lockIn(t, dir)) != "chart.js@4.5.0" {
		t.Fatalf("latest: %v %v", lockIn(t, dir), err)
	}
	if _, err := runCmd("https://github.com/chartjs/Chart.js@v4.4.0"); err != nil || directs(lockIn(t, dir)) != "chart.js@4.4.0" {
		t.Fatalf("tag (changes the version): %v %v", lockIn(t, dir), err)
	}
	if _, err := runCmd("github.com/chartjs/Chart.js@main"); err == nil {
		t.Error("a branch should be an error")
	}
	if _, err := runCmd("github.com/nobody/nothing"); err == nil || !strings.Contains(err.Error(), "package.json") {
		t.Errorf("repo without package.json: %v", err)
	}
	if _, err := runCmd("github.com/only-the-owner"); err == nil {
		t.Error("a link without the repository should be an error")
	}
}

func TestDownloadLinkRangesAndTags(t *testing.T) {
	r := newRegistry(t)
	for _, v := range []string{"3.9.1", "4.1.0", "4.5.0", "5.0.0"} {
		r.add("lib", v, nil, nil)
	}
	for link, want := range map[string]string{"lib": "lib@5.0.0", "lib@4": "lib@4.5.0", "lib@^4.1.0": "lib@4.5.0", "lib@~3.9": "lib@3.9.1", "lib@4.1.0": "lib@4.1.0"} {
		dir := project(t)
		if _, err := runCmd(link); err != nil || directs(lockIn(t, dir)) != want {
			t.Errorf("%s: %v %v (expected %s)", link, lockIn(t, dir), err, want)
		}
	}
	project(t)
	if _, err := runCmd("lib@9"); err == nil {
		t.Error("missing version")
	}
	if _, err := runCmd("does-not-exist"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing package: %v", err)
	}
	if _, err := runCmd("../../etc"); err == nil {
		t.Error("invalid name")
	}
}

func TestDownloadLinkConflictSavesNothing(t *testing.T) {
	r := newRegistry(t)
	r.add("c", "1.0.0", nil, nil)
	r.add("c", "2.0.0", nil, nil)
	r.add("a", "1.0.0", map[string]string{"c": "^1.0.0"}, nil)
	r.add("b", "1.0.0", map[string]string{"c": "^2.0.0"}, nil)
	dir := project(t)
	if _, err := runCmd("a", "b"); err == nil || !strings.Contains(err.Error(), "version conflict for c") {
		t.Errorf("conflict: %v", err)
	}
	if len(lockIn(t, dir)) != 0 {
		t.Error("does not write the lock when it fails")
	}
}

func TestDownloadLinkRejectsTamperedAndUnsupported(t *testing.T) {
	r := newRegistry(t)
	r.add("ok", "1.0.0", nil, nil)
	r.pkgs["ok"]["1.0.0"].evil = true
	project(t)
	if _, err := runCmd("ok"); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Errorf("integrity: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "pkg", "mod", "ok@1.0.0")); err == nil {
		t.Error("a tampered package cannot stay in the cache")
	}

	r.add("git", "1.0.0", map[string]string{"x": "github:user/x"}, nil)
	if _, err := runCmd("git"); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("git dependency: %v", err)
	}

	r.add("locked", "1.0.0", nil, nil)
	project(t, "locked@1.0.0[sha512-other]")
	if _, err := runCmd("locked"); err == nil || !strings.Contains(err.Error(), "pinned in lib") {
		t.Errorf("lock: %v", err)
	}
}

func TestDownloadLinkKeepsLockedTransitive(t *testing.T) {
	r := newRegistry(t)
	r.add("dep", "1.0.0", nil, nil)
	r.add("app", "1.0.0", map[string]string{"dep": "^1.0.0"}, nil)
	dir := project(t)
	if _, err := runCmd("app"); err != nil {
		t.Fatal(err)
	}
	r.add("dep", "1.1.0", nil, nil)
	r.add("other", "1.0.0", nil, nil)
	if _, err := runCmd("other"); err != nil {
		t.Fatal(err)
	}
	if want := r.lib("dep", "1.0.0", true); !slices.Contains(lockIn(t, dir), want) {
		t.Errorf("a dependency changed on its own: %v", lockIn(t, dir))
	}
	if directs(lockIn(t, dir)) != "app@1.0.0,other@1.0.0" {
		t.Errorf("direct: %v", lockIn(t, dir))
	}
}
