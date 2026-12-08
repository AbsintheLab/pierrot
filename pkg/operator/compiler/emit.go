package compiler

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var reSpaces = regexp.MustCompile(`\s+`)

var blockTags = map[string]bool{
	"html": true, "head": true, "body": true, "title": true, "meta": true, "link": true,
	"div": true, "p": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true, "th": true,
	"section": true, "article": true, "aside": true, "header": true, "footer": true, "nav": true,
	"main": true, "form": true, "fieldset": true, "blockquote": true, "hr": true, "br": true,
	"figure": true, "figcaption": true, "details": true, "summary": true, "address": true,
	"select": true, "option": true, "textarea": true, "pre": true,
}

var rawTextTags = map[string]bool{"pre": true, "textarea": true}

// emitter turns an expanded page template into the static HTML of the page and
// the JavaScript that keeps its dynamic parts alive. Everything static goes
// straight into html. Each dynamic piece (a ${x}, an @if or @for block, an
// attribute with an expression, an event) is tied to an element the script can
// find by id: the element's own static id, or a short numeric id reserved for
// it with marker, never one the page already uses. js collects the calls to
// the runtime's binding helpers (bindText, bindAttr, block, on...). In parallel
// the emitter tries a lean version that needs no runtime at all: when every
// dynamic value is a plain top-level variable and there are no blocks, it
// writes direct textContent updates and listeners instead (leanJS). With omit
// set, which minify turns on, optional end tags such as </p> and </li> are
// left out.
type emitter struct {
	html     strings.Builder
	js       strings.Builder
	n        int
	taken    map[string]bool
	jsx      func(expr string) string
	omit     bool
	omitNext bool

	parent string

	code string
	lean leanMode
}

type leanMode struct {
	off      bool
	vars     []string
	byHandle map[string]string
	updates  []string
	events   []string
	decl     map[string]bool
}

func (e *emitter) leanOff() { e.lean.off = true }

func (e *emitter) plainName(expr string) bool {
	if e.lean.decl == nil {
		e.lean.decl = map[string]bool{}
		for _, n := range topLevelDecls(e.code) {
			e.lean.decl[n] = true
		}
	}
	expr = strings.TrimSpace(expr)
	return isIdent(expr) && e.lean.decl[expr]
}

func (e *emitter) leanVar(handle string) string {
	if e.lean.byHandle == nil {
		e.lean.byHandle = map[string]string{}
	}
	if v, ok := e.lean.byHandle[handle]; ok {
		return v
	}
	v := "$" + strconv.Itoa(len(e.lean.byHandle))
	e.lean.byHandle[handle] = v
	e.lean.vars = append(e.lean.vars, v+"=document.getElementById("+handle+")")
	return v
}

func (e *emitter) leanText(handle, expr string) {
	if e.lean.off {
		return
	}
	e.lean.updates = append(e.lean.updates, e.leanVar(handle)+".textContent="+expr)
}

func (e *emitter) leanJS() string {
	if e.lean.off || (len(e.lean.updates) == 0 && len(e.lean.events) == 0) {
		return ""
	}
	var b strings.Builder
	if len(e.lean.vars) > 0 {
		b.WriteString("var " + strings.Join(e.lean.vars, ",") + ";")
	}
	update := ""
	if len(e.lean.updates) > 0 {
		b.WriteString("const $u=()=>{" + strings.Join(e.lean.updates, ";") + "};")
		update = "$u();"
	}
	for _, ev := range e.lean.events {
		b.WriteString(strings.ReplaceAll(ev, leanUpdateMark, update))
	}
	b.WriteString(update)
	return b.String()
}

func (e *emitter) leanSleep() string {
	if len(e.lean.updates) > 0 {
		return "const $sl=ms=>new Promise(r=>setTimeout(()=>{r();setTimeout($u,0)},ms));"
	}
	return "const $sl=ms=>new Promise(r=>setTimeout(r,ms));"
}

