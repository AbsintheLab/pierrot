package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func libProject(t *testing.T, home map[string]map[string]string, lock []entities.LockEntry, lib []string, homeSrc string, extra map[string]string) (*entities.BuildResult, []entities.Diag, string) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("PIERROT_HOME", h)
	for dirName, files := range home {
		for f, body := range files {
			p := filepath.Join(h, "pkg", "mod", filepath.FromSlash(dirName), filepath.FromSlash(f))
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(body), 0o644)
		}
	}
	root := t.TempDir()
	files := map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": homeSrc,
	}
	for k, v := range extra {
		files[k] = v
	}
	for name, content := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	s := &entities.Settings{}

	direct := map[string]bool{}
	for _, l := range lib {
		direct[l[:strings.LastIndex(l, "@")]] = true
	}
	for i := range lock {
		lock[i].Indirect = !direct[lock[i].Name]
	}
	s.Lib = entities.NewLib(lock)
	s.Prd.Minify = true
	s.Prd.SelfHostFonts = ptr(false)
	s.Prd.MangleNames = ptr(false)
	_, res, err := CompileSite(root, s)
	if err != nil {
		return nil, []entities.Diag{{Msg: err.Error()}}, root
	}
	return res, nil, root
}

func allOutput(res *entities.BuildResult) string {
	var b strings.Builder
	for _, o := range res.Outputs {
		b.Write(o.Document)
	}
	return b.String()
}

const chartHome = `<script>
 import { Chart } from "chart.js";
 Chart.hello("MARCADOR_CHART");
</script><p>x</p>`

func TestLibFromHomeCache(t *testing.T) {
	res, diags, root := libProject(t,
		map[string]map[string]string{
			"chart.js@4.5.0": {
				"package.json":  `{"name":"chart.js","exports":{".":{"import":"./dist/chart.js","require":"./dist/chart.cjs"},"./helpers":"./dist/helpers.js"}}`,
				"dist/chart.js": `import { color } from "@kurkle/color"; export const Chart = { hello(x) { console.log(x, color()); } };`,
			},
			"@kurkle/color@0.3.4": {
				"package.json":      `{"name":"@kurkle/color","module":"./dist/color.esm.js","main":"./dist/color.cjs"}`,
				"dist/color.esm.js": `export const color = () => "MARCADOR_COLOR";`,
			},
		},
		[]entities.LockEntry{{Name: "chart.js", Version: "4.5.0", Integrity: "sha512-a"}, {Name: "@kurkle/color", Version: "0.3.4", Integrity: "sha512-b"}},
		[]string{"chart.js@4.5.0"}, chartHome,
		map[string]string{"node_modules/chart.js/package.json": `{"main":"x.js"}`, "node_modules/chart.js/x.js": `export const Chart = { hello() { console.log("DO_NODE_MODULES") } }`},
	)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	out := allOutput(res)
	if !strings.Contains(out, "MARCADOR_CHART") || !strings.Contains(out, "MARCADOR_COLOR") {
		t.Errorf("the library from the cache did not get into the bundle: %s", out)
	}
	if strings.Contains(out, "DO_NODE_MODULES") {
		t.Error("the project's node_modules cannot be used")
	}
	for _, bad := range []string{"node_modules/.pierrot", ".pierrot"} {
		if _, err := os.Stat(filepath.Join(root, bad)); err == nil && bad == ".pierrot" {
			t.Error("the project should not create .pierrot")
		}
	}
}

