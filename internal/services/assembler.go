package services

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/evanw/esbuild/pkg/api"
)

//go:embed runtime/runtime.js
var runtimeJS string

type builder struct {
	rust   map[string]*entities.RustCmd // funções Rust importadas (nome local → comando)
	libSet *libSet
	p      *entities.Project
	minify bool
	res    entities.BuildResult
	diags  []entities.Diag

	envLoaded bool
	env       map[string]string
	emitted   map[string]bool
	warned    map[string]bool
	names     *nameTable
	site      *siteText
	policies  []routePolicy
}

type routePolicy struct{ route, policy string }

func Build(p *entities.Project) (*entities.BuildResult, []entities.Diag) {
	b := &builder{p: p, rust: rustLocals(p), minify: p.Settings.GetPrd().GetMinify(), emitted: map[string]bool{}, warned: map[string]bool{}}
	layout := p.Files[p.Entry]
	if layout == nil {
		return &b.res, nil
	}
	if b.minify && p.Settings.GetPrd().GetMangleNames() {
		b.names = buildNameTable(p)
	}
	if p.Settings.GetPrd().GetSelfHostFonts() {
		st := scanSiteText(p)
		b.site = &st

		if b.subsetOn() {
			if fams := googleFamilies(p); len(fams) > 0 {
				b.site.perFamily, b.site.noItalic = famText(p, b.expandedTrees(layout), st.base, fams)
			}
		}
	}
	tauri := p.Settings.GetPrd().GetTauri()
	for _, pg := range p.Pages {
		// No Tauri não há servidor: o 404.html nunca é pedido (o Tauri cai no index.html).
		if tauri && pg.Route == "404" {
			continue
		}
		b.page(layout, pg)
	}
	if p.I18n != nil {
		b.rootRedirect()
	}
	b.statics(layout)
	if tauri {
		return &b.res, b.diags
	}
	b.sitemap(layout)
	if b.cspInHeaders() {
		b.writeHeaders()
	}
	b.writeRewrites(p.Pages)
	return &b.res, b.diags
}

func (b *builder) cspInHeaders() bool {
	if b.p.Settings.GetPrd().GetTauri() {
		return false // não há servidor para mandar cabeçalhos
	}
	switch mode := strings.ToLower(b.p.Settings.GetPrd().GetCSP()); mode {
	case "headers":
		return true
	case "", "meta":
	default:
		if !b.warned["csp"] {
			b.warned["csp"] = true
			b.warn(`prd.csp %q não existe (use "meta" ou "headers"); usando "meta"`, mode)
		}
	}
	return false
}

func headerPaths(route string) []string {
	switch route {
	case "/":
		return []string{"/", "/index.html"}
	case "404":
		return []string{"/404.html"}
	}
	r := reDynSegment.ReplaceAllString(route, ":$1")
	return []string{r, r + "/"}
}

var reDynSegment = regexp.MustCompile(`\[(\w+)\]`)

func (b *builder) writeHeaders() {
	sort.Slice(b.policies, func(i, j int) bool { return b.policies[i].route < b.policies[j].route })
	var out strings.Builder
	for _, rp := range b.policies {
		for _, path := range headerPaths(rp.route) {
			out.WriteString(path + "\n  Content-Security-Policy: " + rp.policy + "\n")
		}
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: "_headers", Document: entities.Document(out.String())})
	b.warn("prd.csp = \"headers\": a política só vale em hospedagens que leem o arquivo _headers (Netlify, Cloudflare Pages); em outras as páginas ficam sem política")
}

// writeRewrites gera as regras de reescrita das rotas dinâmicas: o build grava
// uma pasta literal por rota (post/[id]/index.html), então /post/42 só resolve
// se o servidor reescrever o caminho.
func (b *builder) writeRewrites(pages []entities.Page) {
	routes := dynamicRoutes(pages)
	if len(routes) == 0 {
		return
	}
	var redirects, nginx strings.Builder
	nginx.WriteString("# Rotas dinâmicas do Pierrot: dentro do bloco server { ... }.\n# Arquivos e pastas que existem de verdade ganham da reescrita.\n")
	for _, route := range routes {
		target := route + "/index.html"
		redirects.WriteString(reDynSegment.ReplaceAllString(route, ":$1") + "  " + target + "  200\n")
		nginx.WriteString("location ~ ^" + nginxPattern(route) + "/?$ {\n    try_files $uri $uri/index.html " + target + ";\n}\n")
	}
	b.addRoot("_redirects", redirects.String())
	b.addRoot("nginx.conf", nginx.String())
}

// dynamicRoutes devolve as rotas com [param], das mais específicas (menos
// parâmetros) para as menos, que é a ordem em que devem ser testadas.
func dynamicRoutes(pages []entities.Page) []string {
	var routes []string
	for _, pg := range pages {
		if pg.Route != "/" && pg.Route != "404" && reDynSegment.MatchString(pg.Route) {
			routes = append(routes, pg.Route)
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		di, dj := len(reDynSegment.FindAllString(routes[i], -1)), len(reDynSegment.FindAllString(routes[j], -1))
		if di != dj {
			return di < dj
		}
		return routes[i] < routes[j]
	})
	return routes
}

