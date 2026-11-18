package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func sitemapSite(extraSet string) map[string]string {
	return map[string]string{
		"src/main.pierrot": `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Errors } from "./pages/errors/index.pierrot";
    set.Default(Home);
    set.Fallback(Errors);
    ` + extraSet + `
</script><Page />`,
		"src/pages/home/index.pierrot":      "<p>oi</p>",
		"src/pages/errors/index.pierrot":    "<p>404</p>",
		"src/pages/about/index.pierrot":     "<p>sobre</p>",
		"src/pages/blog/[id]/index.pierrot": "<p>post</p>",
	}
}

func domain(d string) func(*entities.Settings) {
	return func(s *entities.Settings) { s.Prd.SetDomain(d) }
}

func TestSitemapDefaultsToRoot(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(""), domain("https://murkio.com/"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	xml, ok := outputAt(res, "", "sitemap.xml")
	if !ok {
		t.Fatal("faltou sitemap.xml na raiz")
	}
	for _, want := range []string{"<loc>https://murkio.com/</loc>", "<loc>https://murkio.com/about/</loc>"} {
		if !strings.Contains(xml, want) {
			t.Errorf("sitemap sem %s:\n%s", want, xml)
		}
	}
	for _, bad := range []string{"404", "errors", "blog", "["} {
		if strings.Contains(xml, bad) {
			t.Errorf("sitemap não devia ter %q:\n%s", bad, xml)
		}
	}
}

func TestSitemapPathLikeRobots(t *testing.T) {
	for _, set := range []string{
		`set.Sitemap("./assets/sitemap.xml");`,
		`set.Sitemap("assets/sitemap.xml");`,
		`set.Sitemap("./seo/mapa.xml");`,
	} {
		res, diags := projectWith(t, sitemapSite(set), domain("https://murkio.com"))
		if len(diags) > 0 {
			t.Fatal(set, diags)
		}
		xml, ok := outputAt(res, "", "sitemap.xml")
		if !ok || !strings.Contains(xml, "<loc>https://murkio.com/about/</loc>") {
			t.Errorf("%s: faltou o sitemap gerado na raiz:\n%s", set, xml)
		}
		for _, o := range res.Outputs {
			if o.Name == "sitemap.xml" && o.Path != "" {
				t.Errorf("%s: sitemap fora da raiz (%s)", set, o.Path)
			}
		}
	}
}

func TestSitemapWithoutDomain(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(""), nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if _, ok := outputAt(res, "", "sitemap.xml"); ok {
		t.Error("sem prd.domain não gera sitemap")
	}
	if _, diags := projectWith(t, sitemapSite(`set.Sitemap("sitemap.xml");`), nil); len(diags) == 0 {
		t.Error("set.Sitemap sem prd.domain devia dar erro")
	}
}

func TestSitemapInvalid(t *testing.T) {
	for _, d := range []string{"murkio.com", "https://murkio.com/blog", "ftp://murkio.com"} {
		if _, diags := projectWith(t, sitemapSite(""), domain(d)); len(diags) == 0 {
			t.Errorf("prd.domain %q devia dar erro", d)
		}
	}
	for _, set := range []string{`set.Sitemap("");`, `set.Sitemap("seo/");`, `set.Sitemap("../x.xml");`, `set.Sitemap(nome);`} {
		if _, diags := projectWith(t, sitemapSite(set), domain("https://murkio.com")); len(diags) == 0 {
			t.Errorf("%s devia dar erro", set)
		}
	}
}

func TestSitemapUsesAuthorFile(t *testing.T) {
	files := sitemapSite(`set.Sitemap("./assets/sitemap.xml");`)
	files["src/assets/sitemap.xml"] = "<urlset/>"
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if xml, _ := outputAt(res, "", "sitemap.xml"); xml != "<urlset/>" {
		t.Errorf("o sitemap do autor devia ser publicado na raiz, veio %q", xml)
	}
	if _, ok := outputAt(res, "assets", "sitemap.xml"); ok {
		t.Error("o sitemap do autor não devia ser copiado também para assets/")
	}
}

func TestSitemapI18N(t *testing.T) {
	files := sitemapSite(`set.I18N("./i18n");`)
	files["src/i18n/pt-br.json"] = `{"a":"b"}`
	files["src/i18n/en.json"] = `{"a":"b"}`
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	xml, _ := outputAt(res, "", "sitemap.xml")
	for _, want := range []string{"https://murkio.com/en/</loc>", "https://murkio.com/pt-br/</loc>", "https://murkio.com/en/about/</loc>"} {
		if !strings.Contains(xml, want) {
			t.Errorf("sitemap sem %s:\n%s", want, xml)
		}
	}
}

func robotsSite(extraSet, robots string) map[string]string {
	files := sitemapSite(`set.Robots("./assets/robots.txt");` + "\n    " + extraSet)
	files["src/assets/robots.txt"] = robots
	return files
}

func TestSitemapAppendedToRobots(t *testing.T) {
	for _, set := range []string{``, `set.Sitemap("./assets/sitemap.xml");`} {
		want := "Sitemap: https://murkio.com/sitemap.xml\n"
		res, diags := projectWith(t, robotsSite(set, "User-agent: *\nDisallow:"), domain("https://murkio.com/"))
		if len(diags) > 0 {
			t.Fatal(set, diags)
		}
		got, ok := outputAt(res, "", "robots.txt")
		if !ok {
			t.Fatal(set, ": faltou robots.txt")
		}
		if got != "User-agent: *\nDisallow:\n"+want {
			t.Errorf("%q: robots.txt = %q", set, got)
		}
	}
}

func TestRobotsKeepsAuthorSitemapLine(t *testing.T) {
	robots := "User-agent: *\nDisallow:\nsitemap: https://murkio.com/outro.xml\n"
	res, diags := projectWith(t, robotsSite("", robots), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if got, _ := outputAt(res, "", "robots.txt"); got != robots {
		t.Errorf("robots.txt devia ficar como está, veio %q", got)
	}
}

func TestRobotsUntouchedWithoutDomain(t *testing.T) {
	res, _ := projectWith(t, robotsSite("", "User-agent: *\nDisallow:\n"), nil)
	if got, _ := outputAt(res, "", "robots.txt"); strings.Contains(got, "Sitemap") {
		t.Errorf("sem prd.domain o robots.txt não muda, veio %q", got)
	}
}

func TestSitemapGeneratedFileInSrcIsRegenerated(t *testing.T) {
	files := sitemapSite(`set.Sitemap("./assets/sitemap.xml");`)
	files["src/assets/sitemap.xml"] = "<?xml version=\"1.0\"?>\n" + sitemapMark + "\n<urlset><url><loc>https://velho.com/</loc></url></urlset>\n"
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	xml, _ := outputAt(res, "", "sitemap.xml")
	if strings.Contains(xml, "velho.com") || !strings.Contains(xml, "<loc>https://murkio.com/about/</loc>") {
		t.Errorf("o sitemap marcado devia ser refeito:\n%s", xml)
	}
	if strings.Contains(xml, sitemapMark) {
		t.Error("a marca não vai para o sitemap publicado")
	}
	if res.SourceSitemap == nil || !strings.Contains(string(res.SourceSitemap.Document), sitemapMark) ||
		!strings.HasSuffix(res.SourceSitemap.Path, "sitemap.xml") {
		t.Errorf("faltou o sitemap marcado para o dev gravar no src: %+v", res.SourceSitemap)
	}
	if strings.Index(string(res.SourceSitemap.Document), "<?xml") != 0 {
		t.Error("a declaração <?xml ?> tem que continuar na primeira linha")
	}
}

func TestSitemapMissingFileIsGeneratedForSrc(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(`set.Sitemap("./assets/sitemap.xml");`), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap == nil {
		t.Fatal("sem o arquivo no src, o dev precisa receber o gerado para gravar")
	}
}

func TestSitemapAuthorFileIsNeverOverwritten(t *testing.T) {
	files := sitemapSite(`set.Sitemap("./assets/sitemap.xml");`)
	files["src/assets/sitemap.xml"] = "<urlset><url><loc>https://meu.com/</loc></url></urlset>"
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap != nil {
		t.Error("arquivo do autor (sem marca) não pode ser sobrescrito pelo dev")
	}
	if xml, _ := outputAt(res, "", "sitemap.xml"); !strings.Contains(xml, "meu.com") {
		t.Errorf("o arquivo do autor devia ser publicado como está:\n%s", xml)
	}
}

func TestSitemapWithoutSetSitemapWritesNothingToSrc(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(""), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap != nil {
		t.Error("sem set.Sitemap não há onde gravar no src")
	}
}
