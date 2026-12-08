package compiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func project(t *testing.T, files map[string]string) (*entities.BuildResult, []entities.Diag) {
	t.Helper()
	return projectWith(t, files, nil)
}

func projectWith(t *testing.T, files map[string]string, tweak func(*entities.Settings)) (*entities.BuildResult, []entities.Diag) {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	settings := &entities.Settings{}
	settings.Prd.Minify = true
	settings.Prd.SelfHostFonts = ptr(false)
	settings.Prd.MangleNames = ptr(false)
	if tweak != nil {
		tweak(settings)
	}
	p, diags := Load(root, settings)
	diags = append(diags, Analyze(p)...)
	if len(diags) > 0 {
		return nil, diags
	}
	return Build(p)
}

const layout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script>
<Page />`

func hasDiag(diags []entities.Diag, want string) bool {
	for _, d := range diags {
		if strings.Contains(d.Msg, want) {
			return true
		}
	}
	return false
}

func TestStaticPageHasNoJS(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<h1>oi</h1>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	for _, o := range res.Outputs {
		if strings.HasSuffix(o.Name, ".js") {
			t.Errorf("a static page produced JS: %s", o.Name)
		}
		if o.Name == "index.html" && strings.Contains(string(o.Document), "<script") {
			t.Errorf("a static page has a <script>")
		}
	}
}

func TestGeneratedOutputIsSafe(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": layout,
		"src/pages/home/index.pierrot": `<script>
    let x = "<img src=x onerror=alert(1)>";
    function go() { x = ""; }
</script>
<button @click={go}>${x}</button>
<a href="${x}">l</a>
@if x
    <p>${x}</p>
@end`,
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	bad := regexp.MustCompile(`\beval\(|new Function|document\.write|innerHTML|\bonclick=`)
	for _, o := range res.Outputs {
		s := string(o.Document)
		if bad.MatchString(s) {
			t.Errorf("%s has an unsafe construct: %q", o.Name, bad.FindString(s))
		}
		if o.Name == "index.html" {
			checkScriptPolicy(t, s)
		}
	}
}

var (
	reCSPMeta   = regexp.MustCompile(`http-equiv=Content-Security-Policy content="([^"]*)"`)
	reInlineJS  = regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	reExternalJ = regexp.MustCompile(`<script defer src=(/_pierrot/[0-9a-f]{8}\.js)></script>`)
)

func checkScriptPolicy(t *testing.T, doc string) {
	t.Helper()
	m := reCSPMeta.FindStringSubmatch(doc)
	if m == nil {
		t.Fatalf("no CSP in the HTML: %s", doc)
	}
	policy := m[1]
	if strings.Contains(policy, "unsafe-inline") && !strings.Contains(policy, "style-src-attr 'unsafe-inline'") {
		t.Errorf("CSP with unsafe-inline outside style-src-attr: %s", policy)
	}
	if n := strings.Count(doc, "<script"); n > 1 {
		t.Errorf("more than one <script>: %d", n)
	}
	for _, in := range reInlineJS.FindAllStringSubmatch(doc, -1) {
		if !strings.Contains(policy, sha256Source(in[1])) {
			t.Errorf("inline script without a hash in the CSP: %s", policy)
		}
	}
	if reExternalJ.MatchString(doc) && !strings.Contains(policy, "script-src 'self'") {
		t.Errorf("external script without 'self' in the CSP: %s", policy)
	}
}

func TestBlockedInputs(t *testing.T) {
	cases := []struct {
		name, page, want string
	}{
		{"href javascript", `<a href="javascript:alert(1)">x</a>`, "blocked URL scheme"},
		{"href with an entity", `<a href="java&#x09;script:alert(1)">x</a>`, "blocked URL scheme"},
		{"href with capitals and a space", `<a href=" JaVaScRiPt:alert(1)">x</a>`, "blocked URL scheme"},
		{"href data", `<a href="data:text/html,<b>">x</a>`, "blocked URL scheme"},
		{"onclick", `<div onclick="x()">x</div>`, "is inline JS"},
		{"srcdoc", `<iframe srcdoc="<b>">x</iframe>`, "srcdoc"},
		{"style with attributes", `<style media="print">a{}</style>`, "is not allowed"},
		{"component without an import", `<Nope />`, "does not match any imported component"},
		{"dynamic Dotenv", "<script>\nlet a = get.Dotenv(name);\n</script>", "string literal"},
		{"bind on a div", `<div @bind={a}>x</div>`, "@bind only works"},
	}
	for _, c := range cases {
		_, diags := project(t, map[string]string{
			"src/main.pierrot":             layout,
			"src/pages/home/index.pierrot": c.page,
		})
		if !hasDiag(diags, c.want) {
			t.Errorf("%s: expected an error with %q, got %v", c.name, c.want, diags)
		}
	}
}

func TestSafeURLsAllowed(t *testing.T) {
	for _, u := range []string{"https://a.com", "http://a.com", "mailto:a@b.c", "tel:+55", "/rota", "./x", "#topo", "?q=1:2", "a/b:c"} {
		if unsafeURL(u) {
			t.Errorf("%q should be allowed", u)
		}
	}
	for _, u := range []string{"javascript:x", "JAVASCRIPT:x", " java\tscript:x", "data:text/html,x", "vbscript:x", "&#106;avascript:x"} {
		if !unsafeURL(u) {
			t.Errorf("%q should be blocked", u)
		}
	}
}

