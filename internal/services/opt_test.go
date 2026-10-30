package services

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func page(t *testing.T, res *entities.BuildResult, name string) string {
	t.Helper()
	for _, o := range res.Outputs {
		if o.Name == name && o.Path == "" {
			return string(o.Document)
		}
	}
	t.Fatalf("sem %s nos outputs", name)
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
		t.Fatalf("esperava JS inline pequeno: %s", doc)
	}
	js := reInlineJS.FindStringSubmatch(doc)[1]
	for _, bad := range []string{"querySelector", "binds", "getElementById"} {
		if strings.Contains(js, bad) || reMarker.MatchString(doc) {
			t.Errorf("motor de repintura vazou para página sem ligações (%q): %s", bad, js)
		}
	}
	if len(js) > 80 {
		t.Errorf("JS de uma linha ficou com %d B: %s", len(js), js)
	}
}

func TestUnusedScriptCodeProducesNoJS(t *testing.T) {
	res := build(t, "<script>\n let x = 1;\n function f() { return x; }\n</script><p>oi</p>", nil)
	if jsFiles(res) != 0 || strings.Contains(page(t, res, "index.html"), "<script") {
		t.Errorf("código sem uso devia sumir: %s", page(t, res, "index.html"))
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
		t.Errorf("constantes não foram inlinadas: %s", doc)
	}

	if len(reMarker.FindAllString(doc, -1)) < 3 {
		t.Errorf("variáveis alteradas foram inlinadas por engano: %s", doc)
	}
	if strings.Contains(doc, "<p>1</p>") || strings.Contains(doc, "<p>x</p>") || strings.Contains(doc, "<p>y</p>") {
		t.Errorf("inlinou variável que muda: %s", doc)
	}
}

func TestOnlyConstantsMeansNoJS(t *testing.T) {
	res := build(t, "<script>\n const title = \"Olá\";\n let n = 2;\n</script><h1>${title}</h1><p>${n}</p>", nil)
	doc := page(t, res, "index.html")
	if jsFiles(res) != 0 || strings.Contains(doc, "<script") || !strings.Contains(doc, "<h1>Olá</h1>") || !strings.Contains(doc, "<p>2</p>") {
		t.Errorf("página só com constantes devia ser HTML puro: %s", doc)
	}
}

func TestTailoredCSP(t *testing.T) {
	policy := func(doc string) string { return reCSPMeta.FindStringSubmatch(doc)[1] }

	res := build(t, "<p>oi</p>", nil)
	if p := policy(page(t, res, "index.html")); p != "default-src 'none';base-uri 'none';img-src data:" {
		t.Errorf("CSP de página estática: %s", p)
	}

	res = build(t, `<img src="/a.png"><p style="color:red">x</p>`, nil)
	p := policy(page(t, res, "index.html"))
	for _, want := range []string{"img-src 'self'", "style-src-attr 'unsafe-inline'"} {
		if !strings.Contains(p, want) {
			t.Errorf("CSP sem %q: %s", want, p)
		}
	}
	if strings.Contains(p, "script-src") || strings.Contains(p, "connect-src") {
		t.Errorf("CSP liberou o que a página não usa: %s", p)
	}

	res = build(t, "<script>\n function f() { fetch(\"/api\"); }\n f();\n</script>", nil)
	if p := policy(page(t, res, "index.html")); !strings.Contains(p, "connect-src 'self'") {
		t.Errorf("fetch sem connect-src: %s", p)
	}

	res = build(t, `<img src="https://cdn.example.com/x.png">`, nil)
	if p := policy(page(t, res, "index.html")); !strings.Contains(p, "https://cdn.example.com") {
		t.Errorf("origem externa: %s", p)
	}
}

func TestInlineLimitAndHashedAssets(t *testing.T) {
	home := "<script>\n let a = 1;\n function f() { a++; }\n</script><button @click={f}>${a}</button>"

	res := build(t, home, func(s *entities.Settings) { s.Prd.InlineLimit = -1 })
	doc := page(t, res, "index.html")
	if !reExternalJ.MatchString(doc) || jsFiles(res) != 1 {
		t.Errorf("com inline desligado esperava arquivo externo com hash: %s", doc)
	}
	checkScriptPolicy(t, doc)

	res = build(t, home, func(s *entities.Settings) { s.Prd.InlineLimit = 100000 })
	doc = page(t, res, "index.html")
	if jsFiles(res) != 0 || !strings.Contains(doc, "<script>") {
		t.Errorf("com limite alto esperava JS inline: %s", doc)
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
		t.Errorf("páginas com JS idêntico devem compartilhar 1 arquivo, geraram %d", n)
	}
}

