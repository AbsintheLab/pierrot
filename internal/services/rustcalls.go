package services

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// tauriPrefix: import { f } from "@tauri/x.rs" aponta para src-tauri/src/x.rs.
const tauriPrefix = "@tauri/"

// ---- ambiente de tipos de um arquivo ----

type typeEnv struct {
	vars     map[string]jt
	explicit map[string]bool // anotada pelo autor: só essas têm atribuição conferida
	issues   []string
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
)

// continues: a linha é só o começo de uma instrução maior; não dá para tipar sozinha.
func continues(line, next string) bool {
	line, next = strings.TrimSpace(line), strings.TrimSpace(next)
	if line != "" && strings.ContainsRune("+-*/&|,?:=(<[{%^!.", rune(line[len(line)-1])) && !strings.HasSuffix(line, "++") && !strings.HasSuffix(line, "--") {
		return true
	}
	return next != "" && strings.ContainsRune("+-*/&|,?:=.%^([`", rune(next[0]))
}

func buildEnv(script string, props []entities.Prop, rust map[string]*entities.RustCmd, types map[string]jt) *typeEnv {
	env := &typeEnv{vars: map[string]jt{}, explicit: map[string]bool{}}
	mask := jsMask(script)
	count := map[string]int{}     // quantas vezes o nome é declarado
	typed := map[string][]jt{}    // tipos das declarações que têm anotação ou valor conhecido
	annotated := map[string]int{} // declarações com anotação

	for _, p := range props {
		env.vars[p.Name] = parseTSType(p.Type, types)
		env.explicit[p.Name] = true
		count[p.Name]++
		typed[p.Name] = append(typed[p.Name], env.vars[p.Name])
		annotated[p.Name]++
	}
	for _, m := range reAnyDecl.FindAllStringSubmatchIndex(script, -1) {
		if mask[m[0]] {
			continue
		}
		if m[2] >= 0 {
			count[script[m[2]:m[3]]]++
			continue
		}
		// desestruturação: os nomes de dentro viram desconhecidos
		open := m[4]
		if end := matchCloseJS(script, open, mask); end > 0 {
			for _, id := range regexp.MustCompile(`[A-Za-z_$][\w$]*`).FindAllString(script[open+1:end], -1) {
				count[id]++
			}
		}
	}
	addParams := func(list string) {
		for _, part := range splitTopRust(list) {
			part = strings.TrimSpace(part)
			if eq := strings.Index(part, "="); eq >= 0 && !strings.Contains(part[:eq], "=") {
				part = strings.TrimSpace(part[:eq])
			}
			name, typ := part, ""
			if c := strings.Index(part, ":"); c >= 0 {
				name, typ = strings.TrimSpace(part[:c]), strings.TrimSpace(part[c+1:])
			}
			name = strings.TrimPrefix(name, "...")
			if !reIdentOnly.MatchString(name) {
				continue
			}
			count[name]++
			if typ != "" {
				typed[name] = append(typed[name], parseTSType(typ, types))
				annotated[name]++
			}
		}
	}
	for _, m := range reFuncParam.FindAllStringSubmatchIndex(script, -1) {
		if !mask[m[0]] {
			addParams(script[m[2]:m[3]])
		}
	}
	for _, m := range reArrowPar.FindAllStringSubmatchIndex(script, -1) {
		if !mask[m[0]] {
			addParams(script[m[2]:m[3]])
		}
	}
	for _, m := range reArrowOne.FindAllStringSubmatchIndex(script, -1) {
		if !mask[m[0]] {
			count[script[m[2]:m[3]]]++
		}
	}
	for _, m := range reCatchVar.FindAllStringSubmatchIndex(script, -1) {
		if !mask[m[0]] {
			count[script[m[2]:m[3]]]++
		}
	}

	// declarações de uma linha, em ordem: o tipo de uma pode vir de outra
	lines := strings.Split(script, "\n")
	pos := 0
	partial := map[string]jt{}
	for k, name := range env.vars {
		partial[k] = name
	}
	nextLine := func(i int) string {
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) != "" {
				return lines[j]
			}
		}
		return ""
	}
	for i, line := range lines {
		start := pos
		pos += len(line) + 1
		if start < len(mask) && mask[start] && strings.TrimSpace(line) != "" && !strings.HasPrefix(strings.TrimSpace(line), "let") && !strings.HasPrefix(strings.TrimSpace(line), "const") && !strings.HasPrefix(strings.TrimSpace(line), "var") {
			continue
		}
		m := reDecl.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		name, ann, init := m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[3])
		cont := continues(line, nextLine(i))
		var t jt
		switch {
		case ann != "":
			t = parseTSType(ann, types)
			annotated[name]++
			if init != "" && !cont {
				have, errs := inferExprFull(init, partial, rust)
				env.issues = append(env.issues, errs...)
				if why := compat(have, t); why != "" {
					env.issues = append(env.issues, fmt.Sprintf("%s: esperado %s, recebeu %s", name, typeLabel(t), why))
				}
			}
		case init != "" && !cont:
			var errs []string
			t, errs = inferExprFull(init, partial, rust)
			env.issues = append(env.issues, errs...)
			t.HasVal, t.HasStr = false, false
		}
		typed[name] = append(typed[name], t)
		partial[name] = t
	}

	for name, n := range count {
		ts := typed[name]
		t := unknownT
		if len(ts) == n && n > 0 {
			t = ts[0]
			for _, o := range ts[1:] {
				if o.Kind != t.Kind {
					t = unknownT
				}
			}
		}
		env.vars[name] = t
		env.explicit[name] = annotated[name] == n && t.Kind != ""
	}

	// atribuições a variáveis anotadas
	pos = 0
	for i, line := range lines {
		pos += len(line) + 1
		if reDecl.MatchString(line) {
			continue
		}
		m := reAssign.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil || !env.explicit[m[1]] || continues(line, nextLine(i)) {
			continue
		}
		have, errs := inferExprFull(m[2], env.vars, rust)
		env.issues = append(env.issues, errs...)
		if why := compat(have, env.vars[m[1]]); why != "" {
			env.issues = append(env.issues, fmt.Sprintf("%s: esperado %s, recebeu %s", m[1], typeLabel(env.vars[m[1]]), why))
		}
	}
	return env
}

