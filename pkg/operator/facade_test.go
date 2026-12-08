package operator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

const treeLayout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script>
<Page />`

func resultOutput(res *Result, path, name string) *entities.CodeOutput {
	for i, o := range res.Outputs {
		if o.Path == path && o.Name == name {
			return &res.Outputs[i]
		}
	}
	return nil
}

var treeFiles = map[string]string{
	"settings.json": `{
    "dev": {"entry": "./src/main.pierrot"},
    "prd": {"build": "./dist", "minify": true, "compress": true, "selfHostFonts": false}
}`,
	"src/main.pierrot": treeLayout,
	"src/pages/home/index.pierrot": "<script>\n set.Title(\"Arvore\");\n</script>\n<main><h1>Oi</h1><p>" +
		strings.Repeat("Some text that is long enough to be worth compressing. ", 12) + "</p></main>",
	"src/pages/sobre/index.pierrot": "<p>sobre</p>",
}

func TestTreeCompilerWritesBuild(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, treeFiles)

	for _, arg := range []string{filepath.Join(root, "settings.json"), root} {
		res, err := TreeCompiler(arg, false, nil)
		if err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
		checkTreeBuild(t, root, res)
	}
}

func checkTreeBuild(t *testing.T, root string, res *Result) {
	t.Helper()
	dist := filepath.Join(root, "dist")
	if res.Root != root || res.OutDir != dist {
		t.Fatalf("root = %q, outDir = %q", res.Root, res.OutDir)
	}
	html, err := os.ReadFile(filepath.Join(dist, "index.html"))
	if err != nil || !strings.Contains(string(html), "<title>Arvore</title>") {
		t.Fatalf("index.html: %v\n%s", err, html)
	}
	if !fileExists(filepath.Join(dist, "sobre", "index.html")) {
		t.Error("the page in pages/sobre should become /sobre")
	}
	if !fileExists(filepath.Join(dist, "index.html.gz")) || !fileExists(filepath.Join(dist, "index.html.br")) {
		t.Error("prd.compress should produce .gz and .br")
	}
	if resultOutput(res, "", "index.html.gz") == nil {
		t.Error("the compressed files also come back in Outputs")
	}
	if !fileExists(filepath.Join(dist, ".pierrot-manifest")) {
		t.Error("no manifest")
	}
	if len(res.Pages) != 2 || res.Pages[0].Route != "/" || res.Pages[1].Route != "/sobre" {
		t.Errorf("pages = %+v", res.Pages)
	}
}

func TestTreeCompilerDevModeKeepsEverythingInMemory(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, treeFiles)

	res, err := TreeCompiler(root, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.OutDir != "" || fileExists(filepath.Join(root, "dist")) {
		t.Fatal("in devMode nothing goes to disk")
	}
	idx := resultOutput(res, "", "index.html")
	if idx == nil || !strings.Contains(string(idx.Document), "<title>Arvore</title>") {
		t.Fatalf("index.html in memory: %+v", idx)
	}
	if !strings.Contains(string(idx.Document), "http-equiv=Content-Security-Policy") {
		t.Error("in dev the CSP goes in a <meta>")
	}
	if resultOutput(res, "", "index.html.gz") != nil {
		t.Error("in dev there is no compression")
	}

	prd, err := TreeCompiler(root, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := resultOutput(prd, "", "index.html"); p == nil || len(p.Document) >= len(idx.Document) {
		t.Error("the production build should come out minified (smaller than the dev one)")
	}
}

func TestTreeCompilerReportsEachStage(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, treeFiles)
	for devMode, want := range map[bool]string{false: "1/5 2/5 3/5 4/5 5/5", true: "1/3 2/3 3/3"} {
		var got []string
		if _, err := TreeCompiler(root, devMode, func(done, total int) { got = append(got, fmt.Sprintf("%d/%d", done, total)) }); err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("devMode %v: stages %v, expected %s", devMode, got, want)
		}
	}
}

func TestTreeCompilerWithoutSettings(t *testing.T) {
	if _, err := TreeCompiler(t.TempDir(), false, nil); !errors.Is(err, errors.ErrNoSettings) {
		t.Fatalf("expected ErrNoSettings, got %v", err)
	}
	if _, err := TreeCompiler(filepath.Join(t.TempDir(), "settings.json"), false, nil); err == nil {
		t.Fatal("a settings file that does not exist should fail")
	}
}

func TestTreeCompilerReportsCompileErrors(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"settings.json":    `{"prd": {"build": "./build"}}`,
		"src/main.pierrot": "<script>\n import { X } from \"./missing.pierrot\";\n set.Default(X);\n</script><Page />",
	})
	if _, err := TreeCompiler(root, false, nil); err == nil || !strings.Contains(err.Error(), "missing.pierrot") {
		t.Fatalf("expected the import error: %v", err)
	}
	if fileExists(filepath.Join(root, "build")) {
		t.Error("with a compile error nothing should be written")
	}
}

func TestFileCompiler(t *testing.T) {
	wd, _ := os.Getwd()
	dir := t.TempDir()
	file := filepath.Join(dir, "solta.pierrot")
	writeTree(t, dir, map[string]string{
		"solta.pierrot": "<script>\n set.Title(\"Solta\");\n let n = 0;\n function inc() { n = n + 1; }\n</script>\n<button @click={inc}>${n}</button>",
	})

	dev, err := FileCompiler(file, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dev.OutDir != "" || fileExists(filepath.Join(dir, "build")) {
		t.Fatal("in devMode nothing goes to disk")
	}
	if idx := resultOutput(dev, "", "index.html"); idx == nil || !strings.Contains(string(idx.Document), "<title>Solta</title>") {
		t.Fatalf("index.html in memory: %+v", idx)
	}

	res, err := FileCompiler(file, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Root != dir || res.OutDir != filepath.Join(dir, "build") {
		t.Fatalf("root = %q, outDir = %q", res.Root, res.OutDir)
	}
	html, err := os.ReadFile(filepath.Join(dir, "build", "index.html"))
	if err != nil || !strings.Contains(string(html), "<title>Solta</title>") || !strings.Contains(string(html), "<button") {
		t.Fatalf("build/index.html: %v\n%s", err, html)
	}
	if got, _ := os.Getwd(); got != wd {
		t.Errorf("the compiler cannot change the process's working folder: %s", got)
	}
	if _, err := FileCompiler(filepath.Join(dir, "missing.pierrot"), false, nil); err == nil {
		t.Error("a file that does not exist should fail")
	}
}