// fallbackScript é o que faz as rotas dinâmicas funcionarem em qualquer
// hospedagem estática, inclusive sem reescrita (GitHub Pages): o 404.html
// reconhece /post/42 e manda para post/[id]/ levando o caminho original em
// ?_p=, que o runtime devolve à barra de endereço antes de ler os parâmetros.
//
// desk (Tauri) não tem 404.html por idioma para encaminhar: sem toLang, para o
// caminho desconhecido não ficar num laço de redirecionamentos.
func fallbackScript(pages []entities.Page, i18n *entities.I18n, desk bool) string {
	routes := dynamicRoutes(pages)
	guard, end, toLang := "", "", ""
	if i18n != nil {
		guard, end = langGuardJS(i18n), "}"
		// sem rota dinâmica casando, o 404 de um idioma que não é o padrão
		// fica em /<idioma>/404.html
		if !desk {
			toLang = `if(!f&&q.split("/")[1]!=` + jsString(i18n.Default) + `){location.replace("/"+q.split("/")[1]+"/404.html?_p="+encodeURIComponent(q+location.search+location.hash))}`
		}
	}
	if len(routes) == 0 {
		if guard == "" {
			return ""
		}
		return guard + "var f=0;" + toLang + end
	}
	var rules []string
	for _, route := range routes {
		rules = append(rules, "["+jsPattern(route)+`,"`+route+`/"]`)
	}
	if i18n == nil {
		return "var p=location.pathname;for(var r of[" + strings.Join(rules, ",") +
			`])if(r[0].test(p)){location.replace(r[1]+"?_p="+encodeURIComponent(p+location.search+location.hash));break}`
	}
	return guard + "var f=0,p=q;for(var r of[" + strings.Join(rules, ",") +
		`])if(r[0].test(p)){f=1;location.replace(r[1]+"?_p="+encodeURIComponent(p+location.search+location.hash));break}` + toLang + end
}

func jsPattern(route string) string {
	var out strings.Builder
	out.WriteString("/^")
	for _, seg := range routeSegments(route) {
		out.WriteString(`\/`)
		if reDynSegment.MatchString(seg) {
			out.WriteString(`[^\/]+`)
		} else {
			out.WriteString(regexp.QuoteMeta(seg))
		}
	}
	out.WriteString(`\/?$/`)
	return out.String()
}

func nginxPattern(route string) string {
	var out strings.Builder
	for _, seg := range routeSegments(route) {
		out.WriteString("/")
		if reDynSegment.MatchString(seg) {
			out.WriteString("[^/]+")
		} else {
			out.WriteString(regexp.QuoteMeta(seg))
		}
	}
	return out.String()
}

// addRoot grava um arquivo na raiz do build, a não ser que o autor já tenha
// um com o mesmo nome em assets/.
func (b *builder) addRoot(name, content string) {
	for _, o := range b.res.Outputs {
		if o.Path == "" && o.Name == name {
			b.warn("%s do projeto mantido; as reescritas das rotas dinâmicas não foram geradas", name)
			return
		}
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Document: entities.Document(content)})
}

func (b *builder) errAt(file, msg string) {
	b.diags = append(b.diags, entities.Diag{Pos: entities.Pos{File: file, Line: 1, Col: 1}, Msg: msg})
}

func (b *builder) warn(format string, a ...any) {
	b.res.Warnings = append(b.res.Warnings, fmt.Sprintf(format, a...))
}

type scriptBlock struct {
	file      *entities.CodeInput
	component bool
}

type pageCtx struct {
	ipc    bool // a página chama funções Rust (precisa do IPC do Tauri na CSP)
	lang   string
	b      *builder
	layout *entities.CodeInput
	page   *entities.CodeInput

	css     []string
	blocks  []scriptBlock
	seen    map[string]bool
	meta    map[string]string
	sawPage bool
	links   []string
}

type propVal struct {
	lit  bool
	text string
}

