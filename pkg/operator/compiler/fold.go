package compiler

import (
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var reNumberLit = regexp.MustCompile(`^-?(0|[1-9]\d{0,14})(\.\d{1,10})?$`)

type cval struct {
	text string
	kind byte
}

func parseTyped(s string) (cval, bool) {
	t, k, ok := parseLit(s)
	return cval{t, k}, ok
}

func parseLit(s string) (string, byte, bool) {
	s = strings.TrimSpace(s)
	switch {
	case s == "true" || s == "false":
		return s, 'b', true
	case len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"':
		var v string
		if json.Unmarshal([]byte(s), &v) != nil {
			return "", 0, false
		}
		return v, 's', true
	case len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'':
		inner := s[1 : len(s)-1]
		if strings.ContainsAny(inner, "\\'\n\r") {
			return "", 0, false
		}
		return inner, 's', true
	case reNumberLit.MatchString(s) && s != "-0":
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return "", 0, false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), 'n', true
	}
	return "", 0, false
}

type constDecl struct {
	name  string
	val   cval
	start int
	end   int
}

func findConstDecls(code string, mask []bool) []constDecl {
	var out []constDecl
	depth := 0
	for i := 0; i < len(code); i++ {
		if mask[i] {
			continue
		}
		if d := bracketDelta(code[i]); d != 0 {
			depth += d
			continue
		}
		if depth != 0 || !isIdentStart(code[i]) || (i > 0 && isIdentChar(code[i-1])) {
			continue
		}
		d, next := constDeclAt(code, i)
		if d != nil {
			out = append(out, *d)
		}
		i = next
	}
	return out
}

func constDeclAt(code string, i int) (decl *constDecl, next int) {
	j := identEnd(code, i)
	if kw := code[i:j]; kw != "let" && kw != "const" && kw != "var" {
		return nil, j - 1
	}
	k := skipFwd(code, j, " \t")
	e := identEnd(code, k)
	if e == k {
		return nil, j - 1
	}
	p := indexAnyFrom(code, e, "=;\n")
	if p >= len(code) || code[p] != '=' || (p+1 < len(code) && (code[p+1] == '=' || code[p+1] == '>')) {
		return nil, e - 1
	}
	q := indexAnyFrom(code, p+1, ";\n")
	v, ok := parseTyped(code[p+1 : q])
	if !ok {
		return nil, q
	}
	end := q
	if end < len(code) {
		end++
	}
	return &constDecl{name: code[k:e], val: v, start: i, end: end}, q
}

func indexAnyFrom(s string, from int, chars string) int {
	if k := strings.IndexAny(s[from:], chars); k >= 0 {
		return from + k
	}
	return len(s)
}

func blank(s string, mask []bool) []byte {
	b := []byte(s)
	for i := range b {
		if mask[i] && b[i] != '\n' {
			b[i] = ' '
		}
	}
	return b
}

func reassigned(name string, text []byte) bool {
	q := regexp.QuoteMeta(name)
	pats := []string{
		`(^|[^\w$.])` + q + `\s*(=([^=>]|$)|\+=|-=|\*=|/=|%=|\*\*=|<<=|>>=|>>>=|&=|\|=|\^=|&&=|\|\|=|\?\?=|\+\+|--)`,
		`(\+\+|--)\s*` + q + `\b`,
		`[\[{][^\]};]*(^|[^\w$.])` + q + `\b[^\]};=]*[\]}]\s*=([^=>]|$)`,
		`\bfor\s*\(\s*(let|const|var)?\s*` + q + `\s+(in|of)\b`,
	}
	for _, p := range pats {
		if regexp.MustCompile(p).Match(text) {
			return true
		}
	}
	return false
}

