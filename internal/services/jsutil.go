package services

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func jsMask(s string) []bool {
	m := make([]bool, len(s))
	mark := func(a, b int) {
		for k := a; k <= b && k < len(s); k++ {
			m[k] = true
		}
	}
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i
			}
			mark(i, i+end)
			i += end
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				mark(i, len(s))
				return m
			}
			mark(i, i+2+end+1)
			i += 2 + end + 1
		case s[i] == '"' || s[i] == '\'' || s[i] == '`':
			end := skipJSString(s, i)
			if end < 0 {
				mark(i, len(s))
				return m
			}
			mark(i, end)
			i = end
		}
	}
	return m
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || isLetter(c)
}

func isIdentChar(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

func isIdent(s string) bool {
	if s == "" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentChar(s[i]) {
			return false
		}
	}
	return true
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func replaceIdents(expr string, repl map[string]string) string {
	if len(repl) == 0 {
		return expr
	}
	mask := jsMask(expr)
	var out strings.Builder
	for i := 0; i < len(expr); {
		if mask[i] || !isIdentStart(expr[i]) {
			out.WriteByte(expr[i])
			i++
			continue
		}
		j := i
		for j < len(expr) && isIdentChar(expr[j]) {
			j++
		}
		word := expr[i:j]
		prev := byte(0)
		for k := i - 1; k >= 0; k-- {
			if expr[k] != ' ' && expr[k] != '\t' {
				prev = expr[k]
				break
			}
		}
		if r, ok := repl[word]; ok && prev != '.' {
			out.WriteString(r)
		} else {
			out.WriteString(word)
		}
		i = j
	}
	return out.String()
}

var (
	reDotenvCall = regexp.MustCompile(`get\.Dotenv\(\s*"([^"\\]*)"\s*\)`)
	reDeclKw     = map[string]bool{"let": true, "const": true, "var": true, "function": true, "class": true}
)

// replaceDotenv troca cada get.Dotenv("NOME") pelo valor do .env. Só as
// variáveis citadas no código chegam à saída; chamadas dentro de comentários
// são ignoradas, para o valor não aparecer num build sem minify.
func replaceDotenv(code string, env map[string]string, found, missing func(name string)) string {
	comments := commentMask(code)
	var out strings.Builder
	last := 0
	for _, loc := range reDotenvCall.FindAllStringSubmatchIndex(code, -1) {
		if comments[loc[0]] {
			continue
		}
		name := code[loc[2]:loc[3]]
		found(name)
		v, ok := env[name]
		if !ok {
			missing(name)
		}
		out.WriteString(code[last:loc[0]])
		out.WriteString(jsString(v))
		last = loc[1]
	}
	out.WriteString(code[last:])
	return out.String()
}

// commentMask marca só os comentários (// e /* */); strings e templates
// ficam como código, porque ${get.Dotenv("X")} é uma chamada de verdade.
func commentMask(s string) []bool {
	m := make([]bool, len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i
			}
			for k := i; k < i+end; k++ {
				m[k] = true
			}
			i += end
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			stop := len(s) - 1
			if end >= 0 {
				stop = i + 2 + end + 1
			}
			for k := i; k <= stop && k < len(s); k++ {
				m[k] = true
			}
			i = stop
		case s[i] == '"' || s[i] == '\'' || s[i] == '`':
			end := skipJSString(s, i)
			if end < 0 {
				return m
			}
			i = end
		}
	}
	return m
}

func injectAwait(code string) (string, error) {
	mask := jsMask(code)
	var calls []int
	for i := 0; ; {
		k := strings.Index(code[i:], "time.Sleep(")
		if k < 0 {
			break
		}
		at := i + k
		i = at + len("time.Sleep(")
		if !mask[at] && (at == 0 || !isIdentChar(code[at-1]) && code[at-1] != '.') {
			calls = append(calls, at)
		}
	}
	if len(calls) == 0 {
		return code, nil
	}

	bodies := funcBodies(code, mask)
	var stack []*funcInfo
	type edit struct {
		at  int
		ins string
	}
	var edits []edit
	asyncDone := map[*funcInfo]bool{}

	next := 0
	for i := 0; i < len(code) && next < len(calls); i++ {
		if mask[i] {
			continue
		}
		switch code[i] {
		case '{':
			stack = append(stack, bodies[i])
		case '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
		if i == calls[next] {
			var fn *funcInfo
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k] != nil {
					fn = stack[k]
					break
				}
			}
			if fn == nil {
				return "", fmt.Errorf("time.Sleep precisa estar dentro de uma função (function nome() { ... })")
			}
			if !asyncDone[fn] && !fn.async {
				edits = append(edits, edit{fn.insertAt, "async "})
			}
			asyncDone[fn] = true
			if !endsWithAwait(code[:i]) {
				edits = append(edits, edit{i, "await "})
			}
			next++
		}
	}

	sort.SliceStable(edits, func(a, b int) bool { return edits[a].at > edits[b].at })
	for _, e := range edits {
		code = code[:e.at] + e.ins + code[e.at:]
	}
	return code, nil
}

