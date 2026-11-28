package services

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// rustSubdir é onde ficam os .rs do app; "@tauri/x.rs" no <script> aponta para cá.
const rustSubdir = "src-tauri/src"

// loadRust lê os .rs do projeto. Nil quando não há src-tauri/src.
func loadRust(root string) *entities.RustIndex {
	dir := filepath.Join(root, filepath.FromSlash(rustSubdir))
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil
	}
	idx := &entities.RustIndex{Dir: dir, Cmds: map[string][]*entities.RustCmd{}, Defs: map[string][]*entities.RustDef{}, Registered: map[string]bool{}}
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".rs" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		cmds, handlers, defs := parseRust(string(src), path)
		idx.Cmds[path] = cmds
		idx.Defs[path] = defs
		for _, h := range handlers {
			idx.HasHandler = true
			idx.Registered[h] = true
		}
		return nil
	})
	linkRustTypes(idx)
	return idx
}

// stripRust troca comentários e o conteúdo de strings por espaços, mantendo o
// tamanho e as quebras de linha: o que sobra é só código.
func stripRust(s string) string {
	b := []byte(s)
	blank := func(a, z int) {
		for k := a; k < z && k < len(b); k++ {
			if b[k] != '\n' {
				b[k] = ' '
			}
		}
	}
	for i := 0; i < len(b); i++ {
		switch {
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i
			}
			blank(i, i+end)
			i += end
		case strings.HasPrefix(s[i:], "/*"):
			depth, j := 1, i+2
			for j < len(s) && depth > 0 {
				switch {
				case strings.HasPrefix(s[j:], "/*"):
					depth++
					j += 2
				case strings.HasPrefix(s[j:], "*/"):
					depth--
					j += 2
				default:
					j++
				}
			}
			blank(i, j)
			i = j - 1
		case b[i] == '"' || (b[i] == 'r' && rawStringAt(s, i)):
			j := endOfRustString(s, i)
			blank(i, j)
			i = j - 1
		case b[i] == '\'':
			if j := charLiteralEnd(s, i); j > 0 {
				blank(i, j)
				i = j - 1
			}
		}
	}
	return string(b)
}

