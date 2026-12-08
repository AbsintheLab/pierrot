package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func testFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func noEnv(string) (string, bool) { return "", false }

func compileTest(t *testing.T, files map[string]string, env TestEnv) (*entities.TestSuite, []entities.Diag) {
	t.Helper()
	dir := testFixture(t, files)
	if env == nil {
		env = noEnv
	}
	return CompileTestFile(dir, nil, filepath.Join(dir, "a_test.pierrot"), env)
}

func script(body string) string { return "<script>\n" + body + "\n</script>\n" }

func TestFindsTestsAndTargets(t *testing.T) {
	su, diags := compileTest(t, map[string]string{
		"a.html": "<h1>hi</h1>",
		"a_test.pierrot": script(`import { x } from "./util.ts";
let email:regex = "/^[a-z]{5,8}@murkio\.com$/";
// function Commented(target) {}
const text = "function Fake(target) {}";

function PageA(page) {
    function inner(target) {}
    click().OnId("a");
}
async function Sum() { expect(x(1)).toBe(2); }
export function Exported(t: any) {}
function _helper() {}
const arrow = function Expression() {};`),
		"util.ts": "export const x = (n: number) => n + 1;",
	}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var got []string
	for _, tc := range su.Tests {
		got = append(got, tc.Name+":"+map[bool]string{true: "target", false: "-"}[tc.WithTarget])
	}
	if want := "PageA:target Sum:- Exported:target"; strings.Join(got, " ") != want {
		t.Errorf("tests = %q, want %q", strings.Join(got, " "), want)
	}
	if su.Target == nil || su.Target.Kind != "html" || filepath.Base(su.Target.Path) != "a.html" {
		t.Errorf("target = %+v", su.Target)
	}
	js := string(su.Bundle)
	for _, s := range []string{`__test.regex(`, `murkio\\.com`, "__tests"} {
		if !strings.Contains(js, s) {
			t.Errorf("bundle without %q", s)
		}
	}
	if strings.Contains(js, ":regex") {
		t.Error("the regex type annotation stayed in the bundle")
	}
}

func TestTargetIsOnlyRequiredByTestsThatReceiveIt(t *testing.T) {
	su, diags := compileTest(t, map[string]string{"a_test.pierrot": script("function Soma() {}")}, nil)
	if len(diags) > 0 || su.Target != nil {
		t.Fatalf("a function test does not need a target: %v %+v", diags, su)
	}
	_, diags = compileTest(t, map[string]string{"a_test.pierrot": script("function Pagina(p) {}")}, nil)
	if !hasDiag(diags, "there is no a.pierrot") {
		t.Fatalf("missing the target error: %v", diags)
	}
}

func TestTargetOfPrefersPierrotThenHTML(t *testing.T) {
	dir := testFixture(t, map[string]string{"x_test.pierrot": "", "x.css": "", "x.html": "", "y_test.pierrot": "", "y.css": ""})
	for file, want := range map[string]string{"x_test.pierrot": "x.html", "y_test.pierrot": "y.css"} {
		tg, err := TestTargetOf(filepath.Join(dir, file))
		if err != nil || filepath.Base(tg.Path) != want {
			t.Errorf("%s → %+v %v; want %s", file, tg, err, want)
		}
	}
	os.WriteFile(filepath.Join(dir, "x.pierrot"), nil, 0o644)
	if tg, _ := TestTargetOf(filepath.Join(dir, "x_test.pierrot")); filepath.Base(tg.Path) != "x.pierrot" || tg.Kind != "pierrot" {
		t.Errorf("x.pierrot should win over x.html: %+v", tg)
	}
	if _, err := TestTargetOf(filepath.Join(dir, "x.pierrot")); err == nil {
		t.Error("a file without _test in the name should be an error")
	}
}

func TestKeepsLineNumbers(t *testing.T) {
	_, diags := compileTest(t, map[string]string{
		"a_test.pierrot": "\n<script>\nvar e:regex = \"[a-z]\"\n\nfunction T() {\n  let a = ;\n}\n</script>\n",
	}, nil)
	if len(diags) != 1 || diags[0].Pos.Line != 6 {
		t.Fatalf("expected 1 error on line 6, got %v", diags)
	}
}

func TestFileShape(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"no script":       {"<h1>hi</h1>", "needs a <script> block"},
		"with a template": {"<script>function T() {}</script><h1>oi</h1>", "has no template"},
		"two scripts":     {"<script>function T() {}</script><script>function U() {}</script>", "can only have one <script> block"},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := compileTest(t, map[string]string{"a_test.pierrot": tc.src}, nil)
			if !hasDiag(diags, tc.want) {
				t.Fatalf("want %q, got %v", tc.want, diags)
			}
		})
	}
}

