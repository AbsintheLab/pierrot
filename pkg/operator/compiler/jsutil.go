package compiler

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

// jsMask marks the bytes of JavaScript source that are inside strings,
// template literals or comments, so the regex-based passes of the compiler
// only look at code. A template literal is masked whole, ${} included, which
// leaves the code inside it alone. Regex literals are not recognized: a quote
// inside /.../ opens a string as far as the mask is concerned. An unterminated
// string or comment masks everything after it.
func jsMask(s string) []bool {
	m := make([]bool, len(s))
	for i := 0; i < len(s); i++ {
		var end int
		switch {
		case strings.HasPrefix(s[i:], "//"):
			end = lineCommentEnd(s, i)
		case strings.HasPrefix(s[i:], "/*"):
			end = blockCommentEnd(s, i)
		case isQuote(s[i]):
			end = skipJSString(s, i)
		default:
			continue
		}
		if end < 0 {
			markRange(m, i, len(s))
			return m
		}
		markRange(m, i, end)
		i = end
	}
	return m
}

func lineCommentEnd(s string, i int) int {
	if end := strings.IndexByte(s[i:], '\n'); end >= 0 {
		return i + end
	}
	return len(s)
}

func blockCommentEnd(s string, i int) int {
	if end := strings.Index(s[i+2:], "*/"); end >= 0 {
		return i + 2 + end + 1
	}
	return -1
}

func markRange(m []bool, a, b int) {
	for k := a; k <= b && k < len(m); k++ {
		m[k] = true
	}
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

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

func identEnd(s string, i int) int {
	for i < len(s) && isIdentChar(s[i]) {
		i++
	}
	return i
}

const jsSpace = " \t\r\n"

func skipFwd(s string, i int, set string) int {
	for i < len(s) && strings.IndexByte(set, s[i]) >= 0 {
		i++
	}
	return i
}

func skipBack(s string, i int, set string) int {
	for i >= 0 && strings.IndexByte(set, s[i]) >= 0 {
		i--
	}
	return i
}

func bracketDelta(c byte) int {
	switch c {
	case '{', '(', '[':
		return 1
	case '}', ')', ']':
		return -1
	}
	return 0
}

func callStart(code string, mask []bool, start int) bool {
	return !mask[start] && (start == 0 || (code[start-1] != '.' && !isIdentChar(code[start-1])))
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
		j := identEnd(expr, i)
		word := expr[i:j]
		if r, ok := repl[word]; ok && prevNonBlank(expr, i) != '.' {
			out.WriteString(r)
		} else {
			out.WriteString(word)
		}
		i = j
	}
	return out.String()
}

func prevNonBlank(s string, i int) byte {
	if k := skipBack(s, i-1, " \t"); k >= 0 {
		return s[k]
	}
	return 0
}

var (
	reDotenvCall = regexp.MustCompile(`get\.Dotenv\(\s*"([^"\\]*)"\s*\)`)
	reDeclKw     = map[string]bool{"let": true, "const": true, "var": true, "function": true, "class": true}
)

// replaceDotenv inlines each get.Dotenv("NAME") as a string literal holding
// the value from the .env file. Only the variables the code reads reach the
// output, which keeps the rest of the .env out of the published JavaScript.
// Calls inside comments are skipped, so their values never show up in an
// unminified build, while calls inside template literals are real code and are
// replaced. found is called for every name that is read (the builder uses it
// to warn about names that look like secrets) and missing for each name the
// .env file does not have.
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

func commentMask(s string) []bool {
	m := make([]bool, len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "//"):
			end := lineCommentEnd(s, i)
			markRange(m, i, end-1)
			i = end
		case strings.HasPrefix(s[i:], "/*"):
			stop := blockCommentEnd(s, i)
			if stop < 0 {
				stop = len(s) - 1
			}
			markRange(m, i, stop)
			i = stop
		case isQuote(s[i]):
			end := skipJSString(s, i)
			if end < 0 {
				return m
			}
			i = end
		}
	}
	return m
}