func isRustIdent(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// rawStringAt: r"..." ou r#"..."# (com ou sem b na frente), e não um identificador que termina em r.
func rawStringAt(s string, i int) bool {
	if i > 0 && isRustIdent(s[i-1]) && !(s[i-1] == 'b' && (i < 2 || !isRustIdent(s[i-2]))) {
		return false
	}
	j := i + 1
	for j < len(s) && s[j] == '#' {
		j++
	}
	return j < len(s) && s[j] == '"'
}

func endOfRustString(s string, i int) int {
	if s[i] == 'r' {
		j := i + 1
		for s[j] == '#' {
			j++
		}
		hashes := j - i - 1
		closer := "\"" + strings.Repeat("#", hashes)
		if k := strings.Index(s[j+1:], closer); k >= 0 {
			return j + 1 + k + len(closer)
		}
		return len(s)
	}
	for j := i + 1; j < len(s); j++ {
		if s[j] == '\\' {
			j++
		} else if s[j] == '"' {
			return j + 1
		}
	}
	return len(s)
}

// charLiteralEnd devolve o fim de 'x' / '\n' / '\u{..}'; 0 quando é um lifetime ('a).
func charLiteralEnd(s string, i int) int {
	if i+1 >= len(s) {
		return 0
	}
	if s[i+1] == '\\' {
		if k := strings.IndexByte(s[i+2:], '\''); k >= 0 {
			return i + 2 + k + 1
		}
		return 0
	}
	// 'x' pode ter mais de um byte (UTF-8)
	for n := 1; n <= 4 && i+1+n < len(s); n++ {
		if s[i+1+n] == '\'' {
			return i + 1 + n + 1
		}
		if s[i+1+n] < 0x80 && n > 0 && s[i+1+n] != '\'' && s[i+1] < 0x80 {
			break
		}
	}
	return 0
}

// matchClose devolve o índice do fecho que casa com o abre em s[i].
func matchClose(s string, i int) int {
	open := s[i]
	var closer byte
	switch open {
	case '(':
		closer = ')'
	case '[':
		closer = ']'
	case '{':
		closer = '}'
	default:
		return -1
	}
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case open:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// splitTopRust separa por vírgula fora de (), [], {} e <>.
func splitTopRust(s string) []string {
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

var (
	reCmdAttr     = regexp.MustCompile(`#\s*\[\s*(?:tauri\s*::\s*)?command\b`)
	reHandler     = regexp.MustCompile(`generate_handler\s*!\s*[\[(]`)
	reRenameAll   = regexp.MustCompile(`rename_all\s*=\s*"(\w+)"`)
	reRustIdent   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	rustFnKeyword = map[string]bool{"pub": true, "async": true, "unsafe": true, "const": true, "extern": true}
)

// parseRust acha os #[tauri::command] de um arquivo e os nomes registrados em
// generate_handler![...]. Não compila: lê a assinatura das funções.
func parseRust(src, file string) (cmds []*entities.RustCmd, handlers []string, defs []*entities.RustDef) {
	t := stripRust(src)

	for _, m := range reHandler.FindAllStringIndex(t, -1) {
		open := m[1] - 1
		end := matchClose(t, open)
		if end < 0 {
			continue
		}
		handlers = append(handlers, "") // o generate_handler existe, mesmo que vazio
		for _, item := range splitTopRust(t[open+1 : end]) {
			item = strings.TrimSpace(item)
			if k := strings.LastIndex(item, "::"); k >= 0 {
				item = item[k+2:]
			}
			if reRustIdent.MatchString(item) {
				handlers = append(handlers, item)
			}
		}
	}

	for _, m := range reCmdAttr.FindAllStringIndex(t, -1) {
		attrEnd := matchClose(t, strings.IndexByte(t[m[0]:], '[')+m[0])
		if attrEnd < 0 {
			continue
		}
		rename := ""
		if rm := reRenameAll.FindStringSubmatch(src[m[0] : attrEnd+1]); rm != nil {
			rename = rm[1]
		}
		if c := parseRustFn(t, attrEnd+1, rename, file); c != nil {
			cmds = append(cmds, c)
		}
	}
	return cmds, handlers, parseRustDefs(src, t, file)
}

func skipSpace(t string, i int) int {
	for i < len(t) && (t[i] == ' ' || t[i] == '\t' || t[i] == '\n' || t[i] == '\r') {
		i++
	}
	return i
}

func readIdent(t string, i int) (string, int) {
	j := i
	for j < len(t) && isRustIdent(t[j]) {
		j++
	}
	return t[i:j], j
}

func parseRustFn(t string, i int, rename, file string) *entities.RustCmd {
	i = skipSpace(t, i)
	for i < len(t) && t[i] == '#' { // outros atributos entre o command e a função
		j := strings.IndexByte(t[i:], '[')
		if j < 0 {
			return nil
		}
		end := matchClose(t, i+j)
		if end < 0 {
			return nil
		}
		i = skipSpace(t, end+1)
	}
	for {
		w, j := readIdent(t, i)
		if !rustFnKeyword[w] {
			break
		}
		i = skipSpace(t, j)
		if w == "pub" && i < len(t) && t[i] == '(' { // pub(crate)
			if end := matchClose(t, i); end > 0 {
				i = skipSpace(t, end+1)
			}
		}
		if w == "extern" && i < len(t) && t[i] == '"' {
			i = skipSpace(t, i+1)
		}
	}
	if w, j := readIdent(t, i); w == "fn" {
		i = skipSpace(t, j)
	} else {
		return nil
	}
	name, j := readIdent(t, i)
	if name == "" {
		return nil
	}
	i = skipSpace(t, j)
	if i < len(t) && t[i] == '<' { // genéricos da função
		depth := 0
		for ; i < len(t); i++ {
			if t[i] == '<' {
				depth++
			} else if t[i] == '>' && t[i-1] != '-' {
				depth--
				if depth == 0 {
					i++
					break
				}
			}
		}
		i = skipSpace(t, i)
	}
	if i >= len(t) || t[i] != '(' {
		return nil
	}
	end := matchClose(t, i)
	if end < 0 {
		return nil
	}
	cmd := &entities.RustCmd{Name: name, File: file}
	switch rename {
	case "", "camelCase", "snake_case":
	default:
		cmd.Unsupported = "rename_all = \"" + rename + "\" não é suportado; use tauri.Invoke"
	}
	for _, p := range splitTopRust(t[i+1 : end]) {
		p = strings.TrimSpace(p)
		if p == "" || p == "self" || p == "&self" || p == "&mut self" {
			continue
		}
		colon := topColon(p)
		if colon < 0 {
			cmd.Unsupported = "parâmetro que não consegui ler: " + p
			continue
		}
		pat := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p[:colon]), "mut "))
		typ := strings.TrimSpace(p[colon+1:])
		if rustInjected(typ) {
			continue
		}
		if !reRustIdent.MatchString(pat) {
			cmd.Unsupported = "parâmetro com padrão (" + pat + "); use tauri.Invoke"
			continue
		}
		key := camelCase(pat)
		if rename == "snake_case" {
			key = pat
		}
		cmd.Params = append(cmd.Params, entities.RustParam{Name: pat, Key: key, Type: rustToJ(typ)})
	}
	rest := skipSpace(t, end+1)
	if strings.HasPrefix(t[rest:], "->") {
		stop := len(t)
		depth := 0
		for k := rest + 2; k < len(t); k++ {
			c := t[k]
			if c == '<' || c == '(' || c == '[' {
				depth++
			} else if c == '>' || c == ')' || c == ']' {
				depth--
			} else if depth == 0 && (c == '{' || c == ';' || strings.HasPrefix(t[k:], "where ") || strings.HasPrefix(t[k:], "where\n")) {
				stop = k
				break
			}
		}
		cmd.Ret = rustToJ(strings.TrimSpace(t[rest+2 : stop]))
	} else {
		cmd.Ret = entities.JType{Kind: "void", Name: "()"}
	}
	return cmd
}

