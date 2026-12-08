package compiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func page(t *testing.T, res *entities.BuildResult, name string) string {
	t.Helper()
	for _, o := range res.Outputs {
		if o.Name == name && o.Path == "" {
			return string(o.Document)
		}
	}
	t.Fatalf("no %s in the outputs", name)
	return ""
}

func jsFiles(res *entities.BuildResult) int {
	n := 0
	for _, o := range res.Outputs {
		if strings.HasSuffix(o.Name, ".js") {
			n++
		}
	}
	return n
}

func build(t *testing.T, home string, tweak func(*entities.Settings)) *entities.BuildResult {
	t.Helper()
	res, diags := projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": home,
	}, tweak)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	return res
}

func TestNoMotorWhenNoBindings(t *testing.T) {
	res := build(t, "<script>\n document.title = \"x\";\n</script><p>oi</p>", nil)
	doc := page(t, res, "index.html")
	if jsFiles(res) != 0 || !strings.Contains(doc, "<script>") {
		t.Fatalf("expected small inline JS: %s", doc)
	}
	js := reInlineJS.FindStringSubmatch(doc)[1]
	for _, bad := range []string{"querySelector", "binds", "getElementById"} {
		if strings.Contains(js, bad) || reMarker.MatchString(doc) {
			t.Errorf("the repaint engine leaked into a page without bindings (%q): %s", bad, js)
		}
	}
	if len(js) > 80 {
		t.Errorf("a one-line JS came out at %d B: %s", len(js), js)
	}
}

func TestUnusedScriptCodeProducesNoJS(t *testing.T) {
	res := build(t, "<script>\n let x = 1;\n function f() { return x; }\n</script><p>oi</p>", nil)
	if jsFiles(res) != 0 || strings.Contains(page(t, res, "index.html"), "<script") {
		t.Errorf("unused code should go away: %s", page(t, res, "index.html"))
	}
}

func TestConstantsAreFolded(t *testing.T) {
	res := build(t, `<script>
    const name = "Ana <b>";
    let n: number = 3;
    let m = 1;
    let q = "a";
    let e = "x";
    function inc() { m++; }
    function setE() { e = "y"; }
</script>
<p>${name}</p><p>${n}</p><p>${m}</p><input @bind={q}><p>${e}</p><p class="c-${name.length}">k</p>`, nil)
	doc := page(t, res, "index.html")
	if !strings.Contains(doc, "<p>Ana &lt;b&gt;<p>3<p id=0>") {
		t.Errorf("constants were not inlined: %s", doc)
	}

	if len(reMarker.FindAllString(doc, -1)) < 3 {
		t.Errorf("changed variables were inlined by mistake: %s", doc)
	}
	if strings.Contains(doc, "<p>1</p>") || strings.Contains(doc, "<p>x</p>") || strings.Contains(doc, "<p>y</p>") {
		t.Errorf("inlined a variable that changes: %s", doc)
	}
}

func TestOnlyConstantsMeansNoJS(t *testing.T) {
	res := build(t, "<script>\n const title = \"Olá\";\n let n = 2;\n</script><h1>${title}</h1><p>${n}</p>", nil)
	doc := page(t, res, "index.html")
	if jsFiles(res) != 0 || strings.Contains(doc, "<script") || !strings.Contains(doc, "<h1>Olá</h1>") || !strings.Contains(doc, "<p>2</p>") {
		t.Errorf("a page with only constants should be plain HTML: %s", doc)
	}
}

func TestTailoredCSP(t *testing.T) {
	policy := func(doc string) string { return reCSPMeta.FindStringSubmatch(doc)[1] }

	res := build(t, "<p>oi</p>", nil)
	if p := policy(page(t, res, "index.html")); p != "default-src 'none';base-uri 'none';img-src data:" {
		t.Errorf("CSP of a static page: %s", p)
	}

	res = build(t, `<img src="/a.png"><p style="color:red">x</p>`, nil)
	p := policy(page(t, res, "index.html"))
	for _, want := range []string{"img-src 'self'", "style-src-attr 'unsafe-inline'"} {
		if !strings.Contains(p, want) {
			t.Errorf("CSP without %q: %s", want, p)
		}
	}
	if strings.Contains(p, "script-src") || strings.Contains(p, "connect-src") {
		t.Errorf("the CSP allowed what the page does not use: %s", p)
	}

	res = build(t, "<script>\n function f() { fetch(\"/api\"); }\n f();\n</script>", nil)
	if p := policy(page(t, res, "index.html")); !strings.Contains(p, "connect-src 'self'") {
		t.Errorf("fetch without connect-src: %s", p)
	}

	res = build(t, `<img src="https://cdn.example.com/x.png">`, nil)
	if p := policy(page(t, res, "index.html")); !strings.Contains(p, "https://cdn.example.com") {
		t.Errorf("external origin: %s", p)
	}
}

