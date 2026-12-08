package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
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

func TestPropTypesAreChecked(t *testing.T) {
	files := func(use string) map[string]string {
		return map[string]string{
			"src/main.pierrot":             "<script>\n import { Home } from \"./pages/home/index.pierrot\";\n set.Default(Home);\n</script><Page />",
			"src/pages/home/index.pierrot": "<script>\n import { Card } from \"../../card.pierrot\";\n let n: number = 1;\n let s: string = \"a\";\n</script>" + use,
			"src/card.pierrot":             "<script>\n let titulo: string;\n</script><h1>${titulo}</h1>",
		}
	}
	if _, d := projectWith(t, files(`<Card titulo={n} />`), nil); !hasDiag(d, `the prop "titulo" expects string, got a number`) {
		t.Errorf("expected a prop error: %v", d)
	}
	if _, d := projectWith(t, files(`<Card titulo={s} />`), nil); len(d) > 0 {
		t.Errorf("a correct prop cannot be an error: %v", d)
	}
	if _, d := projectWith(t, files(`<Card titulo="fixo" />`), nil); len(d) > 0 {
		t.Errorf("fixed text is not checked: %v", d)
	}
}

func TestAnnotatedVariablesAreChecked(t *testing.T) {
	page := func(script string) map[string]string {
		return map[string]string{
			"src/main.pierrot":             layout,
			"src/pages/home/index.pierrot": "<script>\n" + script + "\n</script><p>x</p>",
		}
	}
	cases := map[string]string{
		"let n: number = \"a\";":                    `n: expected number, got a string`,
		"let s: string = \"a\";\ns = 2;":            `s: expected string, got a number`,
		"let xs: number[] = [1, \"b\"];":            `xs: expected number[], got an array with an item that is a string`,
		"let o = {a: \"x\"};\nlet n: number = o.a;": `n: expected number, got a string`,
		"let p: string = null;":                     `p: expected string, got null/undefined, but the type is not optional`,
	}
	for script, want := range cases {
		if _, d := projectWith(t, page(script), nil); !hasDiag(d, want) {
			t.Errorf("%q: expected %q, got %v", script, want, d)
		}
	}
	for _, ok := range []string{
		"let n: number = 1 + 2;",
		"let o = {a: 1};\nlet n: number = o.a;",
		"let s: string | null = null;",
		"let d;\nlet n: number = d;",
		"async function f() {\n    let n: number = await g();\n}\nfunction g() { return 1; }",
	} {
		if _, d := projectWith(t, page(ok), nil); len(d) > 0 {
			t.Errorf("%q cannot be an error: %v", ok, d)
		}
	}
}

func TestCheckInProject(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"settings.json":                `{"dev":{"entry":"./src/main.pierrot"}}`,
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<p>disco</p>",
	})
	page := filepath.Join(root, "src/pages/home/index.pierrot")
	bad := "<script>\nlet n: number = \"x\";\n</script><p>x</p>"
	diags, ok := CheckInProject(page, []byte(bad))
	if !ok {
		t.Fatal("the file is in the project")
	}
	if !hasDiag(diags, "n: expected number, got a string") {
		t.Errorf("missing the type error in the editor text: %v", diags)
	}
	for _, d := range diags {
		if filepath.Clean(d.Pos.File) != page {
			t.Errorf("only errors from the open file should come: %v", d)
		}
	}
	good := "<script>\nlet n: number = 1;\n</script><p>x</p>"
	if diags, _ := CheckInProject(page, []byte(good)); len(diags) > 0 {
		t.Errorf("correct text should not be an error: %v", diags)
	}
	if _, ok := CheckInProject(filepath.Join(root, "solto.pierrot"), []byte("<p>x</p>")); ok {
		t.Error("a file that main.pierrot does not reach is not analyzed")
	}
	if _, ok := CheckInProject(filepath.Join(t.TempDir(), "x.pierrot"), []byte("<p>x</p>")); ok {
		t.Error("outside a project there is no analysis")
	}
}
