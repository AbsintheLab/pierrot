package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func TestI18NHrefGetsLanguagePrefix(t *testing.T) {
	home := `<a href="/sobre">a</a><a href="/en/sobre">b</a><a href="/">c</a><a href="/post/${id}">d</a><a href="/assets/x.pdf">e</a><a href="https://x.com">f</a><a href="//cdn.x">g</a><script>let id = 1;</script>`
	res, diags := projectWith(t, i18nSite(home, nil), func(s *entities.Settings) { s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	pt, _ := outputAt(res, "pt-br", "index.html")
	en, _ := outputAt(res, "en", "index.html")
	for _, want := range []string{`href=/pt-br/sobre`, `href=/en/sobre`, `href=/pt-br/>`, `href=/assets/x.pdf`, `href=https://x.com`, `href=//cdn.x`} {
		if !strings.Contains(pt, want) {
			t.Errorf("pt-br sem %q:\n%s", want, pt)
		}
	}
	if !strings.Contains(en, `href=/en/sobre`) || strings.Contains(en, `/pt-br/`) || !strings.Contains(en, `href=/en/>`) {
		t.Errorf("en com links errados:\n%s", en)
	}
}

func TestComponentEventsAndCallArgs(t *testing.T) {
	comp := "<script>\n let title: string;\n</script>\n<div class=\"card\"><b>${title}</b></div>"
	home := "<script>\n import { Card } from \"../../components/card.pierrot\";\n function ir(p: string): void { client.Redirect(p) }\n</script>\n<Card @onClick={ir(\"/lambda\")} title=\"x\" />"
	res, diags := projectWith(t, siteWith("", home, map[string]string{"src/components/card.pierrot": comp}), func(s *entities.Settings) { s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	out := page(t, res, "index.html")
	for _, o := range res.Outputs {
		if o.Path == "_pierrot" && strings.HasSuffix(o.Name, ".js") {
			out += "\n" + string(o.Document)
		}
	}
	if !strings.Contains(out, `"click"`) && !strings.Contains(out, `"click"`) && !strings.Contains(out, "addEventListener") {
		t.Fatalf("evento não foi ligado:\n%s", out)
	}
	if !strings.Contains(out, "/lambda") {
		t.Fatalf("argumento sumiu:\n%s", out)
	}
}

func TestI18NRedirectRuntimePrefix(t *testing.T) {
	home := "<script>\n function ir(p: string): void { client.Redirect(p) }\n function lam(): void { client.Redirect(\"/lambda\") }\n</script>\n<button @click={ir(\"/x\")}>a</button><button @click={lam}>b</button>"
	res, diags := projectWith(t, i18nSite(home, nil), func(s *entities.Settings) { s.Prd.Minify = false })
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	var js string
	for _, o := range res.Outputs {
		if o.Path == "_pierrot" && strings.HasSuffix(o.Name, ".js") {
			js += string(o.Document)
		}
	}
	if strings.Contains(js, `location.assign("/lambda")`) || !strings.Contains(js, "langs") {
		t.Fatalf("Redirect com i18n devia passar pelo runtime com o idioma:\n%s", js)
	}
}

func TestI18N404RedirectsPathsWithoutLanguage(t *testing.T) {
	res, diags := projectWith(t, i18nSite(`<p>${i18n.oi}</p>`, nil), nil)
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	nf, ok := outputAt(res, "", "404.html")
	if !ok {
		t.Fatal("faltou o 404.html")
	}
	for _, want := range []string{`["en","pt-br"]`, `L.indexOf(q.split("/")[1])<0`, `location.replace("/"+D+q+location.search+location.hash)`, "navigator.languages"} {
		if !strings.Contains(nf, want) {
			t.Errorf("404 sem %q:\n%s", want, nf)
		}
	}
}
