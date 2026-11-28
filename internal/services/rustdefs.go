package services

import (
	"regexp"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

var (
	reItemKw    = regexp.MustCompile(`\b(struct|enum)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reDerive    = regexp.MustCompile(`derive\s*\(([^)]*)\)`)
	reSerdeAttr = regexp.MustCompile(`serde\s*\(((?:[^()]|\([^()]*\))*)\)`)
	reSerdeKV   = regexp.MustCompile(`(\w+)\s*=\s*"([^"]*)"`)
	reSerdeWord = regexp.MustCompile(`\b(\w+)\b`)
	reWordSplit = regexp.MustCompile(`[A-Z]+[a-z0-9]*|[a-z0-9]+`)
	reRawIdent  = regexp.MustCompile(`^r#`)
)

// splitRanges é o splitTopRust devolvendo os intervalos (para voltar ao texto original, com strings).
func splitRanges(s string) [][2]int {
	var out [][2]int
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
				out = append(out, [2]int{last, i})
				last = i + 1
			}
		}
	}
	return append(out, [2]int{last, len(s)})
}

// attrsBefore devolve o texto original dos atributos #[...] logo antes de kw (e do pub).
func attrsBefore(src, t string, kw int) []string {
	var attrs []string
	j := kw
	trim := func(n int) int {
		for n > 0 && (t[n-1] == ' ' || t[n-1] == '\n' || t[n-1] == '\t' || t[n-1] == '\r') {
			n--
		}
		return n
	}
	e := trim(j)
	if strings.HasSuffix(t[:e], ")") { // pub(crate)
		if k := strings.LastIndex(t[:e], "pub("); k >= 0 && !strings.Contains(t[k:e], "\n") {
			e = trim(k)
		}
	}
	if strings.HasSuffix(t[:e], "pub") && (e < 4 || !isRustIdent(t[e-4])) {
		e = trim(e - 3)
	}
	for e > 0 && t[e-1] == ']' {
		depth, k := 0, e-1
		for ; k >= 0; k-- {
			if t[k] == ']' {
				depth++
			} else if t[k] == '[' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if k <= 0 || t[k-1] != '#' {
			break
		}
		attrs = append(attrs, src[k-1:e])
		e = trim(k - 1)
	}
	return attrs
}

type serdeAttrs struct {
	kv    map[string]string
	words map[string]bool
}

func parseSerde(attrs []string) serdeAttrs {
	s := serdeAttrs{kv: map[string]string{}, words: map[string]bool{}}
	for _, a := range attrs {
		for _, m := range reSerdeAttr.FindAllStringSubmatch(a, -1) {
			body := m[1]
			for _, kv := range reSerdeKV.FindAllStringSubmatch(body, -1) {
				s.kv[kv[1]] = kv[2]
			}
			for _, w := range reSerdeWord.FindAllString(reSerdeKV.ReplaceAllString(body, ""), -1) {
				s.words[w] = true
			}
		}
	}
	return s
}

func hasSerdeDerive(attrs []string) bool {
	for _, a := range attrs {
		for _, m := range reDerive.FindAllStringSubmatch(a, -1) {
			if strings.Contains(m[1], "Serialize") || strings.Contains(m[1], "Deserialize") {
				return true
			}
		}
	}
	return false
}

func splitWords(name string) []string {
	if strings.Contains(name, "_") {
		var out []string
		for _, w := range strings.Split(name, "_") {
			if w != "" {
				out = append(out, w)
			}
		}
		return out
	}
	return reWordSplit.FindAllString(name, -1)
}

func capitalize(w string) string {
	if w == "" {
		return w
	}
	return strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
}

// applyRename aplica um rename_all do serde ao nome de um campo (snake_case) ou variante (PascalCase).
func applyRename(name, rule string) (string, bool) {
	words := splitWords(name)
	low := make([]string, len(words))
	for i, w := range words {
		low[i] = strings.ToLower(w)
	}
	switch rule {
	case "":
		return name, true
	case "lowercase":
		return strings.Join(low, ""), true
	case "UPPERCASE":
		return strings.ToUpper(strings.Join(low, "")), true
	case "snake_case":
		return strings.Join(low, "_"), true
	case "SCREAMING_SNAKE_CASE":
		return strings.ToUpper(strings.Join(low, "_")), true
	case "kebab-case":
		return strings.Join(low, "-"), true
	case "SCREAMING-KEBAB-CASE":
		return strings.ToUpper(strings.Join(low, "-")), true
	case "PascalCase", "camelCase":
		out := make([]string, len(low))
		for i, w := range low {
			out[i] = capitalize(w)
		}
		if rule == "camelCase" && len(low) > 0 {
			out[0] = low[0]
		}
		return strings.Join(out, ""), true
	}
	return name, false
}

// parseRustDefs lê os struct e enum com serde de um arquivo. t é o código sem comentários/strings.
func parseRustDefs(src, t, file string) []*entities.RustDef {
	var defs []*entities.RustDef
	for _, m := range reItemKw.FindAllStringSubmatchIndex(t, -1) {
		if m[0] > 0 && isRustIdent(t[m[0]-1]) {
			continue
		}
		attrs := attrsBefore(src, t, m[0])
		if !hasSerdeDerive(attrs) {
			continue
		}
		kind, name := t[m[2]:m[3]], t[m[4]:m[5]]
		def := &entities.RustDef{Name: name}
		ser := parseSerde(attrs)
		i := skipSpace(t, m[1])
		switch {
		case i < len(t) && t[i] == '<':
			def.Unsupported = "tipo genérico não é suportado"
		case kind == "struct":
			parseStructBody(src, t, i, ser, def)
		default:
			parseEnumBody(src, t, i, ser, def)
		}
		defs = append(defs, def)
	}
	return defs
}

func containerUnsupported(ser serdeAttrs) string {
	for _, k := range []string{"tag", "content", "from", "into", "try_from", "remote"} {
		if _, ok := ser.kv[k]; ok {
			return "serde(" + k + ") não é suportado"
		}
	}
	for _, w := range []string{"untagged", "transparent", "flatten"} {
		if ser.words[w] {
			return "serde(" + w + ") não é suportado"
		}
	}
	return ""
}

func parseStructBody(src, t string, i int, ser serdeAttrs, def *entities.RustDef) {
	if why := containerUnsupported(ser); why != "" {
		def.Unsupported = why
		return
	}
	for i < len(t) && t[i] != '{' && t[i] != '(' && t[i] != ';' { // where, etc.
		i++
	}
	if i >= len(t) || t[i] == ';' {
		def.Unsupported = "struct sem campos"
		return
	}
	end := matchClose(t, i)
	if end < 0 {
		def.Unsupported = "não consegui ler o struct"
		return
	}
	body := t[i+1 : end]
	if t[i] == '(' { // tuple struct: um campo serializa como o próprio valor
		parts := splitRanges(body)
		if len(parts) == 1 || (len(parts) == 2 && strings.TrimSpace(body[parts[1][0]:parts[1][1]]) == "") {
			inner := strings.TrimSpace(body[parts[0][0]:parts[0][1]])
			inner = strings.TrimSpace(strings.TrimPrefix(inner, "pub "))
			def.Type = rustToJ(inner)
			def.Type.Name = def.Name
			return
		}
		def.Type = entities.JType{Kind: "array", Name: def.Name}
		return
	}
	obj := &entities.ObjType{Name: def.Name}
	for _, r := range splitRanges(body) {
		chunk, orig := body[r[0]:r[1]], src[i+1+r[0]:i+1+r[1]]
		if strings.TrimSpace(chunk) == "" {
			continue
		}
		f, skip, why := parseField(chunk, orig, ser.kv["rename_all"])
		if why != "" {
			def.Unsupported = why
			return
		}
		if !skip {
			obj.Fields = append(obj.Fields, f)
		}
	}
	def.Type = entities.JType{Kind: "object", Obj: obj, Name: def.Name}
}

// fieldHead separa os atributos do começo de um campo/variante e devolve o resto.
func fieldHead(chunk, orig string) (attrs []string, rest, origRest string) {
	rest, origRest = strings.TrimSpace(chunk), orig
	off := len(chunk) - len(strings.TrimLeft(chunk, " \t\r\n"))
	origRest = orig[off:]
	for strings.HasPrefix(rest, "#") {
		k := strings.IndexByte(rest, '[')
		if k < 0 {
			break
		}
		e := matchClose(rest, k)
		if e < 0 {
			break
		}
		attrs = append(attrs, origRest[:e+1])
		cut := e + 1
		cut += len(rest[cut:]) - len(strings.TrimLeft(rest[cut:], " \t\r\n"))
		rest, origRest = rest[cut:], origRest[cut:]
	}
	return attrs, rest, origRest
}

func parseField(chunk, orig, renameAll string) (f entities.ObjField, skip bool, why string) {
	attrs, rest, _ := fieldHead(chunk, orig)
	ser := parseSerde(attrs)
	if ser.words["flatten"] {
		return f, false, "serde(flatten) não é suportado"
	}
	if ser.words["skip"] || ser.words["skip_deserializing"] || ser.words["skip_serializing"] {
		return f, true, ""
	}
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "pub(") {
		if e := matchClose(rest, 3); e > 0 {
			rest = strings.TrimSpace(rest[e+1:])
		}
	} else {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "pub "))
	}
	colon := topColon(rest)
	if colon < 0 {
		return f, false, "campo que não consegui ler: " + rest
	}
	name := reRawIdent.ReplaceAllString(strings.TrimSpace(rest[:colon]), "")
	f.Type = rustToJ(strings.TrimSpace(rest[colon+1:]))
	if ser.kv["with"] != "" || ser.kv["serialize_with"] != "" || ser.kv["deserialize_with"] != "" {
		f.Type = entities.JType{Name: f.Type.Name}
	}
	f.Key = name
	if r, ok := ser.kv["rename"]; ok {
		f.Key = r
	} else if renameAll != "" {
		k, ok := applyRename(name, renameAll)
		if !ok {
			return f, false, "rename_all = \"" + renameAll + "\" não é suportado"
		}
		f.Key = k
	}
	f.Opt = f.Type.Opt || ser.words["default"] || ser.kv["default"] != "" || ser.kv["skip_serializing_if"] != ""
	return f, false, ""
}

