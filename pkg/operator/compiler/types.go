package compiler

import (
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

type jt = entities.JType

var unknownT = jt{}

const (
	kindString  = "string"
	kindNumber  = "number"
	kindBoolean = "boolean"
	kindArray   = "array"
	kindObject  = "object"
	kindNull    = "null"
	kindVoid    = "void"
)

func splitTopLevel(s string) []string {
	var parts []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}':
			depth--
		case '>':
			if i == 0 || (s[i-1] != '-' && s[i-1] != '=') {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		}
	}
	return append(parts, s[last:])
}

// parseTSType reads the type annotation of a let, a prop or a parameter. It
// knows the primitives (string, number, boolean, void, and Pierrot's regex,
// which is a string at runtime), string and number literal types, T[] and
// Array<T>, Ref<T> as T, and unions. A union is only known when all of its
// parts share one kind; null or undefined in it make the type optional.
// Anything else, such as an interface name, keeps its Name for messages but
// has no Kind, so it never causes an error.
func parseTSType(s string) jt {
	s = strings.TrimSpace(s)
	if in, ok := refType(s); ok {
		s = in
	}
	if s == "" {
		return unknownT
	}
	if strings.Contains(s, "|") {
		return parseUnion(s)
	}
	if k, ok := tsPrimitives[s]; ok {
		return jt{Kind: k, Name: s}
	}
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return jt{Kind: kindString, Name: s}
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return jt{Kind: kindNumber, Name: s}
	}
	if elem, ok := arrayElemType(s); ok {
		e := parseTSType(elem)
		return jt{Kind: kindArray, Elem: &e, Name: s}
	}
	return jt{Name: s}
}

var tsPrimitives = map[string]string{
	"string": kindString,
	// regex is a string at runtime
	"regex":   kindString,
	"number":  kindNumber,
	"boolean": kindBoolean,
	"void":    kindVoid,
}

