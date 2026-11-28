package services

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// Verificador de tipos do Pierrot: prova o que dá para provar num subconjunto do
// TypeScript (literais, variáveis anotadas, props, retorno de funções Rust,
// operadores simples). O que não dá para provar fica desconhecido (Kind vazio)
// e nunca vira erro.

type jt = entities.JType

var unknownT = jt{}

// parseTSType lê a anotação de tipo de um let/prop/parâmetro.
func parseTSType(s string, types map[string]jt) jt {
	s = strings.TrimSpace(s)
	if in, ok := refType(s); ok {
		s = in
	}
	if s == "" {
		return unknownT
	}
	if strings.Contains(s, "|") {
		var base *jt
		opt := false
		for _, part := range splitTopRust(strings.ReplaceAll(s, "|", ",")) {
			part = strings.TrimSpace(part)
			if part == "null" || part == "undefined" {
				opt = true
				continue
			}
			t := parseTSType(part, types)
			if t.Kind == "" || (base != nil && base.Kind != t.Kind) {
				return unknownT
			}
			if base == nil {
				base = &t
			}
		}
		if base == nil {
			return unknownT
		}
		out := *base
		out.Opt, out.Name = opt, s
		return out
	}
	switch s {
	case "string":
		return jt{Kind: "string", Name: s}
	case "regex": // em execução é uma string
		return jt{Kind: "string", Name: s}
	case "number":
		return jt{Kind: "number", Name: s}
	case "boolean":
		return jt{Kind: "boolean", Name: s}
	case "void":
		return jt{Kind: "void", Name: s}
	}
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return jt{Kind: "string", Name: s}
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return jt{Kind: "number", Name: s}
	}
	if strings.HasSuffix(s, "[]") {
		e := parseTSType(s[:len(s)-2], types)
		return jt{Kind: "array", Elem: &e, Name: s}
	}
	if strings.HasPrefix(s, "Array<") && strings.HasSuffix(s, ">") {
		e := parseTSType(s[len("Array<"):len(s)-1], types)
		return jt{Kind: "array", Elem: &e, Name: s}
	}
	if t, ok := types[s]; ok { // struct/enum do Rust importado de @tauri/x.rs
		t.Name = s
		return t
	}
	return jt{Name: s}
}

func kindPT(t jt) string {
	switch t.Kind {
	case "string":
		return "um texto"
	case "number":
		return "um número"
	case "boolean":
		return "um booleano"
	case "array":
		return "uma lista"
	case "object":
		return "um objeto"
	}
	return "outro tipo"
}

func typeLabel(t jt) string {
	if t.Name != "" {
		return t.Name
	}
	return t.Kind
}

// compat devolve por que `have` não serve para `want` ("" se serve ou se não dá para provar).
func compat(have, want jt) string {
	if want.Kind == "" {
		return ""
	}
	switch have.Kind {
	case "":
		return ""
	case "promise":
		return "uma Promise (falta await?)"
	case "null":
		if want.Opt {
			return ""
		}
		return "null/undefined, mas o tipo não é opcional"
	case "void":
		return "sem valor (void)"
	}
	if have.Kind != want.Kind {
		return kindPT(have)
	}
	if want.Kind == "number" && want.Int && have.HasVal {
		v := have.Val
		switch {
		case v != float64(int64(v)):
			return "um número que não é inteiro"
		case !want.Signed && v < 0:
			return "um número negativo"
		case want.Bits < 64:
			max := float64(uint64(1)<<uint(want.Bits)) - 1
			min := 0.0
			if want.Signed {
				max = float64(uint64(1)<<uint(want.Bits-1)) - 1
				min = -float64(uint64(1) << uint(want.Bits-1))
			}
			if v > max || v < min {
				return "um número que não cabe em " + want.Name
			}
		}
	}
	if want.Kind == "string" && want.Obj != nil && want.Obj.Enum != nil && have.HasStr {
		found := false
		for _, v := range want.Obj.Enum {
			found = found || v == have.Str
		}
		if !found {
			return fmt.Sprintf("o texto %q, que não é uma variante de %s (%s)", have.Str, want.Obj.Name, enumList(want.Obj.Enum))
		}
	}
	if want.Kind == "array" && want.Elem != nil {
		if len(have.Items) > 0 {
			for _, it := range have.Items {
				if why := compat(it, *want.Elem); why != "" {
					return "uma lista com item que é " + why
				}
			}
		} else if have.Elem != nil {
			if why := compat(*have.Elem, *want.Elem); why != "" {
				return "uma lista com item que é " + why
			}
		}
	}
	if want.Kind == "object" && want.Obj != nil && have.Kind == "object" && have.Obj != nil && have.Obj.Lit {
		return compatObject(have.Obj, want.Obj)
	}
	return ""
}

