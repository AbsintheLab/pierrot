package compiler

import (
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestOptimizeVars(t *testing.T) {
	cases := []struct{ name, css, extra, want string }{
		{"unused goes away, fixed becomes a value", `:root{--a:1;--b:2}p{color:var(--a)}`, "", `p{color:1}`},
		{"declared twice stays", `:root{--a:red}.x{--a:blue}p{color:var(--a)}`, "", `:root{--a:red}.x{--a:blue}p{color:var(--a)}`},
		{"outside html stays", `.card{--a:red}p{color:var(--a)}`, "", `.card{--a:red}p{color:var(--a)}`},
		{"named in the JS stays", `:root{--a:red}`, `el.style.getPropertyValue("--a")`, `:root{--a:red}`},
		{"chain", `:root{--a:var(--b);--b:red}p{color:var(--a)}`, "", `:root{--a:red}p{color:var(--a)}`},
		{"with fallback", `:root{--a:red}p{color:var(--a,blue)}`, "", `p{color:red}`},
		{"inside @media", `:root{--a:red}@media (min-width:1px){p{color:var(--a)}}`, "", `@media (min-width:1px){p{color:red}}`},
		{"inside @media is not global", `@media (min-width:1px){:root{--a:red}}p{color:var(--a)}`, "", `@media (min-width:1px){:root{--a:red}}p{color:var(--a)}`},
		{"dead one used only by a dead one", `:root{--a:var(--b);--b:red}`, "", ``},
		{"used in keyframes", `:root{--a:red}@keyframes k{from{color:var(--a)}}`, "", `@keyframes k{from{color:red}}`},
		{"a value with !important is not inlined", `:root{--a:red !important}p{color:var(--a)}`, "", `:root{--a:red !important}p{color:var(--a)}`},
	}
	for _, c := range cases {
		if got := optimizeVars(c.css, c.extra); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	if got := minifyCustomValue("rgba(26, 20, 16, .08)"); got != "rgba(26,20,16,.08)" {
		t.Errorf("minifyCustomValue = %s", got)
	}
	if got := minifyCustomValue(`'Inter', sans-serif`); got != `'Inter',sans-serif` {
		t.Errorf("minifyCustomValue = %s", got)
	}
	if got := minifyCustomValue("1px  solid   red"); got != "1px solid red" {
		t.Errorf("minifyCustomValue = %s", got)
	}
}

const twoFonts = `@import url('https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&family=JetBrains+Mono:ital,wght@0,100..800;1,100..800&display=swap');`

func TestPruneFontImports(t *testing.T) {
	got := pruneFontImports(twoFonts+`h1{font-family:"Instrument Serif",serif}`, "")
	if !strings.Contains(got, "family=Instrument+Serif:ital@0;1") || strings.Contains(got, "JetBrains") || !strings.Contains(got, "&display=swap") {
		t.Errorf("only Instrument Serif should remain: %s", got)
	}
	if got := pruneFontImports(twoFonts+`p{margin:0}`, ""); strings.Contains(got, "@import") {
		t.Errorf("with no family in use the @import goes away: %s", got)
	}
	if got := pruneFontImports(twoFonts+`p{margin:0}`, `el.style.fontFamily = "JetBrains Mono"`); !strings.Contains(got, "JetBrains") || strings.Contains(got, "Instrument") {
		t.Errorf("a family named in the JS counts as used: %s", got)
	}

	other := `@import url('https://cdn.example.com/a.css');p{margin:0}`
	if got := pruneFontImports(other, ""); got != other {
		t.Errorf("an import from another service should not change: %s", got)
	}
}

func TestUnloadedFonts(t *testing.T) {
	got := unloadedFonts(twoFonts + `*{font-family:'Inter',sans-serif}h1{font-family:"Instrument Serif",serif}p{font-family:Georgia,serif}@font-face{font-family:Mine;src:url(a.woff2)}b{font-family:Mine}`)
	if len(got) != 1 || got[0] != "Inter" {
		t.Errorf("only Inter should be reported: %v", got)
	}
}

func TestExtractImportLinks(t *testing.T) {
	rest, links := extractImportLinks(`@import"https://x.com/a.css";@import url('https://y.com/b.css');p{margin:0}`)
	if rest != "p{margin:0}" || len(links) != 2 || links[0] != "https://x.com/a.css" || links[1] != "https://y.com/b.css" {
		t.Errorf("rest=%q links=%v", rest, links)
	}

	in := `@import url(https://x.com/a.css) screen;p{margin:0}`
	if rest, links := extractImportLinks(in); rest != in || len(links) != 0 {
		t.Errorf("an import with media should stay: %q %v", rest, links)
	}
}

func TestEvalCond(t *testing.T) {
	vals := map[string]cval{"status": {"404", 's'}, "n": {"0", 'n'}, "on": {"true", 'b'}, "empty": {"", 's'}}
	cases := []struct {
		expr   string
		want   bool
		wantOK bool
	}{
		{"status == 404", true, true},
		{"status === 404", false, true},
		{`status === "404"`, true, true},
		{"status != 404", false, true},
		{"status !== 404", true, true},
		{"404 == status", true, true},
		{"!status", false, true},
		{"status", true, true},
		{"n", false, true},
		{"!n", true, true},
		{"on", true, true},
		{"empty", false, true},
		{"on == 1", true, true},
		{"true", true, true},
		{"false", false, true},
		{`"a" == "b"`, false, true},
		{"count > 3", false, false},
		{"a == b", false, false},
		{"status == other", false, false},
		{"fn() == 1", false, false},
	}
	for _, c := range cases {
		got, ok := evalCond(c.expr, vals)
		if ok != c.wantOK || (ok && got != c.want) {
			t.Errorf("evalCond(%q) = %v,%v; want %v,%v", c.expr, got, ok, c.want, c.wantOK)
		}
	}
}

const errorsPage = `<script>
    let status = get.Status();
    let count: number = 30;

    function timeToHome(): void {
        while (count > 0) {
            time.Sleep(1).sec();
            count--;
        }
        client.Redirect("/");
        return;
    }
    function redirectToHome(): void {
        client.Redirect("/");
        return;
    }
    timeToHome();
</script>
<main>
@if status == 404
    <h1>404</h1>
    <p>Heading back home in <span class="count">${count}s</span></p>
    <button @click={redirectToHome}>back</button>
@endif
</main>`

func scriptOf(res *entities.BuildResult, doc string) string {
	if m := reInlineJS.FindStringSubmatch(doc); m != nil {
		return m[1]
	}
	if m := reExternalJ.FindStringSubmatch(doc); m != nil {
		for _, o := range res.Outputs {
			if "/_pierrot/"+o.Name == m[1] {
				return string(o.Document)
			}
		}
	}
	return ""
}

func TestFallbackPageStatusIsFoldedAtBuild(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
</script><Page />`,
		"src/pages/home/index.pierrot":   "<p>home</p>",
		"src/pages/errors/index.pierrot": errorsPage,
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "404.html")
	for _, want := range []string{"<h1>404</h1>", "Heading back home in"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the @if content should be in the HTML: %s", doc)
		}
	}
	js := scriptOf(res, doc)
	if js == "" {
		t.Fatalf("the countdown needs JS: %s", doc)
	}
	for _, bad := range []string{"replaceChildren", "createElement", "decodeURIComponent", "queueMicrotask", "month", "status"} {
		if strings.Contains(js, bad) {
			t.Errorf("the JS should not contain %q: %s", bad, js)
		}
	}
	if !strings.Contains(js, "location.assign") {
		t.Errorf("a literal Redirect should become location.assign: %s", js)
	}
	if len(js) > 700 {
		t.Errorf("the 404 JS came out at %d B: %s", len(js), js)
	}
	if strings.Contains(doc, "<i id=") {
		t.Errorf("no block anchor should be left: %s", doc)
	}

	home := page(t, res, "index.html")
	if strings.Contains(home, "<h1>404") {
		t.Errorf("home with 404 content: %s", home)
	}
}

func TestConstantIfWithLiteralsAndProps(t *testing.T) {
	res := build(t, "<script>\n const mode = \"dark\";\n</script>\n@if mode == \"dark\"\n<p>dark theme</p>\n@else\n<p>light theme</p>\n@end\n@if false\n<p>never shown</p>\n@end", nil)
	doc := page(t, res, "index.html")
	if !strings.Contains(doc, "<p>dark theme</p>") || strings.Contains(doc, "light theme") || strings.Contains(doc, "never shown") || jsFiles(res) != 0 || strings.Contains(doc, "<script") {
		t.Errorf("a constant @if should become plain HTML: %s", doc)
	}
}

func TestDynamicIfIsKept(t *testing.T) {
	res := build(t, "<script>\n let on = true;\n function f() { on = !on; }\n</script>\n@if on\n<p>a</p>\n@end\n<button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	if !reMarker.MatchString(doc) || !strings.Contains(scriptOf(res, doc), "replaceChildren") && !strings.Contains(scriptOf(res, doc), "before(") {
		t.Errorf("an @if that depends on a changed variable stays dynamic: %s", doc)
	}
}

func TestFontsPrunedPerPage(t *testing.T) {
	files := func(css string) map[string]string {
		return map[string]string{
			"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
			"src/styles.css":               twoFonts + css,
			"src/pages/home/index.pierrot": "<h1>oi</h1>",
		}
	}
	res, diags := project(t, files(`h1{font-family:'Instrument Serif'}`))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	if strings.Contains(doc, "JetBrains") || !strings.Contains(doc, "Instrument+Serif") {
		t.Errorf("only the used family should be requested: %s", doc)
	}

	res, diags = project(t, files(`p{margin:0}`))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc = page(t, res, "index.html")
	if strings.Contains(doc, "googleapis") || strings.Contains(doc, "gstatic") || strings.Contains(doc, "<link rel=stylesheet") {
		t.Errorf("with no family in use nothing external is requested, not even in the CSP: %s", doc)
	}
}

func TestMissingFontIsWarnedOnce(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/styles.css":                "*{font-family:'Inter',sans-serif}",
		"src/pages/home/index.pierrot":  "<p>a</p>",
		"src/pages/about/index.pierrot": "<p>b</p>",
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	n := 0
	for _, w := range res.Warnings {
		if strings.Contains(w, `"Inter"`) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("should warn about Inter once, warned %d times: %v", n, res.Warnings)
	}
}

func TestVarsPrunedInBuild(t *testing.T) {
	_, doc := themeProject(t, "", `:root{--a:#111;--b:#222;--c:#333}body{color:var(--a)}`)
	if strings.Contains(doc, "--") || !strings.Contains(doc, "body{color:#111}") {
		t.Errorf("the variables should go away and the used one become a value: %s", doc)
	}
}

var _ = entities.Settings{}

func TestNonASCIITextSurvives(t *testing.T) {
	res, diags := project(t, map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Title("Início — Ação");
    set.Default(Home);
</script><Page />`,
		"src/pages/home/index.pierrot": `<script>
    const name = "João";
    let n = 1;
    let rotulo = "Não";
    function f() { n++; rotulo = "Sim"; }
</script>
<h1 title="ação">Olá, ${name} — café ☕ Łódź</h1>
<p>${n} ç ${rotulo}</p>
@for x in [1]
<li>Ação ${x} ã</li>
@end
<button @click={f}>Começar</button>`,
	})
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	for _, want := range []string{"<title>Início — Ação</title>", "Olá, João — café ☕ Łódź", "title=ação", "Começar"} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %q in the HTML: %s", want, doc)
		}
	}

	if js := scriptOf(res, doc); !strings.Contains(js, "Ação ") || !strings.Contains(js, "Sim") || !strings.Contains(js, " ç ") {
		t.Errorf("the text of the @for block should be intact in the JS: %s", js)
	}
	for _, o := range res.Outputs {
		if strings.ContainsAny(string(o.Document), "ÃÅ") && !strings.Contains(string(o.Document), "Ação") {
			t.Errorf("%s has corrupted text (mojibake)", o.Name)
		}
	}
}
