package services

import (
	"encoding/json"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

var reNumberLit = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,14})(\.[0-9]{1,10})?$`)

type cval struct {
	text string
	kind byte
}

func parseLiteral(s string) (string, bool) {
	c, ok := parseTyped(s)
	return c.text, ok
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
		switch code[i] {
		case '{', '(', '[':
			depth++
			continue
		case '}', ')', ']':
			depth--
			continue
		}
		if depth != 0 || !isIdentStart(code[i]) || (i > 0 && isIdentChar(code[i-1])) {
			continue
		}
		j := i
		for j < len(code) && isIdentChar(code[j]) {
			j++
		}
		kw := code[i:j]
		if kw != "let" && kw != "const" && kw != "var" {
			i = j - 1
			continue
		}
		k := j
		for k < len(code) && (code[k] == ' ' || code[k] == '\t') {
			k++
		}
		e := k
		for e < len(code) && isIdentChar(code[e]) {
			e++
		}
		if e == k {
			i = j - 1
			continue
		}
		name := code[k:e]

		p := e
		for p < len(code) && code[p] != '=' && code[p] != ';' && code[p] != '\n' {
			p++
		}
		if p >= len(code) || code[p] != '=' || (p+1 < len(code) && (code[p+1] == '=' || code[p+1] == '>')) {
			i = e - 1
			continue
		}
		q := p + 1
		for q < len(code) && !(code[q] == ';' || code[q] == '\n') {
			q++
		}
		if v, ok := parseTyped(code[p+1 : q]); ok {
			end := q
			if end < len(code) {
				end++
			}
			out = append(out, constDecl{name: name, val: v, start: i, end: end})
		}
		i = q
	}
	return out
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

func foldConstants(tree []*entities.Node, code string) []*entities.Node {
	mask := jsMask(code)
	decls := findConstDecls(code, mask)
	hasIf := false
	walkNodes(tree, func(n *entities.Node) { hasIf = hasIf || n.Kind == entities.NodeIf })
	if len(decls) == 0 && !hasIf {
		return tree
	}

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
		}
	})

	topCount := map[string]int{}
	for _, name := range topLevelDecls(code) {
		topCount[name]++
	}

	vals := map[string]cval{}
	for _, d := range decls {
		if topCount[d.name] != 1 || loopVars[d.name] {
			continue
		}
		text := blank(code, mask)
		for k := d.start; k < d.end && k < len(text); k++ {
			if text[k] != '\n' {
				text[k] = ' '
			}
		}
		if reassigned(d.name, text) {
			continue
		}
		changed := false
		for _, t := range tpl {
			if reassigned(d.name, blank(t, jsMask(t))) {
				changed = true
				break
			}
		}
		if !changed {
			vals[d.name] = d.val
		}
	}
	if len(vals) == 0 && !hasIf {
		return tree
	}
	return foldTree(tree, vals)
}

func foldTree(nodes []*entities.Node, vals map[string]cval) []*entities.Node {
	out := make([]*entities.Node, 0, len(nodes))
	for _, n := range nodes {
		c := *n
		switch n.Kind {
		case entities.NodeInterp:
			if v, ok := vals[n.Text]; ok {
				c = entities.Node{Kind: entities.NodeText, Text: html.EscapeString(v.text), Pos: n.Pos}
			}
		case entities.NodeElement:
			c.Attrs = foldAttrs(n.Attrs, vals)
			c.Children = foldTree(n.Children, vals)
		case entities.NodeIf:

			if res, ok := evalCond(n.Text, vals); ok {
				branch := n.Children
				if !res {
					branch = n.Else
				}
				out = append(out, foldTree(branch, vals)...)
				continue
			}
			c.Children = foldTree(n.Children, vals)
			c.Else = foldTree(n.Else, vals)
		case entities.NodeFor:
			c.Children = foldTree(n.Children, vals)
			c.Else = foldTree(n.Else, vals)
		}
		out = append(out, &c)
	}
	return out
}

func foldAttrs(attrs []entities.Attr, vals map[string]cval) []entities.Attr {
	var out []entities.Attr
	for i, a := range attrs {
		if a.Kind != entities.AttrInterp {
			continue
		}
		var parts []entities.Part
		changed := false
		for _, p := range a.Parts {
			if v, ok := vals[p.Text]; ok && p.Expr {
				p = entities.Part{Text: v.text}
				changed = true
			}
			if n := len(parts); n > 0 && !p.Expr && !parts[n-1].Expr {
				parts[n-1].Text += p.Text
				continue
			}
			parts = append(parts, p)
		}
		if !changed {
			continue
		}
		if out == nil {
			out = append([]entities.Attr(nil), attrs...)
		}
		a.Parts = parts
		a.Kind = entities.AttrStatic
		for _, p := range parts {
			if p.Expr {
				a.Kind = entities.AttrInterp
			}
		}
		out[i] = a
	}
	if out == nil {
		return attrs
	}
	return out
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
		i := strings.Index(s, op)
		if i <= 0 {
			continue
		}
		l, ok1 := operand(s[:i], vals)
		r, ok2 := operand(s[i+len(op):], vals)
		if !ok1 || !ok2 {
			return false, false
		}
		var eq bool
		if op == "===" || op == "!==" {
			eq = l.kind == r.kind && (l.text == r.text || l.kind == 'n' && looseEqual(l, r))
		} else {
			eq = looseEqual(l, r)
		}
		if op[0] == '!' {
			eq = !eq
		}
		return eq, true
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

var reStatusCall = regexp.MustCompile(`get\.Status\(\s*\)`)

func replaceStatus(code, status string) string {
	if !strings.Contains(code, "get.Status") {
		return code
	}
	mask := jsMask(code)
	var out strings.Builder
	last := 0
	for _, m := range reStatusCall.FindAllStringIndex(code, -1) {
		if mask[m[0]] || (m[0] > 0 && (code[m[0]-1] == '.' || isIdentChar(code[m[0]-1]))) {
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
				c.Attrs[j] = a
			}
		}
		c.Children = mapExprs(n.Children, fn)
		c.Else = mapExprs(n.Else, fn)
		out[i] = &c
	}
	return out
}