func (b *builder) page(layout *entities.CodeInput, pg entities.Page) {
	page := b.p.Files[pg.File]
	if page == nil {
		return
	}
	pc := &pageCtx{b: b, layout: layout, page: page, lang: pg.Lang, seen: map[string]bool{}, meta: map[string]string{}}
	pc.register(layout, false)
	tree := pc.expand(layout, layout.Template, nil)
	if !pc.sawPage {
		b.errAt(layout.Source, "o layout precisa ter <Page /> para receber as páginas")
		return
	}

	slug := routeSlug(pg.Route)
	if pg.Route == "404" && pg.Lang != "" {
		slug += "-" + pg.Lang
	}
	code := pc.joinScripts()
	status := "200"
	if pg.Route == "404" {
		status = "404"
	}
	code, tree = foldStatus(code, tree, status)
	tree = foldConstants(tree, code)

	code, fx := foldDOMEffects(code, len(pc.tsImports()) > 0, exprTexts(tree))
	if pg.Lang != "" {
		fx.target("html")["lang"] = pg.Lang
	}

	origTree := tree
	fxClasses, fxIDs := fx.names()
	var pn *pageNames
	if b.names != nil {
		pn = b.names.forPage(tree, code)
		if pn.enabled() {
			tree = pn.renameTree(tree)
			for _, m := range []map[string]string{fx.html, fx.body} {
				if c, ok := m["class"]; ok {
					m["class"] = pn.renameClassList(c)
				}
				if id, ok := m["id"]; ok {
					m["id"] = pn.id(id)
				}
			}
		}
	}

	em := newEmitter(b.dotenvJS(pg.File))
	em.omit = b.minify
	em.code = code
	em.prepare(tree, append(append([]string{}, fx.html["id"], fx.body["id"]), ""))
	em.top(tree, false)

	var js string
	if strings.TrimSpace(code) != "" || em.js.Len() > 0 || len(pc.tsImports()) > 0 {
		js = b.bundleJS(pg, slug, pc, em, code, em.js.String())
	}
	usage := collectUsage(origTree, code)
	usage.names = pn
	for _, c := range fxClasses {
		usage.classes[c] = true
	}
	for _, id := range fxIDs {
		usage.ids[id] = true
	}
	usage.staticAttrs = staticHTMLAttrs(fx.html, tree)
	css, links := b.bundleCSS(pc, usage)
	pc.links = links
	for _, m := range []map[string]string{fx.html, fx.body} {
		for _, name := range dropUnusedData(m, css) {
			if !usage.resolved[name] {
				b.warn("%s: o atributo %s não é usado por nenhum CSS ou JS da página; não foi escrito no HTML", pg.Route, name)
			}
		}
	}

	limit := b.inlineLimit()
	var jsTag, cssTag string
	var scriptSrc, styleSrc []string
	if js != "" {
		if len(js) <= limit && canInline(js, "script") {
			jsTag = "<script>" + js + "</script>"
			scriptSrc = []string{sha256Source(js)}
		} else {
			jsTag = "<script defer src=" + b.asset(js, ".js") + "></script>"
			scriptSrc = []string{"'self'"}
		}
	}
	if css != "" {
		if len(css) <= limit && canInline(css, "style") {
			cssTag = "<style>" + css + "</style>"
			styleSrc = []string{sha256Source(css)}
		} else {
			cssTag = "<link rel=stylesheet href=" + b.asset(css, ".css") + ">"
			styleSrc = []string{"'self'"}
		}
	}

	connect, imgJS, tauri := false, false, false
	if js != "" {
		connect, imgJS = jsCaps(code)
		tauri = reTauriJS.MatchString(code) || pc.ipc
	}
	var linkTags strings.Builder
	for _, l := range links {
		linkTags.WriteString("<link rel=stylesheet href=" + attrVal(l) + ">")
	}
	cssTag = linkTags.String() + cssTag

	body := em.html.String()
	// No Tauri o 404 não existe: quem recebe URLs desconhecidas é o index.html
	// (fallback do Tauri), então o roteador das rotas dinâmicas mora nele.
	deskHome := b.p.Settings.GetPrd().GetTauri() && pg.Route == "/"
	if pg.Route == "404" || deskHome {
		fb := fallbackScript(b.p.Pages, b.p.I18n, deskHome)
		if i := b.p.I18n; i != nil && pg.Lang != i.Default {
			fb = restoreURLJS
		}
		if fb != "" && canInline(fb, "script") {
			body = "<script>" + fb + "</script>" + body
			scriptSrc = append(scriptSrc, sha256Source(fb))
		}
	}
	doc := b.document(pc, tree, css, connect, imgJS, tauri, cssTag, body, jsTag, scriptSrc, styleSrc, fx, pg.Route)
	dir, name := routeFile(pg.Route)
	if i := b.p.I18n; i != nil && pg.Route == "404" && pg.Lang != i.Default {
		dir = pg.Lang
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Path: dir, Document: entities.Document(doc)})
}

func (b *builder) inlineLimit() int {
	switch l := b.p.Settings.GetPrd().GetInlineLimit(); {
	case l < 0:
		return 0
	case l == 0:
		return 1024
	default:
		return l
	}
}

func canInline(content, tag string) bool {
	low := strings.ToLower(content)
	if strings.Contains(low, "</"+tag) {
		return false
	}
	return tag != "script" || !strings.Contains(low, "<!--")
}

func (b *builder) asset(content, ext string) string {
	sum := sha256.Sum256([]byte(content))
	name := hex.EncodeToString(sum[:4]) + ext
	path := "_pierrot/" + name
	if !b.emitted[path] {
		b.emitted[path] = true
		b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Path: "_pierrot", Document: entities.Document(content)})
	}
	return "/" + path
}

func (pc *pageCtx) register(f *entities.CodeInput, component bool) {
	if pc.seen[f.Source] {
		return
	}
	pc.seen[f.Source] = true
	pc.css = append(pc.css, f.Css...)
	pc.blocks = append(pc.blocks, scriptBlock{f, component})
	if !component {
		for k, v := range f.Meta {
			if f == pc.page && (k == "Default" || k == "Fallback") {
				continue
			}
			pc.meta[k] = v
		}
	}
}

func (pc *pageCtx) joinScripts() string {
	var parts []string
	declared := map[string]string{}
	ordered := make([]scriptBlock, 0, len(pc.blocks))
	for _, bl := range pc.blocks {
		if !bl.component {
			ordered = append(ordered, bl)
		}
	}
	for _, bl := range pc.blocks {
		if bl.component {
			ordered = append(ordered, bl)
		}
	}
	for _, bl := range ordered {
		var src strings.Builder
		if !bl.component {
			for _, p := range bl.file.Props {
				t := ""
				if p.Type != "" {
					t = ": " + p.Type
				}
				fmt.Fprintf(&src, "let %s%s;\n", p.Name, t)
			}
		}
		src.WriteString(bl.file.Script)
		for _, name := range topLevelDecls(src.String()) {
			if prev, dup := declared[name]; dup && prev != bl.file.Source {
				pc.b.errAt(bl.file.Source, fmt.Sprintf("\"%s\" já foi declarado em %s; os scripts da página compartilham o mesmo escopo, renomeie um deles", name, rel(pc.b.p.Root, []string{prev})[0]))
			}
			declared[name] = bl.file.Source
		}
		if s := strings.TrimSpace(src.String()); s != "" {
			parts = append(parts, s)
		}
	}
	code := strings.Join(parts, "\n")
	code = replaceDotenv(code, pc.b.getEnv(), pc.b.noteEnv, func(name string) {
		pc.b.errAt(pc.page.Source, fmt.Sprintf("get.Dotenv(%q): variável não existe no arquivo .env", name))
	})
	out, err := injectAwait(code)
	if err != nil {
		pc.b.errAt(pc.page.Source, err.Error())
		return code
	}
	return out
}