const leanUpdateMark = "\x00U\x00"

func newEmitter(jsx func(string) string) *emitter {
	if jsx == nil {
		jsx = func(s string) string { return s }
	}
	return &emitter{jsx: jsx, taken: map[string]bool{}}
}

func (e *emitter) prepare(tree []*entities.Node, extraIDs []string) {
	for _, id := range extraIDs {
		e.taken[id] = true
	}
	walkNodes(tree, func(n *entities.Node) {
		for _, a := range n.Attrs {
			if strings.EqualFold(a.Name, "id") && a.Kind == entities.AttrStatic && a.Literal() != "" {
				e.taken[a.Literal()] = true
			}
		}
	})
}

func (e *emitter) marker() (lit, attr string) {
	for e.taken[strconv.Itoa(e.n)] {
		e.n++
	}
	lit = strconv.Itoa(e.n)
	e.n++
	return lit, " id=" + lit
}

func (e *emitter) expr(s string) string { return "(" + e.jsx(s) + ")" }

func textAt(children []*entities.Node, i int, raw bool) string {
	s := children[i].Text
	if raw {
		return s
	}
	c := reSpaces.ReplaceAllString(s, " ")
	blockNeighbor := func(j int) bool {
		if j < 0 || j >= len(children) {
			return true
		}
		n := children[j]
		switch n.Kind {
		case entities.NodeElement:
			return blockTags[strings.ToLower(n.Tag)]
		case entities.NodeIf, entities.NodeFor:
			return true
		}
		return false
	}
	if blockNeighbor(i - 1) {
		c = strings.TrimLeft(c, " ")
	}
	if blockNeighbor(i + 1) {
		c = strings.TrimRight(c, " ")
	}
	return c
}

func (e *emitter) top(nodes []*entities.Node, raw bool) {
	for i, n := range nodes {
		switch n.Kind {
		case entities.NodeText:
			e.html.WriteString(textAt(nodes, i, raw))

		case entities.NodeInterp:
			h, attr := e.marker()
			e.html.WriteString("<span" + attr + "></span>")
			fmt.Fprintf(&e.js, "$bt(%s,()=>%s);", h, e.expr(n.Text))
			if e.plainName(n.Text) {
				e.leanText(h, strings.TrimSpace(n.Text)+`??""`)
			} else {
				e.leanOff()
			}

		case entities.NodeElement:
			e.omitNext = e.omit && e.canOmitEnd(nodes, i, raw)
			e.topElement(n, raw)

		case entities.NodeIf, entities.NodeFor:
			h, attr := e.marker()
			e.html.WriteString("<i" + attr + " hidden></i>")
			fmt.Fprintf(&e.js, "$bl(%s,()=>%s);", h, e.blockBody(n))
			e.leanOff()
		}
	}
}

func soleDynamic(children []*entities.Node, raw bool) *entities.Node {
	var found *entities.Node
	for i, c := range children {
		switch c.Kind {
		case entities.NodeText:
			if textAt(children, i, raw) != "" {
				return nil
			}
		case entities.NodeInterp, entities.NodeIf, entities.NodeFor:
			if found != nil {
				return nil
			}
			found = c
		default:
			return nil
		}
	}
	return found
}

func (e *emitter) mixedText(children []*entities.Node, raw bool) (string, string, bool) {
	var parts, lean []string
	leanOK := true
	hasInterp, hasText := false, false
	for i, c := range children {
		switch c.Kind {
		case entities.NodeText:
			if s := html.UnescapeString(textAt(children, i, raw)); s != "" {
				parts = append(parts, jsString(s))
				lean = append(lean, jsString(s))
				hasText = true
			}
		case entities.NodeInterp:
			parts = append(parts, "$v(()=>"+e.expr(c.Text)+")")
			if e.plainName(c.Text) {
				lean = append(lean, "("+strings.TrimSpace(c.Text)+`??"")`)
			} else {
				leanOK = false
			}
			hasInterp = true
		default:
			return "", "", false
		}
	}
	if !hasInterp || !hasText {
		return "", "", false
	}
	leanExpr := ""
	if leanOK {
		leanExpr = strings.Join(lean, "+")
		if !strings.HasPrefix(leanExpr, `"`) {
			leanExpr = `""+` + leanExpr
		}
	}
	return strings.Join(parts, "+"), leanExpr, true
}