func TestDiagnostics(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"index type", "var a:index = \"./a.html\"\nfunction T() {}", "the index type does not exist"},
		{"non-literal regex", "var a:regex = foo + 'x'\nfunction T() {}", "string literal"},
		{"two parameters", "function T(a, b) {}", "more than one parameter"},
		{"repeated declaration", "var a:regex = \"x\"\nvar a:regex = \"y\"\nfunction T() {}", "already declared"},
		{"no tests", "const a = 1", "no test functions"},
		{"get.Env without a literal", "const a = get.Env(name)\nfunction T() {}", "string literal"},
		{"get.Env without the variable", "const a = get.Env(\"MISSING\")\nfunction T() {}", "is not set"},
		{"unknown get", "const a = get.Path(1)\nfunction T() {}", "get.Path does not exist"},
		{"sleep without a unit", "function T() { time.Sleep(1) }", "needs a unit"},
		{"syntax error", "function T() { let = ; }", "JS:"},
		{"missing import", "import x from \"./missing.ts\"\nfunction T() { x }", "missing.ts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, diags := compileTest(t, map[string]string{"a.html": "x", "a_test.pierrot": script(tc.src)}, nil)
			if !hasDiag(diags, tc.want) {
				t.Fatalf("want an error with %q, got %v", tc.want, diags)
			}
		})
	}
}