var reUnresolved = regexp.MustCompile(`^Could not resolve "([^"./][^"]*\.(?:ts|mjs|js))"`)

func (pc *pageCtx) tsImports() []string {
	var out []string
	seen := map[string]bool{}
	for _, bl := range pc.blocks {
		for _, s := range bl.file.Scripts {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func (pc *pageCtx) expand(file *entities.CodeInput, nodes []*entities.Node, props map[string]propVal) []*entities.Node {
	repl := replMap(props)
	var out []*entities.Node
	for _, n := range nodes {
		switch n.Kind {
		case entities.NodeText:
			c := *n
			out = append(out, &c)

		case entities.NodeInterp:
			if key, ok := i18nKeyOf(n.Text); ok && pc.b.p.I18n != nil {
				out = append(out, &entities.Node{Kind: entities.NodeText, Text: html.EscapeString(pc.i18n(key, n.Pos)), Pos: n.Pos})
				continue
			}
			if pv, ok := props[n.Text]; ok {
				if pv.lit {
					out = append(out, &entities.Node{Kind: entities.NodeText, Text: html.EscapeString(pv.text), Pos: n.Pos})
				} else {
					out = append(out, &entities.Node{Kind: entities.NodeInterp, Text: pv.text, Pos: n.Pos})
				}
				continue
			}
			c := *n
			c.Text = replaceIdents(n.Text, repl)
			out = append(out, &c)

		case entities.NodeElement:
			c := *n
			c.Attrs = pc.langHref(n.Tag, substAttrs(pc.i18nAttrs(n.Attrs), props, repl))
			c.Children = pc.expand(file, n.Children, props)
			out = append(out, &c)

		case entities.NodeIf, entities.NodeFor:
			c := *n
			c.Text = replaceIdents(n.Text, repl)
			c.Children = pc.expand(file, n.Children, props)
			c.Else = pc.expand(file, n.Else, props)
			out = append(out, &c)

		case entities.NodeComponent:
			out = append(out, pc.component(file, n, props, repl)...)
		}
	}
	return out
}

func (pc *pageCtx) component(file *entities.CodeInput, n *entities.Node, props map[string]propVal, repl map[string]string) []*entities.Node {
	if n.Tag == "Page" {
		pc.sawPage = true
		pc.register(pc.page, false)
		return pc.expand(pc.page, pc.page.Template, nil)
	}
	var target *entities.CodeInput
	for _, imp := range file.Imports {
		if imp.Name == n.Tag {
			target = pc.b.p.Files[imp.Path]
		}
	}
	if target == nil {
		return nil
	}
	pc.register(target, true)

	passed := map[string]propVal{}
	var events []entities.Attr
	for _, a := range pc.i18nAttrs(n.Attrs) {
		if a.Kind == entities.AttrEvent {
			a.Expr = replaceIdents(a.Expr, repl)
			events = append(events, a)
			continue
		}
		passed[a.Name] = attrToProp(a, props, repl)
	}
	inner := map[string]propVal{}
	for _, pr := range target.Props {
		if v, ok := passed[pr.Name]; ok {
			inner[pr.Name] = v
		} else {
			inner[pr.Name] = propVal{lit: true}
		}
	}
	out := pc.expand(target, target.Template, inner)
	if len(events) > 0 {
		out = pc.forwardEvents(n, out, events)
	}
	return out
}

// forwardEvents liga os @eventos passados a um componente (<Card @click={f("x")} />)
// aos elementos raiz dele, já que o componente é expandido no lugar da tag.
func (pc *pageCtx) forwardEvents(n *entities.Node, nodes []*entities.Node, events []entities.Attr) []*entities.Node {
	found := false
	for i, r := range nodes {
		if r.Kind != entities.NodeElement {
			continue
		}
		found = true
		c := *r
		c.Attrs = append(append([]entities.Attr(nil), r.Attrs...), events...)
		nodes[i] = &c
	}
	if !found {
		pc.b.diags = append(pc.b.diags, entities.Diag{Pos: n.Pos, Msg: "<" + n.Tag + " /> não tem um elemento raiz para receber @" + events[0].Name})
	}
	return nodes
}

// i18n devolve a tradução de uma chave no idioma da página.
func (pc *pageCtx) i18n(key string, pos entities.Pos) string {
	lang := pc.lang
	if lang == "" {
		lang = pc.b.p.I18n.Default
	}
	v, ok, _ := i18nValue(pc.b.p.I18n, lang, key)
	if !ok {
		pc.b.diags = append(pc.b.diags, entities.Diag{Pos: pos, Msg: "i18n." + key + " não existe em " + lang + ".json"})
	}
	return v
}

// i18nAttrs troca ${i18n.chave} nos atributos pelo texto do idioma da página.
func (pc *pageCtx) i18nAttrs(attrs []entities.Attr) []entities.Attr {
	if pc.b.p.I18n == nil {
		return attrs
	}
	var out []entities.Attr
	for idx, a := range attrs {
		na, changed := a, false
		switch a.Kind {
		case entities.AttrInterp:
			var parts []entities.Part
			for _, p := range a.Parts {
				if key, ok := i18nKeyOf(p.Text); ok && p.Expr {
					p = entities.Part{Text: pc.i18n(key, a.Pos)}
					changed = true
				}
				if n := len(parts); n > 0 && !p.Expr && !parts[n-1].Expr {
					parts[n-1].Text += p.Text
				} else {
					parts = append(parts, p)
				}
			}
			if changed {
				na.Parts, na.Kind = parts, entities.AttrStatic
				for _, p := range parts {
					if p.Expr {
						na.Kind = entities.AttrInterp
					}
				}
			}
		case entities.AttrExpr:
			if key, ok := i18nKeyOf(a.Expr); ok {
				na.Parts, na.Kind, na.Expr, changed = []entities.Part{{Text: pc.i18n(key, a.Pos)}}, entities.AttrStatic, "", true
			}
		}
		if changed && out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		if changed {
			out[idx] = na
		}
	}
	if out == nil {
		return attrs
	}
	return out
}

func replMap(props map[string]propVal) map[string]string {
	m := make(map[string]string, len(props))
	for k, v := range props {
		if v.lit {
			m[k] = jsString(v.text)
		} else {
			m[k] = "(" + v.text + ")"
		}
	}
	return m
}

func substParts(parts []entities.Part, props map[string]propVal, repl map[string]string) []entities.Part {
	var out []entities.Part
	push := func(p entities.Part) {
		if n := len(out); n > 0 && !p.Expr && !out[n-1].Expr {
			out[n-1].Text += p.Text
			return
		}
		out = append(out, p)
	}
	for _, p := range parts {
		if !p.Expr {
			push(p)
			continue
		}
		if pv, ok := props[p.Text]; ok && pv.lit {
			push(entities.Part{Text: pv.text})
			continue
		}
		push(entities.Part{Expr: true, Text: replaceIdents(p.Text, repl)})
	}
	return out
}

func substAttrs(attrs []entities.Attr, props map[string]propVal, repl map[string]string) []entities.Attr {
	if len(props) == 0 {
		return attrs
	}
	out := make([]entities.Attr, len(attrs))
	for i, a := range attrs {
		switch a.Kind {
		case entities.AttrInterp:
			a.Parts = substParts(a.Parts, props, repl)
			a.Kind = entities.AttrStatic
			for _, p := range a.Parts {
				if p.Expr {
					a.Kind = entities.AttrInterp
				}
			}
		case entities.AttrExpr, entities.AttrEvent:
			a.Expr = replaceIdents(a.Expr, repl)
		case entities.AttrBind:
			a.Expr = bindTarget(a.Expr, props)
		}
		out[i] = a
	}
	return out
}

// bindTarget troca, em @bind={prop}, a prop pela variável que a página passou
// (valor={nome} faz @bind={valor} virar @bind={nome}). Aceita prop.campo.
func bindTarget(expr string, props map[string]propVal) string {
	head, rest := expr, ""
	if dot := strings.IndexByte(expr, '.'); dot >= 0 {
		head, rest = expr[:dot], expr[dot:]
	}
	if pv, ok := props[head]; ok && !pv.lit && reIdentPath.MatchString(pv.text) {
		return pv.text + rest
	}
	return expr
}

func attrToProp(a entities.Attr, parent map[string]propVal, repl map[string]string) propVal {
	switch a.Kind {
	case entities.AttrStatic:
		return propVal{lit: true, text: a.Literal()}
	case entities.AttrExpr:
		if pv, ok := parent[a.Expr]; ok {
			return pv
		}
		return propVal{text: replaceIdents(a.Expr, repl)}
	}
	parts := substParts(a.Parts, parent, repl)
	var lit strings.Builder
	var js []string
	allLit := true
	for _, p := range parts {
		if p.Expr {
			allLit = false
			js = append(js, "String("+p.Text+")")
		} else {
			lit.WriteString(p.Text)
			js = append(js, jsString(p.Text))
		}
	}
	if allLit {
		return propVal{lit: true, text: lit.String()}
	}
	return propVal{text: `(""+` + strings.Join(js, "+") + ")"}
}

var reRealAsync = regexp.MustCompile(`\bawait\b|\.then\s*\(|\bfetch\s*\(|\bPromise\b`)

var reAsyncCode = regexp.MustCompile(`\basync\b|\bawait\b|\bPromise\b|\.then\s*\(|\bfetch\s*\(|\$sl\(|\$ts\(`)

var reEmptyIIFE = regexp.MustCompile(`^\s*\(\(\)\s*=>\s*\{\s*\}\)\(\);?\s*$`)

func (b *builder) bundleJS(pg entities.Page, slug string, pc *pageCtx, em *emitter, code, bindings string) string {
	used := map[string]bool{}
	i18nOn := b.p.I18n != nil
	if len(b.rust) > 0 {
		dev := b.p.Settings.GetPrd().Dev
		code = rewriteRustCalls(code, b.rust, used, dev)
		bindings = rewriteRustCalls(bindings, b.rust, used, dev)
		pc.ipc = used["tInvoke as $ti"] || used["tGuard as $tg"]
	}
	code = rewriteAPIsLang(code, used, i18nOn)
	bindings = rewriteAPIsLang(bindings, used, i18nOn)

	asyncTop := false
	if strings.TrimSpace(bindings) != "" && reRealAsync.MatchString(strings.NewReplacer("await $sl(", "", "await $ts(", "").Replace(code)) {
		code, asyncTop = wrapTopLevelAsync(code)
	}

	lean := em.leanJS()
	useLean := lean != "" && !used["tSleep as $ts"] && !used["tInvoke as $ti"] && !used["tGuard as $tg"] && !asyncTop
	if useLean {
		bindings = rewriteAPIsLang(lean, used, i18nOn)
		if used["sleep as $sl"] {
			delete(used, "sleep as $sl")
			code = em.leanSleep() + "\n" + code
		}
	}
	hasBind := strings.TrimSpace(bindings) != "" && !useLean
	needCfg := used["gParam as $gm"] || used["gStatus as $gs"] || (i18nOn && used["cRedirect as $cr"])

	if hasBind {
		for _, n := range []string{"update as $s", "bindText as $bt", "bindAttr as $ba", "on as $on",
			"bindValue as $bv", "block as $bl", "h as $h", "ev as $ev", "bnd as $bn", "t as $t", "tv as $tv", "v as $v"} {
			used[n] = true
		}
	}
	if hasBind && asyncTop {
		used["after as $aw"] = true
	}
	if needCfg {
		used["init as $i"] = true
	}
	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	sort.Strings(names)

	var entry strings.Builder
	if len(names) > 0 {
		fmt.Fprintf(&entry, "import {%s} from \"pierrot:runtime\";\n", strings.Join(names, ","))
	}
	for _, ts := range pc.tsImports() {
		fmt.Fprintf(&entry, "import %s;\n", jsString(esbuildSpec(ts)))
	}
	if needCfg {
		status := "200"
		if pg.Route == "404" {
			status = "404"
		}
		cfg := map[string]any{"status": status, "route": routeSegments(pg.Route)}
		if i18nOn {
			lang := pg.Lang
			if lang == "" {
				lang = b.p.I18n.Default
			}
			cfg["lang"], cfg["langs"] = lang, b.p.I18n.Langs
		}
		routeCfg, _ := json.Marshal(cfg)
		fmt.Fprintf(&entry, "$i(%s);\n", routeCfg)
	}
	fmt.Fprintf(&entry, "%s\n%s\n", code, bindings)
	if hasBind {
		entry.WriteString("$s();\n")
	}

	res := api.Build(api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   entry.String(),
			ResolveDir: b.p.Root,
			Sourcefile: slug + ".entry.ts",
			Loader:     api.LoaderTS,
		},
		Bundle:            true,
		Write:             false,
		Outdir:            "out",
		Format:            api.FormatIIFE,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2022,
		Charset:           api.CharsetUTF8,
		MinifyWhitespace:  b.minify,
		MinifyIdentifiers: b.minify,
		MinifySyntax:      b.minify,
		TreeShaking:       api.TreeShakingTrue,
		LegalComments:     api.LegalCommentsNone,
		LogLevel:          api.LogLevelSilent,
		Plugins:           []api.Plugin{runtimePlugin(), libPlugin(b.libs())},
		Define:            map[string]string{"__ASYNC__": strconv.FormatBool(reAsyncCode.MatchString(code + "\n" + bindings))},
	})
	for _, m := range res.Errors {
		pos := entities.Pos{File: pg.File, Line: 1, Col: 1}
		if m.Location != nil {
			pos = entities.Pos{File: m.Location.File, Line: m.Location.Line, Col: m.Location.Column + 1}
		}
		text := m.Text
		if q := reUnresolved.FindStringSubmatch(text); q != nil {
			text += fmt.Sprintf(` (se %q é um arquivo seu, escreva "./%s": sem o "./" ele é tratado como pacote do npm)`, q[1], q[1])
		}
		b.diags = append(b.diags, entities.Diag{Pos: pos, Msg: "JS: " + text})
	}
	var js string
	for _, f := range res.OutputFiles {
		switch filepath.Ext(f.Path) {
		case ".js":
			js = strings.TrimSpace(string(f.Contents))
		case ".css":
			pc.css = append(pc.css, "\x00"+string(f.Contents))
		}
	}
	if js == "" || reEmptyIIFE.MatchString(js) {
		return ""
	}
	return js
}

func (b *builder) libs() *libSet {
	if b.libSet == nil {
		b.libSet = loadLibs(b.p.Root, b.p.Settings)
	}
	return b.libSet
}

func runtimePlugin() api.Plugin {
	return api.Plugin{
		Name: "pierrot-runtime",
		Setup: func(pb api.PluginBuild) {
			pb.OnResolve(api.OnResolveOptions{Filter: `^pierrot:runtime$`}, func(api.OnResolveArgs) (api.OnResolveResult, error) {
				return api.OnResolveResult{Path: "runtime.js", Namespace: "pierrot"}, nil
			})
			pb.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "pierrot"}, func(api.OnLoadArgs) (api.OnLoadResult, error) {
				src := runtimeJS
				return api.OnLoadResult{Contents: &src, Loader: api.LoaderJS}, nil
			})
		},
	}
}