func topColon(p string) int {
	depth := 0
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			depth--
		case ':':
			if depth == 0 {
				if i+1 < len(p) && p[i+1] == ':' {
					i++
					continue
				}
				return i
			}
		}
	}
	return -1
}

func camelCase(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

var rustInjectedTypes = map[string]bool{"State": true, "AppHandle": true, "Window": true, "WebviewWindow": true, "Webview": true}

func rustInjected(typ string) bool {
	return rustInjectedTypes[rustTypeHead(typ)]
}

// rustTypeHead devolve o último segmento do caminho do tipo, sem genéricos nem referências.
func rustTypeHead(t string) string {
	t = rustStripRefs(t)
	if k := strings.IndexByte(t, '<'); k >= 0 {
		t = t[:k]
	}
	if k := strings.LastIndex(t, "::"); k >= 0 {
		t = t[k+2:]
	}
	return strings.TrimSpace(t)
}

func rustStripRefs(t string) string {
	t = strings.TrimSpace(t)
	for {
		switch {
		case strings.HasPrefix(t, "&"):
			t = strings.TrimSpace(t[1:])
			if strings.HasPrefix(t, "'") { // lifetime
				k := 1
				for k < len(t) && isRustIdent(t[k]) {
					k++
				}
				t = strings.TrimSpace(t[k:])
			}
		case strings.HasPrefix(t, "mut "):
			t = strings.TrimSpace(t[4:])
		case strings.HasPrefix(t, "dyn "):
			t = strings.TrimSpace(t[4:])
		default:
			return t
		}
	}
}

func rustGenericArgs(t string) []string {
	open := strings.IndexByte(t, '<')
	if open < 0 || !strings.HasSuffix(t, ">") {
		return nil
	}
	return splitTopRust(t[open+1 : len(t)-1])
}

var rustInts = map[string]struct {
	bits   int
	signed bool
}{
	"i8": {8, true}, "i16": {16, true}, "i32": {32, true}, "i64": {64, true}, "i128": {64, true}, "isize": {64, true},
	"u8": {8, false}, "u16": {16, false}, "u32": {32, false}, "u64": {64, false}, "u128": {64, false}, "usize": {64, false},
}

// rustToJ diz o que o JS precisa mandar para este tipo Rust. Tipos próprios
// (structs, enums) ficam desconhecidos: o serde confere na hora.
func rustToJ(raw string) entities.JType {
	t := rustStripRefs(raw)
	name := strings.TrimSpace(raw)
	head := rustTypeHead(t)
	args := rustGenericArgs(t)
	switch {
	case head == "Option" && len(args) == 1:
		in := rustToJ(args[0])
		in.Opt, in.Name = true, name
		return in
	case head == "Result" && len(args) >= 1:
		in := rustToJ(args[0])
		in.Name = name
		return in
	case head == "String" || head == "str" || head == "PathBuf" || head == "Path" || head == "char" || head == "OsString":
		return entities.JType{Kind: "string", Name: name}
	case head == "bool":
		return entities.JType{Kind: "boolean", Name: name}
	case head == "f32" || head == "f64":
		return entities.JType{Kind: "number", Name: name}
	case rustInts[head].bits > 0:
		i := rustInts[head]
		return entities.JType{Kind: "number", Int: true, Signed: i.signed, Bits: i.bits, Name: name}
	case (head == "Vec" || head == "VecDeque" || head == "HashSet" || head == "BTreeSet") && len(args) == 1:
		e := rustToJ(args[0])
		return entities.JType{Kind: "array", Elem: &e, Name: name}
	case strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]"):
		inner := t[1 : len(t)-1]
		if k := strings.LastIndex(inner, ";"); k >= 0 {
			inner = inner[:k]
		}
		e := rustToJ(inner)
		return entities.JType{Kind: "array", Elem: &e, Name: name}
	case strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")"):
		if strings.TrimSpace(t[1:len(t)-1]) == "" {
			return entities.JType{Kind: "void", Name: name}
		}
		return entities.JType{Kind: "array", Name: name}
	case head == "HashMap" || head == "BTreeMap":
		return entities.JType{Kind: "object", Name: name}
	case (head == "Box" || head == "Arc" || head == "Rc" || head == "Cow") && len(args) >= 1:
		in := rustToJ(args[len(args)-1])
		in.Name = name
		return in
	}
	if reRustIdent.MatchString(head) {
		return entities.JType{Name: name, Ref: head}
	}
	return entities.JType{Name: name}
}

// rustFiles lista, em ordem, os arquivos lidos (para mensagens de "não existe").
func rustFileNames(idx *entities.RustIndex) []string {
	var out []string
	for f := range idx.Cmds {
		r, _ := filepath.Rel(idx.Dir, f)
		out = append(out, filepath.ToSlash(r))
	}
	sort.Strings(out)
	return out
}
