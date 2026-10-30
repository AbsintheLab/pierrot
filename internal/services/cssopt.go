package services

import (
	"net/url"
	"regexp"
	"strings"
)

type cssDecl struct{ prop, value string }

type cssNode struct {
	prelude string
	decls   []cssDecl
	kids    []*cssNode
	raw     string
	kind    int
}

const (
	cssRaw = iota
	cssRule
	cssGroup
)

func parseCSSTree(css string) []*cssNode {
	var out []*cssNode
	i := 0
	for i < len(css) {
		if strings.HasPrefix(css[i:], "/*") {
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				break
			}
			i += 2 + end + 2
			continue
		}
		if css[i] == ' ' || css[i] == '\n' || css[i] == '\t' || css[i] == '\r' {
			i++
			continue
		}
		start := i
		i = preludeEnd(css, i)
		if i >= len(css) {
			out = append(out, &cssNode{raw: css[start:]})
			break
		}
		if css[i] == ';' {
			out = append(out, &cssNode{raw: css[start : i+1]})
			i++
			continue
		}
		prelude := strings.TrimSpace(css[start:i])
		end := matchCSSBlock(css, i)
		if end < 0 {
			out = append(out, &cssNode{raw: css[start:]})
			break
		}
		body := css[i+1 : end]
		i = end + 1

		switch {
		case strings.HasPrefix(prelude, "@"):
			name := strings.ToLower(strings.Fields(prelude + " ")[0])
			switch name {
			case "@media", "@supports", "@layer", "@container":
				out = append(out, &cssNode{kind: cssGroup, prelude: prelude, kids: parseCSSTree(body)})
			default:
				out = append(out, &cssNode{raw: prelude + "{" + body + "}"})
			}
		case strings.Contains(body, "{"):
			out = append(out, &cssNode{raw: prelude + "{" + body + "}"})
		default:
			out = append(out, &cssNode{kind: cssRule, prelude: prelude, decls: splitDecls(body)})
		}
	}
	return out
}

func splitDecls(body string) []cssDecl {
	var decls []cssDecl
	add := func(piece string) {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			return
		}
		if c := strings.IndexByte(piece, ':'); c > 0 {
			decls = append(decls, cssDecl{strings.TrimSpace(piece[:c]), strings.TrimSpace(piece[c+1:])})
			return
		}
		decls = append(decls, cssDecl{"", piece})
	}
	depth, last := 0, 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '"', '\'':
			q := body[i]
			for i++; i < len(body) && body[i] != q; i++ {
				if body[i] == '\\' {
					i++
				}
			}
		case '(':
			depth++
		case ')':
			depth--
		case ';':
			if depth <= 0 {
				add(body[last:i])
				last = i + 1
			}
		}
	}
	add(body[last:])
	return decls
}

func serializeCSS(nodes []*cssNode) string {
	var b strings.Builder
	for _, n := range nodes {
		switch n.kind {
		case cssRaw:
			b.WriteString(n.raw)
		case cssRule:
			if len(n.decls) == 0 {
				continue
			}
			b.WriteString(n.prelude + "{")
			for i, d := range n.decls {
				if i > 0 {
					b.WriteByte(';')
				}
				if d.prop == "" {
					b.WriteString(d.value)
				} else {
					b.WriteString(d.prop + ":" + d.value)
				}
			}
			b.WriteByte('}')
		case cssGroup:
			inner := serializeCSS(n.kids)
			if strings.TrimSpace(inner) != "" {
				b.WriteString(n.prelude + "{" + inner + "}")
			}
		}
	}
	return b.String()
}

var (
	reVarRef   = regexp.MustCompile(`var\(\s*(--[\w-]+)`)
	reVarName  = regexp.MustCompile(`--[\w-]+`)
	rootOnlyRE = regexp.MustCompile(`^(:root|html)(:root)*$`)
)

func rootOnly(prelude string) bool {
	for _, sel := range splitSelectors(prelude) {
		if !rootOnlyRE.MatchString(strings.ToLower(strings.TrimSpace(sel))) {
			return false
		}
	}
	return true
}

