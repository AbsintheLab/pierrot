package compiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func loopNode(t *testing.T, tpl string) (text, v string, diags []entities.Diag) {
	t.Helper()
	toks, d := Tokenize("x.pierrot", tpl, 1)
	tree, d2 := buildTree(toks)
	d = append(d, d2...)
	for _, n := range tree {
		if n.Kind == 4 {
			return n.Text, n.Var, d
		}
	}
	t.Fatal("no @for in the tree")
	return
}

func TestLoopForms(t *testing.T) {
	cases := []struct {
		src, text, v string
	}{
		{"@for 0...3\n<p>a</p>\n@end\n", "[0,1,2,3]", "_"},
		{"@for i in 1...3\n<p>a</p>\n@end\n", "[1,2,3]", "i"},
		{"@for x in items\n<p>a</p>\n@end\n", "items", "x"},
		{"@for i in 0...100\n<p>a</p>\n@end\n", "Array.from({length:101},(_,k)=>k)", "i"},
		{"@for i in 5...20\n<p>a</p>\n@end\n", "Array.from({length:16},(_,k)=>5+k)", "i"},
		{"@for i in 0...n\n<p>a</p>\n@end\n", "Array.from({length:Math.max(0,(n)-(0)+1)},(_,k)=>(0)+k)", "i"},
		{"@for x in [...a, ...b]\n<p>a</p>\n@end\n", "[...a, ...b]", "x"},
		{"@for i in 3...1\n<p>a</p>\n@end\n", "[]", "i"},
	}
	for _, c := range cases {
		text, v, d := loopNode(t, c.src)
		if len(d) > 0 || text != c.text || v != c.v {
			t.Errorf("%q: text=%q var=%q diags=%v", c.src, text, v, d)
		}
	}
}

func TestLoopBreak(t *testing.T) {
	text, v, d := loopNode(t, "@for\n@break i >= 3\n<p>${i}</p>\n@end\n")
	if len(d) > 0 || v != "i" || !strings.Contains(text, "if(i >= 3)break") || !strings.Contains(text, "length:1000") {
		t.Errorf("bare: %q %q %v", text, v, d)
	}
	text, _, d = loopNode(t, "@for n in items\n@break n > 2\n<p>${n}</p>\n@end\n")
	if len(d) > 0 || !strings.Contains(text, "of items") {
		t.Errorf("with a list: %q %v", text, d)
	}
}

func TestLoopErrors(t *testing.T) {
	cases := map[string]string{
		"@for\n<p>x</p>\n@end\n":                      "repeat forever",
		"@for 0...3\n<p>x</p>\n@break a\n@end\n":      "first line",
		"@for 0...3\n@break\n@end\n":                  "needs a condition",
		"@break x\n":                                  "only works directly",
		"@for abc\n<p>x</p>\n@end\n":                  "use @for",
		"@for i in 0...999999\n<p>x</p>\n@end\n":      "at most",
		"@for 0...3\n<div>\n@break a\n</div>\n@end\n": "only works directly",
	}
	for src, want := range cases {
		_, _, d := loopNode2(src)
		if !hasDiag(d, want) {
			t.Errorf("%q: expected %q, got %v", src, want, d)
		}
	}
}

func loopNode2(src string) (string, string, []entities.Diag) {
	toks, d := Tokenize("x.pierrot", src, 1)
	_, d2 := buildTree(toks)
	return "", "", append(d, d2...)
}

func TestLoopBuilds(t *testing.T) {
	res := build(t, "<ul>\n@for i in 0...2\n<li>n${i}</li>\n@end\n</ul>", nil)
	js := ""
	for _, o := range res.Outputs {
		js += string(o.Document)
	}
	if !strings.Contains(js, "[0,1,2]") {
		t.Errorf("the range did not reach the build: %s", js)
	}
}

