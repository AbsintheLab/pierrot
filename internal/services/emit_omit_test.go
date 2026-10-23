package services

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func emitBody(t *testing.T, tpl string, omit bool) string {
	t.Helper()
	code, diags := ParseFile("/p/a.pierrot", []byte(tpl))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	e := newEmitter(nil)
	e.omit = omit
	e.prepare(code.Template, nil)
	e.top(code.Template, false)
	return e.html.String()
}

func domOf(t *testing.T, markup string) string {
	t.Helper()
	nodes, err := html.ParseFragment(strings.NewReader(markup), &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	for _, n := range nodes {
		if err := html.Render(&b, n); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

func TestOmittedEndTagsBuildTheSameDOM(t *testing.T) {
	cases := map[string]string{
		"lista":                 "<ul><li>a</li><li>b</li><li>c</li></ul>",
		"listas aninhadas":      "<ul><li>a<ul><li>x</li><li>y</li></ul></li><li>b</li></ul>",
		"ol com texto e link":   "<ol><li><a href=/a>um</a></li><li>dois <b>2</b></li></ol>",
		"dl":                    "<dl><dt>a</dt><dd>1</dd><dt>b</dt><dd>2</dd><dd>3</dd></dl>",
		"parágrafos":            "<p>a</p><p>b</p><p>c</p>",
		"p antes de bloco":      "<p>a</p><div>x</div><p>b</p><ul><li>1</li></ul><p>c</p><h2>t</h2><p>d</p><table><tr><td>1</td></tr></table>",
		"p com texto depois":    "<div><p>a</p>texto solto<p>b</p></div>",
		"p antes de span":       "<div><p>a</p><span>b</span></div>",
		"p no fim do pai":       "<div><p>a</p></div><blockquote><p>q</p></blockquote><section><p>s</p><p>t</p></section>",
		"p em link (não omite)": "<a href=/x><p>a</p></a><p>b</p>",
		"p dentro de li":        "<ul><li><p>a</p></li><li><p>b</p><p>c</p></li></ul>",
		"tabela":                "<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr><tr><td>3</td><td>4</td></tr></tbody><tfoot><tr><td>s</td></tr></tfoot></table>",
		"tabela sem seções":     "<table><tr><td>1</td><td>2</td></tr><tr><td>3</td></tr></table>",
		"select":                "<select><option>a</option><option>b</option><optgroup label=g><option>c</option><option>d</option></optgroup><optgroup label=h><option>e</option></optgroup></select>",
		"td com conteúdo":       "<table><tr><td><p>a</p></td><td><ul><li>x</li></ul></td></tr></table>",
		"misto":                 "<main><h1>t</h1><p>a</p><ul><li>1</li><li>2</li></ul><p>b</p><dl><dt>k</dt><dd>v</dd></dl><p>c</p></main>",
		"elementos vazios":      "<p>a<br>b</p><p><img src=a.png></p><p>c</p>",
		"p seguido de conteúdo": "<p>a</p><pre>x</pre><p>b</p><hr><p>c</p>",
		"li seguido de texto":   "<ul><li>a</li>solto</ul>",
	}
	saved := 0
	for name, tpl := range cases {
		full := emitBody(t, tpl, false)
		short := emitBody(t, tpl, true)
		if domOf(t, full) != domOf(t, short) {
			t.Errorf("%s: o DOM muda com a omissão\n  completo: %s\n  curto:    %s\n  DOM completo: %s\n  DOM curto:    %s", name, full, short, domOf(t, full), domOf(t, short))
		}
		saved += len(full) - len(short)
	}
	if saved <= 0 {
		t.Error("a omissão devia economizar bytes")
	}
}

func TestOmissionRespectsSpecRules(t *testing.T) {
	cases := []struct{ name, tpl, want string }{
		{"li seguido de li", "<ul><li>a</li><li>b</li></ul>", "<ul><li>a<li>b</ul>"},
		{"p seguido de p", "<p>a</p><p>b</p>", "<p>a<p>b</p>"},
		{"p no fim de div", "<div><p>a</p></div>", "<div><p>a</div>"},
		{"p dentro de link fica", "<a href=/x><p>a</p></a>", "<a href=/x><p>a</p></a>"},
		{"p seguido de span fica", "<p>a</p><span>b</span>", "<p>a</p><span>b</span>"},
		{"p seguido de texto fica", "<div><p>a</p>x</div>", "<div><p>a</p>x</div>"},
		{"td e tr", "<table><tr><td>1</td><td>2</td></tr></table>", "<table><tr><td>1<td>2</table>"},
		{"dt só omite antes de dt/dd", "<dl><dt>a</dt></dl>", "<dl><dt>a</dt></dl>"},
	}
	for _, c := range cases {
		if got := emitBody(t, c.tpl, true); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestEndTagsStayWhenMinifyIsOff(t *testing.T) {
	res, diags := projectWith(t, siteWith(`.x{margin:0}`, `<ul><li>a</li><li>b</li></ul>`, nil), func(s *entities.Settings) { s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if doc := page(t, res, "index.html"); !strings.Contains(doc, "<li>a</li><li>b</li>") {
		t.Errorf("sem minify o HTML fica completo: %s", doc)
	}
}
