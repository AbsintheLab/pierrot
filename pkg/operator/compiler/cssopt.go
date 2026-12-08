package compiler

import (
	"net/url"
	"regexp"
	"strings"
)

type cssDecl struct{ prop, value string }

// cssNode is one item of a stylesheet as the optimizers see it. A rule has a
// prelude, its selectors, and decls. A group is an at-rule that holds rules
// (@media, @supports, @layer, @container) and keeps them in kids. Anything
// else, such as @import, @font-face, @keyframes or a rule the parser does not
// understand, is kept as raw text and written back exactly as it came.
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
	eachCSSItem(css, func(it cssItem) {
		if it.block {
			out = append(out, blockNode(it.prelude, it.body))
		} else {
			out = append(out, &cssNode{raw: it.raw})
		}
	})
	return out
}

func skipCSSSpace(css string, i int) int {
	for i < len(css) {
		switch {
		case strings.HasPrefix(css[i:], "/*"):
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				return -1
			}
			i += 2 + end + 2
		case isCSSSpace(css[i]):
			i++
		default:
			return i
		}
	}
	return i
}

func blockNode(prelude, body string) *cssNode {
	switch {
	case strings.HasPrefix(prelude, "@"):
		switch strings.ToLower(strings.Fields(prelude + " ")[0]) {
		case "@media", "@supports", "@layer", "@container":
			return &cssNode{kind: cssGroup, prelude: prelude, kids: parseCSSTree(body)}
		}
		return &cssNode{raw: prelude + "{" + body + "}"}
	case strings.Contains(body, "{"):
		return &cssNode{raw: prelude + "{" + body + "}"}
	}
	return &cssNode{kind: cssRule, prelude: prelude, decls: splitDecls(body)}
}

func splitDecls(body string) []cssDecl {
	var decls []cssDecl
	depth, last := 0, 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '"', '\'':
			i = quotedEnd(body, i)
		case '(':
			depth++
		case ')':
			depth--
		case ';':
			if depth <= 0 {
				decls = appendDecl(decls, body[last:i])
				last = i + 1
			}
		}
	}
	return appendDecl(decls, body[last:])
}

func quotedEnd(s string, i int) int {
	q := s[i]
	for i++; i < len(s) && s[i] != q; i++ {
		if s[i] == '\\' {
			i++
		}
	}
	return i
}

func appendDecl(decls []cssDecl, piece string) []cssDecl {
	piece = strings.TrimSpace(piece)
	if piece == "" {
		return decls
	}
	if c := strings.IndexByte(piece, ':'); c > 0 {
		return append(decls, cssDecl{strings.TrimSpace(piece[:c]), strings.TrimSpace(piece[c+1:])})
	}
	return append(decls, cssDecl{"", piece})
}

func serializeCSS(nodes []*cssNode) string {
	var b strings.Builder
	for _, n := range nodes {
		switch n.kind {
		case cssRaw:
			b.WriteString(n.raw)
		case cssRule:
			writeRule(&b, n)
		case cssGroup:
			if inner := serializeCSS(n.kids); strings.TrimSpace(inner) != "" {
				b.WriteString(n.prelude + "{" + inner + "}")
			}
		}
	}
	return b.String()
}

func writeRule(b *strings.Builder, n *cssNode) {
	if len(n.decls) == 0 {
		return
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
		j := closingParen(text, i+3)
		if j < 0 {
			break
		}
		out.WriteString(text[:i])
		if varName(text[i+4:j]) == name {
			out.WriteString(value)
		} else {
			out.WriteString(text[i : j+1])
		}
		text = text[j+1:]
	}
	out.WriteString(text)
	return out.String()
}