func parseUnion(s string) jt {
	var base *jt
	opt := false
	for _, part := range splitTopLevel(strings.ReplaceAll(s, "|", ",")) {
		part = strings.TrimSpace(part)
		if part == "null" || part == "undefined" {
			opt = true
			continue
		}
		t := parseTSType(part)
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

func arrayElemType(s string) (string, bool) {
	if strings.HasSuffix(s, "[]") {
		return s[:len(s)-2], true
	}
	if strings.HasPrefix(s, "Array<") && strings.HasSuffix(s, ">") {
		return s[len("Array<") : len(s)-1], true
	}
	return "", false
}

func kindPhrase(t jt) string {
	switch t.Kind {
	case kindString:
		return "a string"
	case kindNumber:
		return "a number"
	case kindBoolean:
		return "a boolean"
	case kindArray:
		return "an array"
	case kindObject:
		return "an object"
	}
	return "another type"
}

func typeLabel(t jt) string {
	if t.Name != "" {
		return t.Name
	}
	return t.Kind
}

// compat explains why a value of type have does not fit where want is
// expected, in words that go straight into the error message, and returns ""
// when it fits or when that cannot be proven. An unknown type on either side
// always fits. null fits only an optional type, and void never fits. For
// arrays, the items of a literal are checked one by one when they are known,
// otherwise the item types are compared.
func compat(have, want jt) string {
	if want.Kind == "" {
		return ""
	}
	switch have.Kind {
	case "":
		return ""
	case kindNull:
		if want.Opt {
			return ""
		}
		return "null/undefined, but the type is not optional"
	case kindVoid:
		return "no value (void)"
	}
	if have.Kind != want.Kind {
		return kindPhrase(have)
	}
	if want.Kind == kindArray && want.Elem != nil {
		if why := itemsCompat(have, *want.Elem); why != "" {
			return "an array with an item that is " + why
		}
	}
	return ""
}

func itemsCompat(have, want jt) string {
	if len(have.Items) == 0 {
		if have.Elem != nil {
			return compat(*have.Elem, want)
		}
		return ""
	}
	for _, it := range have.Items {
		if why := compat(it, want); why != "" {
			return why
		}
	}
	return ""
}

type tok struct {
	// k is n (number), s (string), i (identifier) or p (punctuation)
	k byte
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
		case isQuote(c):
			end := skipJSString(s, i)
			if end < 0 {
				return nil, false
			}
			out = append(out, tok{'s', s[i : end+1]})
			i = end + 1
		case isDigit(c) || (c == '.' && i+1 < len(s) && isDigit(s[i+1])):
			j := numberEnd(s, i)
			out = append(out, tok{'n', s[i:j]})
			i = j
		case isIdentStart(c):
			j := identEnd(s, i)
			out = append(out, tok{'i', s[i:j]})
			i = j
		default:
			p := punctAt(s, i)
			out = append(out, tok{'p', p})
			i += len(p)
		}
	}
	return out, true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func numberEnd(s string, i int) int {
	hex := strings.HasPrefix(s[i:], "0x")
	j := i
	for j < len(s) && (isIdentChar(s[j]) || s[j] == '.' || (!hex && isExponentSign(s, j))) {
		j++
	}
	return j
}

func isExponentSign(s string, j int) bool {
	return (s[j] == '+' || s[j] == '-') && (s[j-1] == 'e' || s[j-1] == 'E')
}

func punctAt(s string, i int) string {
	for _, cand := range puncts {
		if strings.HasPrefix(s[i:], cand) {
			return cand
		}
	}
	return string(s[i])
}

var binPrec = map[string]int{
	"??": 1, "||": 2, "&&": 3,
	"==": 4, "!=": 4, "===": 4, "!==": 4,
	"<": 5, ">": 5, "<=": 5, ">=": 5, "instanceof": 5, "in": 5,
	"+": 6, "-": 6, "*": 7, "/": 7, "%": 7, "**": 8,
}

var callKinds = map[string]string{
	"String": kindString, "Number": kindNumber, "Boolean": kindBoolean, "parseInt": kindNumber, "parseFloat": kindNumber,
	"JSON.stringify": kindString, "get.Param": kindString, "get.Path": kindString, "get.Status": kindString, "get.Dotenv": kindString,
	"Math.floor": kindNumber, "Math.ceil": kindNumber, "Math.round": kindNumber, "Math.abs": kindNumber, "Math.max": kindNumber,
	"Math.min": kindNumber, "Math.random": kindNumber, "Math.trunc": kindNumber, "Math.sqrt": kindNumber,
}

type exprParser struct {
	toks []tok
	i    int
	bad  bool
	vars map[string]jt
}

// inferExpr infers the type of a JavaScript expression with a small
// precedence-climbing parser, looking names up in vars. It covers literals,
// names, unary and binary operators, the ternary, member access, array and
// object literals and calls to a fixed set of functions whose result is known
// (String, Number, parseInt, Math.*, get.Param and friends). Anything outside
// that subset (new, arrow functions, assignments, spread) makes the whole
// expression unknown, and so does input left over after parsing: an expression
// is either fully understood or not judged at all.
func inferExpr(src string, vars map[string]jt) jt {
	toks, ok := lexExpr(src)
	if !ok || len(toks) == 0 {
		return unknownT
	}
	p := &exprParser{toks: toks, vars: vars}
	t := p.ternary()
	if p.bad || p.i != len(p.toks) {
		return unknownT
	}
	return t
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

func (p *exprParser) binary(minPrec int) jt {
	left := p.unary()
	for !p.bad {
		t := p.peek()
		prec, ok := binPrec[t.t]
		if !ok || (t.k != 'p' && t.k != 'i') || prec < minPrec {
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
		if l.Kind == kindString || r.Kind == kindString {
			return jt{Kind: kindString}
		}
		if l.Kind == kindNumber && r.Kind == kindNumber {
			return jt{Kind: kindNumber}
		}
		return unknownT
	case "-", "*", "/", "%", "**":
		return jt{Kind: kindNumber}
	case "==", "!=", "===", "!==", "<", ">", "<=", ">=", "instanceof", "in":
		return jt{Kind: kindBoolean}
	}
	return joinT(l, r)
}

func (p *exprParser) unary() jt {
	t := p.peek()
	switch {
	case t.k == 'p' && (t.t == "!"):
		p.i++
		p.unary()
		return jt{Kind: kindBoolean}
	case t.k == 'p' && (t.t == "-" || t.t == "+"):
		p.i++
		p.unary()
		return jt{Kind: kindNumber}
	case t.k == 'i' && t.t == "typeof":
		p.i++
		p.unary()
		return jt{Kind: kindString}
	case t.k == 'i' && t.t == "await":
		p.i++
		return p.unary()
	case t.k == 'i' && (t.t == "new" || t.t == "void" || t.t == "delete" || t.t == "function" || t.t == "class" || t.t == "async" || t.t == "yield"),
		t.k == 'p' && (t.t == "++" || t.t == "--" || t.t == "..."):
		p.bad = true
		return unknownT
	}
	return p.postfix()
}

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
	if p.i > 0 && p.toks[p.i-1].k == 'i' {
		name = p.toks[p.i-1].t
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
			cur, name = memberType(cur, name, m.t)
		case p.is("["):
			p.skipGroup()
			cur, name = indexType(cur), ""
		case p.is("("):
			p.skipGroup()
			if p.is("=>") {
				p.bad = true
				return unknownT
			}
			cur, name = callType(name), ""
		default:
			return cur
		}
	}
	return unknownT
}

func memberType(cur jt, name, key string) (jt, string) {
	switch {
	case key == "length" && (cur.Kind == kindString || cur.Kind == kindArray):
		return jt{Kind: kindNumber}, ""
	case cur.Kind == kindObject && cur.Obj != nil:
		return fieldType(cur.Obj, key), ""
	}
	if name != "" {
		name += "." + key
	}
	return unknownT, name
}

func fieldType(obj *entities.ObjType, key string) jt {
	for _, f := range obj.Fields {
		if f.Key == key {
			return f.Type
		}
	}
	return unknownT
}

func indexType(cur jt) jt {
	if cur.Kind == kindArray && cur.Elem != nil {
		return *cur.Elem
	}
	return unknownT
}

func callType(name string) jt {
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
		// a trailing n makes a bigint, which the checker does not model
		if strings.HasSuffix(t.t, "n") && !strings.HasPrefix(t.t, "0x") {
			return unknownT
		}
		return jt{Kind: kindNumber}
	case 's':
		p.i++
		return jt{Kind: kindString}
	case 'i':
		p.i++
		return p.identType(t.t)
	case 'p':
		switch t.t {
		case "(":
			return p.parenExpr()
		case "[":
			return p.arrayLiteral()
		case "{":
			return p.objectLiteral()
		}
	}
	p.bad = true
	return unknownT
}

