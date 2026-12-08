package compiler

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/evanw/esbuild/pkg/api"
)

// runtimeJS is the browser runtime (reactive bindings, get.*, client.Redirect,
// time.Sleep) that esbuild bundles into the JavaScript of each page. Pages
// import only the functions they use from it, through the virtual module
// pierrot:runtime, and tree shaking drops the rest.
//
//go:embed runtime.js
var runtimeJS string

type builder struct {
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

// Build produces every file of the site, in memory, from a loaded and checked
// project. Before the pages it prepares what the whole project shares: the
// short names for classes and ids when minify and mangleNames are on, and the
// text of the site that font subsetting needs. Then each route is built on its
// own (see page), followed by the root language redirect of an i18n site, the
// static files (assets, robots.txt, llms.txt), the sitemap, the _headers file
// when the CSP goes in headers, and the rewrite rules for dynamic routes.
// Problems are returned as diagnostics; warnings go into the result.
func Build(p *entities.Project) (*entities.BuildResult, []entities.Diag) {
	b := &builder{p: p, minify: p.Settings.GetPrd().GetMinify(), emitted: map[string]bool{}, warned: map[string]bool{}}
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
	for _, pg := range p.Pages {
		b.page(layout, pg)
	}
	if p.I18n != nil {
		b.rootRedirect()
	}
	b.statics(layout)
	b.sitemap(layout)
	if b.cspInHeaders() {
		b.writeHeaders()
	}
	b.writeRewrites(p.Pages)
	return &b.res, b.diags
}

func (b *builder) cspInHeaders() bool {
	switch mode := strings.ToLower(b.p.Settings.GetPrd().GetCSP()); mode {
	case "headers":
		return true
	case "", "meta":
	default:
		if !b.warned["csp"] {
			b.warned["csp"] = true
			b.warn(errors.UnknownCSPMode(mode))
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
	b.warn(errors.CSPHeadersOnly())
}

// writeRewrites writes the rewrite rules dynamic routes need. The build has a
// real folder per route (post/[id]/index.html), so /post/42 only reaches it
// when the server rewrites the path. _redirects uses the format of Netlify and
// Cloudflare Pages, and nginx.conf has location blocks to paste inside a
// server block, where real files and folders still win over the rewrite.
// Routes go from the most specific, with fewer parameters, to the least. A
// file with the same name in assets/ is kept, and the generated one is skipped
// with a warning.
func (b *builder) writeRewrites(pages []entities.Page) {
	routes := dynamicRoutes(pages)
	if len(routes) == 0 {
		return
	}
	var redirects, nginx strings.Builder
	nginx.WriteString("# Pierrot's dynamic routes: put this inside the server { ... } block.\n# Files and folders that really exist take precedence over the rewrite.\n")
	for _, route := range routes {
		target := route + "/index.html"
		redirects.WriteString(reDynSegment.ReplaceAllString(route, ":$1") + "  " + target + "  200\n")
		nginx.WriteString("location ~ ^" + nginxPattern(route) + "/?$ {\n    try_files $uri $uri/index.html " + target + ";\n}\n")
	}
	b.addRoot("_redirects", redirects.String())
	b.addRoot("nginx.conf", nginx.String())
}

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

// fallbackScript makes dynamic routes work on any static host, even one
// without rewrites such as GitHub Pages. It runs at the top of 404.html: when
// the path matches a dynamic route (/post/42), the visitor is sent to the real
// folder (/post/[id]/) with the original path in ?_p=, and the runtime of that
// page puts the original URL back in the address bar before reading the
// parameters. On an i18n site it also sends a path without a language to the
// visitor's language, and a missing path of another language to the 404 page
// of that language.
func fallbackScript(pages []entities.Page, i18n *entities.I18n) string {
	routes := dynamicRoutes(pages)
	guard, end, toLang := "", "", ""
	if i18n != nil {
		guard, end = langGuardJS(i18n), "}"

		toLang = `if(!f&&q.split("/")[1]!=` + jsString(i18n.Default) + `){location.replace("/"+q.split("/")[1]+"/404.html?_p="+encodeURIComponent(q+location.search+location.hash))}`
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

func (b *builder) addRoot(name, content string) {
	for _, o := range b.res.Outputs {
		if o.Path == "" && o.Name == name {
			b.warn(errors.RootFileKept(name))
			return
		}
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Document: entities.Document(content)})
}

func (b *builder) errAt(file string, err error) {
	b.diags = append(b.diags, diagAt(entities.Pos{File: file, Line: 1, Col: 1}, err))
}

func (b *builder) warn(err error) {
	b.res.Warnings = append(b.res.Warnings, err.Error())
}

type scriptBlock struct {
	file      *entities.CodeInput
	component bool
}

type pageCtx struct {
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

// page builds one route. The layout is expanded with the page in place of
// <Page /> and every component inlined with its props, and the scripts of the
// layout, the page and the components are joined into one. Then whatever can
// be known at build time is folded in: get.Status(), constants, and what the
// script does to <html> and <body> on load. With minify on, classes and ids
// are renamed. The emitter writes the static HTML and the JavaScript that
// binds the dynamic parts, which esbuild bundles with the runtime and the npm
// libraries, while the CSS of the page goes through purging, font hosting and
// minification. CSS and JS small enough are inlined into the HTML, the rest
// becomes files under _pierrot, and the page gets its own CSP.
func (b *builder) page(layout *entities.CodeInput, pg entities.Page) {
	page := b.p.Files[pg.File]
	if page == nil {
		return
	}
	pc := &pageCtx{b: b, layout: layout, page: page, lang: pg.Lang, seen: map[string]bool{}, meta: map[string]string{}}
	pc.register(layout, false)
	tree := pc.expand(layout, layout.Template, nil)
	if !pc.sawPage {
		b.errAt(layout.Source, errors.LayoutWithoutPage())
		return
	}

	slug := routeSlug(pg.Route)
	if pg.Route == "404" && pg.Lang != "" {
		slug += "-" + pg.Lang
	}
	code := pc.joinScripts()
	code, tree = foldStatus(code, tree, routeStatus(pg.Route))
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
	}
	if pn.enabled() {
		tree = pn.renameTree(tree)
		pn.renameRoot(fx)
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
	usage.addNames(fxClasses, fxIDs)
	usage.staticAttrs = staticHTMLAttrs(fx.html, tree)
	css, links := b.bundleCSS(pc, usage)
	pc.links = links
	b.dropRootData(pg.Route, fx, css, usage)

	d := pageDoc{pc: pc, tree: tree, css: css, fx: fx, route: pg.Route, body: em.html.String()}
	limit := b.inlineLimit()
	d.jsTag, d.scriptSrc = b.scriptTag(js, limit)
	d.cssTag, d.styleSrc = b.styleTag(css, limit)
	if js != "" {
		d.connect, d.imgJS = jsCaps(code)
	}
	d.cssTag = stylesheetLinks(links) + d.cssTag
	if pg.Route == "404" {
		d.body, d.scriptSrc = b.with404Fallback(pg, d.body, d.scriptSrc)
	}
	dir, name := b.pageFile(pg)
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: name, Path: dir, Document: entities.Document(b.document(d))})
}

func routeStatus(route string) string {
	if route == "404" {
		return "404"
	}
	return "200"
}

func (pn *pageNames) renameRoot(fx domEffects) {
	for _, m := range []map[string]string{fx.html, fx.body} {
		if c, ok := m[attrClass]; ok {
			m[attrClass] = pn.renameClassList(c)
		}
		if id, ok := m["id"]; ok {
			m["id"] = pn.id(id)
		}
	}
}

func (b *builder) dropRootData(route string, fx domEffects, css string, usage *cssUsage) {
	for _, m := range []map[string]string{fx.html, fx.body} {
		for _, name := range dropUnusedData(m, css) {
			if !usage.resolved[name] {
				b.warn(errors.UnusedRootAttr(route, name))
			}
		}
	}
}

func (b *builder) scriptTag(js string, limit int) (tag string, src []string) {
	return b.pageAsset(js, limit, tagScript, ".js", func(u string) string { return "<script defer src=" + u + "></script>" })
}

func (b *builder) styleTag(css string, limit int) (tag string, src []string) {
	return b.pageAsset(css, limit, tagStyle, ".css", func(u string) string { return "<link rel=stylesheet href=" + u + ">" })
}

// pageAsset puts content inline in a <tag> when it fits under limit, and
// otherwise in a file under _pierrot named after the first 8 hex digits of its
// sha256, so browsers can cache it for good and pages with the same content
// share it. The CSP source it needs comes back with it: the hash of inline
// content, or 'self' for a file. Content that holds its own closing tag, or a
// script with <!--, is never inlined, because the HTML parser would end the
// tag too early.
func (b *builder) pageAsset(content string, limit int, tag, ext string, ref func(url string) string) (string, []string) {
	if content == "" {
		return "", nil
	}
	if len(content) <= limit && canInline(content, tag) {
		return "<" + tag + ">" + content + "</" + tag + ">", []string{sha256Source(content)}
	}
	return ref(b.asset(content, ext)), []string{srcSelf}
}

func stylesheetLinks(links []string) string {
	var out strings.Builder
	for _, l := range links {
		out.WriteString("<link rel=stylesheet href=" + attrVal(l) + ">")
	}
	return out.String()
}

func (b *builder) with404Fallback(pg entities.Page, body string, scriptSrc []string) (string, []string) {
	fb := fallbackScript(b.p.Pages, b.p.I18n)
	if i := b.p.I18n; i != nil && pg.Lang != i.Default {
		fb = restoreURLJS
	}
	if fb == "" || !canInline(fb, tagScript) {
		return body, scriptSrc
	}
	return "<script>" + fb + "</script>" + body, append(scriptSrc, sha256Source(fb))
}

func (b *builder) pageFile(pg entities.Page) (dir, name string) {
	dir, name = routeFile(pg.Route)
	if i := b.p.I18n; i != nil && pg.Route == "404" && pg.Lang != i.Default {
		dir = pg.Lang
	}
	return dir, name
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
	return tag != tagScript || !strings.Contains(low, "<!--")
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
	pc.css = append(pc.css, f.CSS...)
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

// joinScripts joins the scripts of the layout, the page and the components it
// uses into the single script of the page. They share one scope, so a
// top-level name declared in two files is an error. The layout and the page
// come first, then the components, and the props of the layout and of the
// page become plain let declarations. get.Dotenv values are inlined here, and
// time.Sleep calls get their await (see injectAwait).
func (pc *pageCtx) joinScripts() string {
	var parts []string
	declared := map[string]string{}
	for _, bl := range pc.orderedBlocks() {
		src := blockSource(bl)
		pc.checkRedeclared(declared, bl.file.Source, src)
		if s := strings.TrimSpace(src); s != "" {
			parts = append(parts, s)
		}
	}
	code := strings.Join(parts, "\n")
	code = replaceDotenv(code, pc.b.getEnv(), pc.b.noteEnv, func(name string) {
		pc.b.errAt(pc.page.Source, errors.DotenvUndefined(name))
	})
	out, err := injectAwait(code)
	if err != nil {
		pc.b.errAt(pc.page.Source, err)
		return code
	}
	return out
}

func (pc *pageCtx) orderedBlocks() []scriptBlock {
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
	return ordered
}

func blockSource(bl scriptBlock) string {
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
	return src.String()
}

func (pc *pageCtx) checkRedeclared(declared map[string]string, source, src string) {
	for _, name := range topLevelDecls(src) {
		if prev, dup := declared[name]; dup && prev != source {
			pc.b.errAt(source, errors.Redeclared(name, rel(pc.b.p.Root, []string{prev})[0]))
		}
		declared[name] = source
	}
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

// expand copies a template while resolving what is known at build time.
// ${i18n.key} becomes the text in the page's language. A prop that received a
// literal becomes plain text, and one that received an expression is replaced
// by that expression everywhere, so a component works directly on the
// variables of the page that uses it. Components are replaced by their own
// expanded templates, <Page /> by the page, and on an i18n site the internal
// links of <a> get the language prefix.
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

// component inlines one use of a component. Its attributes become props:
// literal values stay text, expressions are passed as expressions, and a Ref
// prop receives the name of the parent's variable, which is what makes @bind
// work across components. Props that were not passed are empty text. @events
// on the component tag move to the root elements of the component, since the
// tag itself does not exist in the output.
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
		pc.b.diags = append(pc.b.diags, diagAt(n.Pos, errors.NoRootForEvent(n.Tag, events[0].Name)))
	}
	return nodes
}

func (pc *pageCtx) i18n(key string, pos entities.Pos) string {
	lang := pc.lang
	if lang == "" {
		lang = pc.b.p.I18n.Default
	}
	v, ok, _ := i18nValue(pc.b.p.I18n, lang, key)
	if !ok {
		pc.b.diags = append(pc.b.diags, diagAt(pos, errors.I18nMissingKey(key, lang)))
	}
	return v
}

func (pc *pageCtx) i18nAttrs(attrs []entities.Attr) []entities.Attr {
	if pc.b.p.I18n == nil {
		return attrs
	}
	var out []entities.Attr
	for idx, a := range attrs {
		na, changed := pc.i18nAttr(a)
		if !changed {
			continue
		}
		if out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		out[idx] = na
	}
	if out == nil {
		return attrs
	}
	return out
}

func (pc *pageCtx) i18nAttr(a entities.Attr) (entities.Attr, bool) {
	switch a.Kind {
	case entities.AttrInterp:
		parts, changed := pc.i18nParts(a)
		if !changed {
			return a, false
		}
		a.Parts, a.Kind = parts, interpKind(parts)
		return a, true
	case entities.AttrExpr:
		if key, ok := i18nKeyOf(a.Expr); ok {
			a.Parts, a.Kind, a.Expr = []entities.Part{{Text: pc.i18n(key, a.Pos)}}, entities.AttrStatic, ""
			return a, true
		}
	}
	return a, false
}

func (pc *pageCtx) i18nParts(a entities.Attr) ([]entities.Part, bool) {
	var parts []entities.Part
	changed := false
	for _, p := range a.Parts {
		if key, ok := i18nKeyOf(p.Text); ok && p.Expr {
			p = entities.Part{Text: pc.i18n(key, a.Pos)}
			changed = true
		}
		parts = pushPart(parts, p)
	}
	return parts, changed
}

func pushPart(parts []entities.Part, p entities.Part) []entities.Part {
	if n := len(parts); n > 0 && !p.Expr && !parts[n-1].Expr {
		parts[n-1].Text += p.Text
		return parts
	}
	return append(parts, p)
}

func interpKind(parts []entities.Part) entities.AttrKind {
	for _, p := range parts {
		if p.Expr {
			return entities.AttrInterp
		}
	}
	return entities.AttrStatic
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
	for _, p := range parts {
		switch pv, ok := props[p.Text]; {
		case !p.Expr:
			out = pushPart(out, p)
		case ok && pv.lit:
			out = pushPart(out, entities.Part{Text: pv.text})
		default:
			out = pushPart(out, entities.Part{Expr: true, Text: replaceIdents(p.Text, repl)})
		}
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
			a.Kind = interpKind(a.Parts)
		case entities.AttrExpr, entities.AttrEvent:
			a.Expr = replaceIdents(a.Expr, repl)
		case entities.AttrBind:
			a.Expr = bindTarget(a.Expr, props)
		}
		out[i] = a
	}
	return out
}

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

// bundleJS bundles the JavaScript of a page with esbuild into one IIFE for the
// browser: the page script, the template bindings, the runtime functions they
// use and the npm libraries from the lock, resolved by the plugins.
// Minification follows prd.minify and tree shaking drops what is unused.
// __ASYNC__ is false when nothing on the page is asynchronous, which lets
// esbuild drop the runtime's promise handling. Errors are reported against the
// page's file, and CSS imported from the bundled code joins the page's CSS.
func (b *builder) bundleJS(pg entities.Page, slug string, pc *pageCtx, em *emitter, code, bindings string) string {
	parts := b.prepareJS(em, code, bindings)
	res := api.Build(api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   b.jsEntry(pg, pc, parts),
			ResolveDir: b.p.Root,
			Sourcefile: slug + ".entry.ts",
			Loader:     api.LoaderTS,
		},
		AbsWorkingDir:     esbuildWorkDir(b.p.Root),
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
		Define:            map[string]string{"__ASYNC__": strconv.FormatBool(reAsyncCode.MatchString(parts.code + "\n" + parts.bindings))},
	})
	b.reportJSErrors(pg.File, res.Errors)
	return pc.bundleOutput(res.OutputFiles)
}

