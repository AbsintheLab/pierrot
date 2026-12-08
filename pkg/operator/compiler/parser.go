package compiler

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

var (
	reFileImport  = regexp.MustCompile(`^\s*import\s+["']([^"']+)["']\s*;?\s*$`)
	reCompImport  = regexp.MustCompile(`^\s*import\s*\{([^}]*)\}\s*from\s*["']([^"']+\.pierrot)["']\s*;?\s*$`)
	reSetCall     = regexp.MustCompile(`^\s*set\.(\w+)\((.*)\)\s*;?\s*$`)
	rePropDecl    = regexp.MustCompile(`^\s*let\s+([A-Za-z_$][\w$]*)\s*(?::\s*([^=;]+?))?\s*;?\s*$`)
	reRelSpecifer = regexp.MustCompile(`(\bfrom\s*|\bimport\s*\(?\s*|\bimport\s+)(["'])(\.{1,2}/[^"']*)(["'])`)
	reForArgs     = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s+in\s+(.+)$`)
	reIntLit      = regexp.MustCompile(`^-?\d+$`)
)

const (
	maxRangeLen = 100000
	maxBareLoop = 1000
	litRangeLen = 12
)

func splitRange(s string) (a, b string, ok bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'', '`':
			i = quotedEnd(s, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '.':
			if depth == 0 && strings.HasPrefix(s[i:], "...") {
				return rangeParts(s[:i], s[i+3:])
			}
		}
	}
	return "", "", false
}

func rangeParts(left, right string) (a, b string, ok bool) {
	a, b = strings.TrimSpace(left), strings.TrimSpace(right)
	if a == "" || b == "" || strings.HasPrefix(b, ".") {
		return "", "", false
	}
	return a, b, true
}

// rangeExpr turns the bounds of `@for a...b`, both inclusive, into a
// JavaScript expression that yields the numbers. When both sides are integer
// literals the range is computed here: up to 12 items become a literal array,
// longer ones use Array.from with a fixed length, and a range of more than
// 100000 items is reported instead of freezing the page that renders it. When
// either side is an expression the length is computed at runtime, and b < a
// simply yields nothing.
func rangeExpr(a, b string) (expr string, err error) {
	if reIntLit.MatchString(a) && reIntLit.MatchString(b) {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		n := y - x + 1
		switch {
		case n <= 0:
			return "[]", nil
		case n > maxRangeLen:
			return "[]", errors.RangeTooLong(a, b, n, maxRangeLen)
		case n <= litRangeLen:
			items := make([]string, n)
			for i := range items {
				items[i] = strconv.Itoa(x + i)
			}
			return "[" + strings.Join(items, ",") + "]", nil
		case x == 0:
			return fmt.Sprintf("Array.from({length:%d},(_,k)=>k)", n), nil
		}
		return fmt.Sprintf("Array.from({length:%d},(_,k)=>%d+k)", n, x), nil
	}
	return fmt.Sprintf("Array.from({length:Math.max(0,(%s)-(%s)+1)},(_,k)=>(%s)+k)", b, a, a), nil
}

type loopSpec struct {
	v        string
	base     string
	bare     bool
	hasBreak bool
}

func (s *loopSpec) iterable(until string) string {
	if until == "" {
		return s.base
	}
	return "(()=>{const $r=[];for(const " + s.v + " of " + s.base + "){if(" + until + ")break;$r.push(" + s.v + ")}return $r})()"
}

// expandPropShorthand lets a component write {name} instead of ${name} for its
// own props. Only names declared in the same file with `let name: type` are
// expanded, so braces in plain text are kept as they are. A brace right after
// "$" or "=" is never touched, because ${x} and @click={f} already mean
// something else. With `let title: string`, <h1>{title}</h1> becomes
// <h1>${title}</h1> before the template is tokenized.
func expandPropShorthand(template string, props []entities.Prop) string {
	if !strings.Contains(template, "{") {
		return template
	}
	names := make(map[string]bool, len(props))
	for _, p := range props {
		names[p.Name] = true
	}
	var out strings.Builder
	for i := 0; i < len(template); i++ {
		if template[i] == '{' && (i == 0 || template[i-1] != '$' && template[i-1] != '=') {
			if end := strings.IndexByte(template[i:], '}'); end > 0 && (names[template[i+1:i+end]]) {
				out.WriteString("$" + template[i:i+end+1])
				i += end
				continue
			}
		}
		out.WriteByte(template[i])
	}
	return out.String()
}

var reLocalCSSImport = regexp.MustCompile(`@import\s+(?:url\(\s*)?["']([^"']+)["']\s*\)?\s*;`)