func simpleVarValue(v string) bool {
	return v != "" && len(v) <= 80 && !strings.Contains(v, "var(") && !strings.ContainsAny(v, "{};!")
}

func replaceVarCalls(text, name, value string) string {
	var out strings.Builder
	for {
		i := strings.Index(text, "var(")
		if i < 0 {
			break
		}
		depth, j := 0, i+3
		for ; j < len(text); j++ {
			if text[j] == '(' {
				depth++
			} else if text[j] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j >= len(text) {
			break
		}
		args := text[i+4 : j]
		ref := args
		if c := strings.IndexByte(args, ','); c >= 0 {
			ref = args[:c]
		}
		out.WriteString(text[:i])
		if strings.TrimSpace(ref) == name {
			out.WriteString(value)
		} else {
			out.WriteString(text[i : j+1])
		}
		text = text[j+1:]
	}
	out.WriteString(text)
	return out.String()
}

func minifyCustomValue(v string) string {
	var out strings.Builder
	space := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c == '"' || c == '\'' {
			end := skipJSString(v, i)
			if end < 0 {
				return v
			}
			if space && out.Len() > 0 {
				out.WriteByte(' ')
			}
			space = false
			out.WriteString(v[i : end+1])
			i = end
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			space = true
			continue
		}
		if space && out.Len() > 0 {
			last := out.String()[out.Len()-1]
			if !(last == ',' || last == '(') && c != ',' && c != ')' {
				out.WriteByte(' ')
			}
		}
		space = false
		out.WriteByte(c)
	}
	return out.String()
}

