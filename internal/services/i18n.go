package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

var (
	// reI18nKey reconhece a chave sozinha: i18n.apresentacao, i18n.menu.sobre
	reI18nKey  = regexp.MustCompile(`^i18n(\.[A-Za-z0-9_-]+)+$`)
	reI18nWord = regexp.MustCompile(`\bi18n\b`)
	reLangName = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

// loadI18N lê a pasta de set.I18N (um .json por idioma) e troca as rotas do
// projeto por uma por idioma: /pt-br, /pt-br/sobre, /en, ...
func loadI18N(p *entities.Project, layout *entities.CodeInput) []entities.Diag {
	raw, ok := metaString(layout.Meta, "I18N")
	if !ok {
		return nil
	}
	at := entities.Pos{File: layout.Source, Line: 1, Col: 1}
	dir := absPath(filepath.Dir(layout.Source), raw)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []entities.Diag{{Pos: at, Msg: fmt.Sprintf("set.I18N(%q): não consegui ler a pasta de idiomas: %v", raw, err)}}
	}
	i := &entities.I18n{Dir: dir, Tables: map[string]map[string]string{}}
	var diags []entities.Diag
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		lang := strings.TrimSuffix(name, filepath.Ext(name))
		file := filepath.Join(dir, name)
		if !reLangName.MatchString(lang) {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: 1, Col: 1}, Msg: fmt.Sprintf("%q não é um nome de idioma válido (use algo como pt-br.json, en.json)", lang)})
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: 1, Col: 1}, Msg: err.Error()})
			continue
		}
		var tree map[string]any
		if err := json.Unmarshal(data, &tree); err != nil {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: lineOf(data, err), Col: 1}, Msg: "JSON inválido: " + err.Error() + " (confira vírgula sobrando no fim de um objeto)"})
			continue
		}
		table := map[string]string{}
		flattenI18n("", tree, table)
		i.Tables[lang] = table
		i.Langs = append(i.Langs, lang)
	}
	if len(i.Langs) == 0 {
		return append(diags, entities.Diag{Pos: at, Msg: fmt.Sprintf("set.I18N(%q): nenhum arquivo .json de idioma na pasta", raw)})
	}
	sort.Strings(i.Langs)
	i.Default = i.Langs[0]
	p.I18n = i
	p.Pages = i18nPages(p.Pages, i)
	return diags
}

func lineOf(data []byte, err error) int {
	if se, ok := err.(*json.SyntaxError); ok {
		return 1 + strings.Count(string(data[:min(int(se.Offset), len(data))]), "\n")
	}
	return 1
}

func flattenI18n(prefix string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			flattenI18n(join(prefix, k), x, out)
		}
	case []any:
		for n, x := range t {
			flattenI18n(join(prefix, strconv.Itoa(n)), x, out)
		}
	case string:
		out[prefix] = t
	case float64:
		out[prefix] = strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		out[prefix] = strconv.FormatBool(t)
	}
}

func join(prefix, k string) string {
	if prefix == "" {
		return k
	}
	return prefix + "." + k
}

// i18nPages multiplica as páginas pelos idiomas. O 404 também: o do idioma
// padrão fica em /404.html (o que a hospedagem entrega) e ele encaminha um
// caminho /pt-br/x para /pt-br/404.html, o 404 no idioma do visitante.
func i18nPages(pages []entities.Page, i *entities.I18n) []entities.Page {
	var out []entities.Page
	for _, pg := range pages {
		if pg.Route == "404" {
			for _, l := range i.Langs {
				q := pg
				q.Lang = l
				out = append(out, q)
			}
			continue
		}
		for _, l := range i.Langs {
			q := pg
			q.Lang = l
			if pg.Route == "/" {
				q.Route = "/" + l
			} else {
				q.Route = "/" + l + pg.Route
			}
			out = append(out, q)
		}
	}
	return out
}

// i18nKeyOf devolve a chave (sem o "i18n.") se expr for só uma chave.
func i18nKeyOf(expr string) (string, bool) {
	expr = strings.TrimSpace(expr)
	if !reI18nKey.MatchString(expr) {
		return "", false
	}
	return strings.TrimPrefix(expr, "i18n."), true
}

// i18nValue diz se a chave existe como texto no idioma, ou se é um grupo.
func i18nValue(i *entities.I18n, lang, key string) (val string, ok, group bool) {
	t := i.Tables[lang]
	if v, found := t[key]; found {
		return v, true, false
	}
	for k := range t {
		if strings.HasPrefix(k, key+".") {
			return "", false, true
		}
	}
	return "", false, false
}

