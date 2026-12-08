package compiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func mangleOn(s *entities.Settings) { s.Prd.MangleNames = ptr(true) }

func siteWith(css, home string, extra map[string]string) map[string]string {
	files := map[string]string{
		"src/main.pierrot": `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
    set.Default(Home);
</script><Page />`,
		"src/styles.css":               css,
		"src/pages/home/index.pierrot": home,
	}
	for k, v := range extra {
		files[k] = v
	}
	return files
}

func mangle(t *testing.T, css, home string, on bool) (string, *entities.BuildResult) {
	t.Helper()
	tweak := func(s *entities.Settings) { s.Prd.MangleNames = ptr(on) }
	res, diags := projectWith(t, siteWith(css, home, nil), tweak)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	return page(t, res, "index.html"), res
}

var (
	reHTMLClass = regexp.MustCompile(`class=(?:"([^"]*)"|([^\s>"]+))`)
	reCSSClass  = regexp.MustCompile(`\.([A-Za-z_][\w-]*)`)
	reStyleBody = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
)

func htmlClasses(doc string) map[string]bool {
	out := map[string]bool{}
	for _, m := range reHTMLClass.FindAllStringSubmatch(doc, -1) {
		for _, c := range strings.Fields(m[1] + m[2]) {
			out[c] = true
		}
	}
	return out
}

func cssClasses(doc string) []string {
	m := reStyleBody.FindStringSubmatch(doc)
	if m == nil {
		return nil
	}
	var out []string
	for _, c := range reCSSClass.FindAllStringSubmatch(m[1], -1) {
		out = append(out, c[1])
	}
	return out
}

func assertConsistent(t *testing.T, doc string) {
	t.Helper()
	have := htmlClasses(doc)
	for _, c := range cssClasses(doc) {
		if !have[c] {
			t.Errorf("the CSS uses .%s but no element has that class: %s", c, doc)
		}
	}
}

func TestNameGenerator(t *testing.T) {
	if nameAt(0) != "a" || nameAt(25) != "z" || nameAt(26) != "A" || nameAt(51) != "Z" || nameAt(52) != "aa" || nameAt(53) != "ab" {
		t.Errorf("sequence: %s %s %s %s %s %s", nameAt(0), nameAt(25), nameAt(26), nameAt(51), nameAt(52), nameAt(53))
	}
	seen := map[string]bool{}
	for i := 0; i < 6000; i++ {
		n := nameAt(i)
		if seen[n] || !reSimpleName.MatchString(n) {
			t.Fatalf("repeated or invalid name at position %d: %q", i, n)
		}
		seen[n] = true
	}
}

func TestAssignNames(t *testing.T) {
	m := assignNames(map[string]int{"button": 9, "card": 5, "a": 20, "x": 1}, map[string]bool{"card": true})
	if m["button"] == "" || m["button"] == "a" {
		t.Errorf("button should get a short name other than a (already taken): %v", m)
	}
	if _, ok := m["card"]; ok {
		t.Errorf("a blocklisted name cannot be renamed: %v", m)
	}
	if _, ok := m["a"]; ok {
		t.Errorf("a 1-letter name has nothing to gain: %v", m)
	}
	for orig, short := range m {
		if len(short) >= len(orig) {
			t.Errorf("%s -> %s does not shorten", orig, short)
		}
		if short == "a" || short == "x" || short == "card" {
			t.Errorf("%s -> %s collides with an existing name", orig, short)
		}
	}
}

func TestPreludeNames(t *testing.T) {
	sel := `.a#b:not(.c)[data-x=".d"] > .açao:hover`
	toks, ok := preludeNames(sel)
	if !ok {
		t.Fatal("a simple selector should be understood")
	}
	var got []string
	for _, tk := range toks {
		got = append(got, string(tk.kind)+sel[tk.start:tk.end])
	}
	if strings.Join(got, " ") != ".a #b .c .açao" {
		t.Errorf("tokens = %v", got)
	}
	if _, ok := preludeNames(`.sm\:flex`); ok {
		t.Error("escape (\\) is not handled: should refuse")
	}
}

