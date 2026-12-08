package compiler

import (
	"maps"
	"regexp"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func analyzeTypes(path string, code *entities.CodeInput) (*typeEnv, []entities.Diag) {
	at := entities.Pos{File: path, Line: 1, Col: 1}
	env := buildEnv(code.Script, code.Props)
	var diags []entities.Diag
	for _, err := range env.issues {
		diags = append(diags, diagAt(at, err))
	}
	return env, diags
}

func analyzeProps(p *entities.Project, code *entities.CodeInput, n *entities.Node, env *typeEnv) []entities.Diag {
	target := importedFile(p, code, n.Tag)
	if target == nil {
		return nil
	}
	var diags []entities.Diag
	for _, a := range n.Attrs {
		if a.Kind != entities.AttrExpr {
			continue
		}
		for _, pr := range target.Props {
			if err := propTypeProblem(n.Tag, a, pr, env); err != nil {
				diags = append(diags, diagAt(a.Pos, err))
			}
		}
	}
	return diags
}

func importedFile(p *entities.Project, code *entities.CodeInput, tag string) *entities.CodeInput {
	var target *entities.CodeInput
	for _, imp := range code.Imports {
		if imp.Name == tag {
			target = p.Files[imp.Path]
		}
	}
	return target
}

func propTypeProblem(tag string, a entities.Attr, pr entities.Prop, env *typeEnv) error {
	if pr.Name != a.Name || pr.Ref || pr.Type == "" {
		return nil
	}
	want := parseTSType(pr.Type)
	if why := compat(inferExpr(a.Expr, env.vars), want); why != "" {
		return errors.PropType(tag, a.Name, typeLabel(want), why)
	}
	return nil
}

type typeEnv struct {
	vars     map[string]jt
	explicit map[string]bool
	issues   []error
}

var (
	reDecl      = regexp.MustCompile(`^\s*(?:export\s+)?(?:let|const|var)\s+([A-Za-z_$][\w$]*)\s*(?::\s*([^=;]+?))?\s*(?:=\s*(.*?))?\s*;?\s*$`)
	reAssign    = regexp.MustCompile(`^\s*([A-Za-z_$][\w$]*)\s*=\s*([^=].*?)\s*;?\s*$`)
	reAnyDecl   = regexp.MustCompile(`\b(?:let|const|var)\s+(?:([A-Za-z_$][\w$]*)|([{\[]))`)
	reFuncParam = regexp.MustCompile(`\bfunction\s*[\w$]*\s*\(([^()]*)\)`)
	reArrowPar  = regexp.MustCompile(`\(([^()]*)\)\s*(?::\s*[^=)]+)?=>`)
	reArrowOne  = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*=>`)
	reCatchVar  = regexp.MustCompile(`\bcatch\s*\(\s*([A-Za-z_$][\w$]*)`)
	reIdentOnly = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	reIdentAny  = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
)

func continues(line, next string) bool {
	line, next = strings.TrimSpace(line), strings.TrimSpace(next)
	if line != "" && strings.ContainsRune("+-*/&|,?:=(<[{%^!.", rune(line[len(line)-1])) && !strings.HasSuffix(line, "++") && !strings.HasSuffix(line, "--") {
		return true
	}
	return next != "" && strings.ContainsRune("+-*/&|,?:=.%^([`", rune(next[0]))
}

// buildEnv works out which names of a script have a type the checker can
// trust. It reads the script line by line and stays conservative: a name gets
// a type only when every declaration of it, props and parameters included, has
// a known type of the same kind, so a name declared twice with different kinds,
// or once without an annotation or a literal value, stays unknown. Lines are
// typed in order, which lets `let b = a + 1` use the type of a, and a
// statement that continues on the next line is not typed at all. Only names
// the author annotated, props included, get their later assignments checked:
// inferred types never produce errors the author did not ask for.
func buildEnv(script string, props []entities.Prop) *typeEnv {
	b := &envBuilder{
		env:       &typeEnv{vars: map[string]jt{}, explicit: map[string]bool{}},
		script:    script,
		mask:      jsMask(script),
		lines:     strings.Split(script, "\n"),
		count:     map[string]int{},
		typed:     map[string][]jt{},
		annotated: map[string]int{},
	}
	b.addProps(props)
	b.countDecls()
	b.countParams()
	b.typeLines()
	b.resolve()
	b.checkAssigns()
	return b.env
}

type envBuilder struct {
	env    *typeEnv
	script string
	mask   []bool
	lines  []string

	count     map[string]int
	typed     map[string][]jt
	annotated map[string]int
}

func (b *envBuilder) addProps(props []entities.Prop) {
	for _, p := range props {
		t := parseTSType(p.Type)
		b.env.vars[p.Name] = t
		b.env.explicit[p.Name] = true
		b.count[p.Name]++
		b.typed[p.Name] = append(b.typed[p.Name], t)
		b.annotated[p.Name]++
	}
}

func (b *envBuilder) countDecls() {
	for _, m := range reAnyDecl.FindAllStringSubmatchIndex(b.script, -1) {
		if b.mask[m[0]] {
			continue
		}
		if m[2] >= 0 {
			b.count[b.script[m[2]:m[3]]]++
			continue
		}
		open := m[4]
		if end := matchCloseJS(b.script, open, b.mask); end > 0 {
			for _, id := range reIdentAny.FindAllString(b.script[open+1:end], -1) {
				b.count[id]++
			}
		}
	}
}

func (b *envBuilder) countParams() {
	for _, re := range []*regexp.Regexp{reFuncParam, reArrowPar} {
		for _, m := range re.FindAllStringSubmatchIndex(b.script, -1) {
			if !b.mask[m[0]] {
				b.addParams(b.script[m[2]:m[3]])
			}
		}
	}
	for _, re := range []*regexp.Regexp{reArrowOne, reCatchVar} {
		for _, m := range re.FindAllStringSubmatchIndex(b.script, -1) {
			if !b.mask[m[0]] {
				b.count[b.script[m[2]:m[3]]]++
			}
		}
	}
}

func (b *envBuilder) addParams(list string) {
	for _, part := range splitTopLevel(list) {
		name, typ := paramNameType(part)
		if !reIdentOnly.MatchString(name) {
			continue
		}
		b.count[name]++
		if typ != "" {
			b.typed[name] = append(b.typed[name], parseTSType(typ))
			b.annotated[name]++
		}
	}
}

func paramNameType(part string) (name, typ string) {
	part = strings.TrimSpace(part)
	if eq := strings.IndexByte(part, '='); eq >= 0 {
		part = strings.TrimSpace(part[:eq])
	}
	name = part
	if c := strings.Index(part, ":"); c >= 0 {
		name, typ = strings.TrimSpace(part[:c]), strings.TrimSpace(part[c+1:])
	}
	return strings.TrimPrefix(name, "..."), typ
}

func (b *envBuilder) typeLines() {
	partial := maps.Clone(b.env.vars)
	pos := 0
	for i, line := range b.lines {
		start := pos
		pos += len(line) + 1
		if b.maskedLine(start, line) {
			continue
		}
		m := reDecl.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		name := m[1]
		t := b.declType(name, strings.TrimSpace(m[2]), strings.TrimSpace(m[3]), continues(line, b.nextLine(i)), partial)
		b.typed[name] = append(b.typed[name], t)
		partial[name] = t
	}
}

func (b *envBuilder) maskedLine(start int, line string) bool {
	t := strings.TrimSpace(line)
	return start < len(b.mask) && b.mask[start] && t != "" &&
		!strings.HasPrefix(t, "let") && !strings.HasPrefix(t, "const") && !strings.HasPrefix(t, "var")
}

func (b *envBuilder) declType(name, ann, init string, cont bool, partial map[string]jt) jt {
	switch {
	case ann != "":
		t := parseTSType(ann)
		b.annotated[name]++
		if init != "" && !cont {
			b.checkAssign(name, inferExpr(init, partial), t)
		}
		return t
	case init != "" && !cont:
		return inferExpr(init, partial)
	}
	return unknownT
}

func (b *envBuilder) checkAssign(name string, have, want jt) {
	if why := compat(have, want); why != "" {
		b.env.issues = append(b.env.issues, errors.TypeMismatch(name, typeLabel(want), why))
	}
}

func (b *envBuilder) nextLine(i int) string {
	for j := i + 1; j < len(b.lines); j++ {
		if strings.TrimSpace(b.lines[j]) != "" {
			return b.lines[j]
		}
	}
	return ""
}

func (b *envBuilder) resolve() {
	for name, n := range b.count {
		t := sameKind(b.typed[name], n)
		b.env.vars[name] = t
		b.env.explicit[name] = b.annotated[name] == n && t.Kind != ""
	}
}

func sameKind(ts []jt, n int) jt {
	if len(ts) != n || n == 0 {
		return unknownT
	}
	for _, o := range ts[1:] {
		if o.Kind != ts[0].Kind {
			return unknownT
		}
	}
	return ts[0]
}

func (b *envBuilder) checkAssigns() {
	for i, line := range b.lines {
		if reDecl.MatchString(line) {
			continue
		}
		m := reAssign.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil || !b.env.explicit[m[1]] || continues(line, b.nextLine(i)) {
			continue
		}
		b.checkAssign(m[1], inferExpr(m[2], b.env.vars), b.env.vars[m[1]])
	}
}

func matchCloseJS(s string, i int, mask []bool) int {
	depth := 0
	for j := i; j < len(s); j++ {
		if mask[j] {
			continue
		}
		switch s[j] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}
