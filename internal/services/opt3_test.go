package services

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func TestUnusedClassesAreRemoved(t *testing.T) {
	css := `.used{margin:1px}`
	doc, _ := mangle(t, css, `<p class="used dead-one other-dead">a</p><p class=ghost>b</p>`, true)
	for _, bad := range []string{"dead-one", "other-dead", "ghost"} {
		if strings.Contains(doc, bad) {
			t.Errorf("a classe %q não tem CSS nem JS e devia sair: %s", bad, doc)
		}
	}
	if !strings.Contains(doc, "<p class=a>a<p>b</p>") {
		t.Errorf("só a classe útil fica (renomeada); sem classe útil o atributo some: %s", doc)
	}
	assertConsistent(t, doc)
}

func TestUnusedClassIsKeptWhenSomethingCouldUseIt(t *testing.T) {
	cases := []struct {
		name, css, home string
	}{
		{"citada numa string do JS", `.x{margin:1px}`, "<script>\n const k = \"hook\";\n function f(){ return k; }\n f();\n</script><p class=\"x hook\">a</p>"},
		{"JS mexe em classes", `.x{margin:1px}`, "<script>\n document.body.classList.toggle(\"y\");\n</script><p class=\"x hook\">a</p>"},
		{"classe montada por expressão", `.x{margin:1px}`, "<script>\n let k = \"a\";\n function f(){ k = \"b\"; }\n</script><p class=\"x hook ${k}\">a</p><button @click={f}>x</button>"},
		{"só dentro de @media", `.x{margin:1px}@media (min-width:1px){.hook{margin:2px}}`, `<p class="x hook">a</p>`},
		{"só dentro de :not()", `.x{margin:1px}.x:not(.hook){margin:2px}`, `<p class="x hook">a</p>`},
		{"CSS aninhado", `.x{margin:1px}.n{.hook{margin:2px}}`, `<p class="x hook">a</p>`},
		{"seletor [class*=]", `.x{margin:1px}[class*=ho]{margin:2px}`, `<p class="x hook">a</p>`},
		{"folha de outro site", `@import url('https://cdn.example.com/a.css');.x{margin:1px}`, `<p class="x hook">a</p>`},
	}
	for _, c := range cases {
		doc, res := mangle(t, c.css, c.home, true)

		m := regexp.MustCompile(`<p class="?([^">]*)"?>a</p>`).FindStringSubmatch(doc)
		if (m == nil || len(strings.Fields(m[1])) != 2) && !strings.Contains(scriptOf(res, doc), "x hook") {
			t.Errorf("%s: o elemento devia manter as duas classes: %s", c.name, doc)
		}
	}
}

func TestUnusedClassesStayWhenDisabled(t *testing.T) {
	doc, _ := mangle(t, `.x{margin:1px}`, `<p class="x dead-one">a</p>`, false)
	if !strings.Contains(doc, "dead-one") {
		t.Errorf("mangleNames=false não pode remover classes: %s", doc)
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
		t.Errorf("a classe sem uso também sai do JS que monta o bloco: %s", js)
	}
}

func TestMergeIdenticalRules(t *testing.T) {
	cases := []struct{ name, css, want string }{
		{"vizinhas", `.a{color:red}.b{color:red}`, `.a,.b{color:red}`},
		{"separadas por regra sem relação", `.a{color:red}.x{margin:0}.b{color:red}`, `.a,.b{color:red}.x{margin:0}`},
		{"regra no meio muda a mesma propriedade", `.a{color:red}.x{color:blue}.b{color:red}`, `.a{color:red}.x{color:blue}.b{color:red}`},
		{"atalho font afeta line-height", `.a{line-height:1}.x{font:12px/2 serif}.b{line-height:1}`, `.a{line-height:1}.x{font:12px/2 serif}.b{line-height:1}`},
		{"place-items afeta align-items", `.a{align-items:center}.x{place-items:start}.b{align-items:center}`, `.a{align-items:center}.x{place-items:start}.b{align-items:center}`},
		{"all afeta tudo", `.a{color:red}.x{all:unset}.b{color:red}`, `.a{color:red}.x{all:unset}.b{color:red}`},
		{"pseudo de fornecedor não divide regra", `a::-moz-focus-inner{border:0}.b{border:0}`, `a::-moz-focus-inner{border:0}.b{border:0}`},
		{"@media com outra propriedade não atrapalha", `.a{color:red}@media (min-width:1px){.x{margin:0}}.b{color:red}`, `.a,.b{color:red}@media (min-width:1px){.x{margin:0}}`},
		{"@media com a mesma propriedade bloqueia", `.a{color:red}@media (min-width:1px){.x{color:blue}}.b{color:red}`, `.a{color:red}@media (min-width:1px){.x{color:blue}}.b{color:red}`},
		{"CSS aninhado desconhecido bloqueia", `.a{color:red}.n{.m{x:y}}.b{color:red}`, `.a{color:red}.n{.m{x:y}}.b{color:red}`},
		{"dentro de um grupo", `@media (min-width:1px){.a{color:red}.b{color:red}}`, `@media (min-width:1px){.a,.b{color:red}}`},
		{"seletores repetidos", `.a{color:red}.b{color:red}.a{color:red}`, `.a,.b{color:red}`},
		{"valores diferentes ficam", `.a{color:red}.b{color:blue}`, `.a{color:red}.b{color:blue}`},
		{"!important é parte do valor", `.a{color:red!important}.b{color:red}`, `.a{color:red!important}.b{color:red}`},
		{"@font-face no meio não atrapalha", `.a{color:red}@font-face{font-family:F;src:url(a.woff2)}.b{color:red}`, `.a,.b{color:red}@font-face{font-family:F;src:url(a.woff2)}`},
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
		t.Errorf("as duas regras iguais deviam virar uma: %s", doc)
	}
	assertConsistent(t, doc)
}