func TestInlineLimitAndHashedAssets(t *testing.T) {
	home := "<script>\n let a = 1;\n function f() { a++; }\n</script><button @click={f}>${a}</button>"

	res := build(t, home, func(s *entities.Settings) { s.Prd.InlineLimit = -1 })
	doc := page(t, res, "index.html")
	if !reExternalJ.MatchString(doc) || jsFiles(res) != 1 {
		t.Errorf("with inline off expected an external file with a hash: %s", doc)
	}
	checkScriptPolicy(t, doc)

	res = build(t, home, func(s *entities.Settings) { s.Prd.InlineLimit = 100000 })
	doc = page(t, res, "index.html")
	if jsFiles(res) != 0 || !strings.Contains(doc, "<script>") {
		t.Errorf("with a high limit expected inline JS: %s", doc)
	}
	checkScriptPolicy(t, doc)
}

func TestCanInline(t *testing.T) {
	for _, c := range []struct {
		s, tag string
		want   bool
	}{
		{"a=1", "script", true},
		{"a='</script>'", "script", false},
		{"a='</SCRIPT>'", "script", false},
		{"a='<!--'", "script", false},
		{"a{}", "style", true},
		{"a{content:'</style>'}", "style", false},
	} {
		if got := canInline(c.s, c.tag); got != c.want {
			t.Errorf("canInline(%q,%s) = %v", c.s, c.tag, got)
		}
	}
}