// matchCloseJS acha o fecho de ( [ { em JS, ignorando strings e comentários.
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

// ---- chamadas ----

type rustCall struct {
	local      string
	start, end int // start: o nome; end: o ")"
	args       []string
	argStart   []int
}

func rustLocalsRegexp(locals map[string]*entities.RustCmd) *regexp.Regexp {
	if len(locals) == 0 {
		return nil
	}
	names := make([]string, 0, len(locals))
	for n := range locals {
		names = append(names, regexp.QuoteMeta(n))
	}
	sort.Strings(names)
	return regexp.MustCompile(`(^|[^\w$.])(` + strings.Join(names, "|") + `)\s*\(`)
}

func findRustCalls(code string, locals map[string]*entities.RustCmd) []rustCall {
	re := rustLocalsRegexp(locals)
	if re == nil {
		return nil
	}
	mask := jsMask(code)
	var calls []rustCall
	for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
		start, open := m[4], m[1]-1
		if mask[start] {
			continue
		}
		if strings.HasSuffix(strings.TrimRight(code[:start], " \t\r\n"), "function") {
			continue
		}
		end := matchCloseJS(code, open, mask)
		if end < 0 {
			continue
		}
		c := rustCall{local: code[start:m[5]], start: start, end: end}
		depth, from := 0, open+1
		flush := func(to int) {
			if seg := code[from:to]; strings.TrimSpace(seg) != "" {
				lead := len(seg) - len(strings.TrimLeft(seg, " \t\r\n"))
				c.args = append(c.args, strings.TrimSpace(seg))
				c.argStart = append(c.argStart, from+lead)
			}
		}
		for j := open + 1; j < end; j++ {
			if mask[j] {
				continue
			}
			switch code[j] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			case ',':
				if depth == 0 {
					flush(j)
					from = j + 1
				}
			}
		}
		flush(end)
		calls = append(calls, c)
	}
	return calls
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 32 {
		s = s[:29] + "..."
	}
	return s
}

// checkRustCalls confere as chamadas de funções Rust importadas em um trecho de JS.
func checkRustCalls(code string, env *typeEnv, locals map[string]*entities.RustCmd) []string {
	var msgs []string
	for _, c := range findRustCalls(code, locals) {
		cmd := locals[c.local]
		fn := c.local
		spread := false
		for _, a := range c.args {
			if strings.HasPrefix(a, "...") {
				spread = true
			}
		}
		if spread {
			msgs = append(msgs, fn+": não use spread (...); passe os argumentos um a um")
			continue
		}
		req := 0
		var names []string
		for _, p := range cmd.Params {
			names = append(names, p.Name)
			if !p.Type.Opt {
				req++
			}
		}
		if len(c.args) < req || len(c.args) > len(cmd.Params) {
			want := fmt.Sprint(len(cmd.Params))
			if req != len(cmd.Params) {
				want = fmt.Sprintf("%d a %d", req, len(cmd.Params))
			}
			msgs = append(msgs, fmt.Sprintf("%s espera %s argumentos (%s), recebeu %d", fn, want, strings.Join(names, ", "), len(c.args)))
			continue
		}
		for i, a := range c.args {
			p := cmd.Params[i]
			have, errs := inferExprFull(a, env.vars, locals)
			msgs = append(msgs, errs...)
			if why := compat(have, p.Type); why != "" {
				msgs = append(msgs, fmt.Sprintf("%s(%s): esperado %s, recebeu %s (%s)", fn, p.Name, typeLabel(p.Type), why, snippet(a)))
			}
		}
	}
	return msgs
}