type jsParts struct {
	code, bindings string
	used           map[string]bool
	hasBind        bool
	needCfg        bool
}

var bindRuntime = []string{"update as $s", "bindText as $bt", "bindAttr as $ba", "on as $on",
	"bindValue as $bv", "block as $bl", "h as $h", "ev as $ev", "bnd as $bn", "t as $t", "tv as $tv", "v as $v"}

// prepareJS rewrites the Pierrot APIs into runtime calls and picks one of the
// two ways of keeping the template alive: the lean code from the emitter,
// which needs no runtime, or the full bindings, which import the binding
// helpers. The lean code wins when the emitter produced it and the page
// neither uses time.Sleep nor has top-level async calls to wrap; otherwise the
// full runtime is imported, plus after() when those async calls have to
// refresh the page. The route configuration (params, status, language) is
// only included when get.Param, get.Status or an i18n redirect needs it.
func (b *builder) prepareJS(em *emitter, code, bindings string) jsParts {
	used := map[string]bool{}
	i18nOn := b.p.I18n != nil
	code = rewriteAPIs(code, used, i18nOn)
	bindings = rewriteAPIs(bindings, used, i18nOn)

	asyncTop := false
	if strings.TrimSpace(bindings) != "" && reRealAsync.MatchString(strings.NewReplacer("await $sl(", "", "await $ts(", "").Replace(code)) {
		code, asyncTop = wrapTopLevelAsync(code)
	}

	lean := em.leanJS()
	useLean := lean != "" && !used["tSleep as $ts"] && !asyncTop
	if useLean {
		bindings = rewriteAPIs(lean, used, i18nOn)
		if used["sleep as $sl"] {
			delete(used, "sleep as $sl")
			code = em.leanSleep() + "\n" + code
		}
	}
	p := jsParts{code: code, bindings: bindings, used: used}
	p.hasBind = strings.TrimSpace(bindings) != "" && !useLean
	p.needCfg = used["gParam as $gm"] || used["gStatus as $gs"] || (i18nOn && used["cRedirect as $cr"])
	if p.hasBind {
		for _, n := range bindRuntime {
			used[n] = true
		}
	}
	if p.hasBind && asyncTop {
		used["after as $aw"] = true
	}
	if p.needCfg {
		used["init as $i"] = true
	}
	return p
}

