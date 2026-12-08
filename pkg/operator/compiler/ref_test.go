package compiler

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

const refComp = "<script>\n let name: Ref<string>;\n let email: Ref<string>;\n</script>\n<input @bind={name}><input @bind={email}>"

func refSite(home string) map[string]string {
	return siteWith("", "<script>\n import { Form } from \"../../components/form.pierrot\";\n let n = \"\";\n let e = \"\";\n let n2 = \"\";\n let e2 = \"\";\n</script>\n"+home, map[string]string{"src/components/form.pierrot": refComp})
}

func TestRefPropBindsPageVariables(t *testing.T) {
	res, diags := projectWith(t, refSite(`<Form name={n} email={e} /><Form name={n2} email={e2} /><p>${n} ${e} ${n2} ${e2}</p>`), func(s *entities.Settings) { s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	out := page(t, res, "index.html")
	for _, o := range res.Outputs {
		if o.Path == "_pierrot" && strings.HasSuffix(o.Name, ".js") {
			out += "\n" + string(o.Document)
		}
	}
	for i, v := range []string{"n", "e", "n2", "e2"} {
		want := regexp.MustCompile(fmt.Sprintf(`bindValue\(%d, \(\) => %s, \(v2\) => \{\s*%s = v2;`, i, v, v))
		if !want.MatchString(out) {
			t.Fatalf("field %d is not bound to the page variable %q:\n%s", i, v, out)
		}
	}
}

func TestRefPropErrors(t *testing.T) {
	cases := []struct{ name, home, want string }{
		{"fixed text", `<Form name="abc" email={e} />`, "is a Ref and needs a variable"},
		{"expression", `<Form name={n + 1} email={e} />`, "is a Ref and needs a variable"},
		{"missing", `<Form name={n} />`, `needs the prop "email"`},
	}
	for _, c := range cases {
		_, diags := projectWith(t, refSite(c.home), nil)
		if !strings.Contains(diagText(diags), c.want) {
			t.Errorf("%s: expected %q, got %q", c.name, c.want, diagText(diags))
		}
	}
}

func TestPropDeclWithoutSemicolon(t *testing.T) {
	comp := "<script>\n let placeholder:string;\n let value: Ref<string>\n</script>\n<input @bind={value} placeholder=\"${placeholder}\">"
	files := siteWith("", "<script>\n import { Field } from \"../../components/field.pierrot\";\n let text: string;\n</script>\n<Field placeholder=\"x\" value={text} />", map[string]string{"src/components/field.pierrot": comp})
	if _, diags := projectWith(t, files, nil); len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	files["src/pages/home/index.pierrot"] = strings.Replace(files["src/pages/home/index.pierrot"], "value={text}", "value=text", 1)
	_, diags := projectWith(t, files, nil)
	if !strings.Contains(diagText(diags), "is a Ref and needs a variable") {
		t.Fatalf("value=text (without braces) should ask for value={variable}, got %q", diagText(diags))
	}
}
