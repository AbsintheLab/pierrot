package services

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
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
		return nil, errors.New("404")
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

	return func(s *entities.Settings) { s.Prd.SetSelfHostFonts(on); s.Prd.SetFontSubset("latin") }
}

func subsetMode(mode string) func(*entities.Settings) {
	return func(s *entities.Settings) { s.Prd.SetSelfHostFonts(true); s.Prd.SetFontSubset(mode) }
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
			t.Errorf("não devia haver %q: %s", bad, doc)
		}
	}
	if n := strings.Count(doc, "@font-face"); n != 1 {
		t.Errorf("só o latin devia ser hospedado, vieram %d @font-face: %s", n, doc)
	}
	files := outputsNamed(res, "assets/fonts")
	if len(files) != 1 {
		t.Fatalf("esperava 1 arquivo de fonte, veio %d", len(files))
	}
	for name, data := range files {
		if string(data) != "wOF2latin" || !strings.Contains(doc, "/assets/fonts/"+name) {
			t.Errorf("fonte errada ou não referenciada: %s %q", name, data)
		}
	}
	p := reCSPMeta.FindStringSubmatch(doc)[1]
	if !strings.Contains(p, "font-src 'self'") || strings.Contains(p, "https://") || strings.Contains(p, "img-src 'self'") {
		t.Errorf("CSP devia liberar só 'self' para a fonte: %s", p)
	}
	for _, c := range g.calls {
		if strings.Contains(c, "cyr.woff2") || strings.Contains(c, "ext.woff2") {
			t.Errorf("baixou subconjunto sem uso: %s", c)
		}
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
		t.Errorf("latin + latin-ext (por causa do Ł): %d faces: %s", n, doc)
	}
	if !strings.Contains(doc, "unicode-range") {
		t.Errorf("com dois subconjuntos o unicode-range precisa ficar: %s", doc)
	}
	if len(outputsNamed(res, "assets/fonts")) != 2 {
		t.Errorf("esperava 2 arquivos")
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
		t.Fatal("o primeiro build devia buscar na rede")
	}

	fontFetch = func(string, int64) ([]byte, error) { return nil, errors.New("offline") }
	res := run()
	if len(outputsNamed(res, "assets/fonts")) == 0 || strings.Contains(page(t, res, "index.html"), "googleapis") {
		t.Errorf("o segundo build devia usar o cache e hospedar a fonte")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "cache", "fonts")); err != nil {
		t.Errorf("sem pasta de cache no home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pierrot")); err == nil {
		t.Error("o projeto não deve mais ter .pierrot")
	}
}

func TestSelfHostFallsBackToGoogleOnFailure(t *testing.T) {
	for name, tweak := range map[string]func(*fakeGoogle){
		"rede falha": func(g *fakeGoogle) { g.css = ""; delete(g.files, "https://fonts.gstatic.com/s/x/lat.woff2") },
		"fonte fora do gstatic": func(g *fakeGoogle) {
			g.css = strings.ReplaceAll(g.css, "https://fonts.gstatic.com/s/x/lat.woff2", "https://evil.example.com/lat.woff2")
		},
		"arquivo não é woff2":    func(g *fakeGoogle) { g.files["https://fonts.gstatic.com/s/x/lat.woff2"] = []byte("<html>oops") },
		"resposta sem font-face": func(g *fakeGoogle) { g.css = "body{}" },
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
			t.Errorf("%s: devia cair para o <link> do Google: %s", name, doc)
		}
		if !strings.Contains(reCSPMeta.FindStringSubmatch(doc)[1], "https://fonts.googleapis.com") {
			t.Errorf("%s: a CSP precisa liberar o Google quando ele é usado", name)
		}
		if len(outputsNamed(res, "assets/fonts")) != 0 {
			t.Errorf("%s: não devia gravar fonte nenhuma", name)
		}
		warned := false
		for _, w := range res.Warnings {
			warned = warned || strings.Contains(w, "não consegui hospedar")
		}
		if !warned {
			t.Errorf("%s: devia avisar: %v", name, res.Warnings)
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
		t.Errorf("desligado não pode usar a rede nem gravar fontes: %v", g.calls)
	}
	if !strings.Contains(page(t, res, "index.html"), "<link rel=stylesheet") {
		t.Errorf("desligado mantém o comportamento anterior (<link>)")
	}
}