func enumList(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = strconv.Quote(v)
	}
	return strings.Join(q, " | ")
}

func fieldNames(o *entities.ObjType) string {
	names := make([]string, len(o.Fields))
	for i, f := range o.Fields {
		names[i] = f.Key
	}
	return strings.Join(names, ", ")
}

// compatObject confere um objeto literal contra um struct: campos que faltam,
// campos que não existem e tipos errados.
func compatObject(have, want *entities.ObjType) string {
	wf := map[string]entities.ObjField{}
	for _, f := range want.Fields {
		wf[f.Key] = f
	}
	hf := map[string]entities.ObjField{}
	for _, f := range have.Fields {
		hf[f.Key] = f
	}
	for _, f := range want.Fields {
		if _, ok := hf[f.Key]; !ok && !f.Opt && !have.Open {
			return fmt.Sprintf("um objeto sem o campo %q", f.Key)
		}
	}
	for _, f := range have.Fields {
		w, ok := wf[f.Key]
		if !ok {
			if want.Open {
				continue
			}
			return fmt.Sprintf("um objeto com o campo %q, que não existe em %s (campos: %s)", f.Key, want.Name, fieldNames(want))
		}
		if why := compat(f.Type, w.Type); why != "" {
			return fmt.Sprintf("um objeto em que %s é %s", f.Key, why)
		}
	}
	return ""
}

// ---- leitura de expressões ----

type tok struct {
	k byte // n número, s string, i identificador, p pontuação
	t string
}

var puncts = []string{"...", "===", "!==", "**=", "<<=", ">>=", "??=", "&&=", "||=", "=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.", "**", "++", "--", "+=", "-=", "*=", "/=", "%=", "<<", ">>", "&=", "|=", "^="}

func lexExpr(s string) ([]tok, bool) {
	var out []tok
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"' || c == '\'' || c == '`':
			end := skipJSString(s, i)
			if end < 0 {
				return nil, false
			}
			out = append(out, tok{'s', s[i : end+1]})
			i = end + 1
		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9'):
			j := i
			for j < len(s) && (isIdentChar(s[j]) || s[j] == '.' || ((s[j] == '+' || s[j] == '-') && (s[j-1] == 'e' || s[j-1] == 'E') && !strings.HasPrefix(s[i:], "0x"))) {
				j++
			}
			out = append(out, tok{'n', s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentChar(s[j]) {
				j++
			}
			out = append(out, tok{'i', s[i:j]})
			i = j
		default:
			p := string(c)
			for _, cand := range puncts {
				if strings.HasPrefix(s[i:], cand) {
					p = cand
					break
				}
			}
			out = append(out, tok{'p', p})
			i += len(p)
		}
	}
	return out, true
}

var binPrec = map[string]int{
	"??": 1, "||": 2, "&&": 3,
	"==": 4, "!=": 4, "===": 4, "!==": 4,
	"<": 5, ">": 5, "<=": 5, ">=": 5, "instanceof": 5, "in": 5,
	"+": 6, "-": 6, "*": 7, "/": 7, "%": 7, "**": 8,
}

