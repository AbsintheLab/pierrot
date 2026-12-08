package compiler

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

type domEffects struct {
	html map[string]string
	body map[string]string
}

func (d *domEffects) target(which string) map[string]string {
	if which == "body" {
		if d.body == nil {
			d.body = map[string]string{}
		}
		return d.body
	}
	if d.html == nil {
		d.html = map[string]string{}
	}
	return d.html
}

const strLit = `(?:"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*')`

var (
	reSetAttrStmt = regexp.MustCompile(`document\.(documentElement|body)\.setAttribute\(\s*(` + strLit + `)\s*,\s*(` + strLit + `)\s*\)\s*;?`)
	reClassAdd    = regexp.MustCompile(`document\.(documentElement|body)\.classList\.add\(\s*(` + strLit + `(?:\s*,\s*` + strLit + `)*)\s*\)\s*;?`)
	reStrLit      = regexp.MustCompile(strLit)

	reAttrAccess = regexp.MustCompile(`\bdataset\b|\.attributes\b|getAttributeNames|\bouterHTML\b|\binnerHTML\b`)
	reClassUse   = regexp.MustCompile(`\bclassList\b|\bclassName\b`)
)

func strValue(lit string) (string, bool) {
	if lit[0] == '"' {
		var v string
		return v, json.Unmarshal([]byte(lit), &v) == nil
	}
	inner := lit[1 : len(lit)-1]
	if strings.Contains(inner, `\`) {
		return "", false
	}
	return inner, true
}

func exprTexts(tree []*entities.Node) []string {
	var out []string
	walkNodes(tree, func(n *entities.Node) {
		switch n.Kind {
		case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
			out = append(out, n.Text)
		}
		for _, a := range n.Attrs {
			if a.Expr != "" {
				out = append(out, a.Expr)
			}
			for _, p := range a.Parts {
				if p.Expr {
					out = append(out, p.Text)
				}
			}
		}
	})
	return out
}

func foldableAttr(name string) bool {
	n := strings.ToLower(name)
	return !strings.HasPrefix(n, "on") && n != attrStyle && n != "srcdoc" && !urlAttrs[n]
}

// foldDOMEffects takes out of a page script what it does to <html> and <body>
// once, at load, and returns it for the builder to write into the HTML: a
// top-level document.documentElement.setAttribute("name", "value"), the same on
// document.body, and classList.add with literal class names. The page then
// renders with those attributes before any script runs, and the CSS optimizers
// can treat them as fixed. A statement is only folded when no other code could
// notice: the attribute name appears once in the script and the template
// expressions, classList and className are used nowhere else, and the page
// neither imports TypeScript files nor reads attributes in bulk (dataset,
// attributes, innerHTML). Attributes that carry code or URLs (on*, style,
// srcdoc, href...) are never folded.
func foldDOMEffects(code string, hasTSImports bool, tpl []string) (string, domEffects) {
	var fx domEffects
	if hasTSImports || reAttrAccess.MatchString(code) {
		return code, fx
	}
	mask := jsMask(code)
	f := &domFolder{code: code, mask: mask, depth: depthMap(code, mask), all: code + "\n" + strings.Join(tpl, "\n")}
	cuts := f.setAttrs(&fx)
	cuts = append(cuts, f.classAdds(&fx)...)
	if len(cuts) == 0 {
		return code, domEffects{}
	}
	return cutCode(code, cuts), fx
}

type domFolder struct {
	code  string
	mask  []bool
	depth []int
	all   string
}

type codeCut struct{ start, end int }

func (f *domFolder) atStatement(start int) bool {
	if f.mask[start] || f.depth[start] != 0 {
		return false
	}
	k := skipBack(f.code, start-1, " \t\r\n")
	return k < 0 || f.code[k] == ';' || f.code[k] == '}'
}

func (f *domFolder) mentions(name string) int {
	return strings.Count(f.all, `"`+name+`"`) + strings.Count(f.all, `'`+name+`'`)
}

func (f *domFolder) setAttrs(fx *domEffects) []codeCut {
	var cuts []codeCut
	for _, m := range reSetAttrStmt.FindAllStringSubmatchIndex(f.code, -1) {
		if !f.atStatement(m[0]) {
			continue
		}
		name, ok1 := strValue(f.code[m[4]:m[5]])
		val, ok2 := strValue(f.code[m[6]:m[7]])
		if !ok1 || !ok2 || !foldableAttr(name) || f.mentions(name) != 1 {
			continue
		}
		fx.target(f.code[m[2]:m[3]])[name] = safeStatic(name, val)
		cuts = append(cuts, codeCut{m[0], m[1]})
	}
	return cuts
}

func (f *domFolder) classAdds(fx *domEffects) []codeCut {
	var cuts []codeCut
	classes := map[string][]string{}
	for _, m := range reClassAdd.FindAllStringSubmatchIndex(f.code, -1) {
		if !f.atStatement(m[0]) {
			continue
		}
		if toks, ok := classTokens(f.code[m[4]:m[5]]); ok {
			which := f.code[m[2]:m[3]]
			classes[which] = append(classes[which], toks...)
			cuts = append(cuts, codeCut{m[0], m[1]})
		}
	}
	if len(cuts) == 0 || len(reClassUse.FindAllString(f.all, -1)) != len(cuts) {
		return nil
	}
	for which, toks := range classes {
		fx.target(which)[attrClass] = strings.Join(toks, " ")
	}
	return cuts
}

func classTokens(args string) ([]string, bool) {
	var toks []string
	okAll := true
	for _, lit := range reStrLit.FindAllString(args, -1) {
		v, ok := strValue(lit)
		if !ok || strings.ContainsAny(v, " \t\n") {
			okAll = false
		}
		toks = append(toks, v)
	}
	return toks, okAll
}

func cutCode(code string, cuts []codeCut) string {
	sort.Slice(cuts, func(i, j int) bool { return cuts[i].start < cuts[j].start })
	var out strings.Builder
	last := 0
	for _, c := range cuts {
		out.WriteString(code[last:c.start])
		last = c.end
	}
	out.WriteString(code[last:])
	return out.String()
}

func dropUnusedData(m map[string]string, css string) []string {
	var dropped []string
	for name := range m {
		if strings.HasPrefix(strings.ToLower(name), "data-") && !strings.Contains(css, name) {
			delete(m, name)
			dropped = append(dropped, name)
		}
	}
	sort.Strings(dropped)
	return dropped
}

func attrsHTML(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		if m[k] == "" {
			b.WriteString(" " + k)
		} else {
			b.WriteString(" " + k + "=" + attrVal(m[k]))
		}
	}
	return b.String()
}

func staticHTMLAttrs(html map[string]string, tree []*entities.Node) map[string]string {
	if len(html) == 0 {
		return nil
	}
	onElements := map[string]bool{}
	walkNodes(tree, func(n *entities.Node) {
		for _, a := range n.Attrs {
			onElements[strings.ToLower(a.Name)] = true
		}
	})
	out := map[string]string{}
	for k, v := range html {
		if k != attrClass && !onElements[strings.ToLower(k)] {
			out[k] = v
		}
	}
	return out
}

func (d domEffects) names() (classes, ids []string) {
	for _, m := range []map[string]string{d.html, d.body} {
		classes = append(classes, strings.Fields(m[attrClass])...)
		if id := m["id"]; id != "" {
			ids = append(ids, id)
		}
	}
	return classes, ids
}
