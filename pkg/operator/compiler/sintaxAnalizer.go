package compiler

import (
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var (
	reIdentPath    = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\.[A-Za-z_$][\w$]*)*$`)
	reDotenvAny    = regexp.MustCompile(`get\.Dotenv\(`)
	reDotenvStrict = regexp.MustCompile(`get\.Dotenv\(\s*"[^"\\]*"\s*\)`)
)

var urlAttrs = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true,
	"xlink:href": true, "poster": true, "data": true, "cite": true,
}

var stringMeta = map[string]bool{
	"Title": true, "Description": true, "Charset": true,
	"Icon": true, "Robots": true, "Llms": true, "I18N": true, "Sitemap": true,
}

// unsafeURL reports whether a static URL attribute uses a scheme other than
// http, https, mailto or tel; javascript: is the case that matters. The value
// is HTML-unescaped and stripped of spaces and control characters before the
// check, because browsers do the same and "java\tscript:" or "&#106;avascript:"
// would otherwise slip through. A value with no scheme before its first /, ?
// or # is a relative URL and is accepted.
func unsafeURL(v string) bool {
	v = html.UnescapeString(v)
	var b strings.Builder
	for _, r := range v {
		if r > ' ' && r != 0x7f {
			b.WriteRune(r)
		}
	}
	s := strings.ToLower(b.String())
	i := strings.IndexAny(s, ":/?#")
	if i < 0 || s[i] != ':' {
		return false
	}
	switch s[:i] {
	case "http", "https", "mailto", "tel":
		return false
	}
	return true
}

// Analyze checks a loaded project as a whole and returns every problem it
// finds instead of stopping at the first. For each file it validates the set.*
// calls, runs the type checker, flags Pierrot APIs that do not exist and
// get.Dotenv calls that are not a plain string literal, then walks the
// template. Components have to be imported and only receive the props they
// declare, Ref props need a variable, and HTML elements cannot use inline JS,
// dangerous URL schemes, srcdoc or name={expr}. @bind only works on input,
// textarea and select, and ${i18n.key} has to stand alone and exist in every
// language. Files are visited in sorted order so the output is stable.
func Analyze(p *entities.Project) []entities.Diag {
	var diags []entities.Diag
	diags = append(diags, analyzeSitemap(p)...)
	for _, path := range sortedFiles(p) {
		diags = append(diags, analyzeFile(p, path)...)
	}
	return diags
}

func analyzeFile(p *entities.Project, path string) []entities.Diag {
	code := p.Files[path]
	var diags []entities.Diag
	diags = append(diags, analyzeMeta(code)...)
	env, td := analyzeTypes(path, code)
	diags = append(diags, td...)
	diags = append(diags, analyzeScript(path, code.Script)...)
	walkNodes(code.Template, func(n *entities.Node) {
		diags = append(diags, analyzeNode(p, code, n, env)...)
	})
	return diags
}

func analyzeScript(path, script string) []entities.Diag {
	at := entities.Pos{File: path, Line: 1, Col: 1}
	var diags []entities.Diag
	if len(reDotenvAny.FindAllString(script, -1)) != len(reDotenvStrict.FindAllString(script, -1)) {
		diags = append(diags, diagAt(at, errors.DotenvNotLiteral()))
	}
	if reI18nWord.MatchString(script) {
		diags = append(diags, diagAt(at, errors.I18nInScript()))
	}
	for _, bad := range unknownAPI(script) {
		diags = append(diags, diagAt(at, errors.UnknownAPI(bad)))
	}
	return diags
}

func analyzeNode(p *entities.Project, code *entities.CodeInput, n *entities.Node, env *typeEnv) []entities.Diag {
	var diags []entities.Diag
	for _, x := range nodeExprs(n) {
		for _, bad := range unknownAPI(x) {
			diags = append(diags, diagAt(n.Pos, errors.UnknownAPI(bad)))
		}
	}
	diags = append(diags, analyzeI18n(p, n)...)
	switch n.Kind {
	case entities.NodeComponent:
		diags = append(diags, analyzeComponent(p, code, n)...)
		diags = append(diags, analyzeProps(p, code, n, env)...)
	case entities.NodeElement:
		diags = append(diags, analyzeElement(n)...)
	}
	return diags
}