func endsWithAwait(before string) bool {
	t := strings.TrimRight(before, " \t\r\n")
	return strings.HasSuffix(t, "await") && (len(t) == 5 || !isIdentChar(t[len(t)-6]))
}

type funcInfo struct {
	insertAt int
	async    bool
}

func funcBodies(code string, mask []bool) map[int]*funcInfo {
	out := map[int]*funcInfo{}
	for i := 0; i < len(code); i++ {
		if mask[i] {
			continue
		}
		if strings.HasPrefix(code[i:], "function") && (i == 0 || !isIdentChar(code[i-1])) && (i+8 >= len(code) || !isIdentChar(code[i+8])) {
			if brace := findBodyBrace(code, mask, i+8); brace >= 0 {
				insertAt, async := i, endsWithAsync(code[:i])
				if async {
					insertAt = i
				}
				out[brace] = &funcInfo{insertAt: insertAt, async: async}
			}
		}
		if strings.HasPrefix(code[i:], "=>") && !mask[i] {
			j := i + 2
			for j < len(code) && strings.ContainsRune(" \t\r\n", rune(code[j])) {
				j++
			}
			if j < len(code) && code[j] == '{' {
				start := arrowParamsStart(code, mask, i)
				out[j] = &funcInfo{insertAt: start, async: endsWithAsync(code[:start])}
			}
		}
	}
	return out
}

func endsWithAsync(before string) bool {
	t := strings.TrimRight(before, " \t\r\n")
	return strings.HasSuffix(t, "async") && (len(t) == 5 || !isIdentChar(t[len(t)-6]))
}

func findBodyBrace(code string, mask []bool, from int) int {
	depth := 0
	for i := from; i < len(code); i++ {
		if mask[i] {
			continue
		}
		switch code[i] {
		case '(':
			depth++
		case ')':
			depth--
		case '{':
			if depth == 0 {
				return i
			}
		case ';':
			if depth == 0 {
				return -1
			}
		}
	}
	return -1
}

func arrowParamsStart(code string, mask []bool, arrow int) int {
	i := arrow - 1
	for i >= 0 && strings.ContainsRune(" \t\r\n", rune(code[i])) {
		i--
	}
	if i >= 0 && code[i] == ')' {
		return matchParenBack(code, mask, i)
	}

	j := i
	for j >= 0 && (isIdentChar(code[j]) || strings.ContainsRune("<>[]| .", rune(code[j]))) {
		j--
	}
	k := j
	for k >= 0 && strings.ContainsRune(" \t", rune(code[k])) {
		k--
	}
	if k >= 0 && code[k] == ':' {
		k--
		for k >= 0 && strings.ContainsRune(" \t", rune(code[k])) {
			k--
		}
		if k >= 0 && code[k] == ')' {
			return matchParenBack(code, mask, k)
		}
	}

	s := i
	for s >= 0 && isIdentChar(code[s]) {
		s--
	}
	return s + 1
}

