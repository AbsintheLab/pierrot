package compiler

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

const gCSSURL = "https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&display=swap"

const gCSS = `/* cyrillic */
@font-face {
  font-family: 'Instrument Serif';
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url(https://fonts.gstatic.com/s/x/cyr.woff2) format('woff2');
  unicode-range: U+0301, U+0400-045F;
}
/* latin-ext */
@font-face {
  font-family: 'Instrument Serif';
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url(https://fonts.gstatic.com/s/x/ext.woff2) format('woff2');
  unicode-range: U+0100-02BA, U+02BD-02C5;
}
/* latin */
@font-face {
  font-family: 'Instrument Serif';
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url(https://fonts.gstatic.com/s/x/lat.woff2) format('woff2');
  unicode-range: U+0000-00FF, U+0131, U+20AC;
}
`

const gSubsetCSS = `@font-face {
  font-family: 'Instrument Serif';
  font-style: italic;
  font-weight: 400;
  font-display: swap;
  src: url(https://fonts.gstatic.com/l/font?kit=A) format('woff2');
  unicode-range: U+20, U+30-39;
}
@font-face {
  font-family: 'Instrument Serif';
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url(https://fonts.gstatic.com/l/font?kit=B) format('woff2');
  unicode-range: U+20, U+30-39;
}
`

type fakeGoogle struct {
	css   string
	files map[string][]byte
	calls []string
}

func newFakeGoogle() *fakeGoogle {
	return &fakeGoogle{
		css: gCSS,
		files: map[string][]byte{
			"https://fonts.gstatic.com/s/x/cyr.woff2": []byte("wOF2cyrillic"),
			"https://fonts.gstatic.com/s/x/ext.woff2": []byte("wOF2latinext"),
			"https://fonts.gstatic.com/s/x/lat.woff2": []byte("wOF2latin"),
			"https://fonts.gstatic.com/l/font?kit=A":  []byte("wOF2subA"),
			"https://fonts.gstatic.com/l/font?kit=B":  []byte("wOF2subB"),
		},
	}
}

func (g *fakeGoogle) install(t *testing.T) {
	t.Helper()
	t.Setenv("PIERROT_HOME", t.TempDir())
	old := fontFetch
	fontFetch = func(u string, _ int64) ([]byte, error) {
		g.calls = append(g.calls, u)
		if u == gCSSURL {
			return []byte(g.css), nil
		}
		if strings.HasPrefix(u, gCSSURL+"&text=") {
			return []byte(gSubsetCSS), nil
		}
		if d, ok := g.files[u]; ok {
			return d, nil
		}
		return nil, errors.HTTPStatus(u, http.StatusNotFound)
	}
	t.Cleanup(func() { fontFetch = old })
}

func fontSite(css, home string) map[string]string {
	return map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/styles.css":               "@import url('" + gCSSURL + "');" + css,
		"src/pages/home/index.pierrot": home,
	}
}

func selfHost(on bool) func(*entities.Settings) {

	return func(s *entities.Settings) { s.Prd.SelfHostFonts = ptr(on); s.Prd.FontSubset = "latin" }
}

func subsetMode(mode string) func(*entities.Settings) {
	return func(s *entities.Settings) { s.Prd.SelfHostFonts = ptr(true); s.Prd.FontSubset = mode }
}

func outputsNamed(res *entities.BuildResult, dir string) map[string][]byte {
	m := map[string][]byte{}
	for _, o := range res.Outputs {
		if o.Path == dir {
			m[o.Name] = o.Document
		}
	}
	return m
}

