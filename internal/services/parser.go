package services

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

var (
	reFileImport  = regexp.MustCompile(`^\s*import\s+["']([^"']+)["']\s*;?\s*$`)
	reCompImport  = regexp.MustCompile(`^\s*import\s*\{([^}]*)\}\s*from\s*["']([^"']+\.pierrot)["']\s*;?\s*$`)
	reRustImport  = regexp.MustCompile(`^\s*import\s*\{([^}]*)\}\s*from\s*["']@tauri/([^"']+\.rs)["']\s*;?\s*$`)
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
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'', '`':
			quote = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '.':
			if depth == 0 && strings.HasPrefix(s[i:], "...") {
				a, b = strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
				if a == "" || b == "" || strings.HasPrefix(b, ".") {
					return "", "", false
				}
				return a, b, true
			}
		}
	}
	return "", "", false
}

func rangeExpr(a, b string) (expr, errMsg string) {
	if reIntLit.MatchString(a) && reIntLit.MatchString(b) {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		n := y - x + 1
		switch {
		case n <= 0:
			return "[]", ""
		case n > maxRangeLen:
			return "[]", fmt.Sprintf("faixa %s...%s tem %d itens (máximo %d)", a, b, n, maxRangeLen)
		case n <= litRangeLen:
			items := make([]string, n)
			for i := range items {
				items[i] = strconv.Itoa(x + i)
			}
			return "[" + strings.Join(items, ",") + "]", ""
		case x == 0:
			return fmt.Sprintf("Array.from({length:%d},(_,k)=>k)", n), ""
		}
		return fmt.Sprintf("Array.from({length:%d},(_,k)=>%d+k)", n, x), ""
	}
	return fmt.Sprintf("Array.from({length:Math.max(0,(%s)-(%s)+1)},(_,k)=>(%s)+k)", b, a, a), ""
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

// expandPropShorthand aceita {prop} como atalho de ${prop} no template, só para
// nomes que o próprio arquivo declarou como prop (let nome: tipo;). Não mexe em
// ${x} nem em @evento={f}, que vêm depois de $ e =.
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

// reLocalCSSImport pega @import "./x.css" e @import url("./x.css") sem
// condição (media, layer...) depois do caminho.
var reLocalCSSImport = regexp.MustCompile(`@import\s+(?:url\(\s*)?["']([^"']+)["']\s*\)?\s*;`)

// localCSSImports tira de um bloco <style> os @import de arquivos locais e os
// devolve como caminhos absolutos, como se fossem import "./x.css" no script.
// URLs (http, https, //, data:) ficam no CSS.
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

// refType separa Ref<tipo> em (tipo, true).
func refType(t string) (string, bool) {
	if strings.HasPrefix(t, "Ref<") && strings.HasSuffix(t, ">") {
		return strings.TrimSpace(t[len("Ref<") : len(t)-1]), true
	}
	return t, false
}

func ParseFile(path string, src []byte) (*entities.CodeInput, []entities.Diag) {
	script, template, scriptLine, diags := SplitScript(path, string(src))
	code := &entities.CodeInput{Source: path, Meta: map[string]string{}}

	diags = append(diags, parseScript(code, script, scriptLine)...)

	styles, template, d := SplitStyle(path, template)
	diags = append(diags, d...)
	for _, c := range styles {
		c, files := localCSSImports(c, filepath.Dir(path))
		code.Css = append(code.Css, files...)
		code.Css = append(code.Css, inlineCSSMark+c)
	}

	template = expandPropShorthand(template, code.Props)
	toks, d := Tokenize(path, template, 1)
	diags = append(diags, d...)
	tree, d := buildTree(path, toks)
	diags = append(diags, d...)
	code.Template = tree
	return code, diags
}

func parseScript(code *entities.CodeInput, script string, firstLine int) []entities.Diag {
	dir := filepath.Dir(code.Source)
	var diags []entities.Diag
	var keep []string

	for n, line := range strings.Split(script, "\n") {
		pos := entities.Pos{File: code.Source, Line: firstLine + n, Col: 1}
		line = strings.TrimRight(line, "\r")

		if m := reFileImport.FindStringSubmatch(line); m != nil {
			switch ext := strings.ToLower(filepath.Ext(m[1])); ext {
			case ".css":
				code.Css = append(code.Css, absPath(dir, m[1]))
				continue
			case ".ts", ".js", ".mjs":
				code.Scripts = append(code.Scripts, absPath(dir, m[1]))
				continue
			}
		}
		if m := reRustImport.FindStringSubmatch(line); m != nil {
			for _, part := range strings.Split(m[1], ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				name, local := part, part
				if k := strings.Index(part, " as "); k >= 0 {
					name, local = strings.TrimSpace(part[:k]), strings.TrimSpace(part[k+4:])
				}
				if !reIdentOnly.MatchString(name) || !reIdentOnly.MatchString(local) {
					diags = append(diags, entities.Diag{Pos: pos, Msg: "import de @tauri: nome inválido: " + part})
					continue
				}
				code.RustImports = append(code.RustImports, entities.RustImport{Name: name, Local: local, Spec: m[2], Pos: pos})
			}
			continue
		}
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "import") && (strings.Contains(t, `"@tauri/`) || strings.Contains(t, `'@tauri/`)) {
			diags = append(diags, entities.Diag{Pos: pos, Msg: `use: import { funcao } from "@tauri/arquivo.rs";`})
			continue
		}
		if m := reCompImport.FindStringSubmatch(line); m != nil {
			for _, name := range strings.Split(m[1], ",") {
				if name = strings.TrimSpace(name); name != "" {
					code.Imports = append(code.Imports, entities.Import{Name: name, Path: absPath(dir, m[2]), Pos: pos})
				}
			}
			continue
		}
		if m := reSetCall.FindStringSubmatch(line); m != nil {
			code.Meta[m[1]] = strings.TrimSpace(m[2])
			continue
		}
		if m := rePropDecl.FindStringSubmatch(line); m != nil {
			typ, ref := refType(strings.TrimSpace(m[2]))
			code.Props = append(code.Props, entities.Prop{Name: m[1], Type: typ, Ref: ref})
			continue
		}
		keep = append(keep, line)
	}

	code.Script = reRelSpecifer.ReplaceAllStringFunc(strings.TrimSpace(strings.Join(keep, "\n")), func(s string) string {
		m := reRelSpecifer.FindStringSubmatch(s)
		return m[1] + m[2] + esbuildSpec(absPath(dir, m[3])) + m[4]
	})
	return diags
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

func buildTree(file string, toks []entities.Token) ([]*entities.Node, []entities.Diag) {
	var diags []entities.Diag
	var root []*entities.Node
	stack := []*frame{{}}
	loops := map[*entities.Node]*loopSpec{}
	checkLoop := func(n *entities.Node) {
		if sp := loops[n]; sp != nil && sp.bare && !sp.hasBreak {
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "@for sem lista repetiria para sempre: use @break condição, @for i in lista ou @for 0...10"})
		}
	}

	top := func() *frame { return stack[len(stack)-1] }
	add := func(n *entities.Node) {
		f := top()
		switch {
		case f.node == nil:
			root = append(root, n)
		case f.inElse:
			f.node.Else = append(f.node.Else, n)
		default:
			f.node.Children = append(f.node.Children, n)
		}
	}
	isDirective := func(n *entities.Node) bool { return n.Kind == entities.NodeIf || n.Kind == entities.NodeFor }

	popElements := func(until func(*entities.Node) bool, p entities.Pos) {
		for len(stack) > 1 && !until(top().node) {
			n := top().node
			if !optionalClose[strings.ToLower(n.Tag)] && !isDirective(n) {
				diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "<" + n.Tag + "> nunca é fechada"})
			}
			stack = stack[:len(stack)-1]
		}
	}

	for _, t := range toks {
		switch t.Kind {
		case entities.TokText:
			add(&entities.Node{Kind: entities.NodeText, Text: t.Text, Pos: t.Pos})
		case entities.TokInterp:
			if strings.TrimSpace(t.Text) == "" {
				diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "${} vazio"})
				continue
			}
			add(&entities.Node{Kind: entities.NodeInterp, Text: strings.TrimSpace(t.Text), Pos: t.Pos})

		case entities.TokOpen:
			kind := entities.NodeElement
			if t.Name != "" && t.Name[0] >= 'A' && t.Name[0] <= 'Z' {
				kind = entities.NodeComponent
			}
			n := &entities.Node{Kind: kind, Tag: t.Name, Attrs: t.Attrs, Pos: t.Pos}
			add(n)
			if t.SelfClosing || (kind == entities.NodeElement && voidTags[strings.ToLower(t.Name)]) {
				continue
			}
			if kind == entities.NodeComponent {
				diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "componente <" + t.Name + "> deve ser auto-fechado: <" + t.Name + " />"})
				continue
			}
			stack = append(stack, &frame{node: n})

		case entities.TokClose:
			if voidTags[strings.ToLower(t.Name)] {
				continue
			}
			found := -1
			for i := len(stack) - 1; i >= 1; i-- {
				if n := stack[i].node; !isDirective(n) && n.Tag == t.Name {
					found = i
					break
				}
				if isDirective(stack[i].node) {
					break
				}
			}
			if found < 0 {
				diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "</" + t.Name + "> sem tag de abertura correspondente"})
				continue
			}
			popElements(func(n *entities.Node) bool { return n == stack[found].node }, t.Pos)
			stack = stack[:len(stack)-1]

		case entities.TokDirective:
			switch t.Name {
			case "if":
				if t.Text == "" {
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@if precisa de uma condição"})
				}
				n := &entities.Node{Kind: entities.NodeIf, Text: t.Text, Pos: t.Pos}
				add(n)
				stack = append(stack, &frame{node: n})
			case "for":
				spec, msg := parseLoop(t.Text)
				if msg != "" {
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: msg})
				}
				n := &entities.Node{Kind: entities.NodeFor, Var: spec.v, Text: spec.iterable(""), Pos: t.Pos}
				loops[n] = spec
				add(n)
				stack = append(stack, &frame{node: n})
			case "break":
				f := top()
				spec := loops[f.node]
				switch {
				case spec == nil:
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@break só vale direto dentro de um @for"})
				case t.Text == "":
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@break precisa de uma condição"})
				case spec.hasBreak || !onlySpace(f.node.Children):
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@break deve ser a primeira linha do @for (e só pode haver um)"})
				default:
					spec.hasBreak = true
					f.node.Children = nil
					f.node.Text = spec.iterable(t.Text)
				}
			case "else":
				popElements(isDirective, t.Pos)
				f := top()
				if f.node == nil || f.node.Kind != entities.NodeIf || f.inElse {
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@else sem @if correspondente"})
					continue
				}
				f.inElse = true
				if strings.TrimSpace(t.Text) != "" {
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@else não aceita condição (@else if não existe); ponha um @if dentro do @else"})
				}
			case "end", "endif":
				popElements(isDirective, t.Pos)
				if len(stack) == 1 {
					diags = append(diags, entities.Diag{Pos: t.Pos, Msg: "@" + t.Name + " sem @if/@for correspondente"})
					continue
				}
				checkLoop(top().node)
				stack = stack[:len(stack)-1]
			}
		}
	}

	for len(stack) > 1 {
		n := top().node
		switch n.Kind {
		case entities.NodeIf:
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "@if sem @end"})
		case entities.NodeFor:
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "@for sem @end"})
		default:
			if !optionalClose[strings.ToLower(n.Tag)] {
				diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "<" + n.Tag + "> nunca é fechada"})
			}
		}
		stack = stack[:len(stack)-1]
	}
	return root, diags
}

func onlySpace(nodes []*entities.Node) bool {
	for _, n := range nodes {
		if n.Kind != entities.NodeText || strings.TrimSpace(n.Text) != "" {
			return false
		}
	}
	return true
}

func parseLoop(args string) (*loopSpec, string) {
	args = strings.TrimSpace(args)
	if args == "" {
		return &loopSpec{v: "i", bare: true, base: fmt.Sprintf("Array.from({length:%d},(_,k)=>k)", maxBareLoop)}, ""
	}
	v, iter := "_", args
	if m := reForArgs.FindStringSubmatch(args); m != nil {
		v, iter = m[1], strings.TrimSpace(m[2])
	}
	if a, b, ok := splitRange(iter); ok {
		expr, msg := rangeExpr(a, b)
		return &loopSpec{v: v, base: expr}, msg
	}
	if v == "_" && iter == args {
		return &loopSpec{v: "_", base: "[]"}, "use @for, @for variavel in lista ou @for 0...10"
	}
	return &loopSpec{v: v, base: iter}, ""
}
