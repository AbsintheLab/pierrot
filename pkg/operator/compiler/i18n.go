package compiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var (
	reI18nKey  = regexp.MustCompile(`^i18n(\.[A-Za-z0-9_-]+)+$`)
	reI18nWord = regexp.MustCompile(`\bi18n\b`)
	reLangName = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

// loadI18N reads the folder given to set.I18N, relative to the layout. Each
// .json file named after a language tag (pt-br.json, en.json) becomes a
// translation table; other files are ignored, and a file with a bad name or
// invalid JSON is reported at its own line. Nested objects and arrays turn
// into dotted keys (menu.about, steps.0), and numbers and booleans become
// text. Languages are sorted and the first one is the default. Finally the
// project's routes are replaced by one copy per language, see i18nPages.
func loadI18N(p *entities.Project, layout *entities.CodeInput) []entities.Diag {
	raw, ok := metaString(layout.Meta, "I18N")
	if !ok {
		return nil
	}
	at := entities.Pos{File: layout.Source, Line: 1, Col: 1}
	dir := absPath(filepath.Dir(layout.Source), raw)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []entities.Diag{diagAt(at, errors.I18nDir(raw, err))}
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
			diags = append(diags, diagAt(entities.Pos{File: file, Line: 1, Col: 1}, errors.I18nLangName(lang)))
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			diags = append(diags, diagAt(entities.Pos{File: file, Line: 1, Col: 1}, err))
			continue
		}
		var tree map[string]any
		if err := json.Unmarshal(data, &tree); err != nil {
			diags = append(diags, diagAt(entities.Pos{File: file, Line: lineOf(data, err), Col: 1}, errors.I18nJSON(err)))
			continue
		}
		table := map[string]string{}
		flattenI18n("", tree, table)
		i.Tables[lang] = table
		i.Langs = append(i.Langs, lang)
	}
	if len(i.Langs) == 0 {
		return append(diags, diagAt(at, errors.I18nEmpty(raw)))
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

// i18nPages repeats every page once per language under /<lang>, so "/"
// becomes /pt-br and /about becomes /pt-br/about. The 404 page is repeated
// too but keeps the route "404": the copy of the default language is written
// to /404.html, the file hosts actually serve, and the builder gives it a
// script that sends a missing /en/... path to /en/404.html, so visitors get
// the 404 page in their own language.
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

func i18nKeyOf(expr string) (string, bool) {
	expr = strings.TrimSpace(expr)
	if !reI18nKey.MatchString(expr) {
		return "", false
	}
	return strings.TrimPrefix(expr, "i18n."), true
}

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

func checkI18n(p *entities.Project, n *entities.Node, expr string) []entities.Diag {
	key, ok := i18nKeyOf(expr)
	if !ok {
		return nil
	}
	if p.I18n == nil {
		return []entities.Diag{diagAt(n.Pos, errors.I18nNotSet(expr))}
	}
	var diags []entities.Diag
	for _, l := range p.I18n.Langs {
		_, ok, group := i18nValue(p.I18n, l, key)
		switch {
		case group:
			diags = append(diags, diagAt(n.Pos, errors.I18nGroup(key, l)))
		case !ok:
			diags = append(diags, diagAt(n.Pos, errors.I18nMissingKey(key, l)))
		}
	}
	return diags
}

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

func pickLangJS(i *entities.I18n) string {
	langs, _ := json.Marshal(i.Langs)
	def, _ := json.Marshal(i.Default)
	return `var L=` + string(langs) + `,D=` + string(def) +
		`;for(var l of navigator.languages||[navigator.language]){l=String(l).toLowerCase();` +
		`var m=L.find(function(x){return x.toLowerCase()==l})||L.find(function(x){return x.toLowerCase().split("-")[0]==l.split("-")[0]});` +
		`if(m){D=m;break}}`
}

// langGuardJS is the beginning of the script of the root 404.html of an i18n
// site. A path without a language (/about) is sent to the same path in the
// visitor's language (/pt-br/about), chosen by pickLangJS. Only a path that
// already has a language is a real 404, and the caller appends the code for
// that case: the returned text ends with "}else{", so the caller has to close
// it with "}".
func langGuardJS(i *entities.I18n) string {
	return pickLangJS(i) + `var q=location.pathname;if(L.indexOf(q.split("/")[1])<0){location.replace("/"+D+q+location.search+location.hash)}else{`
}

// restoreURLJS runs on the 404 page of a language other than the default. The
// root 404.html sent the visitor there with the original path in ?_p=, and
// this puts that path back in the address bar, but only if it is a path on
// the same site.
const restoreURLJS = `var m=/[?&]_p=([^&]*)/.exec(location.search);if(m){try{var p=decodeURIComponent(m[1]);if(/^\/(?![\/\\])/.test(p))history.replaceState(null,"",p)}catch(e){}}`

// rootRedirect writes the root index.html of an i18n site, which has no
// content of its own. A small script picks the visitor's language (an exact
// match in navigator.languages first, then the same primary language, then
// the default) and replaces the URL with /<lang>/. Without JavaScript a
// <noscript> refresh goes to the default language, and plain links to every
// language let crawlers find all of them. The page carries its own CSP, which
// allows only that script, by hash.
func (b *builder) rootRedirect() {
	i := b.p.I18n
	script := pickLangJS(i) + `location.replace("/"+D+"/")`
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