func TestSelfHostIsOnByDefault(t *testing.T) {
	var s entities.Settings
	if !s.Prd.GetSelfHostFonts() {
		t.Error("sem a chave no settings deve estar ligado")
	}
	if err := json.Unmarshal([]byte(`{"prd":{"selfHostFonts":false}}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.Prd.GetSelfHostFonts() {
		t.Error(`"selfHostFonts": false devia desligar`)
	}
	var on entities.Settings
	json.Unmarshal([]byte(`{"prd":{"selfHostFonts":true}}`), &on)
	if !on.Prd.GetSelfHostFonts() {
		t.Error(`"selfHostFonts": true devia ligar`)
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
		t.Errorf("duas páginas, uma fonte: %d arquivos", n)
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
		"lixo":                     true,
	} {
		if got := rangeHasAny(spec, known); got != want {
			t.Errorf("rangeHasAny(%q) = %v", spec, got)
		}
	}
}

func TestFontHostsAreRestricted(t *testing.T) {
	for _, bad := range []string{"http://fonts.googleapis.com/css", "https://evil.com/x", "https://fonts.googleapis.com.evil.com/x", "ftp://fonts.gstatic.com/x"} {
		if _, err := httpFontFetch(bad, 10); err == nil {
			t.Errorf("httpFontFetch(%q) devia recusar", bad)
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
		t.Fatalf("site estático: devia pedir só o texto do site: %v", g.calls)
	}
	for _, want := range []string{"O", "l", "á", ",", "©", "S", "u", "!", "0", "9", " ", "“", "★"} {
		if !strings.Contains(text, want) {
			t.Errorf("faltou %q no texto pedido: %q", want, text)
		}
	}
	for _, bad := range []string{"z", "Z", "q", "Q", "{", "<", "g", "N"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q não aparece no site e não devia ser pedido: %q", bad, text)
		}
	}
	doc := page(t, res, "index.html")
	files := outputsNamed(res, "assets/fonts")
	if len(files) != 1 || strings.Contains(doc, "unicode-range") || strings.Count(doc, "@font-face") != 1 {
		t.Errorf("só a face normal (nada fica itálico), sem unicode-range: %d arquivos | %s", len(files), doc)
	}
	for _, bad := range []string{"font-style", "font-weight", "format("} {
		if strings.Contains(doc, bad) {
			t.Errorf("descritor que já é o padrão não precisa sair no CSS: %q | %s", bad, doc)
		}
	}
	for _, d := range files {
		if !strings.HasPrefix(string(d), "wOF2sub") {
			t.Errorf("a fonte hospedada devia ser a reduzida: %q", d)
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
			t.Errorf("%s: texto de execução desconhecido: devia pedir a fonte inteira", name)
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
		t.Error(`"text" reduz a fonte mesmo com texto de execução (o usuário aceitou)`)
	}

	g = newFakeGoogle()
	g.install(t)
	projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, static), subsetMode("latin"))
	if _, ok := textRequested(t, g); ok {
		t.Error(`"latin" nunca reduz`)
	}

	g = newFakeGoogle()
	g.install(t)
	res, _ := projectWith(t, fontSite(`h1{font-family:'Instrument Serif'}`, static), subsetMode("qualquer-coisa"))
	if _, ok := textRequested(t, g); !ok {
		t.Error("valor desconhecido usa auto (site estático: reduz)")
	}
	warned := false
	for _, w := range res.Warnings {
		warned = warned || strings.Contains(w, "fontSubset")
	}
	if !warned {
		t.Errorf("devia avisar do valor desconhecido: %v", res.Warnings)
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
		t.Error("texto demais: devia pedir a fonte inteira")
	}
}

func TestFontSubsetKeepsAuthorsTextParameter(t *testing.T) {
	if got := withText("https://fonts.googleapis.com/css2?family=A&text=abc", "xyz"); !strings.HasSuffix(got, "&text=abc") {
		t.Errorf("text= do autor não pode ser trocado: %s", got)
	}
	if got := withText("https://fonts.googleapis.com/css2?family=A", " 09aé"); got != "https://fonts.googleapis.com/css2?family=A&text=%2009a%C3%A9" {
		t.Errorf("codificação: %s", got)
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
		t.Error("site sem texto de execução")
	}
	for _, want := range []string{"C", "a", "f", "é", "©", "&", "T", "í", "t", "u", "l", "O", "á", "0", "9", " "} {
		if !strings.Contains(st.chars, want) {
			t.Errorf("faltou %q em %q", want, st.chars)
		}
	}
	for _, bad := range []string{"k", "x", "q", "z"} {
		if strings.Contains(st.chars, bad) {
			t.Errorf("%q não é texto visível: %q", bad, st.chars)
		}
	}
	if st.chars != string(sortedRunes(st.chars)) {
		t.Errorf("os caracteres precisam sair ordenados e sem repetição: %q", st.chars)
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
		t.Fatal("devia reduzir a fonte")
	}
	for _, want := range []string{"4", "0", "n", "ã", "o", " "} {
		if !strings.Contains(text, want) {
			t.Errorf("faltou %q (texto do h1): %q", want, text)
		}
	}
	for _, bad := range []string{"q", "z", "j", "x", "w", "y", "v"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q é de elemento que não usa a fonte: %q", bad, text)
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
		"variável":           {`:root{--f:'Instrument Serif'}h1{font-family:var(--f)}`, home},
		"JS mexe em classes": {`.t{font-family:'Instrument Serif'}`, "<script>\n document.body.classList.add(\"x\");\n</script>" + home},
		"atributo style":     {`h1{font-family:'Instrument Serif'}`, `<h1>título</h1><p style="font-family:'Instrument Serif'">quartzo vivo jaz</p>`},
		"CSS aninhado":       {`h1{font-family:'Instrument Serif'}.a{.b{font-family:'Instrument Serif'}}`, home},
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
			t.Errorf("%s: devia reduzir (com o texto do site)", name)
			continue
		}
		for _, want := range []string{"q", "z", "j"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: não dá para provar quem usa a fonte; devia pedir o texto do site (faltou %q): %q", name, want, text)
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
			t.Errorf("faltou %q: %q", want, text)
		}
	}
	if strings.Contains(text, "g") || strings.Contains(text, "m") {
		t.Errorf("o <p> sem classe e o botão não usam a fonte: %q", text)
	}
}

func TestFontTextPerFamilyUsesSeparateRequests(t *testing.T) {
	t.Setenv("PIERROT_HOME", t.TempDir())
	g := newFakeGoogle()
	two := "https://fonts.googleapis.com/css2?family=Instrument+Serif:ital@0;1&family=Other+Font&display=swap"
	g.css = ""
	old := fontFetch
	var urls []string
	fontFetch = func(u string, _ int64) ([]byte, error) {
		urls = append(urls, u)
		if strings.HasPrefix(u, "https://fonts.googleapis.com/") {
			return []byte(gSubsetCSS), nil
		}
		if d, ok := g.files[u]; ok {
			return d, nil
		}
		return nil, errors.New("404")
	}
	t.Cleanup(func() { fontFetch = old })
	files := fontSite("", `<h1>aaa</h1><h2>bbb</h2>`)
	files["src/styles.css"] = "@import url('" + two + "');h1{font-family:'Instrument Serif'}h2{font-family:'Other Font'}"
	_, diags := projectWith(t, files, subsetMode("auto"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var css []string
	for _, u := range urls {
		if strings.HasPrefix(u, "https://fonts.googleapis.com/") {
			css = append(css, u)
		}
	}
	if len(css) != 2 {
		t.Fatalf("uma requisição por família: %v", css)
	}
	for _, u := range css {
		dec, _ := url.QueryUnescape(u)
		switch {
		case strings.Contains(dec, "Instrument+Serif"):
			if !strings.Contains(dec, "text=") || strings.Contains(dec, "b") && strings.Contains(strings.SplitN(dec, "text=", 2)[1], "b") || !strings.Contains(strings.SplitN(dec, "text=", 2)[1], "a") {
				t.Errorf("a Instrument Serif só usa o h1 (aaa): %s", dec)
			}
		case strings.Contains(dec, "Other+Font"):
			if tx := strings.SplitN(dec, "text=", 2)[1]; !strings.Contains(tx, "b") || strings.Contains(tx, "a") {
				t.Errorf("a Other Font só usa o h2 (bbb): %s", dec)
			}
		}
		if strings.Contains(dec, "family=Instrument+Serif:ital@0;1&family") || strings.Count(dec, "family=") != 1 {
			t.Errorf("cada requisição tem uma família só: %s", dec)
		}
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
		t.Fatalf("devia reduzir: %v", g.calls)
	}
	if !strings.Contains(text, "b") || !strings.Contains(text, "4") {
		t.Errorf("faltou o texto do h1 da página que importa o CSS: %q", text)
	}
	if strings.Contains(text, "z") || strings.Contains(text, "q") {
		t.Errorf("o h1 da home não usa a fonte (outro CSS): %q", text)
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
			t.Errorf("faltou o texto visível %q: %q", want, got)
		}
	}
	for _, bad := range []string{"xqz", "jwk", "vyx", "kkk", "hhh", "ppp", "tema", "mod.js"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q não é texto de tela: %q", bad, got)
		}
	}
}

func TestItalicFaceIsHostedOnlyWhenSomethingCanBeItalic(t *testing.T) {
	cases := []struct {
		name, css, home string
		wantFaces       int
	}{
		{"nada itálico", `h1{font-family:'Instrument Serif'}h2{font-style:italic}`, `<h1>a</h1><h2>b</h2>`, 1},
		{"o próprio elemento", `h1{font-family:'Instrument Serif';font-style:italic}`, `<h1>a</h1>`, 2},
		{"regra de outro seletor no mesmo elemento", `h1{font-family:'Instrument Serif'}.big{font-style:italic}`, `<h1 class=big>a</h1>`, 2},
		{"filho em <em>", `h1{font-family:'Instrument Serif'}`, `<h1>a <em>b</em></h1>`, 2},
		{"pai itálico", `h1{font-family:'Instrument Serif'}blockquote{font-style:oblique}`, `<blockquote><h1>a</h1></blockquote>`, 2},
		{"pai em <i>", `h1{font-family:'Instrument Serif'}`, `<i><h1>a</h1></i>`, 2},
		{"style inline", `h1{font-family:'Instrument Serif'}`, `<h1 style="font-style:italic">a</h1>`, 2},
		{"font: com itálico", `h1{font-family:'Instrument Serif'}p{font:italic 12px serif}`, `<h1>a</h1><p>b</p>`, 1},
		{"seletor *", `h1{font-family:'Instrument Serif'}*{font-style:italic}`, `<h1>a</h1>`, 2},
		{"JS menciona italic", `h1{font-family:'Instrument Serif'}`, "<script>\n const s = 'italic';\n</script><h1>a</h1>", 2},
	}
	for _, c := range cases {
		g := newFakeGoogle()
		g.install(t)
		res, diags := projectWith(t, fontSite(c.css, c.home), subsetMode("auto"))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", c.name, diags)
		}
		if got := len(outputsNamed(res, "assets/fonts")); got != c.wantFaces {
			t.Errorf("%s: %d faces hospedadas, quer %d", c.name, got, c.wantFaces)
		}
	}
}
