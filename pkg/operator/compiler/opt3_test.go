package compiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestUnusedClassesAreRemoved(t *testing.T) {
	css := `.used{margin:1px}`
	doc, _ := mangle(t, css, `<p class="used dead-one other-dead">a</p><p class=ghost>b</p>`, true)
	for _, bad := range []string{"dead-one", "other-dead", "ghost"} {
		if strings.Contains(doc, bad) {
			t.Errorf("the class %q has no CSS or JS and should be removed: %s", bad, doc)
		}
	}
	if !strings.Contains(doc, "<p class=a>a<p>b</p>") {
		t.Errorf("only the useful class stays (renamed); without a useful class the attribute goes away: %s", doc)
	}
	assertConsistent(t, doc)
}

func TestUnusedClassIsKeptWhenSomethingCouldUseIt(t *testing.T) {
	cases := []struct {
		name, css, home string
	}{
		{"named in a JS string", `.x{margin:1px}`, "<script>\n const k = \"hook\";\n function f(){ return k; }\n f();\n</script><p class=\"x hook\">a</p>"},
		{"JS changes classes", `.x{margin:1px}`, "<script>\n document.body.classList.toggle(\"y\");\n</script><p class=\"x hook\">a</p>"},
		{"class built by an expression", `.x{margin:1px}`, "<script>\n let k = \"a\";\n function f(){ k = \"b\"; }\n</script><p class=\"x hook ${k}\">a</p><button @click={f}>x</button>"},
		{"only inside @media", `.x{margin:1px}@media (min-width:1px){.hook{margin:2px}}`, `<p class="x hook">a</p>`},
		{"only inside :not()", `.x{margin:1px}.x:not(.hook){margin:2px}`, `<p class="x hook">a</p>`},
		{"nested CSS", `.x{margin:1px}.n{.hook{margin:2px}}`, `<p class="x hook">a</p>`},
		{"selector [class*=]", `.x{margin:1px}[class*=ho]{margin:2px}`, `<p class="x hook">a</p>`},
		{"stylesheet from another site", `@import url('https://cdn.example.com/a.css');.x{margin:1px}`, `<p class="x hook">a</p>`},
	}
	for _, c := range cases {
		doc, res := mangle(t, c.css, c.home, true)

		m := regexp.MustCompile(`<p class="?([^">]*)"?>a</p>`).FindStringSubmatch(doc)
		if (m == nil || len(strings.Fields(m[1])) != 2) && !strings.Contains(scriptOf(res, doc), "x hook") {
			t.Errorf("%s: the element should keep both classes: %s", c.name, doc)
		}
	}
}

func TestUnusedClassesStayWhenDisabled(t *testing.T) {
	doc, _ := mangle(t, `.x{margin:1px}`, `<p class="x dead-one">a</p>`, false)
	if !strings.Contains(doc, "dead-one") {
		t.Errorf("mangleNames=false cannot remove classes: %s", doc)
	}
}

func TestUnusedClassesAreRemovedInsideBlocks(t *testing.T) {
	css := `.item{margin:1px}`
	home := "<script>\n let l = [1];\n function f(){ l.push(2); }\n</script><ul>\n@for x in l\n<li class=\"item dead-in-block\">${x}</li>\n@end\n</ul><button @click={f}>+</button>"
	res, diags := projectWith(t, siteWith(css, home, nil), mangleOn)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	doc := page(t, res, "index.html")
	if js := scriptOf(res, doc); strings.Contains(js, "dead-in-block") {
		t.Errorf("the unused class also leaves the JS that builds the block: %s", js)
	}
}

