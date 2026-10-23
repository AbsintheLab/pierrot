package services

import (
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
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
			depth := 0
			for ; i < len(sel); i++ {
				if sel[i] == '"' || sel[i] == '\'' {
					if j := skipJSString(sel, i); j > 0 {
						i = j
					}
					continue
				}
				if sel[i] == '[' {
					depth++
				} else if sel[i] == ']' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
		case '.', '#':
			if i+1 < len(sel) && isCSSNameStart(sel[i+1]) {
				j := i + 1
				for j < len(sel) && isCSSNameChar(sel[j]) {
					j++
				}
				toks = append(toks, nameTok{c, i + 1, j})
				i = j - 1
			}
		}
	}
	return toks, true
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
	var walk func(ns []*cssNode)
	walk = func(ns []*cssNode) {
		for _, n := range ns {
			switch n.kind {
			case cssGroup:
				walk(n.kids)
			case cssRule:
				if reAttrClass.MatchString(n.prelude) {
					s.classOff = true
				}
				if reAttrID.MatchString(n.prelude) {
					s.idOff = true
				}
				if toks, ok := preludeNames(n.prelude); !ok {
					s.lenient(n.prelude)
				} else {
					for _, t := range toks {
						name := n.prelude[t.start:t.end]
						if t.kind == '.' {
							s.classCount[name]++
							s.cssC[name] = true
						} else {
							s.idCount[name]++
						}
					}
				}
				for _, d := range n.decls {
					for _, m := range reHashWord.FindAllStringSubmatch(d.value, -1) {
						s.blackI[m[1]] = true
					}
				}
			case cssRaw:
				low := strings.ToLower(strings.TrimSpace(n.raw))
				if strings.HasPrefix(low, "@import") {

					for _, m := range reImportHost.FindAllStringSubmatch(n.raw, -1) {
						if m[1] != googleCSSHost {
							s.classOff, s.idOff = true, true
						}
					}
				}
				if !rawIsSafe(n.raw) && !strings.HasPrefix(low, "@import") {
					s.lenient(n.raw)
					for _, m := range reHashWord.FindAllStringSubmatch(n.raw, -1) {
						s.blackI[m[1]] = true
					}
				}
			}
		}
	}
	walk(parseCSSTree(css))
}