func (b *builder) bundleCSS(pc *pageCtx, u *cssUsage) (string, []string) {
	var all strings.Builder
	seen := map[string]bool{}
	for _, f := range pc.css {
		if strings.HasPrefix(f, "\x00") {
			all.WriteString(f[1:] + "\n")
			continue
		}
		if seen[f] {
			continue
		}
		seen[f] = true
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		all.WriteString(string(data) + "\n")
	}
	css := all.String()
	if strings.TrimSpace(css) == "" {
		return "", nil
	}
	css = purgeCSS(hoistImports(css), u)
	css = pruneFontImports(css, u.extra)
	for _, f := range unloadedFonts(css) {
		if !b.warned[f] {
			b.warned[f] = true
			b.warn("a fonte %q é usada no CSS, mas não é carregada (nem @font-face, nem Google Fonts); o navegador usa a próxima da lista", f)
		}
	}
	if b.p.Settings.GetPrd().GetSelfHostFonts() {
		css = b.selfHostFonts(css, u.text+"\n"+u.extra+"\n"+css)
	}
	css, links := extractImportLinks(css)
	css = optimizeVars(css, u.extra)
	css = u.names.renameCSS(css)
	css = mergeIdenticalRules(css)
	res := api.Transform(css, api.TransformOptions{
		Loader:           api.LoaderCSS,
		MinifyWhitespace: b.minify,
		MinifySyntax:     b.minify,
		LogLevel:         api.LogLevelSilent,
	})
	for _, m := range res.Errors {
		b.diags = append(b.diags, entities.Diag{Pos: entities.Pos{File: "css", Line: 1, Col: 1}, Msg: "CSS: " + m.Text})
	}
	return strings.TrimSpace(string(res.Code)), links
}