func (b *builder) jsEntry(pg entities.Page, pc *pageCtx, p jsParts) string {
	var entry strings.Builder
	if names := slices.Sorted(maps.Keys(p.used)); len(names) > 0 {
		fmt.Fprintf(&entry, "import {%s} from \"pierrot:runtime\";\n", strings.Join(names, ","))
	}
	for _, ts := range pc.tsImports() {
		fmt.Fprintf(&entry, "import %s;\n", jsString(esbuildSpec(ts)))
	}
	if p.needCfg {
		fmt.Fprintf(&entry, "$i(%s);\n", b.routeConfig(pg))
	}
	fmt.Fprintf(&entry, "%s\n%s\n", p.code, p.bindings)
	if p.hasBind {
		entry.WriteString("$s();\n")
	}
	return entry.String()
}

func (b *builder) routeConfig(pg entities.Page) []byte {
	cfg := map[string]any{"status": routeStatus(pg.Route), "route": routeSegments(pg.Route)}
	if b.p.I18n != nil {
		lang := pg.Lang
		if lang == "" {
			lang = b.p.I18n.Default
		}
		cfg["lang"], cfg["langs"] = lang, b.p.I18n.Langs
	}
	out, _ := json.Marshal(cfg)
	return out
}

func (b *builder) reportJSErrors(file string, msgs []api.Message) {
	for _, m := range msgs {
		pos := entities.Pos{File: file, Line: 1, Col: 1}
		if m.Location != nil {
			pos = entities.Pos{File: m.Location.File, Line: m.Location.Line, Col: m.Location.Column + 1}
		}
		err := errors.JS(m.Text)
		if q := reUnresolved.FindStringSubmatch(m.Text); q != nil {
			err = errors.JSUnresolved(m.Text, q[1])
		}
		b.diags = append(b.diags, diagAt(pos, err))
	}
}