// foldConstants evaluates, at build time, the parts of a template that only
// depend on constants. A top-level let, const or var with a literal value
// (string, number or boolean) is a constant when it is declared once, outside
// any @for, and never assigned again in the script or the template, where a
// @bind counts as an assignment. ${name} of a constant becomes plain text,
// attribute parts become literal, and an @if whose condition is a constant,
// its negation or a comparison of constants with ==, ===, != or !== is replaced
// by the branch it takes, following JavaScript's rules for those literals. The
// runtime gets less work and the CSS and font optimizers see the real markup.
func foldConstants(tree []*entities.Node, code string) []*entities.Node {
	mask := jsMask(code)
	decls := findConstDecls(code, mask)
	hasIf := false
	walkNodes(tree, func(n *entities.Node) { hasIf = hasIf || n.Kind == entities.NodeIf })
	if len(decls) == 0 && !hasIf {
		return tree
	}
	tpl, loopVars := templateExprs(tree)
	vals := constValues(code, mask, decls, tpl, loopVars)
	if len(vals) == 0 && !hasIf {
		return tree
	}
	return foldTree(tree, vals)
}

func templateExprs(tree []*entities.Node) ([]string, map[string]bool) {
	var tpl []string
	loopVars := map[string]bool{}
	walkNodes(tree, func(n *entities.Node) {
		switch n.Kind {
		case entities.NodeInterp, entities.NodeIf:
			tpl = append(tpl, n.Text)
		case entities.NodeFor:
			tpl = append(tpl, n.Text)
			loopVars[n.Var] = true
		}
		for _, a := range n.Attrs {
			tpl = appendAttrExprs(tpl, a)
		}
	})
	return tpl, loopVars
}

func appendAttrExprs(tpl []string, a entities.Attr) []string {
	if a.Expr != "" {
		tpl = append(tpl, a.Expr)
		if a.Kind == entities.AttrBind {
			tpl = append(tpl, a.Expr+" = 0")
		}
	}
	for _, p := range a.Parts {
		if p.Expr {
			tpl = append(tpl, p.Text)
		}
	}
	return tpl
}

func constValues(code string, mask []bool, decls []constDecl, tpl []string, loopVars map[string]bool) map[string]cval {
	topCount := map[string]int{}
	for _, name := range topLevelDecls(code) {
		topCount[name]++
	}
	vals := map[string]cval{}
	for _, d := range decls {
		if topCount[d.name] != 1 || loopVars[d.name] || reassignedOutside(code, mask, d) || reassignedInAny(d.name, tpl) {
			continue
		}
		vals[d.name] = d.val
	}
	return vals
}

func reassignedOutside(code string, mask []bool, d constDecl) bool {
	text := blank(code, mask)
	for k := d.start; k < d.end && k < len(text); k++ {
		if text[k] != '\n' {
			text[k] = ' '
		}
	}
	return reassigned(d.name, text)
}

func reassignedInAny(name string, exprs []string) bool {
	for _, t := range exprs {
		if reassigned(name, blank(t, jsMask(t))) {
			return true
		}
	}
	return false
}

func foldTree(nodes []*entities.Node, vals map[string]cval) []*entities.Node {
	out := make([]*entities.Node, 0, len(nodes))
	for _, n := range nodes {
		if n.Kind == entities.NodeIf {
			if res, ok := evalCond(n.Text, vals); ok {
				branch := n.Children
				if !res {
					branch = n.Else
				}
				out = append(out, foldTree(branch, vals)...)
				continue
			}
		}
		out = append(out, foldNode(n, vals))
	}
	return out
}

func foldNode(n *entities.Node, vals map[string]cval) *entities.Node {
	c := *n
	switch n.Kind {
	case entities.NodeInterp:
		if v, ok := vals[n.Text]; ok {
			c = entities.Node{Kind: entities.NodeText, Text: html.EscapeString(v.text), Pos: n.Pos}
		}
	case entities.NodeElement:
		c.Attrs = foldAttrs(n.Attrs, vals)
		c.Children = foldTree(n.Children, vals)
	case entities.NodeIf, entities.NodeFor:
		c.Children = foldTree(n.Children, vals)
		c.Else = foldTree(n.Else, vals)
	}
	return &c
}

func foldAttrs(attrs []entities.Attr, vals map[string]cval) []entities.Attr {
	var out []entities.Attr
	for i, a := range attrs {
		if a.Kind != entities.AttrInterp {
			continue
		}
		parts, changed := foldParts(a.Parts, vals)
		if !changed {
			continue
		}
		if out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		a.Parts, a.Kind = parts, interpKind(parts)
		out[i] = a
	}
	if out == nil {
		return attrs
	}
	return out
}