// injectAwait makes time.Sleep pause the code that calls it. Every
// time.Sleep(...) outside strings and comments gets an await in front, and
// the innermost function around it becomes async if it was not already. A
// call outside any function is an error, since there is nothing to make async
// there. The edits are applied from the end of the code to the start, so the
// positions found earlier stay valid.
func injectAwait(code string) (string, error) {
	mask := jsMask(code)
	calls := sleepCalls(code, mask)
	if len(calls) == 0 {
		return code, nil
	}
	edits, err := awaitEdits(code, mask, calls)
	if err != nil {
		return "", err
	}
	sort.SliceStable(edits, func(a, b int) bool { return edits[a].at > edits[b].at })
	for _, e := range edits {
		code = code[:e.at] + e.ins + code[e.at:]
	}
	return code, nil
}

const sleepCall = "time.Sleep("

func sleepCalls(code string, mask []bool) []int {
	var calls []int
	for i := 0; ; {
		k := strings.Index(code[i:], sleepCall)
		if k < 0 {
			return calls
		}
		at := i + k
		i = at + len(sleepCall)
		if !mask[at] && (at == 0 || !isIdentChar(code[at-1]) && code[at-1] != '.') {
			calls = append(calls, at)
		}
	}
}

type codeEdit struct {
	at  int
	ins string
}

func awaitEdits(code string, mask []bool, calls []int) ([]codeEdit, error) {
	bodies := funcBodies(code, mask)
	var stack []*funcInfo
	var edits []codeEdit
	asyncDone := map[*funcInfo]bool{}
	next := 0
	for i := 0; i < len(code) && next < len(calls); i++ {
		if mask[i] {
			continue
		}
		stack = trackBraces(stack, code[i], bodies[i])
		if i != calls[next] {
			continue
		}
		fn := innermostFunc(stack)
		if fn == nil {
			return nil, errors.SleepOutsideFunction()
		}
		if !asyncDone[fn] && !fn.async {
			edits = append(edits, codeEdit{fn.insertAt, "async "})
		}
		asyncDone[fn] = true
		if !endsWithAwait(code[:i]) {
			edits = append(edits, codeEdit{i, "await "})
		}
		next++
	}
	return edits, nil
}

func trackBraces(stack []*funcInfo, c byte, body *funcInfo) []*funcInfo {
	switch c {
	case '{':
		return append(stack, body)
	case '}':
		if len(stack) > 0 {
			return stack[:len(stack)-1]
		}
	}
	return stack
}

func innermostFunc(stack []*funcInfo) *funcInfo {
	for k := len(stack) - 1; k >= 0; k-- {
		if stack[k] != nil {
			return stack[k]
		}
	}
	return nil
}

func endsWithAwait(before string) bool {
	t := strings.TrimRight(before, jsSpace)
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
		if isKeywordAt(code, i, "function") {
			if brace := findBodyBrace(code, mask, i+len("function")); brace >= 0 {
				out[brace] = &funcInfo{insertAt: i, async: endsWithAsync(code[:i])}
			}
		}
		if strings.HasPrefix(code[i:], "=>") {
			if j := skipFwd(code, i+2, jsSpace); j < len(code) && code[j] == '{' {
				start := arrowParamsStart(code, mask, i)
				out[j] = &funcInfo{insertAt: start, async: endsWithAsync(code[:start])}
			}
		}
	}
	return out
}

func isKeywordAt(code string, i int, kw string) bool {
	end := i + len(kw)
	return strings.HasPrefix(code[i:], kw) && (i == 0 || !isIdentChar(code[i-1])) && (end >= len(code) || !isIdentChar(code[end]))
}

func endsWithAsync(before string) bool {
	t := strings.TrimRight(before, jsSpace)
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
	i := skipBack(code, arrow-1, jsSpace)
	if i >= 0 && code[i] == ')' {
		return matchParenBack(code, mask, i)
	}
	if k := typedParamsClose(code, i); k >= 0 {
		return matchParenBack(code, mask, k)
	}
	s := i
	for s >= 0 && isIdentChar(code[s]) {
		s--
	}
	return s + 1
}

func typedParamsClose(code string, i int) int {
	j := i
	for j >= 0 && (isIdentChar(code[j]) || strings.IndexByte("<>[]| .", code[j]) >= 0) {
		j--
	}
	k := skipBack(code, j, " \t")
	if k < 0 || code[k] != ':' {
		return -1
	}
	k = skipBack(code, k-1, " \t")
	if k >= 0 && code[k] == ')' {
		return k
	}
	return -1
}

