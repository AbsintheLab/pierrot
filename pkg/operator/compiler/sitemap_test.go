package compiler

import (
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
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
	return func(s *entities.Settings) { s.Prd.Domain = d }
}

func TestSitemapDefaultsToRoot(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(""), domain("https://murkio.com/"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	xml, ok := outputAt(res, "", "sitemap.xml")
	if !ok {
		t.Fatal("missing sitemap.xml at the root")
	}
	for _, want := range []string{"<loc>https://murkio.com/</loc>", "<loc>https://murkio.com/about/</loc>"} {
		if !strings.Contains(xml, want) {
			t.Errorf("sitemap without %s:\n%s", want, xml)
		}
	}
	for _, bad := range []string{"404", "errors", "blog", "["} {
		if strings.Contains(xml, bad) {
			t.Errorf("the sitemap should not have %q:\n%s", bad, xml)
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
			t.Errorf("%s: missing the generated sitemap at the root:\n%s", set, xml)
		}
		for _, o := range res.Outputs {
			if o.Name == "sitemap.xml" && o.Path != "" {
				t.Errorf("%s: sitemap outside the root (%s)", set, o.Path)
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
		t.Error("without prd.domain no sitemap is generated")
	}
	if _, diags := projectWith(t, sitemapSite(`set.Sitemap("sitemap.xml");`), nil); len(diags) == 0 {
		t.Error("set.Sitemap without prd.domain should be an error")
	}
}

func TestSitemapInvalid(t *testing.T) {
	for _, d := range []string{"murkio.com", "https://murkio.com/blog", "ftp://murkio.com"} {
		if _, diags := projectWith(t, sitemapSite(""), domain(d)); len(diags) == 0 {
			t.Errorf("prd.domain %q should be an error", d)
		}
	}
	for _, set := range []string{`set.Sitemap("");`, `set.Sitemap("seo/");`, `set.Sitemap("../x.xml");`, `set.Sitemap(name);`} {
		if _, diags := projectWith(t, sitemapSite(set), domain("https://murkio.com")); len(diags) == 0 {
			t.Errorf("%s should be an error", set)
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
		t.Errorf("the author's sitemap should be published at the root, got %q", xml)
	}
	if _, ok := outputAt(res, "assets", "sitemap.xml"); ok {
		t.Error("the author's sitemap should not also be copied to assets/")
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
			t.Errorf("sitemap without %s:\n%s", want, xml)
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
			t.Fatal(set, ": missing robots.txt")
		}
		if got != "User-agent: *\nDisallow:\n"+want {
			t.Errorf("%q: robots.txt = %q", set, got)
		}
	}
}

func TestRobotsKeepsAuthorSitemapLine(t *testing.T) {
	robots := "User-agent: *\nDisallow:\nsitemap: https://murkio.com/other.xml\n"
	res, diags := projectWith(t, robotsSite("", robots), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if got, _ := outputAt(res, "", "robots.txt"); got != robots {
		t.Errorf("robots.txt should stay as it is, got %q", got)
	}
}

func TestRobotsUntouchedWithoutDomain(t *testing.T) {
	res, _ := projectWith(t, robotsSite("", "User-agent: *\nDisallow:\n"), nil)
	if got, _ := outputAt(res, "", "robots.txt"); strings.Contains(got, "Sitemap") {
		t.Errorf("without prd.domain robots.txt does not change, got %q", got)
	}
}

func TestSitemapOldMarkStillCounts(t *testing.T) {
	if !isGeneratedSitemap([]byte("<?xml version=\"1.0\"?>\n" + oldSitemapMark + "\n<urlset></urlset>\n")) {
		t.Error("a sitemap written with the old mark still belongs to Pierrot")
	}
}

func TestSitemapGeneratedFileInSrcIsRegenerated(t *testing.T) {
	files := sitemapSite(`set.Sitemap("./assets/sitemap.xml");`)
	files["src/assets/sitemap.xml"] = "<?xml version=\"1.0\"?>\n" + sitemapMark + "\n<urlset><url><loc>https://old.com/</loc></url></urlset>\n"
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	xml, _ := outputAt(res, "", "sitemap.xml")
	if strings.Contains(xml, "old.com") || !strings.Contains(xml, "<loc>https://murkio.com/about/</loc>") {
		t.Errorf("the marked sitemap should be regenerated:\n%s", xml)
	}
	if strings.Contains(xml, sitemapMark) {
		t.Error("the mark does not go into the published sitemap")
	}
	if res.SourceSitemap == nil || !strings.Contains(string(res.SourceSitemap.Document), sitemapMark) ||
		!strings.HasSuffix(res.SourceSitemap.Path, "sitemap.xml") {
		t.Errorf("missing the marked sitemap for dev to write into src: %+v", res.SourceSitemap)
	}
	if strings.Index(string(res.SourceSitemap.Document), "<?xml") != 0 {
		t.Error("the <?xml ?> declaration has to stay on the first line")
	}
}

func TestSitemapMissingFileIsGeneratedForSrc(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(`set.Sitemap("./assets/sitemap.xml");`), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap == nil {
		t.Fatal("without the file in src, dev has to get the generated one to write it")
	}
}

func TestSitemapAuthorFileIsNeverOverwritten(t *testing.T) {
	files := sitemapSite(`set.Sitemap("./assets/sitemap.xml");`)
	files["src/assets/sitemap.xml"] = "<urlset><url><loc>https://mine.com/</loc></url></urlset>"
	res, diags := projectWith(t, files, domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap != nil {
		t.Error("an author's file (without the mark) cannot be overwritten by dev")
	}
	if xml, _ := outputAt(res, "", "sitemap.xml"); !strings.Contains(xml, "mine.com") {
		t.Errorf("the author's file should be published as it is:\n%s", xml)
	}
}

func TestSitemapWithoutSetSitemapWritesNothingToSrc(t *testing.T) {
	res, diags := projectWith(t, sitemapSite(""), domain("https://murkio.com"))
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if res.SourceSitemap != nil {
		t.Error("without set.Sitemap there is nowhere to write in src")
	}
}