func TestImportCycleAndDuplicateDecl(t *testing.T) {
	_, diags := project(t, map[string]string{
		"src/main.pierrot": layout,
		"src/pages/home/index.pierrot": `<script>
    import { A } from "../../components/a.pierrot";
</script><A />`,
		"src/components/a.pierrot": `<script>
    import { B } from "./b.pierrot";
</script><B />`,
		"src/components/b.pierrot": `<script>
    import { A } from "./a.pierrot";
</script><A />`,
	})
	if !hasDiag(diags, "circular import") {
		t.Errorf("no cycle error: %v", diags)
	}

	_, diags = project(t, map[string]string{
		"src/main.pierrot": layout,
		"src/pages/home/index.pierrot": `<script>
    import { A } from "../../components/a.pierrot";
    let count = 1;
</script><A />`,
		"src/components/a.pierrot": `<script>
    let count = 2;
</script><p>${count}</p>`,
	})
	_ = diags
	root := t.TempDir()
	write := func(name, content string) {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	write("src/main.pierrot", layout)
	write("src/pages/home/index.pierrot", "<script>\n import { A } from \"../../components/a.pierrot\";\n let count = 1;\n</script><A />")
	write("src/components/a.pierrot", "<script>\n let count = 2;\n</script><p>${count}</p>")
	p, d := Load(root, &entities.Settings{})
	if len(d) > 0 {
		t.Fatal(d)
	}
	_, d = Build(p)
	if !hasDiag(d, `"count" is already declared`) {
		t.Errorf("no duplicate declaration error: %v", d)
	}
}

func TestPropsAreSubstitutedAndEscaped(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": layout,
		"src/pages/home/index.pierrot": `<script>
    import { Card } from "../../components/card.pierrot";
</script><Card title="<b>&</b>" />`,
		"src/components/card.pierrot": `<script>
    let title: string;
    let other: string;
</script><p>${title}|${other}</p>`,
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	for _, o := range res.Outputs {
		if o.Name == "index.html" {
			if !strings.Contains(string(o.Document), "<p>&lt;b&gt;&amp;&lt;/b&gt;|</p>") {
				t.Errorf("literal prop was not escaped: %s", o.Document)
			}
		}
	}
}

func TestInjectAwait(t *testing.T) {
	cases := []struct{ in, want string }{
		{"function f() { time.Sleep(1).sec(); }", "async function f() { await time.Sleep(1).sec(); }"},
		{"async function f() { await time.Sleep(1).sec(); }", "async function f() { await time.Sleep(1).sec(); }"},
		{"const f = () => { time.Sleep(2).min(); };", "const f = async () => { await time.Sleep(2).min(); };"},
		{"function f(): void { while (a) { time.Sleep(1).sec(); a--; } }", "async function f(): void { while (a) { await time.Sleep(1).sec(); a--; } }"},
		{`function f() { log("time.Sleep(1)"); }`, `function f() { log("time.Sleep(1)"); }`},
	}
	for _, c := range cases {
		got, err := injectAwait(c.in)
		if err != nil || got != c.want {
			t.Errorf("injectAwait(%q)\n got %q (%v)\nwant %q", c.in, got, err, c.want)
		}
	}
	if _, err := injectAwait("time.Sleep(1).sec();"); err == nil {
		t.Error("time.Sleep outside a function should be an error")
	}
}

func TestReplaceIdents(t *testing.T) {
	repl := map[string]string{"title": `"X"`}
	cases := []struct{ in, want string }{
		{"title", `"X"`},
		{"title + 1", `"X" + 1`},
		{"obj.title", "obj.title"},
		{`"title"`, `"title"`},
		{"mytitle", "mytitle"},
		{"Click(title)", `Click("X")`},
	}
	for _, c := range cases {
		if got := replaceIdents(c.in, repl); got != c.want {
			t.Errorf("replaceIdents(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJSStringEscapesHTML(t *testing.T) {
	got := jsString(`</script><!--`)
	if strings.Contains(got, "<") || strings.Contains(got, ">") {
		t.Errorf("jsString left a raw < or >: %s", got)
	}
}

func TestPurgeCSS(t *testing.T) {
	u := &cssUsage{classes: map[string]bool{"a": true}, ids: map[string]bool{}, tags: map[string]bool{"html": true, "body": true, "p": true}}
	css := `:root{--x:1}.a{color:red}.b{color:blue}p.a,p.b{margin:0}div{x:y}@media (min-width:1px){.b{x:y}.a{x:y}}@font-face{font-family:F}.a:hover{c:d}`
	got := purgeCSS(css, u)
	for _, want := range []string{":root{--x:1}", ".a{color:red}", "p.a{margin:0}", "@font-face", ".a:hover", "@media (min-width:1px){.a{x:y}}"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{".b{", "div{", "p.b"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q left over in %q", bad, got)
		}
	}
}