func attrVal(v string) string {
	if reUnquoted.MatchString(v) {
		return v
	}
	return `"` + html.EscapeString(v) + `"`
}

func (b *builder) document(pc *pageCtx, tree []*entities.Node, css string, connect, imgJS, tauri bool, cssTag, body, jsTag string, scriptSrc, styleSrc []string, fx domEffects, route string) string {
	var h strings.Builder
	charset := "UTF-8"
	if v, ok := metaString(pc.meta, "Charset"); ok {
		charset = v
	}
	icon := ""
	if v, ok := metaString(pc.meta, "Icon"); ok {
		if _, err := os.Stat(absPath(filepath.Dir(pc.layout.Source), v)); err == nil {
			icon = b.assetURL(pc.layout, v)
		}
	}
	policy := buildCSP(cspInput{tree: tree, css: css, connect: connect, tauri: tauri, connectSrc: b.p.Settings.GetPrd().ConnectSrc, imgJS: imgJS, icon: icon != "", noIcon: icon == "", cssLinks: pc.links, scriptSrc: scriptSrc, styleSrc: styleSrc})

	h.WriteString("<!doctype html>")
	if len(fx.html) > 0 {
		h.WriteString("<html" + attrsHTML(fx.html) + ">")
	}
	h.WriteString("<meta charset=" + attrVal(charset) + ">")
	h.WriteString(`<meta name=viewport content="width=device-width,initial-scale=1">`)
	if b.cspInHeaders() {
		b.policies = append(b.policies, routePolicy{route, policy})
	} else {
		h.WriteString(`<meta http-equiv=Content-Security-Policy content="` + policy + `">`)
	}
	if v, ok := metaString(pc.meta, "Title"); ok {
		h.WriteString("<title>" + html.EscapeString(v) + "</title>")
	}
	if v, ok := metaString(pc.meta, "Description"); ok {
		h.WriteString("<meta name=description content=" + attrVal(v) + ">")
	}
	if icon != "" {
		h.WriteString("<link rel=icon href=" + attrVal(icon) + ">")
	}
	if icon == "" {
		h.WriteString("<link rel=icon href=data:,>")
	}
	h.WriteString(cssTag)
	if len(fx.body) > 0 {
		h.WriteString("<body" + attrsHTML(fx.body) + ">")
	}
	h.WriteString(body)
	h.WriteString(jsTag)
	return h.String()
}

