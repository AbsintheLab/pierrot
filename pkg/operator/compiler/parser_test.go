package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// errorsTemplate and mainTemplate are the 404 page and the layout that
// `pierrot init` used to write, so the parser is tested on real files.
const errorsTemplate = `<script>
    import "./styles.css";

    let status = get.Status();
    let count: number = 30;
    

    function timeToHome(): void {
        while (count > 0) {
            time.Sleep(1).sec();
            count--;
        }
        client.Redirect("/");
        return;
    }

    function redirectToHome(): void {
        client.Redirect("/");
        return;
    }

    timeToHome();
    set.Title("Pierrot - 404");
</script>

<main>
@if status == 404
    <p class="error-code">- error / 404</p>

    <h1>404</h1>
    <h2>This route does not compile</h2>
    <p class="error-message">
        The page you are looking for does not exist, or has not been written yet.
        Heading back home in <span class="count">${count}s</span>
    </p>

    <button @click={redirectToHome}>back to home -></button>
@endif
</main>`

const mainTemplate = `<script>
    import "./styles.css";
    import { Home } from "./pages/home/index.pierrot";
	import { Errors } from "./pages/errors/index.pierrot";

    set.Title("{{projectName}}");
	set.Description("My pierrot project");
	set.Charset("UTF-8");
	set.Robots("./assets/robots.txt");
	set.Default(Home);
	set.Fallback(Errors);
</script>

<Page />`

func TestParseErrorsTemplate(t *testing.T) {
	code, diags := ParseFile("/p/src/pages/errors/index.pierrot", []byte(errorsTemplate))
	if len(diags) > 0 {
		t.Fatalf("unexpected errors: %v", diags)
	}
	if len(code.CSS) != 1 || code.CSS[0] != filepath.FromSlash("/p/src/pages/errors/styles.css") {
		t.Errorf("css = %v", code.CSS)
	}
	if code.Meta["Title"] != `"Pierrot - 404"` {
		t.Errorf("Title = %q", code.Meta["Title"])
	}
	if !strings.Contains(code.Script, "function timeToHome") || strings.Contains(code.Script, "import") {
		t.Errorf("script = %q", code.Script)
	}
	main := findTag(code.Template, "main")
	if main == nil {
		t.Fatalf("no <main>")
	}
	var ifNode *entities.Node
	for _, c := range main.Children {
		if c.Kind == entities.NodeIf {
			ifNode = c
		}
	}
	if ifNode == nil || ifNode.Text != "status == 404" {
		t.Fatalf("@if not found: %+v", main.Children)
	}
	btn := findTag(ifNode.Children, "button")
	if btn == nil || len(btn.Attrs) != 1 || btn.Attrs[0].Kind != entities.AttrEvent || btn.Attrs[0].Name != "click" || btn.Attrs[0].Expr != "redirectToHome" {
		t.Fatalf("button: %+v", btn)
	}
}

func TestParseLayout(t *testing.T) {
	src := strings.ReplaceAll(mainTemplate, "{{projectName}}", "demo")
	code, diags := ParseFile("/p/src/main.pierrot", []byte(src))
	if len(diags) > 0 {
		t.Fatalf("errors: %v", diags)
	}
	if len(code.Imports) != 2 || code.Imports[0].Name != "Home" || code.Imports[0].Path != filepath.FromSlash("/p/src/pages/home/index.pierrot") {
		t.Errorf("imports = %+v", code.Imports)
	}
	if code.Meta["Default"] != "Home" || code.Meta["Fallback"] != "Errors" {
		t.Errorf("meta = %v", code.Meta)
	}
	if page := findTag(code.Template, "Page"); page == nil || page.Kind != entities.NodeComponent {
		t.Errorf("no <Page />: %+v", code.Template)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"if without end", "<div>\n@if a\n<p>x</p>\n</div>", "@if has no @end"},
		{"stray end", "<p>x</p>\n@end\n", "has no matching @if or @for"},
		{"stray else", "@else\n", "@else has no matching @if"},
		{"tag without an opening", "</div>", "no matching opening tag"},
		{"open div", "<div><span>x</span>", "<div> is never closed"},
		{"unclosed component", "<Card>", "self-closing"},
		{"${} without quotes in an attribute", "<input type=${tipo}>", "needs quotes"},
		{"style with attributes", "<style media=\"print\">a{}</style>", "is not allowed"},
		{"duplicate script", "<script>let a;</script><script>let b;</script>", "can only have one"},
		{"invalid for", "@for x\n@end\n", "use @for"},
		{"event without braces", `<button @click="fn()">x</button>`, "takes braces"},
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
			t.Errorf("%s: expected an error with %q, got %v", c.name, c.want, diags)
		}
	}
}

func TestErrorLineNumbers(t *testing.T) {
	src := "<script>\n  let a = 1;\n</script>\n\n<div>\n  @if x\n</div>\n"
	_, diags := ParseFile("/p/a.pierrot", []byte(src))
	for _, d := range diags {
		if strings.Contains(d.Msg, "@if has no @end") && d.Pos.Line != 6 {
			t.Errorf("line = %d, expected 6", d.Pos.Line)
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
		t.Fatal("no ul")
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
			t.Error("the // comment was not removed")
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
