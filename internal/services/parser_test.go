package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/pkg/templates"
)

func TestParseErrorsTemplate(t *testing.T) {
	code, diags := ParseFile("/p/src/pages/errors/index.pierrot", templates.ErrorsIndexPIERROT)
	if len(diags) > 0 {
		t.Fatalf("erros inesperados: %v", diags)
	}
	if len(code.Css) != 1 || code.Css[0] != "/p/src/pages/errors/styles.css" {
		t.Errorf("css = %v", code.Css)
	}
	if code.Meta["Title"] != `"Pierrot - 404"` {
		t.Errorf("Title = %q", code.Meta["Title"])
	}
	if !strings.Contains(code.Script, "function timeToHome") || strings.Contains(code.Script, "import") {
		t.Errorf("script = %q", code.Script)
	}
	if len(code.Template) == 0 || code.Template[len(code.Template)-1].Tag != "main" && findTag(code.Template, "main") == nil {
		t.Fatalf("sem <main>")
	}
	main := findTag(code.Template, "main")
	var ifNode *entities.Node
	for _, c := range main.Children {
		if c.Kind == entities.NodeIf {
			ifNode = c
		}
	}
	if ifNode == nil || ifNode.Text != "status == 404" {
		t.Fatalf("@if não encontrado: %+v", main.Children)
	}
	btn := findTag(ifNode.Children, "button")
	if btn == nil || len(btn.Attrs) != 1 || btn.Attrs[0].Kind != entities.AttrEvent || btn.Attrs[0].Name != "click" || btn.Attrs[0].Expr != "redirectToHome" {
		t.Fatalf("botão: %+v", btn)
	}
}

func TestParseLayout(t *testing.T) {
	src := strings.ReplaceAll(string(templates.MainPIERROT), "{{projectName}}", "demo")
	code, diags := ParseFile("/p/src/main.pierrot", []byte(src))
	if len(diags) > 0 {
		t.Fatalf("erros: %v", diags)
	}
	if len(code.Imports) != 2 || code.Imports[0].Name != "Home" || code.Imports[0].Path != "/p/src/pages/home/index.pierrot" {
		t.Errorf("imports = %+v", code.Imports)
	}
	if code.Meta["Default"] != "Home" || code.Meta["Fallback"] != "Errors" {
		t.Errorf("meta = %v", code.Meta)
	}
	if page := findTag(code.Template, "Page"); page == nil || page.Kind != entities.NodeComponent {
		t.Errorf("sem <Page />: %+v", code.Template)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"if sem end", "<div>\n@if a\n<p>x</p>\n</div>", "@if sem @end"},
		{"end solto", "<p>x</p>\n@end\n", "sem @if/@for"},
		{"else solto", "@else\n", "@else sem @if"},
		{"tag sem abertura", "</div>", "sem tag de abertura"},
		{"div aberta", "<div><span>x</span>", "<div> nunca é fechada"},
		{"componente não fechado", "<Card>", "auto-fechado"},
		{"${} sem aspas em atributo", "<input type=${tipo}>", "precisa de aspas"},
		{"style com atributos", "<style media=\"print\">a{}</style>", "não é permitido"},
		{"script duplicado", "<script>let a;</script><script>let b;</script>", "só pode haver um"},
		{"for inválido", "@for x\n@end\n", "use @for"},
		{"evento sem chaves", `<button @click="fn()">x</button>`, "usa chaves"},
	}
	for _, c := range cases {
		_, diags := ParseFile("/p/a.pierrot", []byte(c.src))
		found := false
		for _, d := range diags {
			if strings.Contains(d.Msg, c.want) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: esperava erro com %q, veio %v", c.name, c.want, diags)
		}
	}
}

func TestErrorLineNumbers(t *testing.T) {
	src := "<script>\n  let a = 1;\n</script>\n\n<div>\n  @if x\n</div>\n"
	_, diags := ParseFile("/p/a.pierrot", []byte(src))
	for _, d := range diags {
		if strings.Contains(d.Msg, "@if sem @end") && d.Pos.Line != 6 {
			t.Errorf("linha = %d, esperava 6", d.Pos.Line)
			return
		}
	}
}

func TestInterpAndAttrs(t *testing.T) {
	src := `<a href="/u/${id}" class="x" disabled>${ a + 1 } e ${"}"}</a>`
	code, diags := ParseFile("/p/a.pierrot", []byte(src))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	a := code.Template[0]
	if a.Tag != "a" || len(a.Attrs) != 3 {
		t.Fatalf("a = %+v", a)
	}
	if a.Attrs[0].Kind != entities.AttrInterp || len(a.Attrs[0].Parts) != 2 || a.Attrs[0].Parts[1].Text != "id" {
		t.Errorf("href = %+v", a.Attrs[0])
	}
	if a.Attrs[1].Kind != entities.AttrStatic || a.Attrs[1].Literal() != "x" {
		t.Errorf("class = %+v", a.Attrs[1])
	}
	var exprs []string
	for _, c := range a.Children {
		if c.Kind == entities.NodeInterp {
			exprs = append(exprs, c.Text)
		}
	}
	if len(exprs) != 2 || exprs[0] != "a + 1" || exprs[1] != `"}"` {
		t.Errorf("interps = %q", exprs)
	}
}

func TestLineCommentAndDirectiveIndent(t *testing.T) {
	src := "// some comment\n<ul>\n    @for x in xs\n    <li>${x}</li>\n    @end\n</ul>\n"
	code, diags := ParseFile("/p/a.pierrot", []byte(src))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	ul := findTag(code.Template, "ul")
	if ul == nil {
		t.Fatal("sem ul")
	}
	var f *entities.Node
	for _, c := range ul.Children {
		if c.Kind == entities.NodeFor {
			f = c
		}
	}
	if f == nil || f.Var != "x" || f.Text != "xs" || findTag(f.Children, "li") == nil {
		t.Fatalf("for = %+v", f)
	}
	for _, n := range code.Template {
		if n.Kind == entities.NodeText && strings.Contains(n.Text, "comment") {
			t.Error("comentário // não foi removido")
		}
	}
}

func findTag(nodes []*entities.Node, tag string) *entities.Node {
	for _, n := range nodes {
		if n.Tag == tag {
			return n
		}
		if r := findTag(n.Children, tag); r != nil {
			return r
		}
		if r := findTag(n.Else, tag); r != nil {
			return r
		}
	}
	return nil
}