func TestHTMLSkeletonIsMinimal(t *testing.T) {
	doc := page(t, build(t, `<p class=a id="x y">oi</p>`, nil), "index.html")
	if !strings.HasPrefix(doc, "<!doctype html><meta charset=UTF-8><meta name=viewport") {
		t.Errorf("início inesperado: %s", doc)
	}
	for _, bad := range []string{"<html", "<head", "<body", "</body>", "</html>", "data-p"} {
		if strings.Contains(doc, bad) {
			t.Errorf("esqueleto devia dispensar %q: %s", bad, doc)
		}
	}
	if !strings.Contains(doc, `<p class=a id="x y">oi</p>`) {
		t.Errorf("aspas: %s", doc)
	}
}

func TestSoleDynamicChildUsesParent(t *testing.T) {
	res := build(t, "<script>\n let a = 1;\n let l = [1];\n function f() { a++; l.push(a); }\n</script><p id=n>${a}</p><ul>\n@for x in l\n<li>${x}</li>\n@end\n</ul><button @click={f}>go</button>", nil)
	doc := page(t, res, "index.html")
	if strings.Contains(doc, "<span") || strings.Contains(doc, "<i ") {
		t.Errorf("filho único devia marcar o pai, sem span/âncora: %s", doc)
	}
	if !regexp.MustCompile(`<p id=n><ul id=\d+></ul>`).MatchString(doc) {
		t.Errorf("marcadores inesperados: %s", doc)
	}
}

func TestUnknownAPIIsReported(t *testing.T) {
	_, diags := project(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\n let a = get.Foo();\n</script><p>${client.Nope}</p>",
	})
	if !hasDiag(diags, "get.Foo não existe") || !hasDiag(diags, "client.Nope não existe") {
		t.Errorf("esperava erros de API inexistente: %v", diags)
	}
}

func TestRewriteAPIs(t *testing.T) {
	used := map[string]bool{}
	got := rewriteAPIs(`let s = get.Status(); const x = "get.Path(1)"; client.Redirect("/").newTab(); a.get.Path(2); await time.Sleep(1).sec();`, used)
	want := `let s = $gs(); const x = "get.Path(1)"; window.open("/","_blank","noopener,noreferrer"); a.get.Path(2); await $sl(1000);`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if !used["gStatus as $gs"] || !used["sleep as $sl"] || len(used) != 2 {
		t.Errorf("used = %v", used)
	}

	used = map[string]bool{}
	got = rewriteAPIs(`client.Redirect(u).newTab(); client.Redirect("javascript:alert(1)"); time.Sleep(n).min(); time.Sleep(3);`, used)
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
		t.Errorf("javascript: chegou ao HTML: %s", doc)
	}
	for _, o := range res.Outputs {
		if strings.Contains(strings.ToLower(string(o.Document)), "javascript:alert") {
			t.Errorf("javascript: chegou a %s", o.Name)
		}
	}
	if !strings.Contains(doc, "href=https://example.com") {
		t.Errorf("URL segura foi alterada: %s", doc)
	}
}