func optimizeVars(css, extra string) string {
	nodes := parseCSSTree(css)

	type vref struct {
		rule *cssNode
		idx  int
		top  bool
	}
	decls := map[string][]vref{}
	var walk func(ns []*cssNode, top bool, fn func(*cssNode, bool))
	walk = func(ns []*cssNode, top bool, fn func(*cssNode, bool)) {
		for _, n := range ns {
			switch n.kind {
			case cssRule:
				fn(n, top)
			case cssGroup:
				walk(n.kids, false, fn)
			}
		}
	}
	walk(nodes, true, func(n *cssNode, top bool) {
		for i, d := range n.decls {
			if strings.HasPrefix(d.prop, "--") {
				decls[d.prop] = append(decls[d.prop], vref{n, i, top})
			}
		}
	})
	if len(decls) == 0 {
		return css
	}

	mentioned := map[string]bool{}
	for _, m := range reVarName.FindAllString(extra, -1) {
		mentioned[m] = true
	}

	dead := map[string]bool{}
	for {
		live := map[string]bool{}
		for k := range mentioned {
			live[k] = true
		}
		mark := func(text string) {
			for _, m := range reVarRef.FindAllStringSubmatch(text, -1) {
				live[m[1]] = true
			}
		}
		var scan func(ns []*cssNode)
		scan = func(ns []*cssNode) {
			for _, n := range ns {
				switch n.kind {
				case cssRaw:
					mark(n.raw)
				case cssGroup:
					scan(n.kids)
				case cssRule:
					for _, d := range n.decls {
						if strings.HasPrefix(d.prop, "--") && dead[d.prop] {
							continue
						}
						mark(d.value)
					}
				}
			}
		}
		scan(nodes)
		changed := false
		for name := range decls {
			if !live[name] && !dead[name] {
				dead[name] = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	inline := map[string]string{}
	for name, refs := range decls {
		if dead[name] || mentioned[name] || len(refs) != 1 {
			continue
		}
		r := refs[0]
		v := r.rule.decls[r.idx].value
		if r.top && rootOnly(r.rule.prelude) && simpleVarValue(v) {
			inline[name] = v
		}
	}

	var apply func(ns []*cssNode)
	apply = func(ns []*cssNode) {
		for _, n := range ns {
			switch n.kind {
			case cssRaw:
				for name, v := range inline {
					n.raw = replaceVarCalls(n.raw, name, v)
				}
			case cssGroup:
				apply(n.kids)
			case cssRule:
				kept := n.decls[:0]
				for _, d := range n.decls {
					if strings.HasPrefix(d.prop, "--") {
						if dead[d.prop] {
							continue
						}
						if _, ok := inline[d.prop]; ok {
							continue
						}
						d.value = minifyCustomValue(d.value)
					}
					for name, v := range inline {
						d.value = replaceVarCalls(d.value, name, v)
					}
					kept = append(kept, d)
				}
				n.decls = kept
			}
		}
	}
	apply(nodes)
	return serializeCSS(nodes)
}

var reGoogleImport = regexp.MustCompile(`@import\s*(?:url\(\s*)?["']?(https://fonts\.googleapis\.com/[^"')\s]+)["']?\s*\)?([^;]*);`)

var reImportStmt = regexp.MustCompile(`@import[^;]*;`)

func familiesOf(rawURL string) []string {
	u, err := url.Parse(strings.ReplaceAll(rawURL, ";", "%3B"))
	if err != nil {
		return nil
	}
	var names []string
	for _, kv := range strings.Split(u.RawQuery, "&") {
		val, ok := strings.CutPrefix(kv, "family=")
		if !ok {
			continue
		}
		for _, fam := range strings.Split(val, "|") {
			names = append(names, familyName(fam))
		}
	}
	return names
}

func familyName(fam string) string {
	if c := strings.IndexByte(fam, ':'); c >= 0 {
		fam = fam[:c]
	}
	fam = strings.ReplaceAll(fam, "+", " ")
	if dec, err := url.QueryUnescape(fam); err == nil {
		fam = dec
	}
	return strings.ToLower(strings.TrimSpace(fam))
}

func pruneFontImports(css, extra string) string {
	hay := strings.ToLower(reImportStmt.ReplaceAllString(css, "") + "\n" + extra)
	return reGoogleImport.ReplaceAllStringFunc(css, func(stmt string) string {
		m := reGoogleImport.FindStringSubmatch(stmt)
		u, tail := m[1], m[2]
		base, query, _ := strings.Cut(u, "?")
		var params []string
		kept := 0
		for _, kv := range splitKeepSemi(query) {
			val, isFam := strings.CutPrefix(kv, "family=")
			if !isFam {
				params = append(params, kv)
				continue
			}
			var fams []string
			for _, fam := range strings.Split(val, "|") {
				if strings.Contains(hay, familyName(fam)) {
					fams = append(fams, fam)
				}
			}
			if len(fams) > 0 {
				kept++
				params = append(params, "family="+strings.Join(fams, "|"))
			}
		}
		if kept == 0 {
			return ""
		}
		return `@import"` + base + "?" + strings.Join(params, "&") + `"` + tail + ";"
	})
}

func splitKeepSemi(q string) []string { return strings.Split(q, "&") }

var systemFonts = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true, "fantasy": true,
	"system-ui": true, "ui-serif": true, "ui-sans-serif": true, "ui-monospace": true, "ui-rounded": true,
	"emoji": true, "math": true, "fangsong": true, "-apple-system": true, "blinkmacsystemfont": true,
	"arial": true, "helvetica": true, "helvetica neue": true, "times": true, "times new roman": true,
	"georgia": true, "verdana": true, "tahoma": true, "trebuchet ms": true, "courier": true,
	"courier new": true, "segoe ui": true, "inherit": true, "initial": true, "unset": true, "revert": true,
	"impact": true, "palatino": true, "garamond": true, "comic sans ms": true, "lucida console": true,
}

var (
	reFontFamilyDecl = regexp.MustCompile(`font-family\s*:\s*([^;}]+)`)
	reFontFaceName   = regexp.MustCompile(`@font-face\s*\{[^}]*font-family\s*:\s*["']?([^;"'}]+)`)
)

func unloadedFonts(css string) []string {
	loaded := map[string]bool{}
	for _, m := range reGoogleImport.FindAllStringSubmatch(css, -1) {
		for _, n := range familiesOf(m[1]) {
			loaded[n] = true
		}
	}
	for _, m := range reFontFaceName.FindAllStringSubmatch(css, -1) {
		loaded[strings.ToLower(strings.TrimSpace(m[1]))] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range reFontFamilyDecl.FindAllStringSubmatch(css, -1) {
		first := strings.TrimSpace(strings.Split(m[1], ",")[0])
		first = strings.Trim(first, `"'`)
		low := strings.ToLower(first)
		if low == "" || strings.Contains(low, "var(") || systemFonts[low] || loaded[low] || seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, first)
	}
	return out
}

var reLeadImport = regexp.MustCompile(`^\s*@import\s*(?:url\(\s*)?["']?(https://[^"')\s]+)["']?\s*\)?\s*;`)

func extractImportLinks(css string) (string, []string) {
	var links []string
	for {
		m := reLeadImport.FindStringSubmatchIndex(css)
		if m == nil {
			break
		}
		links = append(links, css[m[2]:m[3]])
		css = css[m[1]:]
	}
	return css, links
}

func propFamilies(prop string) []string {
	p := strings.ToLower(strings.TrimSpace(prop))
	if strings.HasPrefix(p, "--") {
		return []string{p}
	}
	if strings.HasPrefix(p, "-") {
		if i := strings.IndexByte(p[1:], '-'); i >= 0 {
			p = p[i+2:]
		}
	}
	first := p
	if i := strings.IndexByte(p, '-'); i >= 0 {
		first = p[:i]
	}
	fam := []string{first}
	switch first {
	case "font", "line":
		fam = append(fam, "font", "line")
	case "place", "align", "justify":
		fam = append(fam, "place", "align", "justify")
	case "gap", "row", "column":
		fam = append(fam, "gap", "row", "column")
	case "inset", "top", "right", "bottom", "left":
		fam = append(fam, "inset", "top", "right", "bottom", "left")
	case "all":
		fam = append(fam, "*")
	}
	return fam
}

func declsOverlap(a, b []cssDecl) bool {
	fa := map[string]bool{}
	for _, d := range a {
		for _, f := range propFamilies(d.prop) {
			fa[f] = true
		}
	}
	for _, d := range b {
		for _, f := range propFamilies(d.prop) {
			if fa[f] || fa["*"] || f == "*" {
				return true
			}
		}
	}
	return false
}

func allDecls(n *cssNode) ([]cssDecl, bool) {
	switch n.kind {
	case cssRule:
		return n.decls, true
	case cssGroup:
		var out []cssDecl
		for _, k := range n.kids {
			d, ok := allDecls(k)
			if !ok {
				return nil, false
			}
			out = append(out, d...)
		}
		return out, true
	}

	return nil, rawIsSafe(n.raw) || strings.HasPrefix(strings.ToLower(strings.TrimSpace(n.raw)), "@import")
}

func declsKey(ds []cssDecl) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(strings.ToLower(d.prop) + ":" + d.value + ";")
	}
	return b.String()
}