func TestMarkersAreNumericIDsFoundByGetElementById(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><p>a ${n} b</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !regexp.MustCompile(`<p id=0></p>`).MatchString(doc) || !regexp.MustCompile(`<button id=1>`).MatchString(doc) {
		t.Errorf("marcadores devem ser ids numéricos: %s", doc)
	}
	if !strings.Contains(js, "getElementById") || strings.Contains(js, "querySelector") || strings.Contains(doc, "_p=") {
		t.Errorf("o runtime acha por getElementById: %s", js)
	}
}

func TestAuthorIDIsReusedAsHandle(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><button id=go @click={f}>${n}</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !strings.Contains(doc, "<button id=go>") || reMarker.MatchString(doc) {
		t.Errorf("com id do autor não se escreve marcador: %s", doc)
	}
	if !strings.Contains(js, `"go"`) {
		t.Errorf("o JS devia achar o elemento pelo id do autor: %s", js)
	}
}

func TestMarkersNeverCollideWithAuthorIDs(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><p id=0>fixo</p><p id=1>fixo</p><p>a ${n} b</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	if strings.Count(doc, "id=0") != 1 || strings.Count(doc, "id=1") != 1 {
		t.Errorf("ids do autor (0 e 1) não podem ser reusados como marcador: %s", doc)
	}
	if !regexp.MustCompile(`<p id=2></p>`).MatchString(doc) || !regexp.MustCompile(`<button id=3>`).MatchString(doc) {
		t.Errorf("marcadores devem pular os números em uso: %s", doc)
	}
}

func TestDynamicIDGetsMarkerAndLaterChangesIt(t *testing.T) {
	res := build(t, "<script>\n let n = 1;\n function f(){ n++; }\n</script><div id=\"box-${n}\" @click={f}>x</div>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if !strings.Contains(doc, "<div id=0>x</div>") {
		t.Errorf("elemento com id dinâmico começa com o marcador: %s", doc)
	}
	if !strings.Contains(js, `"id"`) || !strings.Contains(js, "box-") {
		t.Errorf("o JS troca o id depois de ligar o elemento: %s", js)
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
		t.Errorf("marcadores = %v", got)
	}
}

var _ = entities.Settings{}

func TestMixedTextElementIsBoundAsOneTextNode(t *testing.T) {
	res := build(t, "<script>\n let n = 3;\n function f(){ n++; }\n</script><p class=c>Faltam <b>só</b> ${n}</p><p class=d>&copy; Total: ${n}s!</p><p class=e>${n}</p><button @click={f}>x</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	if strings.Count(doc, "<span") != 1 {
		t.Errorf("só o parágrafo com elemento filho usa <span>: %s", doc)
	}

	if !regexp.MustCompile(`<p class=c>Faltam <b>só</b> <i id=|<p class=c>Faltam <b>só</b> <span id=`).MatchString(doc) {
		t.Errorf("parágrafo com elemento filho não é texto misto: %s", doc)
	}

	if !regexp.MustCompile(`<p id=\d+ class=d>`).MatchString(doc) {
		t.Errorf("o <p> com texto e ${} devia ser o ponto de ligação: %s", doc)
	}
	if !strings.Contains(js, `"© Total: "`) || !strings.Contains(js, `"s!"`) {
		t.Errorf("o texto fixo (com a entidade decodificada) vai no JS: %s", js)
	}

	if !regexp.MustCompile(`<p id=\d+ class=e>`).MatchString(doc) {
		t.Errorf("só ${}: o próprio elemento é a ligação: %s", doc)
	}
}