func closingParen(s string, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

func varName(args string) string {
	ref, _, _ := strings.Cut(args, ",")
	return strings.TrimSpace(ref)
}

func minifyCustomValue(v string) string {
	var out strings.Builder
	space := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch c {
		case '"', '\'':
			end := skipJSString(v, i)
			if end < 0 {
				return v
			}
			writeAfterSpace(&out, space, v[i:end+1])
			i = end
		case ' ', '\t', '\n', '\r':
			space = true
			continue
		default:
			if space && out.Len() > 0 && spaceNeeded(out.String()[out.Len()-1], c) {
				out.WriteByte(' ')
			}
			out.WriteByte(c)
		}
		space = false
	}
	return out.String()
}

func writeAfterSpace(out *strings.Builder, space bool, s string) {
	if space && out.Len() > 0 {
		out.WriteByte(' ')
	}
	out.WriteString(s)
}

func spaceNeeded(last, c byte) bool {
	return last != ',' && last != '(' && c != ',' && c != ')'
}

// optimizeVars removes the custom properties nothing reads and inlines the
// simple ones. A property is dead when no var() outside dead declarations
// refers to it and extra, the page's HTML and JavaScript, never mentions it;
// removing one can leave another unused, so this repeats until nothing
// changes. A property declared once, on :root or html outside any group, with
// a short value and no var() inside, is replaced by its value wherever var()
// reads it, unless extra mentions it, because scripts may read or set it at
// runtime. The values of the properties that remain get their spaces trimmed.
func optimizeVars(css, extra string) string {
	nodes := parseCSSTree(css)
	decls := customProps(nodes)
	if len(decls) == 0 {
		return css
	}
	mentioned := map[string]bool{}
	for _, m := range reVarName.FindAllString(extra, -1) {
		mentioned[m] = true
	}
	dead := deadVars(nodes, decls, mentioned)
	applyVars(nodes, dead, inlineVars(decls, dead, mentioned))
	return serializeCSS(nodes)
}

type varDecl struct {
	rule *cssNode
	idx  int
	top  bool
}

func customProps(nodes []*cssNode) map[string][]varDecl {
	decls := map[string][]varDecl{}
	eachRule(nodes, true, func(n *cssNode, top bool) {
		for i, d := range n.decls {
			if strings.HasPrefix(d.prop, "--") {
				decls[d.prop] = append(decls[d.prop], varDecl{n, i, top})
			}
		}
	})
	return decls
}

func eachRule(ns []*cssNode, top bool, fn func(*cssNode, bool)) {
	for _, n := range ns {
		switch n.kind {
		case cssRule:
			fn(n, top)
		case cssGroup:
			eachRule(n.kids, false, fn)
		}
	}
}

func deadVars(nodes []*cssNode, decls map[string][]varDecl, mentioned map[string]bool) map[string]bool {
	dead := map[string]bool{}
	for {
		live := liveVars(nodes, dead, mentioned)
		changed := false
		for name := range decls {
			if !live[name] && !dead[name] {
				dead[name] = true
				changed = true
			}
		}
		if !changed {
			return dead
		}
	}
}

func liveVars(nodes []*cssNode, dead, mentioned map[string]bool) map[string]bool {
	live := map[string]bool{}
	for k := range mentioned {
		live[k] = true
	}
	mark := func(text string) {
		for _, m := range reVarRef.FindAllStringSubmatch(text, -1) {
			live[m[1]] = true
		}
	}
	walkCSS(nodes, func(n *cssNode) {
		if n.kind == cssRaw {
			mark(n.raw)
			return
		}
		for _, d := range n.decls {
			if strings.HasPrefix(d.prop, "--") && dead[d.prop] {
				continue
			}
			mark(d.value)
		}
	})
	return live
}

func inlineVars(decls map[string][]varDecl, dead, mentioned map[string]bool) map[string]string {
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
	return inline
}

func applyVars(nodes []*cssNode, dead map[string]bool, inline map[string]string) {
	walkCSS(nodes, func(n *cssNode) {
		if n.kind == cssRaw {
			n.raw = inlineVarCalls(n.raw, inline)
			return
		}
		kept := n.decls[:0]
		for _, d := range n.decls {
			if nd, keep := applyVarDecl(d, dead, inline); keep {
				kept = append(kept, nd)
			}
		}
		n.decls = kept
	})
}