var callKinds = map[string]string{
	"String": "string", "Number": "number", "Boolean": "boolean", "parseInt": "number", "parseFloat": "number",
	"JSON.stringify": "string", "get.Param": "string", "get.Path": "string", "get.Status": "string", "get.Dotenv": "string",
	"Math.floor": "number", "Math.ceil": "number", "Math.round": "number", "Math.abs": "number", "Math.max": "number",
	"Math.min": "number", "Math.random": "number", "Math.trunc": "number", "Math.sqrt": "number",
}

type exprParser struct {
	toks []tok
	i    int
	bad  bool
	errs []string
	vars map[string]jt
	rust map[string]*entities.RustCmd
}

// inferExpr devolve o tipo de uma expressão, ou desconhecido se não der para provar.
func inferExpr(src string, vars map[string]jt, rust map[string]*entities.RustCmd) jt {
	t, _ := inferExprFull(src, vars, rust)
	return t
}

// inferExprFull também devolve os erros que a própria expressão prova (campo que não existe em um struct).
func inferExprFull(src string, vars map[string]jt, rust map[string]*entities.RustCmd) (jt, []string) {
	toks, ok := lexExpr(src)
	if !ok || len(toks) == 0 {
		return unknownT, nil
	}
	p := &exprParser{toks: toks, vars: vars, rust: rust}
	t := p.ternary()
	if p.bad || p.i != len(p.toks) {
		return unknownT, nil
	}
	return t, p.errs
}

func (p *exprParser) peek() tok {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return tok{}
}

func (p *exprParser) is(s string) bool { t := p.peek(); return (t.k == 'p' || t.k == 'i') && t.t == s }

func (p *exprParser) eat(s string) bool {
	if p.is(s) {
		p.i++
		return true
	}
	return false
}

func joinT(a, b jt) jt {
	if a.Kind != "" && a.Kind == b.Kind {
		return jt{Kind: a.Kind, Name: a.Name}
	}
	return unknownT
}

func (p *exprParser) ternary() jt {
	c := p.binary(0)
	if p.is("?") {
		p.i++
		a := p.ternary()
		if !p.eat(":") {
			p.bad = true
			return unknownT
		}
		return joinT(a, p.ternary())
	}
	return c
}

func (p *exprParser) binary(min int) jt {
	left := p.unary()
	for !p.bad {
		t := p.peek()
		prec, ok := binPrec[t.t]
		if !ok || (t.k != 'p' && t.k != 'i') || prec < min {
			break
		}
		p.i++
		next := prec + 1
		if t.t == "**" {
			next = prec
		}
		right := p.binary(next)
		left = applyBin(t.t, left, right)
	}
	return left
}

func applyBin(op string, l, r jt) jt {
	switch op {
	case "+":
		if l.Kind == "string" || r.Kind == "string" {
			return jt{Kind: "string"}
		}
		if l.Kind == "number" && r.Kind == "number" {
			return jt{Kind: "number"}
		}
		return unknownT
	case "-", "*", "/", "%", "**":
		return jt{Kind: "number"}
	case "==", "!=", "===", "!==", "<", ">", "<=", ">=", "instanceof", "in":
		return jt{Kind: "boolean"}
	}
	return joinT(l, r) // && || ??
}

func (p *exprParser) unary() jt {
	t := p.peek()
	switch {
	case t.k == 'p' && (t.t == "!"):
		p.i++
		p.unary()
		return jt{Kind: "boolean"}
	case t.k == 'p' && (t.t == "-" || t.t == "+"):
		p.i++
		v := p.unary()
		if v.Kind == "number" && v.HasVal && t.t == "-" {
			v.Val = -v.Val
			return v
		}
		return jt{Kind: "number"}
	case t.k == 'i' && t.t == "typeof":
		p.i++
		p.unary()
		return jt{Kind: "string"}
	case t.k == 'i' && t.t == "await":
		p.i++
		v := p.unary()
		if v.Kind == "promise" {
			if v.Elem != nil {
				return *v.Elem
			}
			return unknownT
		}
		return v
	case t.k == 'i' && (t.t == "new" || t.t == "void" || t.t == "delete" || t.t == "function" || t.t == "class" || t.t == "async" || t.t == "yield"):
		p.bad = true
		return unknownT
	case t.k == 'p' && (t.t == "++" || t.t == "--" || t.t == "..."):
		p.bad = true
		return unknownT
	}
	return p.postfix()
}

