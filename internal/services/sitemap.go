package services

import (
	"bytes"
	"encoding/xml"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// sitemapFile é onde o sitemap vai no build: sempre na raiz, como o robots.txt.
const sitemapFile = "sitemap.xml"

// sitemapDomain lê prd.domain do settings e devolve a origem do site sem a
// barra final ("https://murkio.com"). ok é false quando o campo está vazio.
func sitemapDomain(s *entities.Settings) (domain string, ok bool, err string) {
	raw := strings.TrimSpace(s.GetPrd().GetDomain())
	if raw == "" {
		return "", false, ""
	}
	u, e := url.Parse(raw)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false, `prd.domain (` + raw + `): use a URL completa do site, como "https://murkio.com"`
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", false, `prd.domain (` + raw + `): passe só o domínio, sem caminho (por exemplo "https://murkio.com")`
	}
	return u.Scheme + "://" + u.Host, true, ""
}

// sitemapSource lê set.Sitemap do layout: o caminho de um sitemap já pronto,
// relativo ao arquivo que chama (igual set.Robots). found é false sem
// set.Sitemap. msg vem preenchida quando o caminho não serve.
func sitemapSource(layout *entities.CodeInput) (src string, found bool, msg string) {
	raw, found := metaString(layout.Meta, "Sitemap")
	if !found {
		return "", false, ""
	}
	if strings.TrimSpace(raw) == "" || strings.HasSuffix(raw, "/") || strings.Contains(raw, "..") {
		return "", true, `set.Sitemap(` + raw + `): use o caminho do arquivo, como "./assets/sitemap.xml"`
	}
	return absPath(filepath.Dir(layout.Source), raw), true, ""
}

// analyzeSitemap confere prd.domain e a ligação dele com set.Sitemap.
func analyzeSitemap(p *entities.Project) []entities.Diag {
	at := entities.Pos{File: p.Entry, Line: 1, Col: 1}
	var diags []entities.Diag
	_, ok, msg := sitemapDomain(p.Settings)
	if msg != "" {
		diags = append(diags, entities.Diag{Pos: at, Msg: msg})
	}
	if layout := p.Files[p.Entry]; layout != nil && !ok && msg == "" {
		if _, has := layout.Meta["Sitemap"]; has {
			diags = append(diags, entities.Diag{Pos: at, Msg: `set.Sitemap precisa de "domain" em prd no settings (por exemplo "https://murkio.com")`})
		}
	}
	return diags
}

// sitemapMark é a marca que o pierrot põe no sitemap que ele mesmo gravou em
// src. Com a marca, o arquivo é dele e é refeito a cada build; sem a marca, é
// do autor e é publicado como está.
const sitemapMark = "<!-- gerado pelo pierrot dev: é refeito a cada save; apague esta linha para escrever o seu à mão -->"

func isGeneratedSitemap(data []byte) bool {
	return bytes.Contains(data, []byte(sitemapMark))
}

// markSitemap põe a marca logo depois da declaração <?xml ?>.
func markSitemap(xml string) string {
	i := strings.Index(xml, "\n")
	if i < 0 {
		return xml
	}
	return xml[:i+1] + sitemapMark + "\n" + xml[i+1:]
}

// sitemapXML monta o sitemap.xml com uma URL por página do site. A página 404
// e as rotas com [param] ficam de fora: não existe uma URL única para elas.
func sitemapXML(domain string, pages []entities.Page) string {
	var out strings.Builder
	out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	out.WriteString("<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, pg := range pages {
		if pg.Route == "404" || reDynSegment.MatchString(pg.Route) {
			continue
		}
		loc := domain + "/"
		if pg.Route != "/" {
			loc = domain + "/" + strings.Trim(pg.Route, "/") + "/"
		}
		var esc bytes.Buffer
		xml.EscapeText(&esc, []byte(loc))
		out.WriteString("  <url><loc>" + esc.String() + "</loc></url>\n")
	}
	out.WriteString("</urlset>\n")
	return out.String()
}

// sitemap grava o sitemap.xml na raiz do build quando o settings tem
// prd.domain. Com set.Sitemap apontando para um arquivo do autor (sem a marca
// de gerado), esse arquivo é publicado como está; senão o sitemap é gerado com
// uma URL por página, e uma cópia marcada vai em res.SourceSitemap para o
// pierrot dev gravar no src. O robots.txt da raiz ganha, na última linha, "Sitemap: <url>".
func (b *builder) sitemap(layout *entities.CodeInput) {
	domain, ok, _ := sitemapDomain(b.p.Settings)
	if !ok {
		return
	}
	b.robotsSitemap(domain + "/" + sitemapFile)
	gen := sitemapXML(domain, b.p.Pages)
	doc := entities.Document(gen)
	if src, found, _ := sitemapSource(layout); found && src != "" {
		if data, err := os.ReadFile(src); err == nil && !isGeneratedSitemap(data) {
			doc = data
		} else {
			b.res.SourceSitemap = &entities.CodeOutput{Name: filepath.Base(src), Path: src, Document: entities.Document(markSitemap(gen))}
		}
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: sitemapFile, Document: doc})
}

// robotsSitemap acrescenta "Sitemap: url" no fim do robots.txt da raiz do
// build. Se o autor já escreveu uma linha Sitemap:, o arquivo fica como está.
// Sem robots.txt (set.Robots ausente), nada é criado.
func (b *builder) robotsSitemap(url string) {
	for i, o := range b.res.Outputs {
		if o.Path != "" || o.Name != "robots.txt" {
			continue
		}
		for _, line := range strings.Split(string(o.Document), "\n") {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "sitemap:") {
				return
			}
		}
		doc := string(o.Document)
		if doc != "" && !strings.HasSuffix(doc, "\n") {
			doc += "\n"
		}
		b.res.Outputs[i].Document = entities.Document(doc + "Sitemap: " + url + "\n")
		return
	}
}