// localCSSImports removes the @import rules of local files from a <style>
// block and returns them as absolute paths, exactly what `import "./x.css"` in
// the script would add. They then go through the same pipeline as the other
// stylesheets of the component (purge, renaming, bundling) instead of becoming
// an extra request in the browser. Remote URLs (http, https, //, data:) and
// imports with a media or layer condition stay in the CSS untouched.
func localCSSImports(css, dir string) (string, []string) {
	var files []string
	css = reLocalCSSImport.ReplaceAllStringFunc(css, func(m string) string {
		p := reLocalCSSImport.FindStringSubmatch(m)[1]
		if strings.HasPrefix(p, "//") || strings.Contains(p, ":") {
			return m
		}
		files = append(files, absPath(dir, p))
		return ""
	})
	return css, files
}

func refType(t string) (string, bool) {
	if strings.HasPrefix(t, "Ref<") && strings.HasSuffix(t, ">") {
		return strings.TrimSpace(t[len("Ref<") : len(t)-1]), true
	}
	return t, false
}

// ParseFile parses one .pierrot file. The <script> block is read first and
// reduced as described in CodeInput. Then every <style> block is lifted out of
// the template: its local @import rules become CSS files of the component and
// the rest becomes an inline stylesheet, stored in CSS with the inlineCSSMark
// prefix. Finally the {prop} shorthand is expanded and the template is
// tokenized and built into a tree. Problems from every step are returned
// together, and the CodeInput is always returned as complete as the source
// allows, so the editor and the loader can keep going after an error.
func ParseFile(path string, src []byte) (*entities.CodeInput, []entities.Diag) {
	script, template, scriptLine, diags := SplitScript(path, string(src))
	code := &entities.CodeInput{Source: path, Meta: map[string]string{}}

	parseScript(code, script, scriptLine)

	styles, template, d := SplitStyle(path, template)
	diags = append(diags, d...)
	for _, c := range styles {
		c, files := localCSSImports(c, filepath.Dir(path))
		code.CSS = append(code.CSS, files...)
		code.CSS = append(code.CSS, inlineCSSMark+c)
	}

	template = expandPropShorthand(template, code.Props)
	toks, d := Tokenize(path, template, 1)
	diags = append(diags, d...)
	tree, d := buildTree(toks)
	diags = append(diags, d...)
	code.Template = tree
	return code, diags
}

func parseScript(code *entities.CodeInput, script string, firstLine int) {
	dir := filepath.Dir(code.Source)
	var keep []string
	for n, line := range strings.Split(script, "\n") {
		pos := entities.Pos{File: code.Source, Line: firstLine + n, Col: 1}
		line = strings.TrimRight(line, "\r")
		if !scriptDecl(code, dir, line, pos) {
			keep = append(keep, line)
		}
	}

	code.Script = reRelSpecifer.ReplaceAllStringFunc(strings.TrimSpace(strings.Join(keep, "\n")), func(s string) string {
		m := reRelSpecifer.FindStringSubmatch(s)
		return m[1] + m[2] + esbuildSpec(absPath(dir, m[3])) + m[4]
	})
}

func scriptDecl(code *entities.CodeInput, dir, line string, pos entities.Pos) bool {
	if m := reFileImport.FindStringSubmatch(line); m != nil {
		switch strings.ToLower(filepath.Ext(m[1])) {
		case ".css":
			code.CSS = append(code.CSS, absPath(dir, m[1]))
			return true
		case ".ts", ".js", ".mjs":
			code.Scripts = append(code.Scripts, absPath(dir, m[1]))
			return true
		}
	}
	if m := reCompImport.FindStringSubmatch(line); m != nil {
		for _, name := range strings.Split(m[1], ",") {
			if name = strings.TrimSpace(name); name != "" {
				code.Imports = append(code.Imports, entities.Import{Name: name, Path: absPath(dir, m[2]), Pos: pos})
			}
		}
		return true
	}
	if m := reSetCall.FindStringSubmatch(line); m != nil {
		code.Meta[m[1]] = strings.TrimSpace(m[2])
		return true
	}
	if m := rePropDecl.FindStringSubmatch(line); m != nil {
		typ, ref := refType(strings.TrimSpace(m[2]))
		code.Props = append(code.Props, entities.Prop{Name: m[1], Type: typ, Ref: ref})
		return true
	}
	return false
}

// esbuildWorkDir is the folder esbuild makes paths relative to: the "// file"
// comments it writes into unminified bundles and the file names in its error
// messages. The compiler never changes the working directory of the process,
// so it passes the project root explicitly and the output does not depend on
// where the command was started. esbuild requires that folder to be absolute;
// an empty string lets it fall back to the working directory.
func esbuildWorkDir(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	return abs
}