func (b *builder) assetURL(layout *entities.CodeInput, v string) string {
	abs := absPath(filepath.Dir(layout.Source), v)
	r, err := filepath.Rel(b.p.SrcDir, abs)
	if err != nil || strings.HasPrefix(r, "..") {
		return ""
	}
	return "/" + filepath.ToSlash(r)
}

func metaString(meta map[string]string, key string) (string, bool) {
	raw, ok := meta[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return "", false
	}
	return s, true
}

func (b *builder) statics(layout *entities.CodeInput) {
	copyFile := func(src, destDir, destName string) {
		data, err := os.ReadFile(src)
		if err != nil {
			b.warn("arquivo não encontrado: %s", rel(b.p.Root, []string{src})[0])
			return
		}
		if b.minify {
			switch strings.ToLower(filepath.Ext(destName)) {
			case ".svg":
				data = minifySVG(data)
			case ".png":
				data = recompressPNG(data)
			}
		}
		b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: destName, Path: destDir, Document: data})
	}
	layoutDir := filepath.Dir(layout.Source)
	skip := map[string]bool{}
	if v, ok := metaString(layout.Meta, "Robots"); ok {
		copyFile(absPath(layoutDir, v), "", "robots.txt")
		skip[absPath(layoutDir, v)] = true
	}
	if src, found, _ := sitemapSource(layout); found && src != "" {
		skip[src] = true
	}
	if v, ok := metaString(layout.Meta, "Llms"); ok {
		copyFile(absPath(layoutDir, v), "", "llms.txt")
		skip[absPath(layoutDir, v)] = true
	}
	assets := filepath.Join(b.p.SrcDir, "assets")
	envFile := ""
	if d := b.p.Settings.GetDev().GetDotenv(); d != "" {
		envFile = absPath(b.p.Root, d)
	}
	filepath.WalkDir(assets, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || skip[path] {
			return nil
		}
		if path == envFile || strings.HasPrefix(d.Name(), ".env") {
			b.warn("assets/%s não foi copiado para o build: arquivos .env nunca são publicados", d.Name())
			return nil
		}
		r, _ := filepath.Rel(b.p.SrcDir, filepath.Dir(path))
		copyFile(path, filepath.ToSlash(r), d.Name())
		return nil
	})
	if v, ok := metaString(layout.Meta, "Icon"); ok {
		if u := b.assetURL(layout, v); u != "" {
			if _, err := os.Stat(absPath(layoutDir, v)); err != nil {
				b.warn("set.Icon(%q): arquivo não encontrado, a página fica sem ícone", v)
			}
		}
	}
}