func parseEnumBody(src, t string, i int, ser serdeAttrs, def *entities.RustDef) {
	if why := containerUnsupported(ser); why != "" {
		def.Unsupported = why
		return
	}
	for i < len(t) && t[i] != '{' {
		i++
	}
	end := matchClose(t, i)
	if i >= len(t) || end < 0 {
		def.Unsupported = "não consegui ler o enum"
		return
	}
	body := t[i+1 : end]
	obj := &entities.ObjType{Name: def.Name, Enum: []string{}}
	for _, r := range splitRanges(body) {
		chunk, orig := body[r[0]:r[1]], src[i+1+r[0]:i+1+r[1]]
		if strings.TrimSpace(chunk) == "" {
			continue
		}
		attrs, rest, _ := fieldHead(chunk, orig)
		vs := parseSerde(attrs)
		if vs.words["skip"] {
			continue
		}
		name, j := readIdent(rest, 0)
		after := strings.TrimSpace(rest[j:])
		if name == "" || strings.HasPrefix(after, "(") || strings.HasPrefix(after, "{") {
			def.Unsupported = "enum com variantes que carregam dados não é suportado"
			return
		}
		key := name
		if r, ok := vs.kv["rename"]; ok {
			key = r
		} else if ra := ser.kv["rename_all"]; ra != "" {
			k, ok := applyRename(name, ra)
			if !ok {
				def.Unsupported = "rename_all = \"" + ra + "\" não é suportado"
				return
			}
			key = k
		}
		obj.Enum = append(obj.Enum, key)
	}
	def.Type = entities.JType{Kind: "string", Obj: obj, Name: def.Name}
}