func TestSelfHostFontsKeepsOnlyLatin(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	res, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif',serif}`, "<h1>Olá, mundo</h1>"), selfHost(true))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	for _, bad := range []string{"googleapis", "gstatic", "<link rel=stylesheet", "unicode-range", "@import"} {
		if strings.Contains(doc, bad) {
			t.Errorf("there should be no %q: %s", bad, doc)
		}
	}
	if n := strings.Count(doc, "@font-face"); n != 1 {
		t.Errorf("only latin should be hosted, got %d @font-face: %s", n, doc)
	}
	files := outputsNamed(res, "assets/fonts")
	if len(files) != 1 {
		t.Fatalf("expected 1 font file, got %d", len(files))
	}
	for name, data := range files {
		if string(data) != "wOF2latin" || !strings.Contains(doc, "/assets/fonts/"+name) {
			t.Errorf("wrong or unreferenced font: %s %q", name, data)
		}
	}
	p := reCSPMeta.FindStringSubmatch(doc)[1]
	if !strings.Contains(p, "font-src 'self'") || strings.Contains(p, "https://") || strings.Contains(p, "img-src 'self'") {
		t.Errorf("the CSP should allow only 'self' for the font: %s", p)
	}
	if calls := strings.Join(g.calls, "\n"); strings.Contains(calls, "cyr.woff2") || strings.Contains(calls, "ext.woff2") {
		t.Errorf("downloaded an unused subset: %s", calls)
	}
}

func TestSelfHostFontsAddsSubsetsThePageNeeds(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	res, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>Łódź</h1>"), selfHost(true))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	if n := strings.Count(doc, "@font-face"); n != 2 {
		t.Errorf("latin + latin-ext (because of the Ł): %d faces: %s", n, doc)
	}
	if !strings.Contains(doc, "unicode-range") {
		t.Errorf("with two subsets the unicode-range has to stay: %s", doc)
	}
	if len(outputsNamed(res, "assets/fonts")) != 2 {
		t.Errorf("expected 2 files")
	}
}

func TestSelfHostFontsUsesCacheOnSecondBuild(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	root := t.TempDir()
	files := fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>oi</h1>")
	for name, c := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	run := func() *entities.BuildResult {
		s := &entities.Settings{}
		s.Prd.Minify = true
		p, d := Load(root, s)
		d = append(d, Analyze(p)...)
		if len(d) > 0 {
			t.Fatal(d)
		}
		res, d := Build(p)
		if len(d) > 0 {
			t.Fatal(d)
		}
		return res
	}
	run()
	first := len(g.calls)
	if first == 0 {
		t.Fatal("the first build should fetch from the network")
	}

	fontFetch = func(u string, _ int64) ([]byte, error) {
		return nil, errors.HTTPStatus(u, http.StatusServiceUnavailable)
	}
	res := run()
	if len(outputsNamed(res, "assets/fonts")) == 0 || strings.Contains(page(t, res, "index.html"), "googleapis") {
		t.Errorf("the second build should use the cache and host the font")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "cache", "fonts")); err != nil {
		t.Errorf("no cache folder in the home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pierrot")); err == nil {
		t.Error("the project should no longer have .pierrot")
	}
}

func TestSelfHostFallsBackToGoogleOnFailure(t *testing.T) {
	for name, tweak := range map[string]func(*fakeGoogle){
		"network fails": func(g *fakeGoogle) { g.css = ""; delete(g.files, "https://fonts.gstatic.com/s/x/lat.woff2") },
		"font outside gstatic": func(g *fakeGoogle) {
			g.css = strings.ReplaceAll(g.css, "https://fonts.gstatic.com/s/x/lat.woff2", "https://evil.example.com/lat.woff2")
		},
		"file is not woff2":        func(g *fakeGoogle) { g.files["https://fonts.gstatic.com/s/x/lat.woff2"] = []byte("<html>oops") },
		"answer without font-face": func(g *fakeGoogle) { g.css = "body{}" },
	} {
		g := newFakeGoogle()
		tweak(g)
		g.install(t)
		res, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>oi</h1>"), selfHost(true))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", name, diags)
		}
		doc := page(t, res, "index.html")
		if !strings.Contains(doc, "<link rel=stylesheet href=") || !strings.Contains(doc, "fonts.googleapis.com") {
			t.Errorf("%s: should fall back to the Google <link>: %s", name, doc)
		}
		if !strings.Contains(reCSPMeta.FindStringSubmatch(doc)[1], "https://fonts.googleapis.com") {
			t.Errorf("%s: the CSP has to allow Google when it is used", name)
		}
		if len(outputsNamed(res, "assets/fonts")) != 0 {
			t.Errorf("%s: should not write any font", name)
		}
		warned := false
		for _, w := range res.Warnings {
			warned = warned || strings.Contains(w, "could not host")
		}
		if !warned {
			t.Errorf("%s: should warn: %v", name, res.Warnings)
		}
	}
}