// checkI18n confere, para todos os idiomas, as chaves que os templates usam.
func checkI18n(p *entities.Project, code *entities.CodeInput, n *entities.Node, expr string) []entities.Diag {
	key, ok := i18nKeyOf(expr)
	if !ok {
		return nil
	}
	if p.I18n == nil {
		return []entities.Diag{{Pos: n.Pos, Msg: expr + ": defina set.I18N(\"./i18n\") no main.pierrot para usar traduções"}}
	}
	var diags []entities.Diag
	for _, l := range p.I18n.Langs {
		_, ok, group := i18nValue(p.I18n, l, key)
		switch {
		case group:
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: fmt.Sprintf("i18n.%s é um grupo em %s.json; use uma chave dele (i18n.%s.<chave>)", key, l, key)})
		case !ok:
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: fmt.Sprintf("i18n.%s não existe em %s.json", key, l)})
		}
	}
	return diags
}

// i18nText junta o texto de todas as traduções, para o subconjunto de fontes
// incluir os caracteres de todos os idiomas.
func i18nText(i *entities.I18n) string {
	if i == nil {
		return ""
	}
	var b strings.Builder
	for _, l := range i.Langs {
		keys := make([]string, 0, len(i.Tables[l]))
		for k := range i.Tables[l] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(i.Tables[l][k])
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// pickLangJS declara L (idiomas) e D (o idioma do navegador, ou o padrão).
func pickLangJS(i *entities.I18n) string {
	langs, _ := json.Marshal(i.Langs)
	def, _ := json.Marshal(i.Default)
	return `var L=` + string(langs) + `,D=` + string(def) +
		`;for(var l of navigator.languages||[navigator.language]){l=String(l).toLowerCase();` +
		`var m=L.find(function(x){return x.toLowerCase()==l})||L.find(function(x){return x.toLowerCase().split("-")[0]==l.split("-")[0]});` +
		`if(m){D=m;break}}`
}

// langGuardJS roda no 404.html: um caminho sem idioma (/sobre) vai para o
// mesmo caminho no idioma do navegador (/pt-br/sobre). Só se o caminho já
// tem idioma o 404 é de verdade e o resto (rest) roda. Termina em "}else{";
// quem usa fecha com "}".
func langGuardJS(i *entities.I18n) string {
	return pickLangJS(i) + `var q=location.pathname;if(L.indexOf(q.split("/")[1])<0){location.replace("/"+D+q+location.search+location.hash)}else{`
}

// restoreURLJS roda no 404 de um idioma que não é o padrão: o 404.html raiz
// mandou o visitante para cá levando o caminho original em ?_p=, e aqui ele
// volta para a barra de endereço.
const restoreURLJS = `var m=/[?&]_p=([^&]*)/.exec(location.search);if(m){try{var p=decodeURIComponent(m[1]);if(/^\/(?![\/\\])/.test(p))history.replaceState(null,"",p)}catch(e){}}`

// rootRedirect é o index.html da raiz: escolhe o idioma do navegador e vai
// para /<idioma>/. Sem JS, o <noscript> leva ao idioma padrão e os links
// deixam o visitante e os buscadores escolherem.
func (b *builder) rootRedirect() {
	i := b.p.I18n
	script := pickLangJS(i) + `location.replace("/"+D+"/")`
	if b.p.Settings.GetPrd().GetTauri() {
		// o Tauri entrega este index.html para qualquer caminho desconhecido:
		// aqui mora o roteador (idioma + rotas dinâmicas), no lugar do 404.html
		script = fallbackScript(b.p.Pages, i, true)
	}
	policy := "default-src 'none';base-uri 'none';script-src " + sha256Source(script) + ";img-src data:"
	var h strings.Builder
	h.WriteString("<!doctype html><meta charset=UTF-8><meta name=viewport content=\"width=device-width,initial-scale=1\">")
	if b.cspInHeaders() {
		b.policies = append(b.policies, routePolicy{"/", policy})
	} else {
		h.WriteString(`<meta http-equiv=Content-Security-Policy content="` + policy + `">`)
	}
	h.WriteString("<link rel=icon href=data:,>")
	h.WriteString("<noscript><meta http-equiv=refresh content=\"0;url=/" + i.Default + "/\"></noscript>")
	for _, l := range i.Langs {
		h.WriteString("<a href=/" + l + "/>" + l + "</a> ")
	}
	h.WriteString("<script>" + script + "</script>")
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: "index.html", Document: entities.Document(h.String())})
}