func (e *emitter) topElement(n *entities.Node, raw bool) {
	omitEnd := e.omitNext
	e.omitNext = false
	isVoid := voidTags[strings.ToLower(n.Tag)]
	childRaw := raw || rawTextTags[strings.ToLower(n.Tag)]
	c := topContent{}
	if !isVoid {
		c.sole = soleDynamic(n.Children, childRaw)
		if c.sole == nil {
			if m, l, ok := e.mixedText(n.Children, childRaw); ok {
				c.mixed, c.mixedLean = m, l
			}
		}
	}

	h, marker := e.handle(n, c.sole != nil || c.mixed != "")
	e.html.WriteString("<" + n.Tag + marker)
	for _, a := range n.Attrs {
		e.topAttr(a, h, marker)
	}
	e.html.WriteString(">")
	if isVoid {
		return
	}
	e.topChildren(n, h, c, childRaw)
	if !omitEnd {
		e.html.WriteString("</" + n.Tag + ">")
	}
}

type topContent struct {
	sole             *entities.Node
	mixed, mixedLean string
}

func (e *emitter) handle(n *entities.Node, dynamicChildren bool) (h, marker string) {
	needsHandle := dynamicChildren
	staticID := ""
	for _, a := range n.Attrs {
		if a.Kind != entities.AttrStatic {
			needsHandle = true
		} else if strings.EqualFold(a.Name, "id") {
			staticID = a.Literal()
		}
	}
	if !needsHandle {
		return "", ""
	}
	if staticID != "" {
		return jsString(staticID), ""
	}
	return e.marker()
}

func (e *emitter) topAttr(a entities.Attr, h, marker string) {
	switch a.Kind {
	case entities.AttrStatic:
		if marker != "" && strings.EqualFold(a.Name, "id") {
			return
		}
		e.html.WriteString(staticAttr(a))
	case entities.AttrInterp:
		fmt.Fprintf(&e.js, "$ba(%s,%s,()=>%s);", h, jsString(a.Name), e.attrValue(a))
		e.leanOff()
	case entities.AttrEvent:
		fmt.Fprintf(&e.js, "$on(%s,%s,(event)=>(%s));", h, jsString(a.Name), e.callExpr(a.Expr))
		e.leanEvent(h, a)
	case entities.AttrBind:
		x := e.jsx(a.Expr)
		fmt.Fprintf(&e.js, "$bv(%s,()=>%s,(v)=>{%s=v});", h, x, x)
		e.leanOff()
	}
}

func (e *emitter) topChildren(n *entities.Node, h string, c topContent, childRaw bool) {
	switch {
	case c.mixed != "":
		fmt.Fprintf(&e.js, "$bt(%s,()=>%s);", h, c.mixed)
		if c.mixedLean != "" {
			e.leanText(h, c.mixedLean)
		} else {
			e.leanOff()
		}
	case c.sole == nil:
		outer := e.parent
		e.parent = strings.ToLower(n.Tag)
		e.top(n.Children, childRaw)
		e.parent = outer
	case c.sole.Kind == entities.NodeInterp:
		fmt.Fprintf(&e.js, "$bt(%s,()=>%s);", h, e.expr(c.sole.Text))
		if e.plainName(c.sole.Text) {
			e.leanText(h, strings.TrimSpace(c.sole.Text)+`??""`)
		} else {
			e.leanOff()
		}
	default:
		fmt.Fprintf(&e.js, "$bl(%s,()=>%s,1);", h, e.blockBody(c.sole))
		e.leanOff()
	}
}