func TestSelfHostCanBeDisabled(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	res, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>oi</h1>"), selfHost(false))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if len(g.calls) != 0 || len(outputsNamed(res, "assets/fonts")) != 0 {
		t.Errorf("when off it cannot use the network or write fonts: %v", g.calls)
	}
	if !strings.Contains(page(t, res, "index.html"), "<link rel=stylesheet") {
		t.Errorf("when off it keeps the old behavior (<link>)")
	}
}

func TestSelfHostIsOnByDefault(t *testing.T) {
	var s entities.Settings
	if !s.Prd.GetSelfHostFonts() {
		t.Error("without the key in the settings it should be on")
	}
	if err := json.Unmarshal([]byte(`{"prd":{"selfHostFonts":false}}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.Prd.GetSelfHostFonts() {
		t.Error(`"selfHostFonts": false should turn it off`)
	}
	var on entities.Settings
	json.Unmarshal([]byte(`{"prd":{"selfHostFonts":true}}`), &on)
	if !on.Prd.GetSelfHostFonts() {
		t.Error(`"selfHostFonts": true should turn it on`)
	}
}

func TestSelfHostedFontsAreSharedAcrossPages(t *testing.T) {
	newFakeGoogle().install(t)
	files := fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>a</h1>")
	files["src/pages/about/index.pierrot"] = "<h1>b</h1>"
	res, diags := projectWith(t, files, selfHost(true))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if n := len(outputsNamed(res, "assets/fonts")); n != 1 {
		t.Errorf("two pages, one font: %d files", n)
	}
}

func TestRangeHasAny(t *testing.T) {
	known := map[rune]bool{'ł': true}
	for spec, want := range map[string]bool{
		"U+0100-02BA, U+02BD-02C5": true,
		"U+0301, U+0400-045F":      false,
		"U+0142":                   true,
		"U+01??":                   true,
		"U+04??":                   false,
		"garbage":                  true,
	} {
		if got := rangeHasAny(spec, known); got != want {
			t.Errorf("rangeHasAny(%q) = %v", spec, got)
		}
	}
}

func TestFontHostsAreRestricted(t *testing.T) {
	for _, bad := range []string{"http://fonts.googleapis.com/css", "https://evil.com/x", "https://fonts.googleapis.com.evil.com/x", "ftp://fonts.gstatic.com/x"} {
		if _, err := httpFontFetch(bad, 10); err == nil {
			t.Errorf("httpFontFetch(%q) should refuse", bad)
		}
	}
}

func textRequested(t *testing.T, g *fakeGoogle) (string, bool) {
	t.Helper()
	for _, c := range g.calls {
		if i := strings.Index(c, "&text="); i >= 0 {
			dec, err := url.QueryUnescape(c[i+len("&text="):])
			if err != nil {
				t.Fatal(err)
			}
			return dec, true
		}
	}
	return "", false
}

func TestFontSubsetAsksOnlyForTheSiteText(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	css := `h1{font-family:'Instrument Serif'}.q::before{content:"\201C ★"}`
	home := "<script>\n const aviso = \"Sucesso!\";\n</script><h1>Olá, mundo &copy;</h1><input placeholder=\"Seu nome\"><img src=/a.png alt=\"logo\">"
	res, diags := projectWith(t, fontSite(css, home), subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	text, ok := textRequested(t, g)
	if !ok {
		t.Fatalf("static site: should request only the site's text: %v", g.calls)
	}
	if miss := absent(text, "O", "l", "á", ",", "©", "S", "u", "!", "0", "9", " ", "“", "★"); len(miss) > 0 {
		t.Errorf("missing %q in the requested text: %q", miss, text)
	}
	if bad := present(text, "z", "Z", "q", "Q", "{", "<", "g", "N"); len(bad) > 0 {
		t.Errorf("%q is not on the site and should not be requested: %q", bad, text)
	}
	doc := page(t, res, "index.html")
	files := outputsNamed(res, "assets/fonts")
	if len(files) != 1 || strings.Contains(doc, "unicode-range") || strings.Count(doc, "@font-face") != 1 {
		t.Errorf("only the normal face (nothing is italic), without unicode-range: %d files | %s", len(files), doc)
	}
	if bad := present(doc, "font-style", "font-weight", "format("); len(bad) > 0 {
		t.Errorf("a descriptor that is already the default does not need to be in the CSS: %q | %s", bad, doc)
	}
	for _, d := range files {
		if !strings.HasPrefix(string(d), "wOF2sub") {
			t.Errorf("the hosted font should be the subset one: %q", d)
		}
	}
}

func TestFontSubsetAutoFallsBackWhenTextIsOnlyKnownAtRuntime(t *testing.T) {
	cases := map[string]string{
		"get.Param":    "<script>\n let id = get.Param(\"id\");\n</script><h1>${id}</h1>",
		"fetch":        "<script>\n async function f() { const r = await fetch(\"/api\"); }\n f();\n</script><h1>a</h1>",
		"@bind":        "<script>\n let n = \"\";\n</script><input @bind={n}><h1>${n}</h1>",
		"Date":         "<script>\n const d = new Date().getFullYear();\n</script><h1>${d}</h1>",
		"Dotenv":       "<script>\n const k = get.Dotenv(\"X\");\n</script><h1>${k}</h1>",
		"localStorage": "<script>\n const k = localStorage.getItem(\"a\");\n</script><h1>${k}</h1>",
	}
	for name, home := range cases {
		g := newFakeGoogle()
		g.install(t)
		files := fontSite(`h1{font-family:'Instrument Serif'}`, home)
		_, diags := projectWith(t, files, subsetMode("auto"))
		if len(diags) > 0 && name != "Dotenv" {
			t.Fatalf("%s: %v", name, diags)
		}
		if _, ok := textRequested(t, g); ok {
			t.Errorf("%s: unknown runtime text: should request the whole font", name)
		}
	}
}

func TestFontSubsetModes(t *testing.T) {
	runtime := "<script>\n let id = get.Param(\"id\");\n</script><h1>${id}</h1>"
	static := "<h1>oi</h1>"

	g := newFakeGoogle()
	g.install(t)
	projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, runtime), subsetMode("text"))
	if _, ok := textRequested(t, g); !ok {
		t.Error(`"text" subsets the font even with runtime text (the user accepted it)`)
	}

	g = newFakeGoogle()
	g.install(t)
	projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, static), subsetMode("latin"))
	if _, ok := textRequested(t, g); ok {
		t.Error(`"latin" never subsets`)
	}

	g = newFakeGoogle()
	g.install(t)
	res, _ := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, static), subsetMode("qualquer-coisa"))
	if _, ok := textRequested(t, g); !ok {
		t.Error("an unknown value uses auto (static site: subsets)")
	}
	warned := false
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, "fontSubset")
	}
	if !warned {
		t.Errorf("should warn about the unknown value: %v", res.Warnings)
	}
}

func TestFontSubsetFallsBackWhenThereIsTooMuchText(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	var sb strings.Builder
	for r := rune(0x4e00); r < 0x4e00+700; r++ {
		sb.WriteRune(r)
	}
	_, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, "<h1>"+sb.String()+"</h1>"), subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if _, ok := textRequested(t, g); ok {
		t.Error("too much text: should request the whole font")
	}
}

func TestFontSubsetKeepsAuthorsTextParameter(t *testing.T) {
	if got := withText("https://fonts.googleapis.com/css2?family=A&text=abc", "xyz"); !strings.HasSuffix(got, "&text=abc") {
		t.Errorf("the author's text= cannot be replaced: %s", got)
	}
	if got := withText("https://fonts.googleapis.com/css2?family=A", " 09aé"); got != "https://fonts.googleapis.com/css2?family=A&text=%2009a%C3%A9" {
		t.Errorf("encoding: %s", got)
	}
}

func TestScanSiteText(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/pages/home/index.pierrot": `<script>
    import { Card } from "../../components/card.pierrot";
    const t = "Título";
</script>
<p class="secretclass" title="dica">Café &copy; &amp; ${1 + 1}</p>
<Card heading="Olá" />`,
		"src/components/card.pierrot": "<script>\n let heading: string;\n</script><h2>${heading}</h2>",
	}
	for name, c := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	p, d := Load(root, &entities.Settings{})
	if len(d) > 0 {
		t.Fatal(d)
	}
	st := scanSiteText(p)
	if st.runtimeText {
		t.Error("site without runtime text")
	}
	for _, want := range []string{"C", "a", "f", "é", "©", "&", "T", "í", "t", "u", "l", "O", "á", "0", "9", " "} {
		if !strings.Contains(st.chars, want) {
			t.Errorf("missing %q in %q", want, st.chars)
		}
	}
	for _, bad := range []string{"k", "x", "q", "z"} {
		if strings.Contains(st.chars, bad) {
			t.Errorf("%q is not visible text: %q", bad, st.chars)
		}
	}
	if st.chars != string(sortedRunes(st.chars)) {
		t.Errorf("the characters have to come out sorted and without repeats: %q", st.chars)
	}
}

func sortedRunes(s string) []rune {
	r := []rune(s)
	sort.Slice(r, func(i, j int) bool { return r[i] < r[j] })
	return r
}

func TestSubjectOf(t *testing.T) {
	cases := []struct {
		sel     string
		tag     string
		classes string
		id      string
		ok      bool
	}{
		{"h1", "h1", "", "", true},
		{".title", "", "title", "", true},
		{"h1.big.red", "h1", "big red", "", true},
		{"#hero", "", "", "hero", true},
		{".card > h2", "h2", "", "", true},
		{"nav ul li a:hover", "a", "", "", true},
		{".a::before", "", "a", "", true},
		{"p:not(.x)", "p", "", "", true},
		{"input[type=text]", "input", "", "", true},
		{"*", "", "", "", false},
		{"body", "", "", "", false},
		{"html", "", "", "", false},
		{":root", "", "", "", false},
		{":hover", "", "", "", false},
		{"[data-x]", "", "", "", false},
		{".a *", "", "", "", false},
	}
	for _, c := range cases {
		s, ok := subjectOf(c.sel)
		if ok != c.ok {
			t.Errorf("%q: ok = %v", c.sel, ok)
			continue
		}
		if ok && (s.tag != c.tag || strings.Join(s.classes, " ") != c.classes || s.id != c.id) {
			t.Errorf("%q: %+v", c.sel, s)
		}
	}
}

func TestFontTextOnlyFromElementsThatUseTheFont(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	home := `<h1>404 não</h1><p>quartzo vivo jaz</p><div class=other>xyzw</div>`
	_, diags := projectWith(t, fontSite(`h1{font-family:'Instrument Serif',serif}.x{margin:0}`, home), subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	text, ok := textRequested(t, g)
	if !ok {
		t.Fatal("should subset the font")
	}
	for _, want := range []string{"4", "0", "n", "ã", "o", " "} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q (text of the h1): %q", want, text)
		}
	}
	for _, bad := range []string{"q", "z", "j", "x", "w", "y", "v"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q belongs to an element that does not use the font: %q", bad, text)
		}
	}
}

func TestFontTextFallsBackToSiteTextWhenUsageIsNotProvable(t *testing.T) {
	home := `<h1 class=t>título</h1><p>quartzo vivo jaz</p>`
	cases := map[string]struct{ css, home string }{
		"body":               {`body{font-family:'Instrument Serif'}`, home},
		"*":                  {`*{font-family:'Instrument Serif'}`, home},
		":root":              {`:root{font-family:'Instrument Serif'}`, home},
		"font shorthand":     {`h1{font:12px 'Instrument Serif'}`, home},
		"variable":           {`:root{--f:'Instrument Serif'}h1{font-family:var(--f)}`, home},
		"JS changes classes": {`.t{font-family:'Instrument Serif'}`, "<script>\n document.body.classList.add(\"x\");\n</script>" + home},
		"style attribute":    {`h1{font-family:'Instrument Serif'}`, `<h1>título</h1><p style="font-family:'Instrument Serif'">quartzo vivo jaz</p>`},
		"nested CSS":         {`h1{font-family:'Instrument Serif'}.a{.b{font-family:'Instrument Serif'}}`, home},
	}
	for name, c := range cases {
		g := newFakeGoogle()
		g.install(t)
		_, diags := projectWith(t, fontSite(c.css, c.home), subsetMode("auto"))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", name, diags)
		}
		text, ok := textRequested(t, g)
		if !ok {
			t.Errorf("%s: should subset (with the site's text)", name)
			continue
		}
		for _, want := range []string{"q", "z", "j"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: it cannot prove who uses the font; should request the site's text (missing %q): %q", name, want, text)
				break
			}
		}
	}
}

func TestFontTextMatchesClassesIdsAndDynamicClasses(t *testing.T) {
	css := `.title{font-family:'Instrument Serif'}#hero{font-family:'Instrument Serif'}`
	home := `<script>
 let k = "title";
 function f(){ k = "x"; }
</script><p class=title>abc</p><p id=hero>def</p><p>ghi</p><p class="${k}">jkl</p><button @click={f}>m</button>`
	g := newFakeGoogle()
	g.install(t)
	_, diags := projectWith(t, fontSite(css, home), subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	text, _ := textRequested(t, g)
	for _, want := range []string{"a", "d", "j"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q: %q", want, text)
		}
	}
	if strings.Contains(text, "g") || strings.Contains(text, "m") {
		t.Errorf("the <p> without a class and the button do not use the font: %q", text)
	}
}

func TestFontTextPerFamilyUsesSeparateRequests(t *testing.T) {
	t.Setenv("PIERROT_HOME", t.TempDir())
	g := newFakeGoogle()
	two := "https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&family=Other+Font&display=swap"
	g.css = ""
	old := fontFetch
	var css []string
	fontFetch = func(u string, _ int64) ([]byte, error) {
		if strings.HasPrefix(u, "https://fonts.googleapis.com/") {
			css = append(css, u)
			return []byte(gSubsetCSS), nil
		}
		if d, ok := g.files[u]; ok {
			return d, nil
		}
		return nil, errors.HTTPStatus(u, http.StatusNotFound)
	}
	t.Cleanup(func() { fontFetch = old })
	files := fontSite("", `<h1>aaa</h1><h2>bbb</h2>`)
	files["src/styles.css"] = "@import url('" + two + "');h1{font-family:'Instrument Serif'}h2{font-family:'Other Font'}"
	_, diags := projectWith(t, files, subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if len(css) != 2 {
		t.Fatalf("one request per family: %v", css)
	}
	for _, u := range css {
		checkFamilyRequest(t, u)
	}
}

func checkFamilyRequest(t *testing.T, u string) {
	t.Helper()
	dec, _ := url.QueryUnescape(u)
	_, text, _ := strings.Cut(dec, "text=")
	switch {
	case strings.Contains(dec, "Instrument+Serif"):
		if !strings.Contains(text, "a") || strings.Contains(text, "b") {
			t.Errorf("Instrument Serif is only used by the h1 (aaa): %s", dec)
		}
	case strings.Contains(dec, "Other+Font"):
		if !strings.Contains(text, "b") || strings.Contains(text, "a") {
			t.Errorf("Other Font is only used by the h2 (bbb): %s", dec)
		}
	}
	if strings.Contains(dec, "family=Instrument+Serif:ital@0;1&family") || strings.Count(dec, "family=") != 1 {
		t.Errorf("each request has a single family: %s", dec)
	}
}

func TestFontTextIsScopedToPagesThatImportTheCSS(t *testing.T) {
	g := newFakeGoogle()
	g.install(t)
	files := map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/pages/home/index.pierrot": `<h1>zzzz qqqq</h1>`,
		"src/pages/about/index.pierrot": `<script>
    import "./styles.css";
</script><h1>bbbb 404</h1>`,
		"src/pages/about/styles.css": "@import url('" + gCSSURL + "');h1{font-family:'Instrument Serif'}",
	}
	_, diags := projectWith(t, files, subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	text, ok := textRequested(t, g)
	if !ok {
		t.Fatalf("should subset: %v", g.calls)
	}
	if !strings.Contains(text, "b") || !strings.Contains(text, "4") {
		t.Errorf("missing the h1 text of the page that imports the CSS: %q", text)
	}
	if strings.Contains(text, "z") || strings.Contains(text, "q") {
		t.Errorf("the home h1 does not use the font (another CSS): %q", text)
	}
}

func TestTextStringsIgnoresCallsThatDoNotShowText(t *testing.T) {
	code := `
		document.documentElement.setAttribute("xqz-flag", "jwk");
		document.body.classList.add("vyx");
		const el = document.querySelector(".kkk");
		client.Redirect("/hhh");
		fetch("/api/ppp");
		localStorage.getItem("tema");
		import("./mod.js");
		const msg = "Olá, mundo";
		el.setAttribute("placeholder", "Digite aqui");
		el.textContent = "Salvo!";
	`
	got := textStrings(code)
	for _, want := range []string{"Olá, mundo", "Digite aqui", "Salvo!"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing the visible text %q: %q", want, got)
		}
	}
	for _, bad := range []string{"xqz", "jwk", "vyx", "kkk", "hhh", "ppp", "tema", "mod.js"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q is not on-screen text: %q", bad, got)
		}
	}
}

func TestItalicFaceIsHostedOnlyWhenSomethingCanBeItalic(t *testing.T) {
	cases := []struct {
		name, css, home string
		wantFaces       int
	}{
		{"nothing italic", `h1{font-family:'Instrument Serif'}h2{font-style:italic}`, `<h1>a</h1><h2>b</h2>`, 1},
		{"the element itself", `h1{font-family:'Instrument Serif';font-style:italic}`, `<h1>a</h1>`, 2},
		{"rule from another selector on the same element", `h1{font-family:'Instrument Serif'}.big{font-style:italic}`, `<h1 class=big>a</h1>`, 2},
		{"child in <em>", `h1{font-family:'Instrument Serif'}`, `<h1>a <em>b</em></h1>`, 2},
		{"italic parent", `h1{font-family:'Instrument Serif'}blockquote{font-style:oblique}`, `<blockquote><h1>a</h1></blockquote>`, 2},
		{"parent in <i>", `h1{font-family:'Instrument Serif'}`, `<i><h1>a</h1></i>`, 2},
		{"style inline", `h1{font-family:'Instrument Serif'}`, `<h1 style="font-style:italic">a</h1>`, 2},
		{"font: with italic", `h1{font-family:'Instrument Serif'}p{font:italic 12px serif}`, `<h1>a</h1><p>b</p>`, 1},
		{"selector *", `h1{font-family:'Instrument Serif'}*{font-style:italic}`, `<h1>a</h1>`, 2},
		{"JS mentions italic", `h1{font-family:'Instrument Serif'}`, "<script>\n const s = 'italic';\n</script><h1>a</h1>", 2},
	}
	for _, c := range cases {
		g := newFakeGoogle()
		g.install(t)
		res, diags := projectWith(t, fontSite(c.css, c.home), subsetMode("auto"))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", c.name, diags)
		}
		if got := len(outputsNamed(res, "assets/fonts")); got != c.wantFaces {
			t.Errorf("%s: %d hosted faces, want %d", c.name, got, c.wantFaces)
		}
	}
}