func TestClassesAreRenamedConsistently(t *testing.T) {
	css := `.error-message{color:red}.error-message:hover{color:green}.count{color:blue}.unused-thing{x:y}`
	home := `<p class="error-message">a</p><p class="error-message count">b</p><span class=count>c</span>`
	on, _ := mangle(t, css, home, true)
	off, _ := mangle(t, css, home, false)

	if strings.Contains(on, "error-message") || strings.Contains(on, "count") {
		t.Errorf("the long names should be gone: %s", on)
	}
	assertConsistent(t, on)
	if len(on) >= len(off) {
		t.Errorf("renaming should shrink the HTML: %d >= %d", len(on), len(off))
	}

	if !strings.Contains(on, ".a{color:red}") || !strings.Contains(on, ".a:hover{color:green}") {
		t.Errorf("the most used should become .a: %s", on)
	}
	if !strings.Contains(on, `<p class=a>a<p`) {
		t.Errorf("HTML without the short class: %s", on)
	}
}

func TestRenameKeepsNamesWhenNotProvable(t *testing.T) {
	cases := []struct {
		name, css, home string
		extra           map[string]string
	}{
		{"JS builds classes", `.item-on{color:red}`, "<script>\n function f(){ document.body.classList.toggle(\"x\"); }\n f();\n</script><p class=item-on>a</p>", nil},
		{"class from an expression", `.item-on{color:red}`, "<script>\n let k = \"on\";\n function f(){ k = \"off\"; }\n</script><p class=\"item-on item-${k}\">a</p><button @click={f}>x</button>", nil},
		{"selector [class*=]", `[class*=item]{color:red}.item-on{color:blue}`, "<p class=item-on>a</p>", nil},
		{"nested CSS", `.item-on{.item-inner{color:red}}`, "<p class=item-on><i class=item-inner>x</i></p>", nil},
		{"escape in the selector", `.item-on\:x{color:red}.item-on{color:blue}`, "<p class=item-on>a</p>", nil},
		{"@import from another site", `@import url('https://cdn.example.com/lib.css');.item-on{color:red}`, "<p class=item-on>a</p>", nil},
		{"link to an external stylesheet", `.item-on{color:red}`, `<link rel=stylesheet href="https://cdn.example.com/a.css"><p class=item-on>a</p>`, nil},
		{"querySelector in the JS", `.item-on{color:red}`, "<script>\n function f(){ document.querySelector(\".item-on\"); }\n f();\n</script><p class=item-on>a</p>", nil},
	}
	for _, c := range cases {
		doc, _ := mangle(t, c.css, c.home, true)
		if !strings.Contains(doc, "item-on") {
			t.Errorf("%s: the name should stay as it is: %s", c.name, doc)
		}
	}
}