func applyVarDecl(d cssDecl, dead map[string]bool, inline map[string]string) (cssDecl, bool) {
	if strings.HasPrefix(d.prop, "--") {
		if _, ok := inline[d.prop]; ok || dead[d.prop] {
			return d, false
		}
		d.value = minifyCustomValue(d.value)
	}
	d.value = inlineVarCalls(d.value, inline)
	return d, true
}

func inlineVarCalls(text string, inline map[string]string) string {
	for name, v := range inline {
		text = replaceVarCalls(text, name, v)
	}
	return text
}

var reGoogleImport = regexp.MustCompile(`@import\s*(?:url\(\s*)?["']?(https://fonts\.googleapis\.com/[^"')\s]+)["']?\s*\)?([^;]*);`)

var reImportStmt = regexp.MustCompile(`@import[^;]*;`)

const familyParam = "family="

func familiesOf(rawURL string) []string {
	u, err := url.Parse(strings.ReplaceAll(rawURL, ";", "%3B"))
	if err != nil {
		return nil
	}
	var names []string
	for _, kv := range strings.Split(u.RawQuery, "&") {
		val, ok := strings.CutPrefix(kv, familyParam)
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
		base, query, _ := strings.Cut(m[1], "?")
		params, kept := usedFamilyParams(query, hay)
		if kept == 0 {
			return ""
		}
		return `@import"` + base + "?" + strings.Join(params, "&") + `"` + m[2] + ";"
	})
}

func usedFamilyParams(query, hay string) ([]string, int) {
	var params []string
	kept := 0
	for _, kv := range strings.Split(query, "&") {
		val, isFam := strings.CutPrefix(kv, familyParam)
		if !isFam {
			params = append(params, kv)
			continue
		}
		if fams := usedFamilies(val, hay); len(fams) > 0 {
			kept++
			params = append(params, familyParam+strings.Join(fams, "|"))
		}
	}
	return params, kept
}

func usedFamilies(val, hay string) []string {
	var fams []string
	for _, fam := range strings.Split(val, "|") {
		if strings.Contains(hay, familyName(fam)) {
			fams = append(fams, fam)
		}
	}
	return fams
}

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

// mergeRules joins a rule into an earlier one with exactly the same
// declarations, so `a{color:red}b{color:red}` becomes `a,b{color:red}`. Order
// matters in CSS, so the earlier rule is only used when nothing between the two
// touches the same properties (shorthands count: margin collides with
// margin-top) and everything in between is understood; an unknown at-rule
// stops the search. Selectors with vendor pseudo-classes are never merged,
// because a browser that does not know one of them drops the whole rule.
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
		target := mergeTarget(out, n)
		if target < 0 {
			out = append(out, n)
			continue
		}
		out[target].prelude = joinSelectors(out[target].prelude, n.prelude)
	}
	return out
}

func mergeTarget(out []*cssNode, n *cssNode) int {
	key := declsKey(n.decls)
	for i := len(out) - 1; i >= 0; i-- {
		o := out[i]
		if o.kind == cssRule && mergeable(o.prelude) && declsKey(o.decls) == key {
			return i
		}
		ds, known := allDecls(o)
		if !known || declsOverlap(ds, n.decls) {
			return -1
		}
	}
	return -1
}

func joinSelectors(a, b string) string {
	seen := map[string]bool{}
	var sels []string
	for _, s := range append(splitSelectors(a), splitSelectors(b)...) {
		if s = strings.TrimSpace(s); !seen[s] {
			seen[s] = true
			sels = append(sels, s)
		}
	}
	return strings.Join(sels, ",")
}

func mergeIdenticalRules(css string) string {
	return serializeCSS(mergeRules(parseCSSTree(css)))
}
