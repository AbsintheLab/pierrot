package services

import (
	"fmt"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"regexp"
	"strings"
	"testing"
)

const refComp = "<script>\n let nome: Ref<string>;\n let email: Ref<string>;\n</script>\n<input @bind={nome}><input @bind={email}>"

func refSite(home string) map[string]string {
	return siteWith("", "<script>\n import { Form } from \"../../components/form.pierrot\";\n let n = \"\";\n let e = \"\";\n let n2 = \"\";\n let e2 = \"\";\n</script>\n"+home, map[string]string{"src/components/form.pierrot": refComp})
}

func TestRefPropBindsPageVariables(t *testing.T) {
	res, diags := projectWith(t, refSite(`<Form nome={n} email={e} /><Form nome={n2} email={e2} /><p>${n} ${e} ${n2} ${e2}</p>`), func(s *entities.Settings) { s.Prd.Minify = false })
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
			t.Fatalf("o campo %d não está ligado à variável %q da página:\n%s", i, v, out)
		}
	}
}

func TestRefPropErrors(t *testing.T) {
	cases := []struct{ name, home, want string }{
		{"texto fixo", `<Form nome="abc" email={e} />`, "é Ref e precisa de uma variável"},
		{"expressão", `<Form nome={n + 1} email={e} />`, "é Ref e precisa de uma variável"},
		{"faltando", `<Form nome={n} />`, `precisa da prop "email"`},
	}
	for _, c := range cases {
		_, diags := projectWith(t, refSite(c.home), nil)
		if !strings.Contains(diagText(diags), c.want) {
			t.Errorf("%s: esperava %q, veio %q", c.name, c.want, diagText(diags))
		}
	}
}

func TestPropDeclWithoutSemicolon(t *testing.T) {
	comp := "<script>\n let placeholder:string;\n let value: Ref<string>\n</script>\n<input @bind={value} placeholder=\"${placeholder}\">"
	files := siteWith("", "<script>\n import { Campo } from \"../../components/campo.pierrot\";\n let texto: string;\n</script>\n<Campo placeholder=\"x\" value={texto} />", map[string]string{"src/components/campo.pierrot": comp})
	if _, diags := projectWith(t, files, nil); len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	files["src/pages/home/index.pierrot"] = strings.Replace(files["src/pages/home/index.pierrot"], "value={texto}", "value=texto", 1)
	_, diags := projectWith(t, files, nil)
	if !strings.Contains(diagText(diags), "é Ref e precisa de uma variável") {
		t.Fatalf("value=texto (sem chaves) devia pedir value={variavel}, veio %q", diagText(diags))
	}
}
