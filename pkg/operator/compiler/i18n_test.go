package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"golang.org/x/net/html"
)

const i18nLayout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
    set.I18N("./i18n");
</script><Page />`

func i18nSite(home string, extra map[string]string) map[string]string {
	files := map[string]string{
		"src/main.pierrot":               i18nLayout,
		"src/pages/errors/index.pierrot": "<p>404</p>",
		"src/i18n/pt-br.json":            `{"oi": "Olá & <b>", "menu": {"sobre": "Sobre"}, "post": "Post"}`,
		"src/i18n/en.json":               `{"oi": "Hello", "menu": {"sobre": "About"}, "post": "Post"}`,
	}
	for k, v := range extra {
		files[k] = v
	}
	return siteWith(`.x{margin:1px}`, home, files)
}

func outputAt(res *entities.BuildResult, dir, name string) (string, bool) {
	for _, o := range res.Outputs {
		if o.Path == dir && o.Name == name {
			return string(o.Document), true
		}
	}
	return "", false
}

func diagText(diags []entities.Diag) string {
	var b strings.Builder
	for _, d := range diags {
		b.WriteString(d.Msg + "\n")
	}
	return b.String()
}

func TestI18NBuildsOnePagePerLanguage(t *testing.T) {
	res, diags := projectWith(t, i18nSite(`<h1 title="${i18n.oi}">${i18n.oi}</h1><a>${i18n.menu.sobre}</a>`, nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	pt, ok := outputAt(res, "pt-br", "index.html")
	if !ok {
		t.Fatal("missing pt-br/index.html")
	}
	en, ok := outputAt(res, "en", "index.html")
	if !ok {
		t.Fatal("missing en/index.html")
	}
	if miss := absent(pt, "<html lang=pt-br>", "Sobre", "Olá &amp; &lt;b&gt;"); len(miss) > 0 {
		t.Errorf("pt-br without %q:\n%s", miss, pt)
	}
	if miss := absent(en, "<html lang=en>", "About", "Hello"); len(miss) > 0 {
		t.Errorf("en without %q:\n%s", miss, en)
	}
	if strings.Contains(pt, "i18n") {
		t.Errorf("the key stayed in the HTML:\n%s", pt)
	}
	doc, err := html.Parse(strings.NewReader(pt))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "b" {
			t.Errorf("the translation became a <b> element; it should be text only")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

func TestI18NRootRedirectAndDefault404(t *testing.T) {
	res, diags := projectWith(t, i18nSite(`<p>${i18n.oi}</p>`, nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	root, ok := outputAt(res, "", "index.html")
	if !ok {
		t.Fatal("missing the root index.html")
	}
	for _, want := range []string{`D="en"`, `["en","pt-br"]`, "<noscript><meta http-equiv=refresh content=\"0;url=/en/\">", "<a href=/pt-br/>", "script-src 'sha256-"} {
		if !strings.Contains(root, want) {
			t.Errorf("root without %q:\n%s", want, root)
		}
	}
	if _, ok := outputAt(res, "", "404.html"); !ok {
		t.Error("missing 404.html")
	}
	if strings.Contains(root, "<p>") {
		t.Error("the root should not render the home page")
	}
}

func TestI18NPerLanguage404(t *testing.T) {
	res, diags := projectWith(t, i18nSite(`<p>${i18n.oi}</p>`, nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	def, ok := outputAt(res, "", "404.html")
	if !ok || !strings.Contains(def, "lang=en") {
		t.Fatalf("the root 404.html should be in the default language: %s", def)
	}
	if !strings.Contains(def, `/404.html?_p=`) {
		t.Errorf("the root 404.html should forward to the 404 of the path's language: %s", def)
	}
	pt, ok := outputAt(res, "pt-br", "404.html")
	if !ok || !strings.Contains(pt, "lang=pt-br") {
		t.Fatalf("missing pt-br/404.html: %s", pt)
	}
	if !strings.Contains(pt, "history.replaceState") {
		t.Errorf("pt-br/404.html should put the original path back in the address bar: %s", pt)
	}
}

func TestI18NDynamicRoutesGetLanguagePrefix(t *testing.T) {
	extra := map[string]string{"src/pages/post/[id]/index.pierrot": "<script>\n let id = get.Param(\"id\");\n</script><p>${i18n.post} ${id}</p>"}
	res, diags := projectWith(t, i18nSite(`<p>x</p>`, extra), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	redirects, _ := outputNamed(res, "_redirects")
	for _, want := range []string{"/pt-br/post/:id  /pt-br/post/[id]/index.html  200", "/en/post/:id  /en/post/[id]/index.html  200"} {
		if !strings.Contains(redirects, want) {
			t.Errorf("_redirects without %q:\n%s", want, redirects)
		}
	}
	page, ok := outputAt(res, "en/post/[id]", "index.html")
	if !ok || !strings.Contains(page, `route:["en","post","[id]"]`) {
		t.Errorf("the route of the dynamic page should include the language: %s", page)
	}
}

func TestI18NErrors(t *testing.T) {
	cases := []struct {
		name  string
		home  string
		extra map[string]string
		want  string
	}{
		{"key missing in one language", `<p>${i18n.so_pt}</p>`, map[string]string{"src/i18n/pt-br.json": `{"so_pt": "x"}`, "src/i18n/en.json": `{}`}, "i18n.so_pt does not exist in en.json"},
		{"key that does not exist", `<p>${i18n.missing}</p>`, nil, "i18n.missing does not exist in en.json"},
		{"group instead of a key", `<p>${i18n.menu}</p>`, nil, "is a group"},
		{"without set.I18N", `<p>${i18n.oi}</p>`, map[string]string{"src/main.pierrot": strings.Replace(i18nLayout, "set.I18N(\"./i18n\");", "", 1)}, "add set.I18N"},
		{"in the script", "<script>\n let a = i18n.oi;\n</script><p>x</p>", nil, "only works in the template"},
		{"in an expression", `<p>${i18n.oi + 1}</p>`, nil, "inside an expression"},
		{"in @if", "<script>\n let a = 1;\n</script>@if i18n.oi\n<p>x</p>\n@end", nil, "in @if or @for"},
		{"json with a trailing comma", `<p>x</p>`, map[string]string{"src/i18n/en.json": `{"oi": "x",}`}, "invalid JSON"},
		{"invalid language name", `<p>x</p>`, map[string]string{"src/i18n/portugues do brasil.json": `{}`}, "is not a valid language name"},
		{"folder without languages", `<p>x</p>`, map[string]string{"src/main.pierrot": strings.Replace(i18nLayout, "./i18n", "./empty", 1), "src/empty/readme.txt": "x"}, "no .json language file"},
	}
	for _, c := range cases {
		_, diags := projectWith(t, i18nSite(c.home, c.extra), nil)
		if got := diagText(diags); !strings.Contains(got, c.want) {
			t.Errorf("%s: expected an error with %q, got:\n%s", c.name, c.want, got)
		}
	}
}

func TestI18NTranslatesComponentProps(t *testing.T) {
	extra := map[string]string{
		"src/components/card.pierrot": "<script>\n let titulo: string;\n</script><b title=\"${i18n.menu.sobre}\">{titulo}</b>",
	}
	home := "<script>\n import { Card } from \"../../components/card.pierrot\";\n</script><Card titulo={i18n.oi} />"
	res, diags := projectWith(t, i18nSite(home, extra), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	en, _ := outputAt(res, "en", "index.html")
	pt, _ := outputAt(res, "pt-br", "index.html")
	if !strings.Contains(en, `<b title=About>Hello</b>`) {
		t.Errorf("en: %s", en)
	}
	if !strings.Contains(pt, `<b title=Sobre>Olá &amp; &lt;b&gt;</b>`) {
		t.Errorf("pt-br: %s", pt)
	}
}

func TestNoI18NLeavesRoutesAlone(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:1px}`, "<p>oi</p>", nil), nil)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	if doc, ok := outputAt(res, "", "index.html"); !ok || strings.Contains(doc, "navigator.languages") || strings.Contains(doc, "lang=") {
		t.Errorf("without set.I18N the root should be the normal page: %s", doc)
	}
}

func TestI18NFeedsFontSubset(t *testing.T) {
	root := t.TempDir()
	for name, content := range i18nSite(`<p>${i18n.oi}</p>`, map[string]string{
		"src/i18n/cy.json": `{"oi": "Croeso ŵ"}`,
		"src/i18n/de.json": `{"oi": "Straße"}`,
	}) {
		writeI18nFile(t, root, name, content)
	}
	settings := &entities.Settings{}
	p, diags := Load(root, settings)
	if len(diags) > 0 {
		t.Fatalf("diags: %v", diags)
	}
	st := scanSiteText(p)
	for _, ch := range []string{"ŵ", "ß", "á"} {
		if !strings.Contains(st.chars+st.base, ch) {
			t.Errorf("the font text does not have %q, which only exists in one translation", ch)
		}
	}
}

func writeI18nFile(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