func nodeExprs(n *entities.Node) []string {
	exprs := []string{}
	if n.Kind == entities.NodeInterp || n.Kind == entities.NodeIf || n.Kind == entities.NodeFor {
		exprs = append(exprs, n.Text)
	}
	for _, a := range n.Attrs {
		exprs = append(exprs, a.Expr)
		for _, p := range a.Parts {
			if p.Expr {
				exprs = append(exprs, p.Text)
			}
		}
	}
	return exprs
}

func analyzeMeta(code *entities.CodeInput) []entities.Diag {
	var diags []entities.Diag
	at := entities.Pos{File: code.Source, Line: 1, Col: 1}
	for key, val := range code.Meta {
		if err := metaProblem(code, key, val); err != nil {
			diags = append(diags, diagAt(at, err))
		}
	}
	return diags
}

func metaProblem(code *entities.CodeInput, key, val string) error {
	switch {
	case stringMeta[key]:
		if len(val) < 2 || val[0] != '"' || val[len(val)-1] != '"' {
			return errors.SetNeedsString(key)
		}
		if key == "Sitemap" {
			_, _, err := sitemapSource(code)
			return err
		}
		return nil
	case key == "Default" || key == "Fallback":
		if !imported(code, val) {
			return errors.SetNotImported(key, val)
		}
		return nil
	}
	return errors.UnknownSet(key)
}

func imported(code *entities.CodeInput, name string) bool {
	for _, imp := range code.Imports {
		if imp.Name == name {
			return true
		}
	}
	return false
}

func analyzeComponent(p *entities.Project, code *entities.CodeInput, n *entities.Node) []entities.Diag {
	if n.Tag == "Page" {
		if code.Source != p.Entry {
			return []entities.Diag{diagAt(n.Pos, errors.PageOutsideLayout())}
		}
		return nil
	}
	target := importedFile(p, code, n.Tag)
	if target == nil {
		return []entities.Diag{diagAt(n.Pos, errors.UnknownComponent(n.Tag))}
	}
	return append(missingRefProps(n, target), propAttrProblems(n, target)...)
}

func missingRefProps(n *entities.Node, target *entities.CodeInput) []entities.Diag {
	passed := map[string]bool{}
	for _, a := range n.Attrs {
		if a.Kind != entities.AttrEvent {
			passed[a.Name] = true
		}
	}
	var diags []entities.Diag
	for _, pr := range target.Props {
		if pr.Ref && !passed[pr.Name] {
			diags = append(diags, diagAt(n.Pos, errors.MissingRefProp(n.Tag, pr.Name)))
		}
	}
	return diags
}

func propAttrProblems(n *entities.Node, target *entities.CodeInput) []entities.Diag {
	props, refs := map[string]bool{}, map[string]bool{}
	for _, pr := range target.Props {
		props[pr.Name] = true
		refs[pr.Name] = pr.Ref
	}
	var diags []entities.Diag
	for _, a := range n.Attrs {
		if err := propAttrProblem(n.Tag, a, props, refs); err != nil {
			diags = append(diags, diagAt(a.Pos, err))
		}
	}
	return diags
}

func propAttrProblem(tag string, a entities.Attr, props, refs map[string]bool) error {
	switch {
	case props[a.Name] && refs[a.Name] && (a.Kind != entities.AttrExpr || !reIdentPath.MatchString(a.Expr)):
		return errors.RefPropNeedsVariable(tag, a.Name)
	// events on a component are forwarded to its root elements
	case a.Kind == entities.AttrEvent:
		return nil
	case a.Kind == entities.AttrBind:
		return errors.BindOnComponent(a.Name)
	case !props[a.Name]:
		return errors.UndeclaredProp(tag, a.Name)
	}
	return nil
}