func matchParenBack(code string, mask []bool, closeAt int) int {
	depth := 0
	for i := closeAt; i >= 0; i-- {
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
	return closeAt
}

func topLevelDecls(code string) []string {
	mask := jsMask(code)
	var names []string
	depth := 0
	for i := 0; i < len(code); i++ {
		if mask[i] {
			continue
		}
		if d := bracketDelta(code[i]); d != 0 {
			depth += d
			continue
		}
		if depth != 0 || !isIdentStart(code[i]) || (i > 0 && isIdentChar(code[i-1])) {
			continue
		}
		j := identEnd(code, i)
		if !reDeclKw[code[i:j]] {
			i = j - 1
			continue
		}
		k := skipFwd(code, j, " \t\r\n*")
		e := identEnd(code, k)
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
}

var reAPICall = regexp.MustCompile(`\b(get\.(?:Path|Param|Status)|client\.Redirect|time\.Sleep)\(`)

// rewriteAPIs replaces the Pierrot APIs in page code with the runtime
// functions that implement them: get.Path, get.Param, get.Status,
// client.Redirect and time.Sleep become short local names ($gp, $gm, $gs,
// $cr, $ts), and used records which ones the page imports from the runtime.
// Calls with literal arguments are handled first: a safe literal
// client.Redirect becomes a plain location.assign (or window.open with
// .newTab()), and time.Sleep(n).unit() becomes a sleep in milliseconds. With
// i18n on, a redirect to a path of the site always goes through the runtime,
// which adds the language prefix.
func rewriteAPIs(code string, used map[string]bool, i18n bool) string {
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

var reAPIMember = regexp.MustCompile(`\b(get|client|time)\.(\w+)`)

var apiMembers = map[string]map[string]bool{
	"get":    {"Path": true, "Param": true, "Status": true, "Dotenv": true},
	"client": {"Redirect": true},
	"time":   {"Sleep": true},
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
	return rewriteSleeps(rewriteRedirects(code, i18n), used)
}

func rewriteRedirects(code string, i18n bool) string {
	mask := jsMask(code)
	var out strings.Builder
	last := 0
	for _, m := range reRedirectLit.FindAllStringSubmatchIndex(code, -1) {
		lit := code[m[2]:m[3]]
		if !callStart(code, mask, m[0]) || !literalRedirect(lit, i18n) {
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
	return out.String()
}

func literalRedirect(lit string, i18n bool) bool {
	val, good := strValue(lit)
	if !good || unsafeURL(val) {
		return false
	}
	return !i18n || !strings.HasPrefix(val, "/") || strings.HasPrefix(val, "//")
}

func rewriteSleeps(code string, used map[string]bool) string {
	mask := jsMask(code)
	var out strings.Builder
	last := 0
	for i := 0; ; {
		k := strings.Index(code[i:], sleepCall)
		if k < 0 {
			break
		}
		at := i + k
		i = at + len(sleepCall)
		if !callStart(code, mask, at) {
			continue
		}
		closeAt := matchParen(code, mask, i-1)
		if closeAt < 0 {
			break
		}
		end := closeAt + 1
		um := reSleepUnit.FindStringSubmatch(code[end:])
		if um == nil {
			continue
		}
		out.WriteString(code[last:at])
		out.WriteString("$sl(" + sleepArg(code[i:end-1], sleepMS[um[1]]) + ")")
		used["sleep as $sl"] = true
		last = end + len(um[0])
		i = last
	}
	out.WriteString(code[last:])
	return out.String()
}

func sleepArg(args string, factor float64) string {
	if t := strings.TrimSpace(args); reNumberLit.MatchString(t) {
		f, _ := strconv.ParseFloat(t, 64)
		return strconv.FormatFloat(f*factor, 'f', -1, 64)
	}
	return "(" + args + ")*" + strconv.FormatFloat(factor, 'f', -1, 64)
}

var reReturnsValue = regexp.MustCompile(`\breturn\s*[^;\s}]`)

// handlerMayReturnPromise reports whether an event handler may return a
// promise, in which case the generated listener updates the page again when it
// settles, so changes made after an await reach the screen. A name or a call
// is looked up in the page code: a function declaration counts when it is
// async or returns a value, an arrow function stored in a variable when it is
// async, has an expression body or returns a value. An inline arrow counts as
// returning, and so does anything the code cannot settle, because an extra
// update is cheap and a missing one is a bug.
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
	if returns, found := funcDeclMayReturn(code, mask, q); found {
		return returns
	}
	return arrowDeclMayReturn(code, mask, q)
}

func funcDeclMayReturn(code string, mask []bool, q string) (returns, found bool) {
	m := regexp.MustCompile(`(async\s+)?function\s*\*?\s+` + q + `\s*\(`).FindStringSubmatchIndex(code)
	if m == nil || mask[m[0]] {
		return false, false
	}
	if m[2] >= 0 {
		return true, true
	}
	if brace := findBodyBrace(code, mask, m[1]-1); brace >= 0 {
		if end := matchPair(code, mask, brace, '{', '}'); end > brace {
			return reReturnsValue.MatchString(code[brace:end]), true
		}
	}
	return true, true
}

func arrowDeclMayReturn(code string, mask []bool, q string) bool {
	m := regexp.MustCompile(`(?:const|let|var)\s+` + q + `\s*(?::[^=]*)?=\s*(async\s+)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*(?::[^=>]*)?=>\s*(\{)?`).FindStringSubmatchIndex(code)
	if m == nil || mask[m[0]] || m[2] >= 0 || m[4] < 0 {
		return true
	}
	if end := matchPair(code, mask, m[4], '{', '}'); end > m[4] {
		return reReturnsValue.MatchString(code[m[4]:end])
	}
	return true
}

func matchPair(s string, mask []bool, open int, opening, closing byte) int {
	depth := 0
	for j := open; j < len(s); j++ {
		if mask[j] {
			continue
		}
		switch s[j] {
		case opening:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

var (
	reAsyncFuncDecl  = regexp.MustCompile(`\basync\s+function\s*\*?\s+([A-Za-z_$][\w$]*)\s*\(`)
	reAsyncConstDecl = regexp.MustCompile(`(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=]*)?=\s*async\b`)
)

// wrapTopLevelAsync wraps each top-level call of one of the page's own async
// functions, written as a statement on its own, in $aw(...). The runtime's
// after() updates the bindings when that promise settles, so a page that runs
// `load()` at the top and fills its variables after a fetch shows the data
// with no extra code. Calls inside expressions or functions are left alone.
// The bool reports whether anything was wrapped; the builder only takes this
// path when the page has reactive bindings and really does asynchronous work.
func wrapTopLevelAsync(code string) (string, bool) {
	mask := jsMask(code)
	depthAt := depthMap(code, mask)
	names := topLevelAsyncNames(code, mask, depthAt)
	if len(names) == 0 {
		return code, false
	}

	var out strings.Builder
	last := 0
	wrapped := false
	for i := 0; i < len(code); i++ {
		if depthAt[i] != 0 || !isIdentStart(code[i]) || !callStart(code, mask, i) {
			continue
		}
		j := identEnd(code, i)
		if !names[code[i:j]] || !statementCall(code, i, j) {
			i = j - 1
			continue
		}
		end := statementEnd(code, mask, depthAt, j)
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

func depthMap(code string, mask []bool) []int {
	depthAt := make([]int, len(code)+1)
	d := 0
	for i := 0; i < len(code); i++ {
		depthAt[i] = d
		if !mask[i] {
			d += bracketDelta(code[i])
		}
	}
	return depthAt
}

func topLevelAsyncNames(code string, mask []bool, depthAt []int) map[string]bool {
	names := map[string]bool{}
	for _, re := range []*regexp.Regexp{reAsyncFuncDecl, reAsyncConstDecl} {
		for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
			if !mask[m[0]] && depthAt[m[0]] == 0 {
				names[code[m[2]:m[3]]] = true
			}
		}
	}
	return names
}

func statementCall(code string, i, j int) bool {
	if j >= len(code) || code[j] != '(' {
		return false
	}
	k := skipBack(code, i-1, " \t")
	return k < 0 || code[k] == '\n' || code[k] == ';' || code[k] == '}'
}

func statementEnd(code string, mask []bool, depthAt []int, j int) int {
	for e := j; e < len(code); e++ {
		if !mask[e] && depthAt[e] == 0 && (code[e] == ';' || code[e] == '\n') {
			return e
		}
	}
	return len(code)
}