func (pc *pageCtx) bundleOutput(files []api.OutputFile) string {
	var js string
	for _, f := range files {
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
		b.libSet = loadLibs(b.p.Settings)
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

// bundleCSS builds the stylesheet of a page. The CSS of the layout, the page
// and its components is joined in that order, each file once, @import rules
// are moved to the top, and selectors the page cannot match are purged.
// Google Fonts imports then lose the families nothing uses, a font that is
// used but never loaded raises a warning, and the remaining fonts are hosted
// by the site when prd.selfHostFonts is on. Remote @import rules left at the
// top become <link> tags, custom properties are optimized, classes and ids
// renamed, identical rules merged, and esbuild minifies the result when
// minify is on.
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
			b.warn(errors.FontNotLoaded(f))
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
		b.diags = append(b.diags, diagAt(entities.Pos{File: "css", Line: 1, Col: 1}, errors.CSS(m.Text)))
	}
	return strings.TrimSpace(string(res.Code)), links
}

func attrVal(v string) string {
	if reUnquoted.MatchString(v) {
		return v
	}
	return `"` + html.EscapeString(v) + `"`
}

type pageDoc struct {
	pc                  *pageCtx
	tree                []*entities.Node
	css                 string
	connect, imgJS      bool
	cssTag, body, jsTag string
	scriptSrc, styleSrc []string
	fx                  domEffects
	route               string
}