// skipGroup pula de um ( [ { até o fecho que casa, em tokens.
func (p *exprParser) skipGroup() {
	depth := 0
	for p.i < len(p.toks) {
		t := p.toks[p.i]
		p.i++
		if t.k == 'p' {
			switch t.t {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth == 0 {
					return
				}
			}
		}
	}
	p.bad = true
}

func (p *exprParser) postfix() jt {
	cur, name := p.primary(), ""
	if t := p.toks; p.i > 0 && p.toks[p.i-1].k == 'i' {
		name = t[p.i-1].t
	}
	for !p.bad {
		switch {
		case p.is(".") || p.is("?."):
			p.i++
			m := p.peek()
			if m.k != 'i' {
				p.bad = true
				return unknownT
			}
			p.i++
			if m.t == "length" && (cur.Kind == "string" || cur.Kind == "array") {
				cur, name = jt{Kind: "number"}, ""
			} else if cur.Kind == "object" && cur.Obj != nil && cur.Obj.Enum == nil {
				found := false
				for _, f := range cur.Obj.Fields {
					if f.Key == m.t {
						cur, found = f.Type, true
						break
					}
				}
				if !found {
					if !cur.Obj.Lit && !cur.Obj.Open && !cur.Opt && len(cur.Obj.Fields) > 0 {
						p.errs = append(p.errs, fmt.Sprintf("o campo %q não existe em %s (campos: %s)", m.t, cur.Obj.Name, fieldNames(cur.Obj)))
					}
					cur = unknownT
				}
				name = ""
			} else {
				cur = unknownT
				if name != "" {
					name += "." + m.t
				}
			}
		case p.is("["):
			p.skipGroup()
			if cur.Kind == "array" && cur.Elem != nil {
				cur = *cur.Elem
			} else {
				cur = unknownT
			}
			name = ""
		case p.is("("):
			// arrow function: (a, b) => ...
			save := p.i
			p.skipGroup()
			if p.is("=>") {
				p.bad = true
				return unknownT
			}
			_ = save
			cur = p.callType(name)
			name = ""
		default:
			return cur
		}
	}
	return unknownT
}

func (p *exprParser) callType(name string) jt {
	if c, ok := p.rust[name]; ok && name != "" {
		ret := c.Ret
		return jt{Kind: "promise", Elem: &ret}
	}
	if k, ok := callKinds[name]; ok {
		return jt{Kind: k}
	}
	return unknownT
}

