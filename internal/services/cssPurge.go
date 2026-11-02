package services

import (
	"os"
	"regexp"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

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
	walkNodes(tree, func(n *entities.Node) {
		if n.Kind != entities.NodeElement {
			return
		}
		u.tags[strings.ToLower(n.Tag)] = true
		for _, a := range n.Attrs {
			name := strings.ToLower(a.Name)
			switch {
			case name == "class":
				for _, p := range a.Parts {
					if p.Expr {
						u.keepClass = true
					}
					for _, w := range reWord.FindAllString(p.Text, -1) {
						u.classes[w] = true
					}
				}
			case name == "id":
				for _, p := range a.Parts {
					if p.Expr {
						u.keepID = true
					}
					for _, w := range reWord.FindAllString(p.Text, -1) {
						u.ids[w] = true
					}
				}
			}
		}
	})

	for _, w := range reWord.FindAllString(script, -1) {
		u.classes[w] = true
		u.ids[w] = true
	}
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
	u.extra = ex.String()
	var tx strings.Builder
	walkNodes(tree, func(n *entities.Node) {
		if n.Kind == entities.NodeText {
			tx.WriteString(n.Text)
		}
	})
	u.text = tx.String()
	return u
}

var (
	reNotLike   = regexp.MustCompile(`:(not|is|where|has)\([^)]*\)`)
	reAttrSel   = regexp.MustCompile(`\[[^\]]*\]`)
	reClassSel  = regexp.MustCompile(`\.(-?[_a-zA-Z][\w-]*)`)
	reIDSel     = regexp.MustCompile(`#(-?[_a-zA-Z][\w-]*)`)
	reTagSel    = regexp.MustCompile(`(?:^|[\s>+~])([a-zA-Z][\w-]*)`)
	rePseudoArg = regexp.MustCompile(`::?[\w-]+(\([^)]*\))?`)
)

func (u *cssUsage) selectorUsed(sel string) bool {
	s := strings.TrimSpace(sel)
	if s == "" {
		return false
	}
	s = reNotLike.ReplaceAllString(s, "")
	s = reAttrSel.ReplaceAllString(s, "")
	s = rePseudoArg.ReplaceAllString(s, "")
	if !u.keepClass {
		for _, m := range reClassSel.FindAllStringSubmatch(s, -1) {
			if !u.classes[m[1]] {
				return false
			}
		}
	}
	if !u.keepID {
		for _, m := range reIDSel.FindAllStringSubmatch(s, -1) {
			if !u.ids[m[1]] {
				return false
			}
		}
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

func purgeCSS(css string, u *cssUsage) string {
	var out strings.Builder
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
			out.WriteString(css[start:])
			break
		}
		if css[i] == ';' {
			out.WriteString(css[start : i+1])
			i++
			continue
		}
		prelude := strings.TrimSpace(css[start:i])
		end := matchCSSBlock(css, i)
		if end < 0 {
			out.WriteString(css[start:])
			break
		}
		body := css[i+1 : end]
		i = end + 1

		if strings.HasPrefix(prelude, "@") {
			name := strings.ToLower(strings.Fields(prelude + " ")[0])
			switch name {
			case "@media", "@supports", "@layer", "@container":
				inner := purgeCSS(body, u)
				if strings.TrimSpace(inner) != "" {
					out.WriteString(prelude + "{" + inner + "}")
				}
			default:
				out.WriteString(prelude + "{" + body + "}")
			}
			continue
		}
		var keep []string
		for _, sel := range splitSelectors(prelude) {
			sel, possible := u.resolveAttr(sel)
			if possible && u.selectorUsed(sel) {
				keep = append(keep, strings.TrimSpace(sel))
			}
		}
		if len(keep) > 0 {
			out.WriteString(strings.Join(keep, ",") + "{" + body + "}")
		}
	}
	return out.String()
}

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
			q := s[j]
			for j++; j < len(s) && s[j] != q; j++ {
				if s[j] == '\\' {
					j++
				}
			}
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
			q := css[i]
			for i++; i < len(css) && css[i] != q; i++ {
				if css[i] == '\\' {
					i++
				}
			}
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

// inlineCSSMark prefixa, em CodeInput.Css, o CSS que veio de um bloco <style>
// (em vez do caminho de um .css importado).
const inlineCSSMark = "\x00"

// readCSS devolve o conteúdo de um item de CodeInput.Css: o próprio texto, se
// veio de <style>, ou o arquivo .css.
func readCSS(item string) (string, error) {
	if strings.HasPrefix(item, inlineCSSMark) {
		return item[len(inlineCSSMark):], nil
	}
	data, err := os.ReadFile(item)
	return string(data), err
}

func hoistImports(css string) string {
	var imports, rest strings.Builder
	seen := map[string]bool{}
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
			rest.WriteByte(css[i])
			i++
			continue
		}
		start := i
		i = preludeEnd(css, i)
		if i >= len(css) {
			rest.WriteString(css[start:])
			break
		}
		if css[i] == ';' {
			stmt := strings.TrimSpace(css[start : i+1])
			i++
			if strings.HasPrefix(strings.ToLower(stmt), "@import") {
				if !seen[stmt] {
					seen[stmt] = true
					imports.WriteString(stmt + "\n")
				}
				continue
			}
			rest.WriteString(stmt)
			continue
		}
		end := matchCSSBlock(css, i)
		if end < 0 {
			rest.WriteString(css[start:])
			break
		}
		rest.WriteString(css[start : end+1])
		i = end + 1
	}
	return imports.String() + rest.String()
}

var reAttrEq = regexp.MustCompile(`\[\s*([\w-]+)\s*(?:=\s*(?:"([^"]*)"|'([^']*)'|([^\]\s"']+)))?\s*\]`)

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