func TestTSImports(t *testing.T) {

	root := t.TempDir()
	for name, content := range map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\n import \"./side.ts\";\n import { dobro } from \"./util.ts\";\n let n = 2;\n function f() { n = dobro(n); }\n</script><p>${n}</p><button @click={f}>x</button>",
		"src/pages/home/side.ts":       "document.title = 'efeito-lateral-xyz';",
		"src/pages/home/util.ts":       "export const dobro = (x: number): number => x * 2;",
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	t.Chdir(root)
	settings := &entities.Settings{}
	settings.Prd.Minify = true
	settings.Prd.SelfHostFonts = ptr(false)
	_, res, err := CompileSite(".", settings)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, o := range res.Outputs {
		all += string(o.Document)
	}
	if !strings.Contains(all, "efeito-lateral-xyz") || !strings.Contains(all, "*2") && !strings.Contains(all, "* 2") {
		t.Errorf("the .ts logic did not get into the bundle: %s", all)
	}
}

func TestBareTSImportHint(t *testing.T) {
	_, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\n import { Hello } from \"script.ts\";\n Hello();\n</script><p>x</p>",
		"src/pages/home/script.ts":     "export function Hello() {}",
	})
	if !hasDiag(diags, `write "./script.ts"`) {
		t.Errorf("missing the ./ hint: %v", diags)
	}
}

func TestAsyncHandlerInBlockReturnsPromise(t *testing.T) {
	res := build(t, "<script>\n let msg = \"\";\n let on = true;\n async function go() { await Promise.resolve(); msg = \"pronto\"; }\n function flip() { on = !on; }\n</script>\n@if on\n<button @click={go}>x</button>\n@end\n<button @click={flip}>y</button><p>${msg}</p>", nil)
	js := ""
	for _, o := range res.Outputs {
		js += string(o.Document)
	}

	if !regexp.MustCompile(`\["click",\w+=>\w+\(\)\]`).MatchString(js) {
		t.Errorf("the handler has to return the call: %s", js)
	}
}

func TestTopLevelAsyncCallRepaints(t *testing.T) {
	res := build(t, "<script>\n let user = \"\";\n async function load() { await Promise.resolve(); user = \"ana\"; }\n load();\n</script><p>${user}</p>", nil)
	js := ""
	for _, o := range res.Outputs {
		js += string(o.Document)
	}
	if !regexp.MustCompile(`\.then\(\w+,\s*\w+\)`).MatchString(js) {
		t.Errorf("a bare load() call has to repaint when it settles: %s", js)
	}

	res = build(t, "<script>\n let user = \"x\";\n function load() { user = \"ana\"; }\n load();\n</script><p>${user}</p>", nil)
	js = ""
	for _, o := range res.Outputs {
		js += string(o.Document)
	}
	if strings.Contains(js, ".then(") {
		t.Errorf("a sync function does not need then: %s", js)
	}
}

func TestWrapTopLevelAsyncCases(t *testing.T) {
	cases := []struct{ in, want string }{
		{"async function f(){}\nf();\n", "async function f(){}\n$aw(f());\n"},
		{"const g = async () => 1;\ng()\nlet x = 1;", "const g = async () => 1;\n$aw(g())\nlet x = 1;"},
		{"async function f(){}\nf(1,\n 2);", "async function f(){}\n$aw(f(1,\n 2));"},
		{"async function f(){}\nfunction h(){ f(); }\n", "async function f(){}\nfunction h(){ f(); }\n"},
		{"async function f(){}\nlet y = f();", "async function f(){}\nlet y = f();"},
		{"async function f(){}\n// f();\n", "async function f(){}\n// f();\n"},
		{"function f(){}\nf();", "function f(){}\nf();"},
	}
	for _, c := range cases {
		got, _ := wrapTopLevelAsync(c.in)
		if got != c.want {
			t.Errorf("%q\n  got      %q\n  expected %q", c.in, got, c.want)
		}
	}
}