func specKind(t jt) string {
	k := "any"
	switch t.Kind {
	case "number":
		switch {
		case t.Int && !t.Signed:
			k = "uint"
		case t.Int:
			k = "int"
		default:
			k = "number"
		}
	case "string", "boolean", "array", "object":
		k = t.Kind
	}
	if t.Opt {
		k += "?"
	}
	return k
}

// rewriteRustCalls troca f(a, b) por $ti("f",{a:a,b:b}). No dev vira $tg(..., spec),
// que confere os tipos em execução e dá um erro claro.
func rewriteRustCalls(code string, locals map[string]*entities.RustCmd, used map[string]bool, dev bool) string {
	calls := findRustCalls(code, locals)
	if len(calls) == 0 {
		return code
	}
	var out strings.Builder
	last := 0
	for _, c := range calls {
		if c.start < last { // chamada dentro dos argumentos de outra: já tratada pela recursão
			continue
		}
		cmd := locals[c.local]
		out.WriteString(code[last:c.start])
		var obj, spec []string
		for i, a := range c.args {
			if i >= len(cmd.Params) {
				break
			}
			p := cmd.Params[i]
			k, _ := json.Marshal(p.Key)
			obj = append(obj, string(k)+":"+rewriteRustCalls(a, locals, used, dev))
		}
		name, _ := json.Marshal(cmd.Name)
		if dev {
			for _, p := range cmd.Params {
				k, _ := json.Marshal(p.Key)
				v, _ := json.Marshal(specKind(p.Type))
				spec = append(spec, string(k)+":"+string(v))
			}
			used["tGuard as $tg"] = true
			out.WriteString("$tg(" + string(name) + ",{" + strings.Join(obj, ",") + "},{" + strings.Join(spec, ",") + "})")
		} else {
			used["tInvoke as $ti"] = true
			out.WriteString("$ti(" + string(name) + ",{" + strings.Join(obj, ",") + "})")
		}
		last = c.end + 1
	}
	out.WriteString(code[last:])
	return out.String()
}

// ---- imports ----

// resolveRustImports liga cada import { f } from "@tauri/x.rs" ao comando Rust e
// devolve o que deu errado. locals: nome local → comando.
func resolveRustImports(idx *entities.RustIndex, imports []entities.RustImport) (map[string]*entities.RustCmd, map[string]jt, []entities.Diag) {
	locals := map[string]*entities.RustCmd{}
	types := map[string]jt{}
	var diags []entities.Diag
	for _, imp := range imports {
		fail := func(msg string) { diags = append(diags, entities.Diag{Pos: imp.Pos, Msg: msg}) }
		if idx == nil {
			fail(`import de "` + tauriPrefix + imp.Spec + `": não há src-tauri/src (rode pierrot tauri init)`)
			continue
		}
		path := filepath.Join(idx.Dir, filepath.FromSlash(imp.Spec))
		if rel, err := filepath.Rel(idx.Dir, path); err != nil || strings.HasPrefix(rel, "..") {
			fail(`"` + tauriPrefix + imp.Spec + `" aponta para fora de src-tauri/src`)
			continue
		}
		cmds, ok := idx.Cmds[path]
		if !ok {
			fail(fmt.Sprintf(`"%s%s" não existe (arquivos: %s)`, tauriPrefix, imp.Spec, strings.Join(rustFileNames(idx), ", ")))
			continue
		}
		var found *entities.RustCmd
		var names []string
		for _, c := range cmds {
			names = append(names, c.Name)
			if c.Name == imp.Name {
				found = c
			}
		}
		if found == nil { // pode ser um struct/enum: import de tipo
			var def *entities.RustDef
			for _, d := range idx.Defs[path] {
				names = append(names, d.Name)
				if d.Name == imp.Name {
					def = d
				}
			}
			switch {
			case def != nil && def.Unsupported != "":
				fail(imp.Name + ": " + def.Unsupported + "; use tauri.Invoke ou deixe o tipo sem anotação")
			case def != nil:
				types[imp.Local] = def.Type
			default:
				sort.Strings(names)
				fail(fmt.Sprintf(`%s não é um #[tauri::command] nem um struct/enum com serde em %s%s (achei: %s)`, imp.Name, tauriPrefix, imp.Spec, strings.Join(names, ", ")))
			}
			continue
		}
		switch {
		case found.Unsupported != "":
			fail(imp.Name + ": " + found.Unsupported)
		case idx.HasHandler && !idx.Registered[imp.Name]:
			fail(imp.Name + " não está em generate_handler![...]: o Tauri não vai achar o comando")
		default:
			if prev, dup := locals[imp.Local]; dup && prev != found {
				fail(imp.Local + " já foi importado de outro lugar neste arquivo")
				continue
			}
			locals[imp.Local] = found
		}
	}
	return locals, types, diags
}