func TestNoIconDeclaresEmptyIcon(t *testing.T) {
	doc := page(t, build(t, "<p>oi</p>", nil), "index.html")
	if !strings.Contains(doc, "<link rel=icon href=data:,>") {
		t.Errorf("sem ícone devia declarar data:, para o navegador não pedir /favicon.ico: %s", doc)
	}
	if !strings.Contains(reCSPMeta.FindStringSubmatch(doc)[1], "img-src data:") {
		t.Errorf("CSP não libera o ícone vazio: %s", doc)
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
			t.Errorf("CSP sem %q: %s", want, p)
		}
	}
	if !strings.Contains(doc, "ital@0;1&amp;display=swap") || !strings.Contains(doc, "<link rel=stylesheet href=") {
		t.Errorf("@import externo devia virar <link> com a URL inteira: %s", doc)
	}
	if strings.Contains(doc, "@import") {
		t.Errorf("o @import devia ter saído do CSS: %s", doc)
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
		t.Errorf("o @import do componente precisa subir e virar <link> antes do <style>: %s", doc)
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
		t.Errorf("a linha do tema devia sumir do JS: %s", doc)
	}
	if strings.Contains(doc, "data-theme") {
		t.Errorf("com o valor fixo o atributo é dispensável (nem no HTML nem no CSS): %s", doc)
	}

	if !strings.Contains(doc, ":root p{color:red}") || !strings.Contains(doc, "background:#fff") {
		t.Errorf("regras do tema ativo deviam valer sempre: %s", doc)
	}
	for _, bad := range []string{"#000", "color:blue", "--bg", "var("} {
		if strings.Contains(doc, bad) {
			t.Errorf("sobrou %q: %s", bad, doc)
		}
	}
	if len(res.Warnings) > 1 {
		t.Errorf("resolver no build não é motivo de aviso: %v", res.Warnings)
	}
}

func TestThemeAttributeKeptWhenSelectorCannotBeResolved(t *testing.T) {
	_, doc := themeProject(t, themeLine, `:root[data-theme~=light]{color:red}`)
	if !strings.Contains(doc, "<html data-theme=light>") || strings.Contains(doc, "<script") {
		t.Errorf("seletor que não dá para decidir mantém o atributo no HTML: %s", doc)
	}
}

func TestUnusedDataAttributeIsDropped(t *testing.T) {
	res, doc := themeProject(t, themeLine, `body{margin:0}`)
	if strings.Contains(doc, "data-theme") || strings.Contains(doc, "<script") {
		t.Errorf("data-theme sem uso devia sumir por completo: %s", doc)
	}
	found := false
	for _, w := range res.Warnings {
		found = found || strings.Contains(w, "data-theme")
	}
	if !found {
		t.Errorf("devia avisar que removeu o atributo: %v", res.Warnings)
	}
}

func TestThemeKeptWhenOtherCodeTouchesIt(t *testing.T) {
	css := `:root[data-theme=light]{--a:1}`
	for name, script := range map[string]string{
		"outro setAttribute": themeLine + "\nfunction toggle() { document.documentElement.setAttribute(\"data-theme\", \"dark\"); }\ntoggle();",
		"dataset":            themeLine + "\nfunction t() { document.documentElement.dataset.theme = \"dark\"; }\nt();",
		"fora da raiz":       "function f() { " + themeLine + " }\nf();",
	} {
		_, doc := themeProject(t, script, css)
		if !strings.Contains(doc, "<script") {
			t.Errorf("%s: o JS devia ser mantido: %s", name, doc)
		}
		if strings.Contains(doc, "<html data-theme") {
			t.Errorf("%s: não devia dobrar para o HTML: %s", name, doc)
		}
	}
}

func TestBodyClassesAndUnsafeNamesAreHandled(t *testing.T) {
	_, doc := themeProject(t, `document.body.classList.add("a", "b");`, `.a{color:red}`)
	if !strings.Contains(doc, `<body class="a b">`) || strings.Contains(doc, "<script") {
		t.Errorf("classList.add devia virar class do body: %s", doc)
	}

	_, doc = themeProject(t, `document.body.setAttribute("style", "color:red");`+"\n"+`document.body.setAttribute("onclick", "x()");`, `body{margin:0}`)
	if !strings.Contains(doc, "<script") || strings.Contains(doc, "<body") {
		t.Errorf("style/on* não podem ser dobrados: %s", doc)
	}
}

func TestCSSOfFoldedBodyClassIsKept(t *testing.T) {
	_, doc := themeProject(t, `document.body.classList.add("dark");`, `.dark{margin:3px}.other{margin:4px}`)
	if !strings.Contains(doc, `<body class=dark>`) || !strings.Contains(doc, ".dark{margin:3px}") {
		t.Errorf("o CSS da classe do body precisa ficar: %s", doc)
	}
	if strings.Contains(doc, ".other") {
		t.Errorf("classe sem uso devia sumir: %s", doc)
	}
}

var reMarker = regexp.MustCompile(`\bid=\d+\b`)