func foldParts(in []entities.Part, vals map[string]cval) ([]entities.Part, bool) {
	var parts []entities.Part
	changed := false
	for _, p := range in {
		if v, ok := vals[p.Text]; ok && p.Expr {
			p = entities.Part{Text: v.text}
			changed = true
		}
		parts = pushPart(parts, p)
	}
	return parts, changed
}

func operand(s string, vals map[string]cval) (cval, bool) {
	s = strings.TrimSpace(s)
	if v, ok := vals[s]; ok {
		return v, true
	}
	return parseTyped(s)
}

func toNumber(c cval) (float64, bool) {
	switch c.kind {
	case 'b':
		if c.text == "true" {
			return 1, true
		}
		return 0, true
	default:
		t := strings.TrimSpace(c.text)
		if t == "" {
			return 0, true
		}
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
}

func looseEqual(a, b cval) bool {
	if a.kind == b.kind {
		if a.kind == 'n' {
			x, _ := toNumber(a)
			y, _ := toNumber(b)
			return x == y
		}
		return a.text == b.text
	}
	x, ok1 := toNumber(a)
	y, ok2 := toNumber(b)
	return ok1 && ok2 && x == y
}

func truthy(c cval) bool {
	switch c.kind {
	case 's':
		return c.text != ""
	case 'n':
		f, _ := toNumber(c)
		return f != 0
	}
	return c.text == "true"
}

func evalCond(expr string, vals map[string]cval) (result bool, ok bool) {
	s := strings.TrimSpace(expr)
	for _, op := range []string{"===", "!==", "==", "!="} {
		if i := strings.Index(s, op); i > 0 {
			return evalCompare(s[:i], op, s[i+len(op):], vals)
		}
	}
	neg := false
	if strings.HasPrefix(s, "!") {
		neg = true
		s = strings.TrimSpace(s[1:])
	}
	v, found := operand(s, vals)
	if !found {
		return false, false
	}
	return truthy(v) != neg, true
}

func evalCompare(left, op, right string, vals map[string]cval) (result bool, ok bool) {
	l, ok1 := operand(left, vals)
	r, ok2 := operand(right, vals)
	if !ok1 || !ok2 {
		return false, false
	}
	var eq bool
	if op == "===" || op == "!==" {
		eq = l.kind == r.kind && (l.text == r.text || l.kind == 'n' && looseEqual(l, r))
	} else {
		eq = looseEqual(l, r)
	}
	return eq != (op[0] == '!'), true
}

var reStatusCall = regexp.MustCompile(`get\.Status\(\s*\)`)

func replaceStatus(code, status string) string {
	if !strings.Contains(code, "get.Status") {
		return code
	}
	mask := jsMask(code)
	var out strings.Builder
	last := 0
	for _, m := range reStatusCall.FindAllStringIndex(code, -1) {
		if !callStart(code, mask, m[0]) {
			continue
		}
		out.WriteString(code[last:m[0]])
		out.WriteString(jsString(status))
		last = m[1]
	}
	out.WriteString(code[last:])
	return out.String()
}

func foldStatus(code string, tree []*entities.Node, status string) (string, []*entities.Node) {
	return replaceStatus(code, status), mapExprs(tree, func(e string) string { return replaceStatus(e, status) })
}

func mapExprs(nodes []*entities.Node, fn func(string) string) []*entities.Node {
	out := make([]*entities.Node, len(nodes))
	for i, n := range nodes {
		c := *n
		switch n.Kind {
		case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
			c.Text = fn(n.Text)
		}
		if len(n.Attrs) > 0 {
			c.Attrs = make([]entities.Attr, len(n.Attrs))
			for j, a := range n.Attrs {
				c.Attrs[j] = mapAttrExprs(a, fn)
			}
		}
		c.Children = mapExprs(n.Children, fn)
		c.Else = mapExprs(n.Else, fn)
		out[i] = &c
	}
	return out
}

func mapAttrExprs(a entities.Attr, fn func(string) string) entities.Attr {
	if a.Expr != "" {
		a.Expr = fn(a.Expr)
	}
	if len(a.Parts) > 0 {
		parts := make([]entities.Part, len(a.Parts))
		for k, p := range a.Parts {
			if p.Expr {
				p.Text = fn(p.Text)
			}
			parts[k] = p
		}
		a.Parts = parts
	}
	return a
}