func TestLibErrors(t *testing.T) {
	pkg := map[string]map[string]string{"x@1.0.0": {"package.json": `{"name":"x","main":"i.js"}`, "i.js": "export const x = 1"}}
	lock := []entities.LockEntry{{Name: "x", Version: "1.0.0", Integrity: "sha512-a"}}
	use := "<script>\n import { x } from \"x\";\n console.log(x);\n</script><p>y</p>"

	_, d, _ := libProject(t, pkg, lock, nil, use, nil)
	if !hasDiag(d, `"x" is not in lib: run`) {
		t.Errorf("outside lib: %v", d)
	}
	_, d, _ = libProject(t, nil, lock, []string{"x@1.0.0"}, use, nil)
	if !hasDiag(d, "missing from the package cache") {
		t.Errorf("outside the cache: %v", d)
	}
	_, d, _ = libProject(t, pkg, nil, []string{"x@1.0.0"}, use, nil)
	if !hasDiag(d, `"x" is not in lib: run`) {
		t.Errorf("without a lock: %v", d)
	}

	both := map[string]map[string]string{"x@1.0.0": pkg["x@1.0.0"], "y@1.0.0": {"package.json": `{"name":"y","main":"i.js"}`, "i.js": "export const y = 2"}}
	lock2 := append(lock, entities.LockEntry{Name: "y", Version: "1.0.0", Integrity: "sha512-b"})
	_, d, _ = libProject(t, both, lock2, []string{"x@1.0.0"}, "<script>\n import { y } from \"y\";\n console.log(y);\n</script><p>y</p>", nil)
	if !hasDiag(d, `"y" is not in lib`) {
		t.Errorf("indirect: %v", d)
	}

	ex := map[string]map[string]string{"x@1.0.0": {"package.json": `{"name":"x","exports":{".":"./i.js"}}`, "i.js": "export const x = 1", "secret.js": "export const s = 1"}}
	_, d, _ = libProject(t, ex, lock, []string{"x@1.0.0"}, "<script>\n import { s } from \"x/secret\";\n console.log(s);\n</script><p>y</p>", nil)
	if !hasDiag(d, "does not export") {
		t.Errorf("subpath: %v", d)
	}

	_, d, _ = libProject(t, pkg, lock, []string{"x@1.0.0"}, "<script>\n import fs from \"fs\";\n console.log(fs);\n</script><p>y</p>", nil)
	if !hasDiag(d, "Node.js built-in") {
		t.Errorf("builtin: %v", d)
	}
}

func TestResolveExports(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.js", "b.cjs", "c/d.js", "m.js", "bro.js"} {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644)
	}
	cases := []struct{ pj, sub, want string }{
		{`{"exports":"./a.js"}`, ".", "a.js"},
		{`{"exports":{"import":"./a.js","require":"./b.cjs"}}`, ".", "a.js"},
		{`{"exports":{"require":"./b.cjs"}}`, ".", "b.cjs"},
		{`{"exports":{"node":"./b.cjs","default":"./a.js"}}`, ".", "a.js"},
		{`{"exports":{".":{"types":"./t.d.ts","browser":"./bro.js","import":"./a.js"}}}`, ".", "bro.js"},
		{`{"exports":{".":"./a.js","./c/*":"./c/*.js"}}`, "./c/d", "c/d.js"},
		{`{"exports":{".":["not-relative","./a.js"]}}`, ".", "a.js"},
		{`{"module":"./m.js","main":"./a.js"}`, ".", "m.js"},
		{`{"main":"./a.js"}`, ".", "a.js"},
		{`{"main":"a"}`, ".", "a.js"},
		{`{"main":"./a.js"}`, "./c/d", "c/d.js"},
		{`{"browser":"./bro.js","main":"./a.js"}`, ".", "bro.js"},
	}
	for _, c := range cases {
		os.WriteFile(filepath.Join(dir, "package.json"), []byte(c.pj), 0o644)
		got, err := resolveInPackage(dir, c.sub)
		rel, _ := filepath.Rel(dir, got)
		if err != nil || filepath.ToSlash(rel) != c.want {
			t.Errorf("%s %s: %q %v, expected %s", c.pj, c.sub, rel, err, c.want)
		}
	}
	for _, bad := range []string{`{"exports":{".":"../outside.js"}}`, `{"exports":{".":"./a.js"}}`} {
		os.WriteFile(filepath.Join(dir, "package.json"), []byte(bad), 0o644)
		sub := "."
		if strings.Contains(bad, "outside") {
			if _, err := resolveInPackage(dir, sub); err == nil {
				t.Errorf("%s should fail", bad)
			}
		} else if _, err := resolveInPackage(dir, "./missing"); err == nil {
			t.Errorf("a missing subpath should fail")
		}
	}
}

func TestOptionalDynamicImportInLibStaysExternal(t *testing.T) {
	res, diags, _ := libProject(t,
		map[string]map[string]string{"opt@1.0.0": {
			"package.json": `{"name":"opt","main":"i.js"}`,
			"i.js":         `export async function load() { try { return await import("pacote-opcional"); } catch { return null; } }`,
		}},
		[]entities.LockEntry{{Name: "opt", Version: "1.0.0", Integrity: "sha512-a"}},
		[]string{"opt@1.0.0"},
		"<script>\n import { load } from \"opt\";\n load().then(console.log);\n</script><p>x</p>", nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(allOutput(res), `import("pacote-opcional")`) {
		t.Error("the optional import() should stay in the bundle as it is")
	}
}