func matchParenBack(code string, mask []bool, close int) int {
	depth := 0
	for i := close; i >= 0; i-- {
		if mask[i] {
			continue
		}
		switch code[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return close
}

func topLevelDecls(code string) []string {
	mask := jsMask(code)
	var names []string
	depth := 0
	for i := 0; i < len(code); i++ {
		if mask[i] {
			continue
		}
		switch code[i] {
		case '{', '(', '[':
			depth++
			continue
		case '}', ')', ']':
			depth--
			continue
		}
		if depth != 0 || !isIdentStart(code[i]) || (i > 0 && isIdentChar(code[i-1])) {
			continue
		}
		j := i
		for j < len(code) && isIdentChar(code[j]) {
			j++
		}
		if !reDeclKw[code[i:j]] {
			i = j - 1
			continue
		}
		k := j
		for k < len(code) && strings.ContainsRune(" \t\r\n*", rune(code[k])) {
			k++
		}
		e := k
		for e < len(code) && isIdentChar(code[e]) {
			e++
		}
		if e > k {
			names = append(names, code[k:e])
		}
		i = e - 1
	}
	return names
}

var apiNames = map[string][2]string{
	"get.Path":        {"gPath", "$gp"},
	"get.Param":       {"gParam", "$gm"},
	"get.Status":      {"gStatus", "$gs"},
	"client.Redirect": {"cRedirect", "$cr"},
	"time.Sleep":      {"tSleep", "$ts"},
	"tauri.Invoke":    {"tInvoke", "$ti"},
}

var reAPICall = regexp.MustCompile(`\b(get\.(?:Path|Param|Status)|client\.Redirect|time\.Sleep|tauri\.Invoke)\(`)

func rewriteAPIs(code string, used map[string]bool) string {
	return rewriteAPIsLang(code, used, false)
}

// rewriteAPIsLang é o rewriteAPIs; com i18n ligado, client.Redirect("/x") não
// vira location.assign direto: passa pelo runtime, que põe o idioma na frente.
func rewriteAPIsLang(code string, used map[string]bool, i18n bool) string {
	code = rewriteLiteralCalls(code, used, i18n)
	mask := jsMask(code)
	var out strings.Builder
	last := 0
	for _, m := range reAPICall.FindAllStringSubmatchIndex(code, -1) {
		start := m[0]
		if mask[start] || (start > 0 && code[start-1] == '.') {
			continue
		}
		api := apiNames[code[m[2]:m[3]]]
		out.WriteString(code[last:start])
		out.WriteString(api[1] + "(")
		used[api[0]+" as "+api[1]] = true
		last = m[1]
	}
	out.WriteString(code[last:])
	return out.String()
}

var reAPIMember = regexp.MustCompile(`\b(get|client|time|tauri)\.(\w+)`)

var apiMembers = map[string]map[string]bool{
	"get":    {"Path": true, "Param": true, "Status": true, "Dotenv": true},
	"client": {"Redirect": true},
	"time":   {"Sleep": true},
	"tauri":  {"Invoke": true},
}

func unknownAPI(code string) []string {
	mask := jsMask(code)
	var bad []string
	for _, m := range reAPIMember.FindAllStringSubmatchIndex(code, -1) {
		if mask[m[0]] || (m[0] > 0 && code[m[0]-1] == '.') {
			continue
		}
		obj, member := code[m[2]:m[3]], code[m[4]:m[5]]
		if !apiMembers[obj][member] {
			bad = append(bad, obj+"."+member)
		}
	}
	return bad
}

var reRedirectLit = regexp.MustCompile(`client\.Redirect\(\s*(` + strLit + `)\s*\)(\s*\.\s*newTab\(\s*\))?`)

var reSleepUnit = regexp.MustCompile(`^\s*\.\s*(msec|sec|min|hr|day|week|month|year)\s*\(\s*\)`)

var sleepMS = map[string]float64{
	"msec": 1, "sec": 1e3, "min": 6e4, "hr": 36e5, "day": 864e5, "week": 6048e5, "month": 2592e6, "year": 31536e6,
}

func rewriteLiteralCalls(code string, used map[string]bool, i18n bool) string {
	mask := jsMask(code)
	ok := func(start int) bool {
		return !mask[start] && (start == 0 || (code[start-1] != '.' && !isIdentChar(code[start-1])))
	}

	var out strings.Builder
	last := 0
	for _, m := range reRedirectLit.FindAllStringSubmatchIndex(code, -1) {
		if !ok(m[0]) {
			continue
		}
		lit := code[m[2]:m[3]]
		val, good := strValue(lit)
		if !good || unsafeURL(val) || (i18n && strings.HasPrefix(val, "/") && !strings.HasPrefix(val, "//")) {
			continue
		}
		out.WriteString(code[last:m[0]])
		if m[4] >= 0 {
			out.WriteString("window.open(" + lit + `,"_blank","noopener,noreferrer")`)
		} else {
			out.WriteString("location.assign(" + lit + ")")
		}
		last = m[1]
	}
	out.WriteString(code[last:])
	code = out.String()

	mask = jsMask(code)
	out.Reset()
	last = 0
	for i := 0; ; {
		k := strings.Index(code[i:], "time.Sleep(")
		if k < 0 {
			break
		}
		at := i + k
		i = at + len("time.Sleep(")
		if !ok(at) {
			continue
		}
		depth, end := 1, i
		for ; end < len(code) && depth > 0; end++ {
			if mask[end] {
				continue
			}
			switch code[end] {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		if depth != 0 {
			break
		}
		args := code[i : end-1]
		um := reSleepUnit.FindStringSubmatch(code[end:])
		if um == nil {
			continue
		}
		factor := sleepMS[um[1]]
		var arg string
		if reNumberLit.MatchString(strings.TrimSpace(args)) {
			f, _ := strconv.ParseFloat(strings.TrimSpace(args), 64)
			arg = strconv.FormatFloat(f*factor, 'f', -1, 64)
		} else {
			arg = "(" + args + ")*" + strconv.FormatFloat(factor, 'f', -1, 64)
		}
		out.WriteString(code[last:at])
		out.WriteString("$sl(" + arg + ")")
		used["sleep as $sl"] = true
		last = end + len(um[0])
		i = last
	}
	out.WriteString(code[last:])
	return out.String()
}

var reReturnsValue = regexp.MustCompile(`\breturn\s*[^;\s}]`)

func handlerMayReturnPromise(code, expr string) bool {
	expr = strings.TrimSpace(expr)
	name := expr
	if i := strings.IndexByte(expr, '('); i >= 0 {
		name = strings.TrimSpace(expr[:i])
	} else if !isIdent(expr) {

		return strings.Contains(expr, "=>")
	}
	if !isIdent(name) {
		return true
	}
	q := regexp.QuoteMeta(name)
	mask := jsMask(code)

	if m := regexp.MustCompile(`(async\s+)?function\s*\*?\s+` + q + `\s*\(`).FindStringSubmatchIndex(code); m != nil && !mask[m[0]] {
		if m[2] >= 0 {
			return true
		}
		if brace := findBodyBrace(code, mask, m[1]-1); brace >= 0 {
			if end := matchBraceMasked(code, mask, brace); end > brace {
				return reReturnsValue.MatchString(code[brace:end])
			}
		}
		return true
	}

	if m := regexp.MustCompile(`(?:const|let|var)\s+` + q + `\s*(?::[^=]*)?=\s*(async\s+)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*(?::[^=>]*)?=>\s*(\{)?`).FindStringSubmatchIndex(code); m != nil && !mask[m[0]] {
		if m[2] >= 0 {
			return true
		}
		if m[4] >= 0 {
			if end := matchBraceMasked(code, mask, m[4]); end > m[4] {
				return reReturnsValue.MatchString(code[m[4]:end])
			}
		}
	}
	return true
}

func matchBraceMasked(code string, mask []bool, open int) int {
	depth := 0
	for i := open; i < len(code); i++ {
		if mask[i] {
			continue
		}
		switch code[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

var (
	reAsyncFuncDecl  = regexp.MustCompile(`\basync\s+function\s*\*?\s+([A-Za-z_$][\w$]*)\s*\(`)
	reAsyncConstDecl = regexp.MustCompile(`(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=]*)?=\s*async\b`)
)

func wrapTopLevelAsync(code string) (string, bool) {
	mask := jsMask(code)
	depthAt := make([]int, len(code)+1)
	d := 0
	for i := 0; i < len(code); i++ {
		depthAt[i] = d
		if mask[i] {
			continue
		}
		switch code[i] {
		case '{', '(', '[':
			d++
		case '}', ')', ']':
			d--
		}
	}
	names := map[string]bool{}
	for _, re := range []*regexp.Regexp{reAsyncFuncDecl, reAsyncConstDecl} {
		for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
			if !mask[m[0]] && depthAt[m[0]] == 0 {
				names[code[m[2]:m[3]]] = true
			}
		}
	}
	if len(names) == 0 {
		return code, false
	}

	var out strings.Builder
	last := 0
	wrapped := false
	for i := 0; i < len(code); i++ {
		if mask[i] || depthAt[i] != 0 || !isIdentStart(code[i]) || (i > 0 && (isIdentChar(code[i-1]) || code[i-1] == '.')) {
			continue
		}
		j := i
		for j < len(code) && isIdentChar(code[j]) {
			j++
		}
		name := code[i:j]

		k := i - 1
		for k >= 0 && (code[k] == ' ' || code[k] == '\t') {
			k--
		}
		if !names[name] || j >= len(code) || code[j] != '(' || (k >= 0 && code[k] != '\n' && code[k] != ';' && code[k] != '}') {
			i = j - 1
			continue
		}

		end := -1
		for e := j; e < len(code); e++ {
			if mask[e] {
				continue
			}
			if depthAt[e] == 0 && (code[e] == ';' || code[e] == '\n') {
				end = e
				break
			}
		}
		if end < 0 {
			end = len(code)
		}
		out.WriteString(code[last:i] + "$aw(" + strings.TrimRight(code[i:end], " \t\r") + ")")
		last = end
		wrapped = true
		i = end - 1
	}
	if !wrapped {
		return code, false
	}
	out.WriteString(code[last:])
	return out.String(), true
}