func mergeable(sel string) bool {
	return !strings.Contains(sel, ":-") && !strings.Contains(sel, "::-")
}

func mergeRules(nodes []*cssNode) []*cssNode {
	var out []*cssNode
	for _, n := range nodes {
		if n.kind == cssGroup {
			n.kids = mergeRules(n.kids)
		}
		if n.kind != cssRule || len(n.decls) == 0 || !mergeable(n.prelude) {
			out = append(out, n)
			continue
		}
		key := declsKey(n.decls)
		target := -1
		for i := len(out) - 1; i >= 0; i-- {
			o := out[i]
			if o.kind == cssRule && mergeable(o.prelude) && declsKey(o.decls) == key {
				target = i
				break
			}

			ds, known := allDecls(o)
			if !known || declsOverlap(ds, n.decls) {
				break
			}
		}
		if target < 0 {
			out = append(out, n)
			continue
		}
		seen := map[string]bool{}
		var sels []string
		for _, s := range append(splitSelectors(out[target].prelude), splitSelectors(n.prelude)...) {
			if s = strings.TrimSpace(s); !seen[s] {
				seen[s] = true
				sels = append(sels, s)
			}
		}
		out[target].prelude = strings.Join(sels, ",")
	}
	return out
}

func mergeIdenticalRules(css string) string {
	return serializeCSS(mergeRules(parseCSSTree(css)))
}