func analyzeElement(n *entities.Node) []entities.Diag {
	var diags []entities.Diag
	tag := strings.ToLower(n.Tag)
	for _, a := range n.Attrs {
		for _, err := range elementAttrProblems(tag, a) {
			diags = append(diags, diagAt(a.Pos, err))
		}
	}
	return diags
}

func elementAttrProblems(tag string, a entities.Attr) []error {
	switch a.Kind {
	case entities.AttrStatic, entities.AttrInterp, entities.AttrExpr:
		return plainAttrProblems(a)
	case entities.AttrEvent:
		if a.Expr == "" {
			return []error{errors.EmptyEvent(a.Name)}
		}
	case entities.AttrBind:
		return bindProblems(tag, a)
	}
	return nil
}

func plainAttrProblems(a entities.Attr) []error {
	name := strings.ToLower(a.Name)
	var out []error
	if strings.HasPrefix(name, "on") {
		out = append(out, errors.InlineHandler(a.Name, strings.TrimPrefix(name, "on")))
	}
	if urlAttrs[name] && a.Kind == entities.AttrStatic && unsafeURL(a.Literal()) {
		out = append(out, errors.BlockedURLScheme(a.Name, a.Literal()))
	}
	if name == "srcdoc" {
		out = append(out, errors.Srcdoc())
	}
	if a.Kind == entities.AttrExpr {
		out = append(out, errors.ExprAttrOnElement(a.Name))
	}
	return out
}

func bindProblems(tag string, a entities.Attr) []error {
	var out []error
	if !reIdentPath.MatchString(a.Expr) {
		out = append(out, errors.BindNeedsVariable())
	}
	if tag != "input" && tag != "textarea" && tag != "select" {
		out = append(out, errors.BindOnWrongTag())
	}
	return out
}

func walkNodes(nodes []*entities.Node, fn func(*entities.Node)) {
	for _, n := range nodes {
		fn(n)
		walkNodes(n.Children, fn)
		walkNodes(n.Else, fn)
	}
}

func sortedFiles(p *entities.Project) []string {
	return slices.Sorted(maps.Keys(p.Files))
}

func analyzeI18n(p *entities.Project, n *entities.Node) []entities.Diag {
	c := &i18nCheck{p: p}
	switch n.Kind {
	case entities.NodeInterp:
		c.key(n.Pos, n.Text)
	case entities.NodeIf, entities.NodeFor:
		if reI18nWord.MatchString(n.Text) {
			c.bad(n.Pos, errors.I18nInDirective())
		}
	}
	for _, a := range n.Attrs {
		c.attr(a)
	}
	return c.diags
}

type i18nCheck struct {
	p     *entities.Project
	diags []entities.Diag
}

func (c *i18nCheck) bad(pos entities.Pos, err error) {
	c.diags = append(c.diags, diagAt(pos, err))
}

func (c *i18nCheck) key(pos entities.Pos, expr string) {
	if !reI18nWord.MatchString(expr) {
		return
	}
	if _, ok := i18nKeyOf(expr); !ok {
		c.bad(pos, errors.I18nInExpression(strings.TrimSpace(expr)))
		return
	}
	c.diags = append(c.diags, checkI18n(c.p, &entities.Node{Pos: pos}, expr)...)
}

func (c *i18nCheck) attr(a entities.Attr) {
	switch a.Kind {
	case entities.AttrInterp:
		for _, part := range a.Parts {
			if part.Expr {
				c.key(a.Pos, part.Text)
			}
		}
	case entities.AttrExpr:
		c.key(a.Pos, a.Expr)
	case entities.AttrEvent, entities.AttrBind:
		if reI18nWord.MatchString(a.Expr) {
			c.bad(a.Pos, errors.I18nInEvent(a.Name))
		}
	}
}
