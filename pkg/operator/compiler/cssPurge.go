package compiler

import (
	"os"
	"regexp"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// cssUsage is what one page can match with its CSS: the tags, classes and ids
// of its expanded template, plus every word of its JavaScript counted as a
// possible class or id, since scripts build class names in ways the compiler
// cannot follow. A class or id attribute written as an expression turns the
// pruning of classes or ids off for the page (keepClass, keepID). staticAttrs
// holds the attributes the build folded into <html> (see foldDOMEffects) and
// resolved records which of them some selector used. extra and text keep the
// page's JavaScript and visible text for the other optimizers.
type cssUsage struct {
	classes   map[string]bool
	ids       map[string]bool
	tags      map[string]bool
	keepClass bool
	keepID    bool

	staticAttrs map[string]string
	resolved    map[string]bool

	extra string
	text  string

	names *pageNames
}

var reWord = regexp.MustCompile(`[A-Za-z0-9_-]+`)

func collectUsage(tree []*entities.Node, script string) *cssUsage {
	u := &cssUsage{classes: map[string]bool{}, ids: map[string]bool{}, tags: map[string]bool{"html": true, "body": true}, resolved: map[string]bool{}}
	walkNodes(tree, u.element)
	for _, w := range reWord.FindAllString(script, -1) {
		u.classes[w] = true
		u.ids[w] = true
	}
	u.extra = usageExtra(tree, script)
	u.text = treeText(tree)
	return u
}

func (u *cssUsage) element(n *entities.Node) {
	if n.Kind != entities.NodeElement {
		return
	}
	u.tags[strings.ToLower(n.Tag)] = true
	for _, a := range n.Attrs {
		switch strings.ToLower(a.Name) {
		case attrClass:
			if addWords(u.classes, a.Parts) {
				u.keepClass = true
			}
		case "id":
			if addWords(u.ids, a.Parts) {
				u.keepID = true
			}
		}
	}
}

func addWords(set map[string]bool, parts []entities.Part) (dynamic bool) {
	for _, p := range parts {
		if p.Expr {
			dynamic = true
		}
		for _, w := range reWord.FindAllString(p.Text, -1) {
			set[w] = true
		}
	}
	return dynamic
}

func usageExtra(tree []*entities.Node, script string) string {
	var ex strings.Builder
	ex.WriteString(script)
	for _, e := range exprTexts(tree) {
		ex.WriteString("\n" + e)
	}
	walkNodes(tree, func(n *entities.Node) {
		for _, a := range n.Attrs {
			for _, part := range a.Parts {
				ex.WriteString("\n" + part.Text)
			}
		}
	})
	return ex.String()
}

func treeText(tree []*entities.Node) string {
	var tx strings.Builder
	walkNodes(tree, func(n *entities.Node) {
		if n.Kind == entities.NodeText {
			tx.WriteString(n.Text)
		}
	})
	return tx.String()
}

func (u *cssUsage) addNames(classes, ids []string) {
	for _, c := range classes {
		u.classes[c] = true
	}
	for _, id := range ids {
		u.ids[id] = true
	}
}

var (
	reNotLike   = regexp.MustCompile(`:(not|is|where|has)\([^)]*\)`)
	reAttrSel   = regexp.MustCompile(`\[[^\]]*\]`)
	reClassSel  = regexp.MustCompile(`\.(-?[_a-zA-Z][\w-]*)`)
	reIDSel     = regexp.MustCompile(`#(-?[_a-zA-Z][\w-]*)`)
	reTagSel    = regexp.MustCompile(`(?:^|[\s>+~])([a-zA-Z][\w-]*)`)
	rePseudoArg = regexp.MustCompile(`::?[\w-]+(\([^)]*\))?`)
)

// selectorUsed reports whether a selector can match something on the page.
// The arguments of :not, :is, :where and :has, attribute selectors and
// pseudo-classes are ignored, which can only keep more. Every class, id and
// tag left in the selector then has to be one the page uses. Combinators are
// not followed, which errs on the safe side: a rule is only dropped when one of
// its parts cannot exist on the page at all.
func (u *cssUsage) selectorUsed(sel string) bool {
	s := strings.TrimSpace(sel)
	if s == "" {
		return false
	}
	s = reNotLike.ReplaceAllString(s, "")
	s = reAttrSel.ReplaceAllString(s, "")
	s = rePseudoArg.ReplaceAllString(s, "")
	if !u.keepClass && !allIn(reClassSel, s, u.classes) {
		return false
	}
	if !u.keepID && !allIn(reIDSel, s, u.ids) {
		return false
	}
	s = reClassSel.ReplaceAllString(s, "")
	s = reIDSel.ReplaceAllString(s, "")
	for _, m := range reTagSel.FindAllStringSubmatch(s, -1) {
		if !u.tags[strings.ToLower(m[1])] {
			return false
		}
	}
	return true
}

func allIn(re *regexp.Regexp, s string, set map[string]bool) bool {
	for _, m := range re.FindAllStringSubmatch(s, -1) {
		if !set[m[1]] {
			return false
		}
	}
	return true
}

// purgeCSS removes from css the selectors the page cannot match, and the rules
// left without any. Rules inside @media, @supports, @layer and @container are
// pruned the same way, and the group goes away when nothing is left in it.
// Other at-rules (@font-face, @keyframes...) and anything that is not a block
// stay as they are. The builder runs this for each page with that page's
// usage, so a rule needed by a single page does not ship with all the others.
func purgeCSS(css string, u *cssUsage) string {
	var out strings.Builder
	eachCSSItem(css, func(it cssItem) {
		switch {
		case !it.block:
			out.WriteString(it.raw)
		case strings.HasPrefix(it.prelude, "@"):
			out.WriteString(u.purgeAt(it.prelude, it.body))
		default:
			if keep := u.usedSelectors(it.prelude); len(keep) > 0 {
				out.WriteString(strings.Join(keep, ",") + "{" + it.body + "}")
			}
		}
	})
	return out.String()
}

func (u *cssUsage) purgeAt(prelude, body string) string {
	switch strings.ToLower(strings.Fields(prelude + " ")[0]) {
	case "@media", "@supports", "@layer", "@container":
		if inner := purgeCSS(body, u); strings.TrimSpace(inner) != "" {
			return prelude + "{" + inner + "}"
		}
		return ""
	}
	return prelude + "{" + body + "}"
}

func (u *cssUsage) usedSelectors(prelude string) []string {
	var keep []string
	for _, sel := range splitSelectors(prelude) {
		sel, possible := u.resolveAttr(sel)
		if possible && u.selectorUsed(sel) {
			keep = append(keep, strings.TrimSpace(sel))
		}
	}
	return keep
}

type cssItem struct {
	raw           string
	prelude, body string
	block         bool
}

func eachCSSItem(css string, fn func(cssItem)) {
	for i := 0; i < len(css); {
		start := skipCSSSpace(css, i)
		if start < 0 || start >= len(css) {
			return
		}
		it, next := cssItemAt(css, start)
		fn(it)
		if next < 0 {
			return
		}
		i = next
	}
}

func cssItemAt(css string, start int) (it cssItem, next int) {
	i := preludeEnd(css, start)
	if i >= len(css) {
		return cssItem{raw: css[start:]}, -1
	}
	if css[i] == ';' {
		return cssItem{raw: css[start : i+1]}, i + 1
	}
	end := matchCSSBlock(css, i)
	if end < 0 {
		return cssItem{raw: css[start:]}, -1
	}
	return cssItem{prelude: strings.TrimSpace(css[start:i]), body: css[i+1 : end], block: true}, end + 1
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }

func matchCSSBlock(s string, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		switch s[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j
			}
		case '"', '\'':
			j = quotedEnd(s, j)
		}
	}
	return -1
}