// document writes the final HTML of a page in the shortest form browsers
// accept: no <html> or <body> tag unless it carries attributes, then the
// charset and viewport metas, the CSP (a meta tag, or recorded for _headers),
// the title, description and icon from set.*, the CSS, the body and the
// script last. A page without set.Icon gets an empty data: icon, so the
// browser does not request /favicon.ico.
func (b *builder) document(d pageDoc) string {
	pc := d.pc
	var h strings.Builder
	charset := "UTF-8"
	if v, ok := metaString(pc.meta, "Charset"); ok {
		charset = v
	}
	icon := b.pageIcon(pc)
	policy := buildCSP(cspInput{tree: d.tree, css: d.css, connect: d.connect, connectSrc: b.p.Settings.GetPrd().ConnectSrc, imgJS: d.imgJS, icon: icon != "", noIcon: icon == "", cssLinks: pc.links, scriptSrc: d.scriptSrc, styleSrc: d.styleSrc})

	h.WriteString("<!doctype html>")
	if len(d.fx.html) > 0 {
		h.WriteString("<html" + attrsHTML(d.fx.html) + ">")
	}
	h.WriteString("<meta charset=" + attrVal(charset) + ">")
	h.WriteString(`<meta name=viewport content="width=device-width,initial-scale=1">`)
	if b.cspInHeaders() {
		b.policies = append(b.policies, routePolicy{d.route, policy})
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
	} else {
		h.WriteString("<link rel=icon href=data:,>")
	}
	h.WriteString(d.cssTag)
	if len(d.fx.body) > 0 {
		h.WriteString("<body" + attrsHTML(d.fx.body) + ">")
	}
	h.WriteString(d.body)
	h.WriteString(d.jsTag)
	return h.String()
}