func TestIgnoresDeclarationsInCommentsAndStrings(t *testing.T) {
	su, diags := compileTest(t, map[string]string{
		"a_test.pierrot": script("// var a:index = \"./missing\"\nconst s = 'var b:regex = x';\n/* get.Env(\"MISSING\") time.Sleep(1) */\nfunction T() {}"),
	}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if su.Target != nil {
		t.Errorf("target = %+v", su.Target)
	}
}

func TestEnvCalls(t *testing.T) {
	env := func(name string) (string, bool) {
		return map[string]string{"ENDPOINT": "http://localhost:3000/app", "NAME": "value\"with quotes"}[name], name == "ENDPOINT" || name == "NAME"
	}
	su, diags := compileTest(t, map[string]string{
		"a_test.pierrot": script("const e = get.Env(\"ENDPOINT\"); const n = get.Env( \"NAME\" );\nfunction T() { expect(e).toBe(n) }"),
	}, env)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if len(su.Origins) != 1 || su.Origins[0] != "http://localhost:3000" {
		t.Errorf("origins = %v", su.Origins)
	}
	js := string(su.Bundle)
	if !strings.Contains(js, `"http://localhost:3000/app"`) || !(strings.Contains(js, `"value\"with quotes"`) || strings.Contains(js, `'value"with quotes'`)) {
		t.Errorf("the values did not get into the bundle escaped:\n%s", js)
	}
}

func TestRegexRawString(t *testing.T) {

	// "\d" in the test file is the regex \d, not the letter "d"
	su, diags := compileTest(t, map[string]string{"a_test.pierrot": script("var r:regex = \"^\\d{3}$\"\nfunction T() {}")}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(string(su.Bundle), `"^\\d{3}$"`) {
		t.Errorf("the \\d turned into something else:\n%s", su.Bundle)
	}
}

func TestSplitRegexLiteral(t *testing.T) {
	for in, want := range map[string][2]string{
		"/^a$/":       {"^a$", ""},
		"/^a$/i":      {"^a$", "i"},
		"[a-z]":       {"[a-z]", ""},
		"a/b":         {"a/b", ""},
		"/a/b/":       {"a/b", ""},
		"/abc":        {"/abc", ""},
		"/x/notflags": {"/x/notflags", ""},
	} {
		p, f := splitRegexLiteral(in)
		if p != want[0] || f != want[1] {
			t.Errorf("splitRegexLiteral(%q) = %q, %q; want %q, %q", in, p, f, want[0], want[1])
		}
	}
}

func TestRegexAST(t *testing.T) {
	for _, pat := range []string{`/^[a-z]{5,8}@murkio\.com$/`, `[a-z]`, `(\d{5})-(\d{3})|abc`, `/^hello$/i`, `a*b+c?`, `.`, `\w+\s\W`} {
		if ast, reason := regexAST(pat); ast == "" || reason != "" {
			t.Errorf("%s: ast=%q reason=%q", pat, ast, reason)
		}
	}
	for _, pat := range []string{`(?=a)b`, `(a)\1`, `[`} {
		if ast, reason := regexAST(pat); ast != "" || reason == "" {
			t.Errorf("%s should be rejected: ast=%q reason=%q", pat, ast, reason)
		}
	}
}

func TestCheckSourcePointsAtTheFileLine(t *testing.T) {
	src := "<h1>x</h1>\n<script>\n    let a = 1\n    let b = 2 let c = 3\n</script>\n"
	diags := CheckSource("/p/a.pierrot", src)
	if len(diags) != 1 {
		t.Fatalf("diags = %v", diags)
	}
	d := diags[0]
	if d.Pos.Line != 4 || d.Pos.Col != 15 || !strings.Contains(d.Msg, `Expected ";"`) {
		t.Errorf("pos = %v, msg = %q", d.Pos, d.Msg)
	}

	// the error is reported on the line of <script>
	diags = CheckSource("/p/a.pierrot", "<script>let a = 1 let b = 2</script>")
	if len(diags) != 1 || diags[0].Pos.Line != 1 || diags[0].Pos.Col != 19 {
		t.Errorf("same line: %v", diags)
	}

	// no semicolons, but valid thanks to ASI: not an error
	if d := CheckSource("/p/a.pierrot", "<script>\nlet a = 1\nlet b = 2\n</script>\n<p>${a}</p>"); len(d) != 0 {
		t.Errorf("ASI: %v", d)
	}
}

func TestCheckSourceTestFiles(t *testing.T) {
	ok := "<script>\nvar e:regex = \"a\"\nfunction T(page) { click().OnId(\"x\") }\n</script>\n"
	if d := CheckSource("/p/a_test.pierrot", ok); len(d) != 0 {
		t.Errorf("valid test file: %v", d)
	}
	if d := CheckSource("/p/a_test.pierrot", "<script>function T() {}</script><h1>x</h1>"); !hasDiag(d, "has no template") {
		t.Errorf("template in a test file: %v", d)
	}
	if d := CheckSource("/p/a_test.pierrot", "<script>\nfunction T() { let = ; }\n</script>"); len(d) != 1 || d[0].Pos.Line != 2 {
		t.Errorf("syntax: %v", d)
	}
}

func TestEmptyTestFileIsNotAnError(t *testing.T) {
	for name, src := range map[string]string{
		"empty":          "",
		"only spaces":    "   \t ",
		"lines":          "\n\n\r\n  \n",
		"only the BOM":   "\ufeff",
		"BOM and a line": "\ufeff\n",
	} {
		if !IsEmptyTestFile(src) {
			t.Errorf("%s: should be empty", name)
		}
		if d := CheckSource("/p/a_test.pierrot", src); len(d) != 0 {
			t.Errorf("%s: the editor should not flag an error, flagged %v", name, d)
		}
	}

	// any content makes the file non-empty again, and it is checked as before
	for name, src := range map[string]string{
		"comment":            "// note",
		"no script":          "<h1>hi</h1>",
		"empty script":       "<script></script>",
		"script with a test": "<script>function T() {}</script>",
	} {
		if IsEmptyTestFile(src) {
			t.Errorf("%s: should not be empty", name)
		}
	}
	if d := CheckSource("/p/a_test.pierrot", "<h1>hi</h1>"); !hasDiag(d, "needs a <script> block") {
		t.Errorf("a file without a script and with content is still an error: %v", d)
	}

	// this only applies to test files: an empty .pierrot page goes the usual way
	if IsEmptyTestFile("x") {
		t.Error("x is not empty")
	}
}