func TestRenameIsOffWithoutMinifyOrWhenDisabled(t *testing.T) {
	css, home := `.error-message{color:red}`, `<p class=error-message>a</p>`
	off, _ := mangle(t, css, home, false)
	if !strings.Contains(off, "error-message") {
		t.Errorf("mangleNames=false should keep the names: %s", off)
	}
	res, diags := projectWith(t, siteWith(css, home, nil), func(s *entities.Settings) { s.Prd.MangleNames = ptr(true); s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(page(t, res, "index.html"), "error-message") {
		t.Errorf("without minify the names stay readable")
	}
}

func TestIDsAndTheirReferencesAreRenamedTogether(t *testing.T) {
	css := `#main-title{margin:1px}#email-field{margin:2px}`
	home := `<h1 id=main-title>T</h1><label for=email-field>E</label><input id=email-field aria-labelledby="main-title email-field">`
	doc, _ := mangle(t, css, home, true)
	if strings.Contains(doc, "main-title") || strings.Contains(doc, "email-field") {
		t.Errorf("the ids should have been renamed: %s", doc)
	}

	m := regexp.MustCompile(`<h1 id=(\w+)>T</h1><label for=(\w+)>E</label><input id=(\w+) aria-labelledby="(\w+) (\w+)">`).FindStringSubmatch(doc)
	if m == nil {
		t.Fatalf("unexpected structure: %s", doc)
	}
	if m[2] != m[3] || m[4] != m[1] || m[5] != m[3] || m[1] == m[2] {
		t.Errorf("inconsistent references: %v", m[1:])
	}
	if !strings.Contains(doc, "#"+m[1]+"{margin:1px}") || !strings.Contains(doc, "#"+m[3]+"{margin:2px}") {
		t.Errorf("the CSS did not follow the ids: %s", doc)
	}
}

func TestIDsUsedAsFragmentsOrByJSAreKept(t *testing.T) {

	doc, _ := mangle(t, `#section-one{color:red}`, `<a href="#section-one">ir</a><h2 id=section-one>x</h2>`, true)
	if !strings.Contains(doc, "section-one") {
		t.Errorf("an id used in href=#... is a public URL and cannot change: %s", doc)
	}

	doc, _ = mangle(t, `.sh{fill:url(#grad-main)}`, `<svg><linearGradient id=grad-main></linearGradient><rect class=sh fill="url(#grad-main)"></rect></svg>`, true)
	if !strings.Contains(doc, "grad-main") {
		t.Errorf("an id referenced by url(#...) should stay: %s", doc)
	}

	doc, _ = mangle(t, `#long-id-name{color:red}`, "<script>\n function f(){ return document.getElementById(\"long-id-name\"); }\n f();\n</script><p id=long-id-name>a</p>", true)
	if !strings.Contains(doc, "long-id-name") {
		t.Errorf("getElementById in the JS turns off id renaming: %s", doc)
	}
}

func TestFragmentLinkFromAnotherPageKeepsID(t *testing.T) {
	files := siteWith(`#team-section{color:red}`, `<h2 id=team-section>time</h2>`, map[string]string{
		"src/pages/about/index.pierrot": `<a href="/#team-section">ver o time</a>`,
	})
	res, diags := projectWith(t, files, mangleOn)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if doc := page(t, res, "index.html"); !strings.Contains(doc, "team-section") {
		t.Errorf("a link from another page points to #team-section, so the id cannot change: %s", doc)
	}
}

func TestRenameReachesBlocksAndBodyClasses(t *testing.T) {
	css := `.long-item{color:red}.dark-theme{margin:3px}`
	home := "<script>\n document.body.classList.add(\"dark-theme\");\n let l = [1,2];\n function f(){ l.push(3); }\n</script>\n<ul>\n@for x in l\n<li class=long-item>${x}</li>\n@end\n</ul><button @click={f}>+</button>"
	res, diags := projectWith(t, siteWith(css, home, nil), mangleOn)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if strings.Contains(doc, "long-item") || strings.Contains(js, "long-item") || strings.Contains(doc, "dark-theme") {
		t.Errorf("a long name was left over (HTML or block JS): %s | %s", doc, js)
	}

	body := regexp.MustCompile(`<body class=(\w+)>`).FindStringSubmatch(doc)
	if body == nil || !strings.Contains(doc, "."+body[1]+"{margin:3px}") {
		t.Errorf("the body class has to match the CSS: %s", doc)
	}
	if !regexp.MustCompile(`class:"\w{1,2}"`).MatchString(js) {
		t.Errorf("the JS generated for the @for should use the short class: %s", js)
	}
}

func TestRenameNeverMergesTwoClasses(t *testing.T) {

	css := `.a{color:red}.some-long-class{color:blue}`
	doc, _ := mangle(t, css, `<p class=a>1</p><p class=some-long-class>2</p>`, true)
	cls := htmlClasses(doc)
	if len(cls) != 2 || !cls["a"] {
		t.Errorf("the two classes have to stay distinct: %v | %s", cls, doc)
	}
	assertConsistent(t, doc)
}

func TestRenameIsDeterministic(t *testing.T) {
	css := `.alpha-one{color:red}.beta-two{color:blue}.gamma-three{color:green}`
	home := `<p class=alpha-one>1</p><p class="beta-two gamma-three">2</p><p class=alpha-one>3</p>`
	first, _ := mangle(t, css, home, true)
	for i := 0; i < 5; i++ {
		if again, _ := mangle(t, css, home, true); again != first {
			t.Fatalf("the output changed between builds:\n%s\n%s", first, again)
		}
	}
}

func TestRenameDoesNotTouchTextOrOtherAttributes(t *testing.T) {
	css := `.title-text{color:red}`
	home := `<p class=title-text title="title-text" data-x="title-text" id=title-text-box>title-text</p>`
	doc, _ := mangle(t, css, home, true)
	for _, keep := range []string{"title=title-text", "data-x=title-text", ">title-text</p>"} {
		if !strings.Contains(doc, keep) {
			t.Errorf("only class and id change; missing %q: %s", keep, doc)
		}
	}
}