func (p *exprParser) primary() jt {
	t := p.peek()
	switch t.k {
	case 'n':
		p.i++
		if strings.HasSuffix(t.t, "n") && !strings.HasPrefix(t.t, "0x") { // bigint
			return unknownT
		}
		clean := strings.ReplaceAll(t.t, "_", "")
		var v float64
		var err error
		if strings.HasPrefix(clean, "0x") || strings.HasPrefix(clean, "0X") {
			var n int64
			n, err = strconv.ParseInt(clean[2:], 16, 64)
			v = float64(n)
		} else {
			v, err = strconv.ParseFloat(clean, 64)
		}
		if err != nil {
			return jt{Kind: "number"}
		}
		return jt{Kind: "number", HasVal: true, Val: v, Int: v == float64(int64(v))}
	case 's':
		p.i++
		if q := t.t; len(q) >= 2 && (q[0] == '"' || q[0] == '\'') && !strings.Contains(q, "\\") {
			return jt{Kind: "string", HasStr: true, Str: q[1 : len(q)-1]}
		}
		return jt{Kind: "string"}
	case 'i':
		p.i++
		switch t.t {
		case "true", "false":
			return jt{Kind: "boolean"}
		case "null", "undefined":
			return jt{Kind: "null"}
		case "NaN", "Infinity":
			return jt{Kind: "number"}
		}
		if p.is("=>") { // x => ...
			p.bad = true
			return unknownT
		}
		if v, ok := p.vars[t.t]; ok {
			v.HasVal = false
			return v
		}
		return unknownT
	case 'p':
		switch t.t {
		case "(":
			// (a, b) => ... ou expressão entre parênteses
			end, depth := p.i, 0
			for ; end < len(p.toks); end++ {
				if p.toks[end].k == 'p' {
					switch p.toks[end].t {
					case "(", "[", "{":
						depth++
					case ")", "]", "}":
						depth--
					}
				}
				if depth == 0 {
					break
				}
			}
			if end+1 < len(p.toks) && p.toks[end+1].t == "=>" {
				p.bad = true
				return unknownT
			}
			p.i++
			v := p.ternary()
			if !p.eat(")") {
				p.bad = true
			}
			return v
		case "[":
			p.i++
			var elem *jt
			var items []jt
			mixed := false
			for !p.is("]") && !p.bad && p.i < len(p.toks) {
				if p.is("...") {
					p.bad = true
					return unknownT
				}
				e := p.ternary()
				items = append(items, e)
				switch {
				case elem == nil:
					elem = &e
				case elem.Kind != e.Kind:
					mixed = true
				}
				if !p.eat(",") {
					break
				}
			}
			if !p.eat("]") {
				p.bad = true
				return unknownT
			}
			out := jt{Kind: "array", Items: items}
			if elem != nil && !mixed && elem.Kind != "" {
				e := *elem
				e.HasVal, e.HasStr = false, false
				out.Elem = &e
			}
			return out
		case "{":
			return p.objectLiteral()
		}
	}
	p.bad = true
	return unknownT
}

// objectLiteral lê { a: 1, b, "c": x, ...resto } como um objeto com campos conhecidos.
func (p *exprParser) objectLiteral() jt {
	start := p.i
	p.i++ // {
	obj := &entities.ObjType{Lit: true}
	for !p.is("}") {
		if p.i >= len(p.toks) {
			p.bad = true
			return unknownT
		}
		t := p.peek()
		if t.t == "..." && t.k == 'p' {
			p.i++
			p.ternary()
			obj.Open = true
		} else {
			key := ""
			switch t.k {
			case 'i':
				key = t.t
			case 's':
				if len(t.t) >= 2 && t.t[0] != '`' {
					key = t.t[1 : len(t.t)-1]
				}
			case 'n':
				key = t.t
			}
			if key == "" {
				p.i = start
				p.skipGroup()
				return jt{Kind: "object", Obj: &entities.ObjType{Lit: true, Open: true}}
			}
			p.i++
			switch {
			case p.eat(":"):
				v := p.ternary()
				v.HasVal, v.HasStr = v.HasVal && v.Kind == "number", v.HasStr && v.Kind == "string"
				obj.Fields = append(obj.Fields, entities.ObjField{Key: key, Type: v})
			case p.is(",") || p.is("}"): // atalho {a}: usa a variável
				v := p.vars[key]
				v.HasVal = false
				obj.Fields = append(obj.Fields, entities.ObjField{Key: key, Type: v})
			default: // método, getter, chave computada...
				p.i = start
				p.skipGroup()
				return jt{Kind: "object", Obj: &entities.ObjType{Lit: true, Open: true}}
			}
		}
		if !p.eat(",") {
			break
		}
	}
	if !p.eat("}") {
		p.bad = true
		return unknownT
	}
	return jt{Kind: "object", Obj: obj}
}