func esbuildSpec(p string) string {
	p = filepath.ToSlash(p)
	if filepath.IsAbs(p) || strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") {
		return p
	}
	return "./" + p
}

func absPath(dir, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(dir, p))
}

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "source": true,
	"track": true, "wbr": true,
}

var optionalClose = map[string]bool{
	"p": true, "li": true, "td": true, "th": true, "tr": true, "option": true,
	"dt": true, "dd": true, "thead": true, "tbody": true, "tfoot": true,
}

type frame struct {
	node   *entities.Node
	inElse bool
}

func buildTree(toks []entities.Token) ([]*entities.Node, []entities.Diag) {
	tb := &treeBuilder{stack: []*frame{{}}, loops: map[*entities.Node]*loopSpec{}}
	for _, t := range toks {
		tb.token(t)
	}
	tb.finish()
	return tb.root, tb.diags
}

// treeBuilder turns the token stream into the template tree. It keeps a stack
// of open elements and directives, whose bottom frame stands for the root.
// HTML lets some closing tags be left out (p, li, td and the others in
// optionalClose), so closing an outer element, @else or @end silently closes
// those, while any other element still open is reported as never closed. A
// closing tag never reaches across an @if or @for: a </div> inside an @if
// cannot close a <div> opened before it.
type treeBuilder struct {
	diags []entities.Diag
	root  []*entities.Node
	stack []*frame
	loops map[*entities.Node]*loopSpec
}

func (tb *treeBuilder) errAt(pos entities.Pos, err error) {
	tb.diags = append(tb.diags, diagAt(pos, err))
}

func (tb *treeBuilder) top() *frame { return tb.stack[len(tb.stack)-1] }

func (tb *treeBuilder) push(n *entities.Node) { tb.stack = append(tb.stack, &frame{node: n}) }

func (tb *treeBuilder) pop() { tb.stack = tb.stack[:len(tb.stack)-1] }

func (tb *treeBuilder) add(n *entities.Node) {
	f := tb.top()
	switch {
	case f.node == nil:
		tb.root = append(tb.root, n)
	case f.inElse:
		f.node.Else = append(f.node.Else, n)
	default:
		f.node.Children = append(f.node.Children, n)
	}
}

func isDirectiveNode(n *entities.Node) bool {
	return n.Kind == entities.NodeIf || n.Kind == entities.NodeFor
}

func (tb *treeBuilder) popElements(until func(*entities.Node) bool) {
	for len(tb.stack) > 1 && !until(tb.top().node) {
		n := tb.top().node
		if !optionalClose[strings.ToLower(n.Tag)] && !isDirectiveNode(n) {
			tb.errAt(n.Pos, errors.ElementNotClosed(n.Tag))
		}
		tb.pop()
	}
}

func (tb *treeBuilder) token(t entities.Token) {
	switch t.Kind {
	case entities.TokText:
		tb.add(&entities.Node{Kind: entities.NodeText, Text: t.Text, Pos: t.Pos})
	case entities.TokInterp:
		if strings.TrimSpace(t.Text) == "" {
			tb.errAt(t.Pos, errors.EmptyInterp())
			return
		}
		tb.add(&entities.Node{Kind: entities.NodeInterp, Text: strings.TrimSpace(t.Text), Pos: t.Pos})
	case entities.TokOpen:
		tb.open(t)
	case entities.TokClose:
		tb.close(t)
	case entities.TokDirective:
		tb.directive(t)
	}
}

func (tb *treeBuilder) open(t entities.Token) {
	kind := entities.NodeElement
	if t.Name != "" && t.Name[0] >= 'A' && t.Name[0] <= 'Z' {
		kind = entities.NodeComponent
	}
	n := &entities.Node{Kind: kind, Tag: t.Name, Attrs: t.Attrs, Pos: t.Pos}
	tb.add(n)
	if t.SelfClosing || (kind == entities.NodeElement && voidTags[strings.ToLower(t.Name)]) {
		return
	}
	if kind == entities.NodeComponent {
		tb.errAt(t.Pos, errors.ComponentNotSelfClosing(t.Name))
		return
	}
	tb.push(n)
}

func (tb *treeBuilder) close(t entities.Token) {
	if voidTags[strings.ToLower(t.Name)] {
		return
	}
	found := tb.openElement(t.Name)
	if found < 0 {
		tb.errAt(t.Pos, errors.UnmatchedClosingTag(t.Name))
		return
	}
	target := tb.stack[found].node
	tb.popElements(func(n *entities.Node) bool { return n == target })
	tb.pop()
}