func TestMergeIdenticalRules(t *testing.T) {
	cases := []struct{ name, css, want string }{
		{"neighbors", `.a{color:red}.b{color:red}`, `.a,.b{color:red}`},
		{"separated by an unrelated rule", `.a{color:red}.x{margin:0}.b{color:red}`, `.a,.b{color:red}.x{margin:0}`},
		{"a rule in between changes the same property", `.a{color:red}.x{color:blue}.b{color:red}`, `.a{color:red}.x{color:blue}.b{color:red}`},
		{"font shorthand affects line-height", `.a{line-height:1}.x{font:12px/2 serif}.b{line-height:1}`, `.a{line-height:1}.x{font:12px/2 serif}.b{line-height:1}`},
		{"place-items affects align-items", `.a{align-items:center}.x{place-items:start}.b{align-items:center}`, `.a{align-items:center}.x{place-items:start}.b{align-items:center}`},
		{"all affects everything", `.a{color:red}.x{all:unset}.b{color:red}`, `.a{color:red}.x{all:unset}.b{color:red}`},
		{"a vendor pseudo does not split the rule", `a::-moz-focus-inner{border:0}.b{border:0}`, `a::-moz-focus-inner{border:0}.b{border:0}`},
		{"@media with another property does not get in the way", `.a{color:red}@media (min-width:1px){.x{margin:0}}.b{color:red}`, `.a,.b{color:red}@media (min-width:1px){.x{margin:0}}`},
		{"@media with the same property blocks it", `.a{color:red}@media (min-width:1px){.x{color:blue}}.b{color:red}`, `.a{color:red}@media (min-width:1px){.x{color:blue}}.b{color:red}`},
		{"unknown nested CSS blocks it", `.a{color:red}.n{.m{x:y}}.b{color:red}`, `.a{color:red}.n{.m{x:y}}.b{color:red}`},
		{"inside a group", `@media (min-width:1px){.a{color:red}.b{color:red}}`, `@media (min-width:1px){.a,.b{color:red}}`},
		{"repeated selectors", `.a{color:red}.b{color:red}.a{color:red}`, `.a,.b{color:red}`},
		{"different values stay", `.a{color:red}.b{color:blue}`, `.a{color:red}.b{color:blue}`},
		{"!important is part of the value", `.a{color:red!important}.b{color:red}`, `.a{color:red!important}.b{color:red}`},
		{"@font-face in between does not get in the way", `.a{color:red}@font-face{font-family:F;src:url(a.woff2)}.b{color:red}`, `.a,.b{color:red}@font-face{font-family:F;src:url(a.woff2)}`},
	}
	for _, c := range cases {
		if got := mergeIdenticalRules(c.css); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestMergedRulesAfterRenameInBuild(t *testing.T) {
	css := `.primary-button{margin:1px}.secondary-button{margin:1px}.other{padding:2px}`
	doc, _ := mangle(t, css, `<p class=primary-button>1</p><p class=secondary-button>2</p><p class=other>3</p>`, true)
	m := regexp.MustCompile(`\.(\w+),\.(\w+)\{margin:1px\}`).FindStringSubmatch(doc)
	if m == nil || m[1] == m[2] {
		t.Errorf("the two equal rules should become one: %s", doc)
	}
	assertConsistent(t, doc)
}

func TestMarkersAreNumericIDsFoundByGetElementById(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><p>a ${n} b</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !regexp.MustCompile(`<p id=0></p>`).MatchString(doc) || !regexp.MustCompile(`<button id=1>`).MatchString(doc) {
		t.Errorf("markers should be numeric ids: %s", doc)
	}
	if !strings.Contains(js, "getElementById") || strings.Contains(js, "querySelector") || strings.Contains(doc, "_p=") {
		t.Errorf("the runtime finds them with getElementById: %s", js)
	}
}

func TestAuthorIDIsReusedAsHandle(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><button id=go @click={f}>${n}</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !strings.Contains(doc, "<button id=go>") || reMarker.MatchString(doc) {
		t.Errorf("with an author id no marker is written: %s", doc)
	}
	if !strings.Contains(js, `"go"`) {
		t.Errorf("the JS should find the element by the author's id: %s", js)
	}
}

func TestMarkersNeverCollideWithAuthorIDs(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><p id=0>fixo</p><p id=1>fixo</p><p>a ${n} b</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	if strings.Count(doc, "id=0") != 1 || strings.Count(doc, "id=1") != 1 {
		t.Errorf("author ids (0 and 1) cannot be reused as markers: %s", doc)
	}
	if !regexp.MustCompile(`<p id=2></p>`).MatchString(doc) || !regexp.MustCompile(`<button id=3>`).MatchString(doc) {
		t.Errorf("markers should skip the numbers in use: %s", doc)
	}
}

func TestDynamicIDGetsMarkerAndLaterChangesIt(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><div id=\"box-${n}\" @click={f}>x</div>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !strings.Contains(doc, "<div id=0>x</div>") {
		t.Errorf("an element with a dynamic id starts with the marker: %s", doc)
	}
	if !strings.Contains(js, `"id"`) || !strings.Contains(js, "box-") {
		t.Errorf("the JS swaps the id after binding the element: %s", js)
	}
}

func TestEmitterMarkerSkipsTakenNumbers(t *testing.T) {
	e := newEmitter(nil)
	e.prepare(nil, []string{"0", "2"})
	var got []string
	for i := 0; i < 3; i++ {
		lit, attr := e.marker()
		if attr != " id="+lit {
			t.Errorf("attr = %q", attr)
		}
		got = append(got, lit)
	}
	if strings.Join(got, ",") != "1,3,4" {
		t.Errorf("markers = %v", got)
	}
}

var _ = entities.Settings{}

func TestMixedTextElementIsBoundAsOneTextNode(t *testing.T) {
	res := build(t, "<script>\n let n = 3;\n function f(){ n++; }\n</script><p class=c>Faltam <b>só</b> ${n}</p><p class=d>&copy; Total: ${n}s!</p><p class=e>${n}</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if strings.Count(doc, "<span") != 1 {
		t.Errorf("only the paragraph with a child element uses <span>: %s", doc)
	}

	if !regexp.MustCompile(`<p class=c>Faltam <b>só</b> <i id=|<p class=c>Faltam <b>só</b> <span id=`).MatchString(doc) {
		t.Errorf("a paragraph with a child element is not mixed text: %s", doc)
	}

	if !regexp.MustCompile(`<p id=\d+ class=d>`).MatchString(doc) {
		t.Errorf("the <p> with text and ${} should be the binding point: %s", doc)
	}
	if !strings.Contains(js, `"© Total: "`) || !strings.Contains(js, `"s!"`) {
		t.Errorf("the fixed text (with the entity decoded) goes in the JS: %s", js)
	}

	if !regexp.MustCompile(`<p id=\d+ class=e>`).MatchString(doc) {
		t.Errorf("only ${}: the element itself is the binding: %s", doc)
	}
}