func TestIdenticalAssetsAreShared(t *testing.T) {
	files := map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
    let t = "x";
    function toggle() { t = t + "y"; }
</script>
<button @click={toggle}>${t}</button><Page />`,
		"src/pages/home/index.pierrot":  "<p>home</p>",
		"src/pages/about/index.pierrot": "<p>about</p>",
	}
	res, diags := projectWith(t, files, func(s *entities.Settings) { s.Prd.InlineLimit = -1 })
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if n := jsFiles(res); n != 1 {
		t.Errorf("pages with identical JS should share 1 file, got %d", n)
	}
}

func TestHTMLSkeletonIsMinimal(t *testing.T) {
	doc := page(t, build(t, `<p class=a id="x y">oi</p>`, nil), "index.html")
	if !strings.HasPrefix(doc, "<!doctype html><meta charset=UTF-8><meta name=viewport") {
		t.Errorf("unexpected start: %s", doc)
	}
	for _, bad := range []string{"<html", "<head", "<body", "</body>", "</html>", "data-p"} {
		if strings.Contains(doc, bad) {
			t.Errorf("the skeleton should drop %q: %s", bad, doc)
		}
	}
	if !strings.Contains(doc, `<p class=a id="x y">oi</p>`) {
		t.Errorf("quotes: %s", doc)
	}
}

func TestSoleDynamicChildUsesParent(t *testing.T) {
	res := build(t, "<script>\n let a = 1;\n let l = [1];\n function f() { a++; l.push(a); }\n</script><p id=n>${a}</p><ul>\n@for x in l\n<li>${x}</li>\n@end\n</ul><button @click={f}>go</button>", nil)
	doc := page(t, res, "index.html")
	if strings.Contains(doc, "<span") || strings.Contains(doc, "<i ") {
		t.Errorf("a single child should mark the parent, without span/anchor: %s", doc)
	}
	if !regexp.MustCompile(`<p id=n><ul id=\d+></ul>`).MatchString(doc) {
		t.Errorf("unexpected markers: %s", doc)
	}
}

func TestUnknownAPIIsReported(t *testing.T) {
	_, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\n let a = get.Foo();\n</script><p>${client.Nope}</p>",
	})
	if !hasDiag(diags, "get.Foo does not exist") || !hasDiag(diags, "client.Nope does not exist") {
		t.Errorf("expected errors for the missing API: %v", diags)
	}
}

func TestRewriteAPIs(t *testing.T) {
	used := map[string]bool{}
	got := rewriteAPIs(`let s = get.Status(); const x = "get.Path(1)"; client.Redirect("/").newTab(); a.get.Path(2); await time.Sleep(1).sec();`, used, false)
	want := `let s = $gs(); const x = "get.Path(1)"; window.open("/","_blank","noopener,noreferrer"); a.get.Path(2); await $sl(1000);`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if !used["gStatus as $gs"] || !used["sleep as $sl"] || len(used) != 2 {
		t.Errorf("used = %v", used)
	}

	used = map[string]bool{}
	got = rewriteAPIs(`client.Redirect(u).newTab(); client.Redirect("javascript:alert(1)"); time.Sleep(n).min(); time.Sleep(3);`, used, false)
	want = `$cr(u).newTab(); $cr("javascript:alert(1)"); $sl((n)*60000); $ts(3);`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

func TestFoldedAndPropURLsAreSanitized(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": layout,
		"src/pages/home/index.pierrot": `<script>
    import { L } from "../../components/l.pierrot";
    const bad = "javascript:alert(1)";
    const ok = "https://example.com";
</script>
<a id=a href="${bad}">x</a><a id=b href="${ok}">y</a><L url="javascript:alert(2)" />
@if true
<a id=c href="${bad}">z</a>
@end`,
		"src/components/l.pierrot": "<script>\n let url: string;\n</script><a id=d href=\"${url}\">w</a>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	if strings.Contains(strings.ToLower(doc), "javascript:") {
		t.Errorf("javascript: reached the HTML: %s", doc)
	}
	for _, o := range res.Outputs {
		if strings.Contains(strings.ToLower(string(o.Document)), "javascript:alert") {
			t.Errorf("javascript: reached %s", o.Name)
		}
	}
	if !strings.Contains(doc, "href=https://example.com") {
		t.Errorf("a safe URL was changed: %s", doc)
	}
}

func TestNoIconDeclaresEmptyIcon(t *testing.T) {
	doc := page(t, build(t, "<p>oi</p>", nil), "index.html")
	if !strings.Contains(doc, "<link rel=icon href=data:,>") {
		t.Errorf("without an icon it should declare data:, so the browser does not request /favicon.ico: %s", doc)
	}
	if !strings.Contains(reCSPMeta.FindStringSubmatch(doc)[1], "img-src data:") {
		t.Errorf("the CSP does not allow the empty icon: %s", doc)
	}
}

const googleImport = `@import url('https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&display=swap');`

func TestGoogleFontsImportIsAllowedByCSP(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/styles.css":               googleImport + "body{margin:0;font-family:'Instrument Serif',serif}",
		"src/pages/home/index.pierrot": "<p>oi</p>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	p := reCSPMeta.FindStringSubmatch(doc)[1]
	for _, want := range []string{"style-src", "https://fonts.googleapis.com", "font-src https://fonts.gstatic.com"} {
		if !strings.Contains(p, want) {
			t.Errorf("CSP without %q: %s", want, p)
		}
	}
	if !strings.Contains(doc, "ital@0;1&amp;display=swap") || !strings.Contains(doc, "<link rel=stylesheet href=") {
		t.Errorf("an external @import should become a <link> with the whole URL: %s", doc)
	}
	if strings.Contains(doc, "@import") {
		t.Errorf("the @import should have left the CSS: %s", doc)
	}
}

func TestImportIsHoistedToTop(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/styles.css":               "body{margin:0}",
		"src/pages/home/styles.css":    googleImport + ".x{color:red;font-family:'Instrument Serif'}",
		"src/pages/home/index.pierrot": "<script>\n import \"./styles.css\";\n</script><p class=x>oi</p>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	link := strings.Index(doc, "<link rel=stylesheet")
	style := strings.Index(doc, "<style>")
	if link < 0 || style < 0 || link > style || strings.Contains(doc[style:], "@import") {
		t.Errorf("the component's @import has to move up and become a <link> before the <style>: %s", doc)
	}
}

func themeProject(t *testing.T, layoutScript, css string) (*entities.BuildResult, string) {
	t.Helper()
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
` + layoutScript + `
</script><Page />`,
		"src/styles.css":               css,
		"src/pages/home/index.pierrot": "<p>oi</p>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	return res, page(t, res, "index.html")
}

