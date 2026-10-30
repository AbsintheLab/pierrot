package services

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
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
	return !strings.HasPrefix(n, "on") && n != "style" && n != "srcdoc" && !urlAttrs[n]
}

func foldDOMEffects(code string, hasTSImports bool, tpl []string) (string, domEffects) {
	var fx domEffects
	if hasTSImports || reAttrAccess.MatchString(code) {
		return code, fx
	}
	mask := jsMask(code)
	depth := make([]int, len(code)+1)
	d := 0
	for i := 0; i < len(code); i++ {
		depth[i] = d
		if mask[i] {
			continue
		}
		switch code[i] {
		case '{', '(', '[':
			d++
		case '}', ')', ']':
			d--
		}
	}

	atStatement := func(start int) bool {
		if mask[start] || depth[start] != 0 {
			return false
		}
		for k := start - 1; k >= 0; k-- {
			switch code[k] {
			case ' ', '\t', '\r', '\n':
				continue
			case ';', '}':
				return true
			}
			return false
		}
		return true
	}
	all := code + "\n" + strings.Join(tpl, "\n")
	mentions := func(name string) int {
		return strings.Count(all, `"`+name+`"`) + strings.Count(all, `'`+name+`'`)
	}

	type cut struct{ start, end int }
	var cuts []cut

	for _, m := range reSetAttrStmt.FindAllStringSubmatchIndex(code, -1) {
		if !atStatement(m[0]) {
			continue
		}
		name, ok1 := strValue(code[m[4]:m[5]])
		val, ok2 := strValue(code[m[6]:m[7]])
		if !ok1 || !ok2 || !foldableAttr(name) || mentions(name) != 1 {
			continue
		}
		fx.target(code[m[2]:m[3]])[name] = safeStatic(name, val)
		cuts = append(cuts, cut{m[0], m[1]})
	}

	var classCuts []cut
	var classes = map[string][]string{}
	for _, m := range reClassAdd.FindAllStringSubmatchIndex(code, -1) {
		if !atStatement(m[0]) {
			continue
		}
		var toks []string
		okAll := true
		for _, lit := range reStrLit.FindAllString(code[m[4]:m[5]], -1) {
			v, ok := strValue(lit)
			if !ok || strings.ContainsAny(v, " \t\n") {
				okAll = false
			}
			toks = append(toks, v)
		}
		if okAll {
			classes[code[m[2]:m[3]]] = append(classes[code[m[2]:m[3]]], toks...)
			classCuts = append(classCuts, cut{m[0], m[1]})
		}
	}

	if len(classCuts) > 0 && len(reClassUse.FindAllString(all, -1)) == len(classCuts) {
		for which, toks := range classes {
			fx.target(which)["class"] = strings.Join(toks, " ")
		}
		cuts = append(cuts, classCuts...)
	}

	if len(cuts) == 0 {
		return code, domEffects{}
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i].start < cuts[j].start })
	var out strings.Builder
	last := 0
	for _, c := range cuts {
		out.WriteString(code[last:c.start])
		last = c.end
	}
	out.WriteString(code[last:])
	return out.String(), fx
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
		if k != "class" && !onElements[strings.ToLower(k)] {
			out[k] = v
		}
	}
	return out
}

func (d domEffects) names() (classes, ids []string) {
	for _, m := range []map[string]string{d.html, d.body} {
		classes = append(classes, strings.Fields(m["class"])...)
		if id := m["id"]; id != "" {
			ids = append(ids, id)
		}
	}
	return classes, ids
}