// resolveRefs troca os tipos próprios ainda por resolver (Ref) pelo struct/enum que eles nomeiam.
func resolveRefs(t *entities.JType, known map[string]entities.JType) {
	if t.Kind == "" && t.Ref != "" {
		if d, ok := known[t.Ref]; ok {
			opt, name := t.Opt, t.Name
			*t = d
			t.Opt = opt || t.Opt
			if name != "" {
				t.Name = name
			}
		}
	}
	if t.Elem != nil {
		resolveRefs(t.Elem, known)
	}
}

// linkRustTypes resolve, em todo o índice, os nomes de struct/enum usados em campos e comandos.
func linkRustTypes(idx *entities.RustIndex) {
	count := map[string]int{}
	for _, defs := range idx.Defs {
		for _, d := range defs {
			count[d.Name]++
		}
	}
	known := map[string]entities.JType{}
	for _, defs := range idx.Defs {
		for _, d := range defs {
			if d.Unsupported == "" && count[d.Name] == 1 {
				known[d.Name] = d.Type
			}
		}
	}
	for pass := 0; pass < 2; pass++ { // apelidos de apelidos (struct Id(Outro))
		for _, defs := range idx.Defs {
			for _, d := range defs {
				if d.Unsupported == "" {
					resolveRefs(&d.Type, known)
					if d.Type.Obj != nil && d.Type.Obj.Name == d.Name {
						known[d.Name] = d.Type
					}
				}
			}
		}
	}
	for _, defs := range idx.Defs {
		for _, d := range defs {
			if d.Type.Obj != nil {
				for k := range d.Type.Obj.Fields {
					resolveRefs(&d.Type.Obj.Fields[k].Type, known)
				}
			}
		}
	}
	for _, cmds := range idx.Cmds {
		for _, c := range cmds {
			for k := range c.Params {
				resolveRefs(&c.Params[k].Type, known)
			}
			resolveRefs(&c.Ret, known)
		}
	}
}