var literalKinds = map[string]string{
	"true": kindBoolean, "false": kindBoolean,
	"null": kindNull, "undefined": kindNull,
	"NaN": kindNumber, "Infinity": kindNumber,
}

func (p *exprParser) identType(name string) jt {
	if k, ok := literalKinds[name]; ok {
		return jt{Kind: k}
	}
	if p.is("=>") {
		p.bad = true
		return unknownT
	}
	if v, ok := p.vars[name]; ok {
		return v
	}
	return unknownT
}

func (p *exprParser) parenExpr() jt {
	if end := p.groupEnd(p.i); end+1 < len(p.toks) && p.toks[end+1].t == "=>" {
		p.bad = true
		return unknownT
	}
	p.i++
	v := p.ternary()
	if !p.eat(")") {
		p.bad = true
	}
	return v
}

func (p *exprParser) groupEnd(start int) int {
	depth := 0
	for end := start; end < len(p.toks); end++ {
		depth += tokDepth(p.toks[end])
		if depth == 0 {
			return end
		}
	}
	return len(p.toks)
}

func tokDepth(t tok) int {
	if t.k != 'p' {
		return 0
	}
	switch t.t {
	case "(", "[", "{":
		return 1
	case ")", "]", "}":
		return -1
	}
	return 0
}

func (p *exprParser) arrayLiteral() jt {
	p.i++
	var items []jt
	for !p.is("]") && !p.bad && p.i < len(p.toks) {
		if p.is("...") {
			p.bad = true
			return unknownT
		}
		items = append(items, p.ternary())
		if !p.eat(",") {
			break
		}
	}
	if !p.eat("]") {
		p.bad = true
		return unknownT
	}
	out := jt{Kind: kindArray, Items: items}
	if e, ok := commonKind(items); ok {
		out.Elem = &e
	}
	return out
}

func commonKind(items []jt) (jt, bool) {
	if len(items) == 0 || items[0].Kind == "" {
		return unknownT, false
	}
	for _, it := range items[1:] {
		if it.Kind != items[0].Kind {
			return unknownT, false
		}
	}
	return items[0], true
}

func (p *exprParser) objectLiteral() jt {
	start := p.i
	p.i++
	obj := &entities.ObjType{}
	for !p.is("}") {
		if p.i >= len(p.toks) {
			p.bad = true
			return unknownT
		}
		if t := p.peek(); t.t == "..." && t.k == 'p' {
			p.i++
			p.ternary()
		} else if !p.objectField(obj) {
			p.i = start
			p.skipGroup()
			return jt{Kind: kindObject, Obj: &entities.ObjType{}}
		}
		if !p.eat(",") {
			break
		}
	}
	if !p.eat("}") {
		p.bad = true
		return unknownT
	}
	return jt{Kind: kindObject, Obj: obj}
}

func (p *exprParser) objectField(obj *entities.ObjType) bool {
	key := objectKey(p.peek())
	if key == "" {
		return false
	}
	p.i++
	switch {
	case p.eat(":"):
		obj.Fields = append(obj.Fields, entities.ObjField{Key: key, Type: p.ternary()})
	case p.is(",") || p.is("}"):
		obj.Fields = append(obj.Fields, entities.ObjField{Key: key, Type: p.vars[key]})
	default:
		return false
	}
	return true
}

func objectKey(t tok) string {
	switch t.k {
	case 'i', 'n':
		return t.t
	case 's':
		if len(t.t) >= 2 && t.t[0] != '`' {
			return t.t[1 : len(t.t)-1]
		}
	}
	return ""
}