func routeFile(route string) (dir, name string) {
	if route == "/" {
		return "", "index.html"
	}
	if route == "404" {
		return "", "404.html"
	}
	return strings.Trim(route, "/"), "index.html"
}

var reNonAlnum = regexp.MustCompile(`[^A-Za-z0-9]+`)

func routeSlug(route string) string {
	if route == "/" {
		return "index"
	}
	return strings.Trim(reNonAlnum.ReplaceAllString(route, "-"), "-")
}

func routeSegments(route string) []string {
	segs := []string{}
	if route == "/" || route == "404" {
		return segs
	}
	for _, s := range strings.Split(strings.Trim(route, "/"), "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	return segs
}

var reSecretName = regexp.MustCompile(`(?i)SECRET|TOKEN|PASSWORD|PRIVATE|KEY`)

func (b *builder) getEnv() map[string]string {
	if b.envLoaded {
		return b.env
	}
	b.envLoaded = true
	b.env = map[string]string{}
	path := b.p.Settings.GetDev().GetDotenv()
	if path == "" {
		return b.env
	}
	data, err := os.ReadFile(absPath(b.p.Root, path))
	if err != nil {
		b.errAt(b.p.Entry, "dev.dotenv aponta para "+path+" mas o arquivo não pôde ser lido")
		return b.env
	}
	b.env = ParseDotenv(string(data))
	return b.env
}

// noteEnv avisa uma vez por variável quando o nome parece segredo: o valor de
// get.Dotenv vai escrito no JS publicado e qualquer visitante consegue lê-lo.
func (b *builder) noteEnv(name string) {
	key := "env:" + name
	if b.warned[key] || !reSecretName.MatchString(name) {
		return
	}
	b.warned[key] = true
	b.warn("get.Dotenv(%q): o valor fica escrito no JS publicado e qualquer visitante consegue lê-lo; o nome parece um segredo (SECRET, TOKEN, PASSWORD, PRIVATE ou KEY)", name)
}

func (b *builder) dotenvJS(file string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, "get.Dotenv(") {
			return s
		}
		return replaceDotenv(s, b.getEnv(), b.noteEnv, func(name string) {
			b.errAt(file, fmt.Sprintf("get.Dotenv(%q): variável não existe no arquivo .env", name))
		})
	}
}

func init() {

	if !strings.Contains(runtimeJS, "export const init") {
		panic("runtime.js embutido está vazio ou inválido")
	}
}

// langHref coloca o idioma da página na frente dos links internos de <a>
// (href="/sobre" vira "/pt-br/sobre"). Links que já começam com um idioma
// (o seletor de idioma), com extensão (arquivos) ou externos ficam como estão.
func (pc *pageCtx) langHref(tag string, attrs []entities.Attr) []entities.Attr {
	i18n := pc.b.p.I18n
	if i18n == nil || !strings.EqualFold(tag, "a") {
		return attrs
	}
	lang := pc.lang
	if lang == "" {
		lang = i18n.Default
	}
	var out []entities.Attr
	for idx, a := range attrs {
		if !strings.EqualFold(a.Name, "href") || (a.Kind != entities.AttrStatic && a.Kind != entities.AttrInterp) || len(a.Parts) == 0 || a.Parts[0].Expr {
			continue
		}
		first := a.Parts[0].Text
		if !strings.HasPrefix(first, "/") || strings.HasPrefix(first, "//") || strings.HasPrefix(first, "/\\") {
			continue
		}
		if hrefHasLang(i18n.Langs, first) || (len(a.Parts) == 1 && hrefIsFile(first)) {
			continue
		}
		if out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		parts := append([]entities.Part(nil), a.Parts...)
		parts[0].Text = "/" + lang + first
		a.Parts = parts
		out[idx] = a
	}
	if out == nil {
		return attrs
	}
	return out
}

// hrefHasLang diz se o caminho já começa com um dos idiomas (/en, /en/x, /en?a).
func hrefHasLang(langs []string, p string) bool {
	seg := strings.TrimPrefix(p, "/")
	if k := strings.IndexAny(seg, "/?#"); k >= 0 {
		seg = seg[:k]
	}
	for _, l := range langs {
		if seg == l {
			return true
		}
	}
	return false
}

// hrefIsFile: o último trecho do caminho tem extensão (/assets/a.pdf).
func hrefIsFile(p string) bool {
	if k := strings.IndexAny(p, "?#"); k >= 0 {
		p = p[:k]
	}
	last := p[strings.LastIndex(p, "/")+1:]
	return strings.Contains(last, ".")
}

// ParseDotenv lê o formato KEY=valor de um .env (aceita `export`, comentários
// com # e valores entre aspas).
func ParseDotenv(data string) map[string]string {
	env := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		env[strings.TrimSpace(k)] = v
	}
	return env
}