func (b *builder) pageIcon(pc *pageCtx) string {
	v, ok := metaString(pc.meta, "Icon")
	if !ok {
		return ""
	}
	if _, err := os.Stat(absPath(filepath.Dir(pc.layout.Source), v)); err != nil {
		return ""
	}
	return b.assetURL(pc.layout, v)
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
	skip := map[string]bool{}
	b.copyMetaFile(layout, "Robots", "robots.txt", skip)
	if src, found, _ := sitemapSource(layout); found && src != "" {
		skip[src] = true
	}
	b.copyMetaFile(layout, "Llms", "llms.txt", skip)
	b.copyAssets(skip)
	if v, ok := metaString(layout.Meta, "Icon"); ok && b.assetURL(layout, v) != "" {
		if _, err := os.Stat(absPath(filepath.Dir(layout.Source), v)); err != nil {
			b.warn(errors.IconMissing(v))
		}
	}
}

func (b *builder) copyMetaFile(layout *entities.CodeInput, key, name string, skip map[string]bool) {
	v, ok := metaString(layout.Meta, key)
	if !ok {
		return
	}
	src := absPath(filepath.Dir(layout.Source), v)
	b.copyStatic(src, "", name)
	skip[src] = true
}

func (b *builder) copyAssets(skip map[string]bool) {
	assets := filepath.Join(b.p.SrcDir, "assets")
	envFile := ""
	if d := b.p.Settings.GetDev().GetDotenv(); d != "" {
		envFile = absPath(b.p.Root, d)
	}

	// The callback never fails: a file that cannot be read is simply left out.
	_ = filepath.WalkDir(assets, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || skip[path] {
			return nil
		}
		if path == envFile || strings.HasPrefix(d.Name(), ".env") {
			b.warn(errors.EnvFileSkipped(d.Name()))
			return nil
		}
		r, _ := filepath.Rel(b.p.SrcDir, filepath.Dir(path))
		b.copyStatic(path, filepath.ToSlash(r), d.Name())
		return nil
	})
}