func splitSelectors(s string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	return append(out, s[last:])
}

func preludeEnd(css string, i int) int {
	depth := 0
	for ; i < len(css); i++ {
		switch css[i] {
		case '"', '\'':
			i = quotedEnd(css, i)
		case '(':
			depth++
		case ')':
			depth--
		case '{', ';':
			if depth <= 0 {
				return i
			}
		}
	}
	return i
}

// inlineCSSMark prefixes, in CodeInput.CSS, the CSS that came from a <style>
// block instead of the path of an imported .css file. A NUL byte never shows
// up in a path, so the two cannot be confused.
const inlineCSSMark = "\x00"

func readCSS(item string) (string, error) {
	if strings.HasPrefix(item, inlineCSSMark) {
		return item[len(inlineCSSMark):], nil
	}
	data, err := os.ReadFile(item)
	return string(data), err
}

func hoistImports(css string) string {
	h := &importHoister{seen: map[string]bool{}}
	for i := 0; i >= 0 && i < len(css); {
		i = h.step(css, i)
	}
	return h.imports.String() + h.rest.String()
}

type importHoister struct {
	imports, rest strings.Builder
	seen          map[string]bool
}

func (h *importHoister) step(css string, i int) int {
	if strings.HasPrefix(css[i:], "/*") {
		end := strings.Index(css[i+2:], "*/")
		if end < 0 {
			return -1
		}
		return i + 2 + end + 2
	}
	if isCSSSpace(css[i]) {
		h.rest.WriteByte(css[i])
		return i + 1
	}
	start := i
	i = preludeEnd(css, i)
	if i >= len(css) {
		h.rest.WriteString(css[start:])
		return -1
	}
	if css[i] == ';' {
		h.statement(strings.TrimSpace(css[start : i+1]))
		return i + 1
	}
	end := matchCSSBlock(css, i)
	if end < 0 {
		h.rest.WriteString(css[start:])
		return -1
	}
	h.rest.WriteString(css[start : end+1])
	return end + 1
}

func (h *importHoister) statement(stmt string) {
	if !strings.HasPrefix(strings.ToLower(stmt), "@import") {
		h.rest.WriteString(stmt)
		return
	}
	if !h.seen[stmt] {
		h.seen[stmt] = true
		h.imports.WriteString(stmt + "\n")
	}
}

var reAttrEq = regexp.MustCompile(`\[\s*([\w-]+)\s*(?:=\s*(?:"([^"]*)"|'([^']*)'|([^\]\s"']+)))?\s*\]`)

// resolveAttr decides attribute selectors on the attributes the build folded
// into <html>, such as data-theme set by a page with
// `document.documentElement.setAttribute("data-theme", "light")`. Folding only
// happens when nothing else changes that attribute, so its value is fixed for
// the page: [data-theme="dark"] can never match and the whole selector is
// dropped (possible is false), while [data-theme] and [data-theme="light"]
// always match and become :root. Attributes that elements of the template also
// use are not in staticAttrs and their selectors stay as written.
func (u *cssUsage) resolveAttr(sel string) (string, bool) {
	if len(u.staticAttrs) == 0 {
		return sel, true
	}
	possible := true
	out := reAttrEq.ReplaceAllStringFunc(sel, func(m string) string {
		sub := reAttrEq.FindStringSubmatch(m)
		want, known := u.staticAttrs[sub[1]]
		if !known {
			return m
		}
		if strings.Contains(m, "=") {
			val := sub[2] + sub[3] + sub[4]
			if val != want {
				possible = false
				return m
			}
		}
		u.resolved[sub[1]] = true
		return ":root"
	})
	return out, possible
}
