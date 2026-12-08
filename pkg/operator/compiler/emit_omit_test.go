package compiler

import (
	"bytes"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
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
		"list":                       "<ul><li>a</li><li>b</li><li>c</li></ul>",
		"nested lists":               "<ul><li>a<ul><li>x</li><li>y</li></ul></li><li>b</li></ul>",
		"ol with text and a link":    "<ol><li><a href=/a>one</a></li><li>two <b>2</b></li></ol>",
		"dl":                         "<dl><dt>a</dt><dd>1</dd><dt>b</dt><dd>2</dd><dd>3</dd></dl>",
		"paragraphs":                 "<p>a</p><p>b</p><p>c</p>",
		"p before a block":           "<p>a</p><div>x</div><p>b</p><ul><li>1</li></ul><p>c</p><h2>t</h2><p>d</p><table><tr><td>1</td></tr></table>",
		"p with text after it":       "<div><p>a</p>loose text<p>b</p></div>",
		"p before a span":            "<div><p>a</p><span>b</span></div>",
		"p at the end of its parent": "<div><p>a</p></div><blockquote><p>q</p></blockquote><section><p>s</p><p>t</p></section>",
		"p in a link (not omitted)":  "<a href=/x><p>a</p></a><p>b</p>",
		"p inside li":                "<ul><li><p>a</p></li><li><p>b</p><p>c</p></li></ul>",
		"table":                      "<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr><tr><td>3</td><td>4</td></tr></tbody><tfoot><tr><td>s</td></tr></tfoot></table>",
		"table without sections":     "<table><tr><td>1</td><td>2</td></tr><tr><td>3</td></tr></table>",
		"select":                     "<select><option>a</option><option>b</option><optgroup label=g><option>c</option><option>d</option></optgroup><optgroup label=h><option>e</option></optgroup></select>",
		"td with content":            "<table><tr><td><p>a</p></td><td><ul><li>x</li></ul></td></tr></table>",
		"mixed":                      "<main><h1>t</h1><p>a</p><ul><li>1</li><li>2</li></ul><p>b</p><dl><dt>k</dt><dd>v</dd></dl><p>c</p></main>",
		"empty elements":             "<p>a<br>b</p><p><img src=a.png></p><p>c</p>",
		"p followed by content":      "<p>a</p><pre>x</pre><p>b</p><hr><p>c</p>",
		"li followed by text":        "<ul><li>a</li>loose</ul>",
	}
	saved := 0
	for name, tpl := range cases {
		full := emitBody(t, tpl, false)
		short := emitBody(t, tpl, true)
		if domOf(t, full) != domOf(t, short) {
			t.Errorf("%s: the omission changes the DOM\n  full:  %s\n  short: %s\n  full DOM:  %s\n  short DOM: %s", name, full, short, domOf(t, full), domOf(t, short))
		}
		saved += len(full) - len(short)
	}
	if saved <= 0 {
		t.Error("the omission should save bytes")
	}
}

func TestOmissionRespectsSpecRules(t *testing.T) {
	cases := []struct{ name, tpl, want string }{
		{"li followed by li", "<ul><li>a</li><li>b</li></ul>", "<ul><li>a<li>b</ul>"},
		{"p followed by p", "<p>a</p><p>b</p>", "<p>a<p>b</p>"},
		{"p at the end of a div", "<div><p>a</p></div>", "<div><p>a</div>"},
		{"p inside a link stays", "<a href=/x><p>a</p></a>", "<a href=/x><p>a</p></a>"},
		{"p followed by span stays", "<p>a</p><span>b</span>", "<p>a</p><span>b</span>"},
		{"p followed by text stays", "<div><p>a</p>x</div>", "<div><p>a</p>x</div>"},
		{"td and tr", "<table><tr><td>1</td><td>2</td></tr></table>", "<table><tr><td>1<td>2</table>"},
		{"dt is omitted only before dt/dd", "<dl><dt>a</dt></dl>", "<dl><dt>a</dt></dl>"},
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
		t.Errorf("without minify the HTML stays complete: %s", doc)
	}
}