func (b *builder) copyStatic(src, destDir, destName string) {
	data, err := os.ReadFile(src)
	if err != nil {
		b.warn(errors.AssetMissing(rel(b.p.Root, []string{src})[0]))
		return
	}
	if b.minify {
		data = minifyStatic(destName, data)
	}
	b.res.Outputs = append(b.res.Outputs, entities.CodeOutput{Name: destName, Path: destDir, Document: data})
}

func minifyStatic(name string, data []byte) []byte {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg":
		return minifySVG(data)
	case ".png":
		return recompressPNG(data)
	}
	return data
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
		b.errAt(b.p.Entry, errors.DotenvUnreadable(path))
		return b.env
	}
	b.env = ParseDotenv(string(data))
	return b.env
}

func (b *builder) noteEnv(name string) {
	key := "env:" + name
	if b.warned[key] || !reSecretName.MatchString(name) {
		return
	}
	b.warned[key] = true
	b.warn(errors.DotenvSecret(name))
}

func (b *builder) dotenvJS(file string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, "get.Dotenv(") {
			return s
		}
		return replaceDotenv(s, b.getEnv(), b.noteEnv, func(name string) {
			b.errAt(file, errors.DotenvUndefined(name))
		})
	}
}

func init() {
	if !strings.Contains(runtimeJS, "export const init") {
		panic(errors.EmbeddedRuntime())
	}
}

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
		if !localHref(a, i18n.Langs) {
			continue
		}
		if out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		parts := append([]entities.Part(nil), a.Parts...)
		parts[0].Text = "/" + lang + parts[0].Text
		a.Parts = parts
		out[idx] = a
	}
	if out == nil {
		return attrs
	}
	return out
}

func localHref(a entities.Attr, langs []string) bool {
	if !strings.EqualFold(a.Name, "href") || (a.Kind != entities.AttrStatic && a.Kind != entities.AttrInterp) || len(a.Parts) == 0 || a.Parts[0].Expr {
		return false
	}
	first := a.Parts[0].Text
	if !strings.HasPrefix(first, "/") || strings.HasPrefix(first, "//") || strings.HasPrefix(first, "/\\") {
		return false
	}
	return !hrefHasLang(langs, first) && (len(a.Parts) != 1 || !hrefIsFile(first))
}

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

func hrefIsFile(p string) bool {
	if k := strings.IndexAny(p, "?#"); k >= 0 {
		p = p[:k]
	}
	last := p[strings.LastIndex(p, "/")+1:]
	return strings.Contains(last, ".")
}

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
