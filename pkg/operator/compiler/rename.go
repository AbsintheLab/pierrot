package compiler

import (
	"regexp"
	"sort"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var (
	reSimpleName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	reHashWord   = regexp.MustCompile(`#([A-Za-z_][\w-]*)`)
	reLenientSel = regexp.MustCompile(`[.#]([A-Za-z_-][\w-]*)`)
	reWordTok    = regexp.MustCompile(`[A-Za-z0-9_$-]+`)
	reAttrClass  = regexp.MustCompile(`(?i)\[\s*class\b`)
	reAttrID     = regexp.MustCompile(`(?i)\[\s*id\b`)
	reImportHost = regexp.MustCompile(`https?://([^/"')\s]+)`)

	reClassAPI = regexp.MustCompile(`\b(classList|className|getElementsByClassName|querySelector|querySelectorAll|closest|matches|insertAdjacentHTML|innerHTML|outerHTML)\b|setAttribute\s*\(\s*["']class`)
	reIDAPI    = regexp.MustCompile(`\b(getElementById|querySelector|querySelectorAll|closest|matches|insertAdjacentHTML|innerHTML|outerHTML|hashchange)\b|\.id\b|location\s*\.\s*hash|setAttribute\s*\(\s*["']id`)
)

var idRefAttrs = map[string]bool{
	"for": true, "form": true, "list": true, "popovertarget": true, "commandfor": true,
	"headers": true, "aria-labelledby": true, "aria-describedby": true, "aria-controls": true,
	"aria-owns": true, "aria-flowto": true, "aria-details": true, "aria-errormessage": true,
	"aria-activedescendant": true,
}

type nameTok struct {
	kind       byte
	start, end int
}

const attrClass = "class"

func isCSSNameStart(c byte) bool { return c == '_' || c == '-' || isLetter(c) || c >= 0x80 }
func isCSSNameChar(c byte) bool  { return isCSSNameStart(c) || c >= '0' && c <= '9' }

func preludeNames(sel string) (toks []nameTok, ok bool) {
	for i := 0; i < len(sel); i++ {
		switch c := sel[i]; c {
		case '\\':
			return nil, false
		case '"', '\'':
			j := skipJSString(sel, i)
			if j < 0 {
				return nil, false
			}
			i = j
		case '[':
			i = attrSelectorEnd(sel, i)
		case '.', '#':
			if i+1 < len(sel) && isCSSNameStart(sel[i+1]) {
				j := nameEnd(sel, i+1)
				toks = append(toks, nameTok{c, i + 1, j})
				i = j - 1
			}
		}
	}
	return toks, true
}

func attrSelectorEnd(sel string, i int) int {
	depth := 0
	for ; i < len(sel); i++ {
		switch sel[i] {
		case '"', '\'':
			if j := skipJSString(sel, i); j > 0 {
				i = j
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return i
}

type nameTable struct {
	classes, ids    map[string]string
	classOff, idOff bool
	cssC            map[string]bool
	blackC          map[string]bool
}

type scan struct {
	classCount, idCount map[string]int
	blackC, blackI      map[string]bool
	cssC                map[string]bool
	classOff, idOff     bool
}

func (s *scan) lenient(text string) {
	for _, m := range reLenientSel.FindAllStringSubmatch(text, -1) {
		s.blackC[m[1]] = true
		s.blackI[m[1]] = true
	}
}

func rawIsSafe(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	for _, p := range []string{"@font-face", "@keyframes", "@-webkit-keyframes", "@charset", "@property",
		"@counter-style", "@font-feature-values", "@namespace", "@page"} {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

func (s *scan) css(css string) {
	walkCSS(parseCSSTree(css), func(n *cssNode) {
		if n.kind == cssRule {
			s.rule(n)
		} else {
			s.raw(n.raw)
		}
	})
}

func (s *scan) rule(n *cssNode) {
	if reAttrClass.MatchString(n.prelude) {
		s.classOff = true
	}
	if reAttrID.MatchString(n.prelude) {
		s.idOff = true
	}
	if toks, ok := preludeNames(n.prelude); ok {
		s.countNames(n.prelude, toks)
	} else {
		s.lenient(n.prelude)
	}
	for _, d := range n.decls {
		addHashes(s.blackI, d.value)
	}
}

func (s *scan) countNames(prelude string, toks []nameTok) {
	for _, t := range toks {
		name := prelude[t.start:t.end]
		if t.kind == '.' {
			s.classCount[name]++
			s.cssC[name] = true
		} else {
			s.idCount[name]++
		}
	}
}

func (s *scan) raw(raw string) {
	low := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(low, "@import") {
		for _, m := range reImportHost.FindAllStringSubmatch(raw, -1) {
			if m[1] != googleCSSHost {
				s.classOff, s.idOff = true, true
			}
		}
		return
	}
	if !rawIsSafe(raw) {
		s.lenient(raw)
		addHashes(s.blackI, raw)
	}
}

func addHashes(black map[string]bool, text string) {
	for _, m := range reHashWord.FindAllStringSubmatch(text, -1) {
		black[m[1]] = true
	}
}

// buildNameTable picks the short names classes and ids get when prd.minify and
// prd.mangleNames are on. It counts every static class and id in the templates
// of the project and gives the shortest names (a, b, ..., A, ..., aa) to the
// most used ones, so as many bytes as possible are saved. A name only changes
// when the new one is shorter, and a new name never collides with one already
// in use. Names the compiler cannot follow keep their spelling: anything that
// is not a simple name, every #name written in scripts or expressions, and the
// names inside CSS it does not understand. An @import of a stylesheet other
// than Google Fonts turns renaming off, since that CSS can use any name. One
// table serves the whole project, so a component keeps its names on every page.
func buildNameTable(p *entities.Project) *nameTable {
	s := &scan{classCount: map[string]int{}, idCount: map[string]int{}, blackC: map[string]bool{}, blackI: map[string]bool{}, cssC: map[string]bool{}}
	seenCSS := map[string]bool{}
	for _, path := range sortedFiles(p) {
		code := p.Files[path]
		walkNodes(code.Template, s.node)
		addHashes(s.blackI, code.Script)
		for _, cssPath := range code.CSS {
			if seenCSS[cssPath] {
				continue
			}
			seenCSS[cssPath] = true
			if data, err := readCSS(cssPath); err == nil {
				s.css(data)
			}
		}
	}

	t := &nameTable{classOff: s.classOff, idOff: s.idOff, cssC: s.cssC, blackC: s.blackC}
	t.classes = assignNames(s.classCount, s.blackC)
	t.ids = assignNames(s.idCount, s.blackI)
	return t
}

func (s *scan) node(n *entities.Node) {
	if n.Kind == entities.NodeInterp || n.Kind == entities.NodeIf || n.Kind == entities.NodeFor {
		addHashes(s.blackI, n.Text)
	}
	for _, a := range n.Attrs {
		s.attr(a)
	}
}

func (s *scan) attr(a entities.Attr) {
	name := strings.ToLower(a.Name)
	for _, part := range a.Parts {
		addHashes(s.blackI, part.Text)
		if part.Expr {
			continue
		}
		switch name {
		case attrClass:
			countTokens(s.classCount, s.blackC, part.Text)
		case "id":
			countTokens(s.idCount, s.blackI, part.Text)
		}
	}
	addHashes(s.blackI, a.Expr)
}

func countTokens(m map[string]int, black map[string]bool, text string) {
	for _, tok := range strings.Fields(text) {
		if reSimpleName.MatchString(tok) {
			m[tok]++
		} else {
			black[tok] = true
		}
	}
}

func assignNames(count map[string]int, black map[string]bool) map[string]string {
	known := map[string]bool{}
	var names []string
	for n := range count {
		known[n] = true
		if !black[n] && len(n) >= 2 {
			names = append(names, n)
		}
	}
	for n := range black {
		known[n] = true
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] != count[names[j]] {
			return count[names[i]] > count[names[j]]
		}
		return names[i] < names[j]
	})
	out := map[string]string{}
	gen := nameGen{known: known}
	for _, n := range names {
		if short := gen.next(); len(short) < len(n) {
			out[n] = short
		}
	}
	return out
}

const (
	firstChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	restChars  = firstChars + "0123456789"
)

type nameGen struct {
	n     int
	known map[string]bool
}

func (g *nameGen) next() string {
	for {
		s := nameAt(g.n)
		g.n++
		if !g.known[s] {
			return s
		}
	}
}

func nameAt(i int) string {
	length, span := 1, len(firstChars)
	for i >= span {
		i -= span
		length++
		span *= len(restChars)
	}
	b := make([]byte, length)
	for k := length - 1; k > 0; k-- {
		b[k] = restChars[i%len(restChars)]
		i /= len(restChars)
	}
	b[0] = firstChars[i]
	return string(b)
}

type pageNames struct {
	t              *nameTable
	classOn, idOn  bool
	blackC, blackI map[string]bool
}

func (pn *pageNames) enabled() bool { return pn != nil && (pn.classOn || pn.idOn) }

func (pn *pageNames) disable() { pn.classOn, pn.idOn = false, false }

func words(text string, inStrings bool) []string {
	mask := jsMask(text)
	b := make([]byte, len(text))
	for i := range b {
		if mask[i] == inStrings {
			b[i] = text[i]
		} else {
			b[i] = ' '
		}
	}
	return reWordTok.FindAllString(string(b), -1)
}

// forPage decides how far renaming can go on one page. Classes keep their
// spelling when the page's code or template expressions use APIs that see
// class names (classList, className, querySelector, innerHTML...) or import an
// npm package, and ids do the same when the code can reach elements by id,
// because those names only show up at runtime. Words inside strings of the
// script are also kept as classes and ids, and bare words as ids, since
// window.name refers to the element with that id. A page that loads external
// CSS or builds class or id attributes at runtime turns renaming off entirely.
func (t *nameTable) forPage(tree []*entities.Node, code string) *pageNames {
	pn := &pageNames{t: t, classOn: !t.classOff, idOn: !t.idOff, blackC: map[string]bool{}, blackI: map[string]bool{}}

	js := append([]string{code}, exprTexts(tree)...)
	all := strings.Join(js, "\n")
	npm := reNpmJS.MatchString(code)
	if reClassAPI.MatchString(all) || npm {
		pn.classOn = false
	}
	if reIDAPI.MatchString(all) || npm {
		pn.idOn = false
	}
	for _, text := range js {
		pn.blackWords(text)
	}
	walkNodes(tree, pn.checkNode)
	return pn
}

func (pn *pageNames) blackWords(text string) {
	for _, w := range words(text, true) {
		pn.blackC[w], pn.blackI[w] = true, true
	}
	for _, w := range words(text, false) {
		pn.blackI[w] = true
	}
}

func (pn *pageNames) checkNode(n *entities.Node) {
	if n.Kind != entities.NodeElement {
		return
	}
	if strings.EqualFold(n.Tag, "link") && linksStylesheet(n) {
		pn.disable()
	}
	for _, a := range n.Attrs {
		name := strings.ToLower(a.Name)
		dynamic := a.Kind != entities.AttrStatic
		if name == attrClass && dynamic {
			pn.classOn = false
		}
		if (name == "id" || idRefAttrs[name]) && dynamic {
			pn.idOn = false
		}
		for _, part := range a.Parts {
			addHashes(pn.blackI, part.Text)
		}
	}
}

func linksStylesheet(n *entities.Node) bool {
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name, "rel") && strings.Contains(strings.ToLower(a.Literal()), "stylesheet") {
			return true
		}
	}
	return false
}

func (pn *pageNames) class(tok string) string {
	if pn.classOn && !pn.blackC[tok] {
		if s, ok := pn.t.classes[tok]; ok {
			return s
		}
	}
	return tok
}

func (pn *pageNames) id(tok string) string {
	if pn.idOn && !pn.blackI[tok] {
		if s, ok := pn.t.ids[tok]; ok {
			return s
		}
	}
	return tok
}

func mapTokens(text string, fn func(string) string) string {
	toks := strings.Fields(text)
	for i, t := range toks {
		toks[i] = fn(t)
	}
	return strings.Join(toks, " ")
}

func (pn *pageNames) renameClassList(text string) string { return mapTokens(text, pn.class) }

// renameTree returns a copy of the template with the page's short names
// applied to static class and id attributes and to the attributes that point
// at ids (for, form, list, popovertarget, headers and the aria-* references).
// A class that no stylesheet of the project uses and no script mentions is
// dropped from the HTML on the way, and a class attribute left empty goes
// away. Attributes written with expressions are never touched; forPage has
// already turned renaming off where such expressions could produce names.
func (pn *pageNames) renameTree(nodes []*entities.Node) []*entities.Node {
	if !pn.enabled() {
		return nodes
	}
	out := make([]*entities.Node, len(nodes))
	for i, n := range nodes {
		c := *n
		if n.Kind == entities.NodeElement {
			c.Attrs = pn.renameAttrs(n.Attrs)
		}
		c.Children = pn.renameTree(n.Children)
		c.Else = pn.renameTree(n.Else)
		out[i] = &c
	}
	return out
}

func (pn *pageNames) dead(tok string) bool {
	return pn.classOn && reSimpleName.MatchString(tok) && !pn.t.cssC[tok] && !pn.t.blackC[tok] && !pn.blackC[tok]
}

func (pn *pageNames) renameAttrs(attrs []entities.Attr) []entities.Attr {
	changed := false
	res := make([]entities.Attr, 0, len(attrs))
	for _, a := range attrs {
		na, keep, ch := pn.renameAttr(a)
		changed = changed || ch
		if keep {
			res = append(res, na)
		}
	}
	if !changed {
		return attrs
	}
	return res
}

func (pn *pageNames) renameAttr(a entities.Attr) (renamed entities.Attr, keep, changed bool) {
	if a.Kind != entities.AttrStatic {
		return a, true, false
	}
	name := strings.ToLower(a.Name)
	switch {
	case name == attrClass && pn.classOn:
		return pn.renameClassAttr(a)
	case (name == "id" || idRefAttrs[name]) && pn.idOn:
		old := a.Literal()
		ids := mapTokens(old, pn.id)
		if ids == strings.Join(strings.Fields(old), " ") {
			return a, true, false
		}
		a.Parts = []entities.Part{{Text: ids}}
		return a, true, true
	}
	return a, true, false
}

func (pn *pageNames) renameClassAttr(a entities.Attr) (renamed entities.Attr, keep, changed bool) {
	old := strings.Fields(a.Literal())
	var kept []string
	for _, tok := range old {
		if !pn.dead(tok) {
			kept = append(kept, pn.class(tok))
		}
	}
	classes := strings.Join(kept, " ")
	changed = classes != strings.Join(old, " ") || len(old) == 0
	if len(kept) == 0 {
		return a, false, changed
	}
	a.Parts = []entities.Part{{Text: classes}}
	return a, true, changed
}

func (pn *pageNames) renameCSS(css string) string {
	if !pn.enabled() {
		return css
	}
	nodes := parseCSSTree(css)
	eachRule(nodes, true, func(n *cssNode, _ bool) {
		n.prelude = pn.renamePrelude(n.prelude)
	})
	return serializeCSS(nodes)
}

func (pn *pageNames) renamePrelude(sel string) string {
	toks, ok := preludeNames(sel)
	if !ok || len(toks) == 0 {
		return sel
	}
	var b strings.Builder
	last := 0
	for _, t := range toks {
		name := sel[t.start:t.end]
		var repl string
		if t.kind == '.' {
			repl = pn.class(name)
		} else {
			repl = pn.id(name)
		}
		b.WriteString(sel[last:t.start])
		b.WriteString(repl)
		last = t.end
	}
	b.WriteString(sel[last:])
	return b.String()
}