const themeLine = `document.documentElement.setAttribute("data-theme", "light");`

func TestThemeSelectorsAreResolvedAtBuild(t *testing.T) {
	css := `:root[data-theme=dark]{--bg:#000}:root[data-theme=light]{--bg:#fff}[data-theme=light] p{color:red}[data-theme=dark] p{color:blue}p{background:var(--bg)}body{margin:0}`
	res, doc := themeProject(t, themeLine, css)
	if jsFiles(res) != 0 || strings.Contains(doc, "<script") {
		t.Errorf("the theme line should leave the JS: %s", doc)
	}
	if strings.Contains(doc, "data-theme") {
		t.Errorf("with the fixed value the attribute is not needed (neither in the HTML nor in the CSS): %s", doc)
	}

	if !strings.Contains(doc, ":root p{color:red}") || !strings.Contains(doc, "background:#fff") {
		t.Errorf("the rules of the active theme should always apply: %s", doc)
	}
	for _, bad := range []string{"#000", "color:blue", "--bg", "var("} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q left over: %s", bad, doc)
		}
	}
	if len(res.Warnings) > 1 {
		t.Errorf("resolving at build time is no reason to warn: %v", res.Warnings)
	}
}

func TestThemeAttributeKeptWhenSelectorCannotBeResolved(t *testing.T) {
	_, doc := themeProject(t, themeLine, `:root[data-theme~=light]{color:red}`)
	if !strings.Contains(doc, "<html data-theme=light>") || strings.Contains(doc, "<script") {
		t.Errorf("a selector that cannot be decided keeps the attribute in the HTML: %s", doc)
	}
}

func TestUnusedDataAttributeIsDropped(t *testing.T) {
	res, doc := themeProject(t, themeLine, `body{margin:0}`)
	if strings.Contains(doc, "data-theme") || strings.Contains(doc, "<script") {
		t.Errorf("an unused data-theme should go away completely: %s", doc)
	}
	found := false
	for _, w := range res.Warnings {
		found = found || strings.Contains(w, "data-theme")
	}
	if !found {
		t.Errorf("should warn that it removed the attribute: %v", res.Warnings)
	}
}

func TestThemeKeptWhenOtherCodeTouchesIt(t *testing.T) {
	css := `:root[data-theme=light]{--a:1}`
	for name, script := range map[string]string{
		"another setAttribute": themeLine + "\nfunction toggle() { document.documentElement.setAttribute(\"data-theme\", \"dark\"); }\ntoggle();",
		"dataset":              themeLine + "\nfunction t() { document.documentElement.dataset.theme = \"dark\"; }\nt();",
		"outside the root":     "function f() { " + themeLine + " }\nf();",
	} {
		_, doc := themeProject(t, script, css)
		if !strings.Contains(doc, "<script") {
			t.Errorf("%s: the JS should be kept: %s", name, doc)
		}
		if strings.Contains(doc, "<html data-theme") {
			t.Errorf("%s: should not fold into the HTML: %s", name, doc)
		}
	}
}

func TestBodyClassesAndUnsafeNamesAreHandled(t *testing.T) {
	_, doc := themeProject(t, `document.body.classList.add("a", "b");`, `.a{color:red}`)
	if !strings.Contains(doc, `<body class="a b">`) || strings.Contains(doc, "<script") {
		t.Errorf("classList.add should become a body class: %s", doc)
	}

	_, doc = themeProject(t, `document.body.setAttribute("style", "color:red");`+"\n"+`document.body.setAttribute("onclick", "x()");`, `body{margin:0}`)
	if !strings.Contains(doc, "<script") || strings.Contains(doc, "<body") {
		t.Errorf("style/on* cannot be folded: %s", doc)
	}
}

func TestCSSOfFoldedBodyClassIsKept(t *testing.T) {
	_, doc := themeProject(t, `document.body.classList.add("dark");`, `.dark{margin:3px}.other{margin:4px}`)
	if !strings.Contains(doc, `<body class=dark>`) || !strings.Contains(doc, ".dark{margin:3px}") {
		t.Errorf("the CSS of the body class has to stay: %s", doc)
	}
	if strings.Contains(doc, ".other") {
		t.Errorf("an unused class should go away: %s", doc)
	}
}

var reMarker = regexp.MustCompile(`\bid=\d+\b`)