func buildNameTable(p *entities.Project) *nameTable {
	s := &scan{classCount: map[string]int{}, idCount: map[string]int{}, blackC: map[string]bool{}, blackI: map[string]bool{}, cssC: map[string]bool{}}

	paths := make([]string, 0, len(p.Files))
	for path := range p.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	count := func(m map[string]int, black map[string]bool, text string) {
		for _, tok := range strings.Fields(text) {
			if reSimpleName.MatchString(tok) {
				m[tok]++
			} else {
				black[tok] = true
			}
		}
	}
	seenCSS := map[string]bool{}
	for _, path := range paths {
		code := p.Files[path]
		walkNodes(code.Template, func(n *entities.Node) {
			switch n.Kind {
			case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
				for _, m := range reHashWord.FindAllStringSubmatch(n.Text, -1) {
					s.blackI[m[1]] = true
				}
			}
			for _, a := range n.Attrs {
				name := strings.ToLower(a.Name)
				for _, part := range a.Parts {
					for _, m := range reHashWord.FindAllStringSubmatch(part.Text, -1) {
						s.blackI[m[1]] = true
					}
					if part.Expr {
						continue
					}
					switch {
					case name == "class":
						count(s.classCount, s.blackC, part.Text)
					case name == "id":
						count(s.idCount, s.blackI, part.Text)
					}
				}
				for _, m := range reHashWord.FindAllStringSubmatch(a.Expr, -1) {
					s.blackI[m[1]] = true
				}
			}
		})
		for _, m := range reHashWord.FindAllStringSubmatch(code.Script, -1) {
			s.blackI[m[1]] = true
		}
		for _, cssPath := range code.Css {
			if seenCSS[cssPath] {
				continue
			}
			seenCSS[cssPath] = true
			if data, err := os.ReadFile(cssPath); err == nil {
				s.css(string(data))
			}
		}
	}

	t := &nameTable{classOff: s.classOff, idOff: s.idOff, cssC: s.cssC, blackC: s.blackC}
	t.classes = assignNames(s.classCount, s.blackC)
	t.ids = assignNames(s.idCount, s.blackI)
	return t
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

func (t *nameTable) forPage(tree []*entities.Node, code string) *pageNames {
	pn := &pageNames{t: t, classOn: !t.classOff, idOn: !t.idOff, blackC: map[string]bool{}, blackI: map[string]bool{}}

	exprs := exprTexts(tree)
	js := append([]string{code}, exprs...)
	all := strings.Join(js, "\n")
	if reClassAPI.MatchString(all) || reNpmJS.MatchString(code) {
		pn.classOn = false
	}
	if reIDAPI.MatchString(all) || reNpmJS.MatchString(code) {
		pn.idOn = false
	}
	for _, text := range js {
		for _, w := range words(text, true) {
			pn.blackC[w], pn.blackI[w] = true, true
		}
		for _, w := range words(text, false) {
			pn.blackI[w] = true
		}
	}

	walkNodes(tree, func(n *entities.Node) {
		if n.Kind != entities.NodeElement {
			return
		}
		if strings.EqualFold(n.Tag, "link") {
			for _, a := range n.Attrs {
				if strings.EqualFold(a.Name, "rel") && strings.Contains(strings.ToLower(a.Literal()), "stylesheet") {
					pn.disable()
				}
			}
		}
		for _, a := range n.Attrs {
			name := strings.ToLower(a.Name)
			if name == "class" && a.Kind != entities.AttrStatic {
				pn.classOn = false
			}
			if (name == "id" || idRefAttrs[name]) && a.Kind != entities.AttrStatic {
				pn.idOn = false
			}
			for _, part := range a.Parts {
				for _, m := range reHashWord.FindAllStringSubmatch(part.Text, -1) {
					pn.blackI[m[1]] = true
				}
			}
		}
	})
	return pn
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

func (pn *pageNames) mapTokens(text string, fn func(string) string) string {
	toks := strings.Fields(text)
	for i, t := range toks {
		toks[i] = fn(t)
	}
	return strings.Join(toks, " ")
}

func (pn *pageNames) renameClassList(text string) string { return pn.mapTokens(text, pn.class) }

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
		if a.Kind == entities.AttrStatic {
			name := strings.ToLower(a.Name)
			switch {
			case name == "class" && pn.classOn:
				old := strings.Fields(a.Literal())
				var kept []string
				for _, tok := range old {
					if !pn.dead(tok) {
						kept = append(kept, pn.class(tok))
					}
				}
				renamed := strings.Join(kept, " ")
				if renamed != strings.Join(old, " ") || len(old) == 0 {
					changed = true
				}
				if len(kept) == 0 {
					continue
				}
				a.Parts = []entities.Part{{Text: renamed}}
			case (name == "id" || idRefAttrs[name]) && pn.idOn:
				old := a.Literal()
				renamed := pn.mapTokens(old, pn.id)
				if renamed != strings.Join(strings.Fields(old), " ") {
					changed = true
					a.Parts = []entities.Part{{Text: renamed}}
				}
			}
		}
		res = append(res, a)
	}
	if !changed {
		return attrs
	}
	return res
}

func (pn *pageNames) renameCSS(css string) string {
	if !pn.enabled() {
		return css
	}
	nodes := parseCSSTree(css)
	var walk func(ns []*cssNode)
	walk = func(ns []*cssNode) {
		for _, n := range ns {
			switch n.kind {
			case cssGroup:
				walk(n.kids)
			case cssRule:
				n.prelude = pn.renamePrelude(n.prelude)
			}
		}
	}
	walk(nodes)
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
		repl := name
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