var reUnquoted = regexp.MustCompile("^[^\\s\"'=<>`]+$")

func safeStatic(name, v string) string {
	if urlAttrs[strings.ToLower(name)] && unsafeURL(v) {
		return "#"
	}
	return v
}

func staticAttr(a entities.Attr) string {
	v := safeStatic(a.Name, a.Literal())
	if v == "" {
		return " " + a.Name
	}
	if reUnquoted.MatchString(v) {
		return " " + a.Name + "=" + v
	}
	return " " + a.Name + `="` + strings.ReplaceAll(v, `"`, "&quot;") + `"`
}

func (e *emitter) attrValue(a entities.Attr) string {
	var parts []string
	for _, p := range a.Parts {
		if p.Expr {
			parts = append(parts, "$v(()=>"+e.expr(p.Text)+")")
		} else if p.Text != "" {
			parts = append(parts, jsString(p.Text))
		}
	}
	if len(parts) == 0 {
		return `""`
	}
	if len(parts) == 1 && !a.Parts[0].Expr {
		return parts[0]
	}
	return `""+` + strings.Join(parts, "+")
}

func (e *emitter) blockBody(n *entities.Node) string {
	switch n.Kind {
	case entities.NodeIf:
		return fmt.Sprintf("%s?[%s]:[%s]", e.expr(n.Text), e.gen(n.Children, false), e.gen(n.Else, false))
	default:
		return fmt.Sprintf("Array.from(%s||[],(%s)=>[%s]).flat()", e.expr(n.Text), n.Var, e.gen(n.Children, false))
	}
}

func (e *emitter) gen(nodes []*entities.Node, raw bool) string {
	var items []string
	for i, n := range nodes {
		switch n.Kind {
		case entities.NodeText:
			if s := textAt(nodes, i, raw); s != "" {
				items = append(items, "$t("+jsString(unescapeText(s))+")")
			}
		case entities.NodeInterp:
			items = append(items, "$tv(()=>"+e.expr(n.Text)+")")
		case entities.NodeElement:
			items = append(items, e.genElement(n, raw))
		case entities.NodeIf, entities.NodeFor:
			items = append(items, "..."+e.blockBody(n))
		}
	}
	return strings.Join(items, ",")
}

func (e *emitter) genElement(n *entities.Node, raw bool) string {
	var attrs, evs []string
	bind := ""
	for _, a := range n.Attrs {
		switch a.Kind {
		case entities.AttrStatic:
			attrs = append(attrs, jsString(a.Name)+":"+jsString(safeStatic(a.Name, a.Literal())))
		case entities.AttrInterp:
			attrs = append(attrs, jsString(a.Name)+":"+e.attrValue(a))
		case entities.AttrEvent:
			evs = append(evs, fmt.Sprintf("[%s,(event)=>(%s)]", jsString(a.Name), e.callExpr(a.Expr)))
		case entities.AttrBind:
			x := e.jsx(a.Expr)
			bind = fmt.Sprintf("()=>%s,(v)=>{%s=v}", x, x)
		}
	}
	attrObj := "0"
	if len(attrs) > 0 {
		attrObj = "{" + strings.Join(attrs, ",") + "}"
	}
	el := "$h(" + jsString(n.Tag) + "," + attrObj
	if !voidTags[strings.ToLower(n.Tag)] {
		if kids := e.gen(n.Children, raw || rawTextTags[strings.ToLower(n.Tag)]); kids != "" {
			el += ",[" + kids + "]"
		}
	}
	el += ")"
	if len(evs) > 0 {
		el = "$ev(" + el + ",[" + strings.Join(evs, ",") + "])"
	}
	if bind != "" {
		el = "$bn(" + el + "," + bind + ")"
	}
	return el
}

var entityReplacer = strings.NewReplacer(
	"&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'",
	"&nbsp;", " ", "&copy;", "©", "&mdash;", "—", "&ndash;", "–", "&rarr;", "→", "&larr;", "←",
)