func (tb *treeBuilder) openElement(tag string) int {
	for i := len(tb.stack) - 1; i >= 1; i-- {
		n := tb.stack[i].node
		if isDirectiveNode(n) {
			return -1
		}
		if n.Tag == tag {
			return i
		}
	}
	return -1
}

func (tb *treeBuilder) directive(t entities.Token) {
	switch t.Name {
	case "if":
		if t.Text == "" {
			tb.errAt(t.Pos, errors.IfNeedsCondition())
		}
		n := &entities.Node{Kind: entities.NodeIf, Text: t.Text, Pos: t.Pos}
		tb.add(n)
		tb.push(n)
	case "for":
		spec, err := parseLoop(t.Text)
		if err != nil {
			tb.errAt(t.Pos, err)
		}
		n := &entities.Node{Kind: entities.NodeFor, Var: spec.v, Text: spec.iterable(""), Pos: t.Pos}
		tb.loops[n] = spec
		tb.add(n)
		tb.push(n)
	case "break":
		tb.breakLoop(t)
	case "else":
		tb.elseBranch(t)
	case "end", "endif":
		tb.end(t)
	}
}

// breakLoop handles `@break condition`, which has to be the first line inside
// an @for. There is no break in the generated code: the condition is folded
// into the list, which becomes the items that come before the first one where
// the condition holds, so the loop is still a plain map over an array. A bare
// @for, without a list, counts up from 0 and is only accepted with a @break,
// because without one it would always render the maximum number of items.
func (tb *treeBuilder) breakLoop(t entities.Token) {
	f := tb.top()
	spec := tb.loops[f.node]
	switch {
	case spec == nil:
		tb.errAt(t.Pos, errors.BreakOutsideFor())
	case t.Text == "":
		tb.errAt(t.Pos, errors.BreakNeedsCondition())
	case spec.hasBreak || !onlySpace(f.node.Children):
		tb.errAt(t.Pos, errors.BreakNotFirst())
	default:
		spec.hasBreak = true
		f.node.Children = nil
		f.node.Text = spec.iterable(t.Text)
	}
}

func (tb *treeBuilder) elseBranch(t entities.Token) {
	tb.popElements(isDirectiveNode)
	f := tb.top()
	if f.node == nil || f.node.Kind != entities.NodeIf || f.inElse {
		tb.errAt(t.Pos, errors.ElseWithoutIf())
		return
	}
	f.inElse = true
	if strings.TrimSpace(t.Text) != "" {
		tb.errAt(t.Pos, errors.ElseWithCondition())
	}
}

func (tb *treeBuilder) end(t entities.Token) {
	tb.popElements(isDirectiveNode)
	if len(tb.stack) == 1 {
		tb.errAt(t.Pos, errors.EndWithoutBlock(t.Name))
		return
	}
	n := tb.top().node
	if sp := tb.loops[n]; sp != nil && sp.bare && !sp.hasBreak {
		tb.errAt(n.Pos, errors.EndlessFor())
	}
	tb.pop()
}

func (tb *treeBuilder) finish() {
	for len(tb.stack) > 1 {
		n := tb.top().node
		switch n.Kind {
		case entities.NodeIf:
			tb.errAt(n.Pos, errors.BlockWithoutEnd("if"))
		case entities.NodeFor:
			tb.errAt(n.Pos, errors.BlockWithoutEnd("for"))
		default:
			if !optionalClose[strings.ToLower(n.Tag)] {
				tb.errAt(n.Pos, errors.ElementNotClosed(n.Tag))
			}
		}
		tb.pop()
	}
}

func onlySpace(nodes []*entities.Node) bool {
	for _, n := range nodes {
		if n.Kind != entities.NodeText || strings.TrimSpace(n.Text) != "" {
			return false
		}
	}
	return true
}

func parseLoop(args string) (*loopSpec, error) {
	args = strings.TrimSpace(args)
	if args == "" {
		return &loopSpec{v: "i", bare: true, base: fmt.Sprintf("Array.from({length:%d},(_,k)=>k)", maxBareLoop)}, nil
	}
	v, iter := "_", args
	if m := reForArgs.FindStringSubmatch(args); m != nil {
		v, iter = m[1], strings.TrimSpace(m[2])
	}
	if a, b, ok := splitRange(iter); ok {
		expr, err := rangeExpr(a, b)
		return &loopSpec{v: v, base: expr}, err
	}
	if v == "_" && iter == args {
		return &loopSpec{v: "_", base: "[]"}, errors.InvalidFor()
	}
	return &loopSpec{v: v, base: iter}, nil
}