func unescapeText(s string) string { return entityReplacer.Replace(s) }

var pFollowers = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "details": true, "div": true,
	"dl": true, "fieldset": true, "figcaption": true, "figure": true, "footer": true, "form": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "header": true,
	"hgroup": true, "hr": true, "main": true, "menu": true, "nav": true, "ol": true, "p": true,
	"pre": true, "search": true, "section": true, "table": true, "ul": true,
}

var pNotLastIn = map[string]bool{"a": true, "audio": true, "del": true, "ins": true, "map": true, "noscript": true, "video": true}

func (e *emitter) canOmitEnd(nodes []*entities.Node, i int, raw bool) bool {
	n := nodes[i]
	if n.Kind != entities.NodeElement {
		return false
	}
	next, atEnd := nextSibling(nodes, i, raw)
	return omittableEnd(strings.ToLower(n.Tag), next, atEnd && e.parent != "", e.parent)
}

func nextSibling(nodes []*entities.Node, i int, raw bool) (next string, atEnd bool) {
	for j := i + 1; j < len(nodes); j++ {
		m := nodes[j]
		if m.Kind == entities.NodeText && textAt(nodes, j, raw) == "" {
			continue
		}
		if m.Kind == entities.NodeElement {
			return strings.ToLower(m.Tag), false
		}
		return "#", false
	}
	return "", true
}

type endRule struct {
	next  string
	atEnd bool
}

var endRules = map[string]endRule{
	"li":       {"li", true},
	"dt":       {"dt dd", false},
	"dd":       {"dd dt", true},
	"option":   {"option optgroup", true},
	"optgroup": {"optgroup", true},
	"thead":    {"tbody tfoot", false},
	"tbody":    {"tbody tfoot", true},
	"tfoot":    {"", true},
	"tr":       {"tr", true},
	"td":       {"td th", true},
	"th":       {"td th", true},
}

// omittableEnd applies the HTML rules for end tags that may be left out, from
// the "optional tags" section of the HTML standard. Each tag in endRules lists
// the next siblings that close it implicitly (an <li> ends where the next <li>
// starts) and whether it may also end together with its parent. A </p> may go
// before a block-level sibling (pFollowers) or at the end of its parent, unless
// the parent is a, audio, del, ins, map, noscript, video or a custom element,
// where the standard does not allow it. Browsers build the same DOM either way.
func omittableEnd(tag, next string, lastInParent bool, parent string) bool {
	if tag == "p" {
		return pFollowers[next] || lastInParent && !pNotLastIn[parent] && !strings.Contains(parent, "-")
	}
	r, ok := endRules[tag]
	if !ok {
		return false
	}
	return (r.atEnd && lastInParent) || slices.Contains(strings.Fields(r.next), next)
}

func (e *emitter) leanEvent(handle string, a entities.Attr) {
	if e.lean.off {
		return
	}
	v := e.leanVar(handle)
	call := e.callExpr(a.Expr)
	body := call + ";" + leanUpdateMark
	if handlerMayReturnPromise(e.code, a.Expr) {
		body = "let r=" + call + ";" + leanUpdateMark + "if(r&&r.then)r.then($u,$u);"
		if len(e.lean.updates) == 0 {
			e.lean.updates = append(e.lean.updates, "")
		}
	}
	e.lean.events = append(e.lean.events, v+`.addEventListener(`+jsString(a.Name)+`,(event)=>{`+body+`});`)
}

func (e *emitter) callExpr(expr string) string {
	x := e.jsx(expr)

	// a component prop arrives as "(name)"; without removing the parentheses the
	// function would not be called
	if n := len(x); n > 2 && x[0] == '(' && x[n-1] == ')' && reIdentPath.MatchString(x[1:n-1]) {
		x = x[1 : n-1]
	}
	if reIdentPath.MatchString(x) {
		return x + "()"
	}
	return x
}
