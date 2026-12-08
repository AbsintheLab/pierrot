package compiler

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	api "github.com/evanw/esbuild/pkg/api"
)

const TestFileSuffix = "_test.pierrot"

func IsEmptyTestFile(src string) bool {
	return strings.TrimSpace(strings.TrimPrefix(src, "\ufeff")) == ""
}

var (
	reEnvAny    = regexp.MustCompile(`\bget\.Env\b`)
	reEnvStrict = regexp.MustCompile(`get\.Env\(\s*"([^"\\]*)"\s*\)`)
	reGetOther  = regexp.MustCompile(`\bget\.([A-Za-z_$][\w$]*)`)
	reTypedDecl = regexp.MustCompile(`\b(var|let|const)\s+([A-Za-z_$][\w$]*)\s*:\s*(index|regex)\b\s*=\s*`)
	reSleepCall = regexp.MustCompile(`\btime\.Sleep\(`)
)

type TestEnv func(name string) (string, bool)

func tdiag(file string, line int, err error) entities.Diag {
	if line < 1 {
		line = 1
	}
	return diagAt(entities.Pos{File: file, Line: line, Col: 1}, err)
}

func targetKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pierrot":
		return "pierrot"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	case ".js", ".mjs", ".ts", ".tsx", ".jsx":
		return tagScript
	}
	return "file"
}

var targetExts = []string{".pierrot", ".html", ".htm", ".css", ".ts", ".tsx", ".js", ".mjs", ".jsx", ".svg"}

func TestTargetOf(file string) (*entities.TestTarget, error) {
	base := filepath.Base(file)
	stem, ok := strings.CutSuffix(base, TestFileSuffix)
	if !ok || stem == "" {
		return nil, errors.NotTestFile(base, TestFileSuffix)
	}
	dir := filepath.Dir(file)
	for _, ext := range targetExts {
		p := filepath.Join(dir, stem+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return &entities.TestTarget{Path: p, Kind: targetKind(p)}, nil
		}
	}
	return nil, errors.TestTargetMissing(stem, base)
}

// CompileTestFile compiles a <name>_test.pierrot file for `pierrot test`. The
// file is only a <script>, and every top-level function in it is a test unless
// its name starts with _. Before bundling, get.Env("NAME") calls are replaced
// by their value, `var x:regex = "pattern"` declarations become calls to the
// test runtime, which gives x the Gen and Validate methods, and APIs that do
// not exist in tests are reported. Every rewrite keeps the number of lines, so
// errors point at the right line. The result is an ES module with the tests
// and everything they import. settings may be nil when the file is not part of
// a Pierrot project; with it, the project's npm libraries can be imported.
func CompileTestFile(root string, settings *entities.Settings, file string, env TestEnv) (*entities.TestSuite, []entities.Diag) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, []entities.Diag{tdiag(file, 1, errors.Unreadable(err))}
	}
	src, diags := testScript(file, string(raw))
	if len(diags) > 0 {
		return nil, diags
	}
	suite := &entities.TestSuite{File: file}

	src, origins, d := testEnv(file, src, env)
	diags = append(diags, d...)
	suite.Origins = origins

	mask := jsMask(src)
	diags = append(diags, testAPIProblems(file, src, mask)...)
	src, d = testDecls(file, src, mask)
	diags = append(diags, d...)
	diags = append(diags, collectTests(suite, file, src, len(diags) > 0)...)
	if len(diags) > 0 {
		return nil, diags
	}

	bundle, diags := bundleTests(root, settings, file, testEntry(src, suite.Tests))
	if len(diags) > 0 {
		return nil, diags
	}
	suite.Bundle = bundle
	return suite, nil
}

func testScript(file, raw string) (string, []entities.Diag) {
	script, template, scriptLine, diags := SplitScript(file, raw)
	switch {
	case !strings.Contains(raw, "<script>"):
		diags = append(diags, tdiag(file, 1, errors.TestFileNoScript()))
	case strings.TrimSpace(template) != "":
		diags = append(diags, tdiag(file, 1, errors.TestFileTemplate()))
	}
	if len(diags) > 0 {
		return "", diags
	}
	return strings.Repeat("\n", scriptLine-1) + script, nil
}

func testAPIProblems(file, src string, mask []bool) []entities.Diag {
	var diags []entities.Diag
	for _, m := range reGetOther.FindAllStringSubmatchIndex(src, -1) {
		if src[m[2]:m[3]] == "Env" || !callStart(src, mask, m[0]) {
			continue
		}
		diags = append(diags, tdiag(file, lineAt(src, m[0]), errors.TestGetUnknown(src[m[2]:m[3]])))
	}
	for _, m := range reSleepCall.FindAllStringIndex(src, -1) {
		if !callStart(src, mask, m[0]) {
			continue
		}
		end := matchParen(src, mask, m[1]-1)
		if end < 0 || !reSleepUnit.MatchString(src[end+1:]) {
			diags = append(diags, tdiag(file, lineAt(src, m[0]), errors.SleepNeedsUnit()))
		}
	}
	return diags
}

func collectTests(suite *entities.TestSuite, file, src string, hadDiags bool) []entities.Diag {
	var diags []entities.Diag
	needsTarget := false
	for _, fn := range testFuncs(src, jsMask(src)) {
		if strings.HasPrefix(fn.name, "_") {
			continue
		}
		t := entities.TestCase{Name: fn.name, Line: lineAt(src, fn.at), WithTarget: len(fn.params) > 0}
		if len(fn.params) > 1 {
			diags = append(diags, tdiag(file, t.Line, errors.TestTooManyParams(fn.name)))
		}
		needsTarget = needsTarget || t.WithTarget
		suite.Tests = append(suite.Tests, t)
	}
	if len(suite.Tests) == 0 && !hadDiags {
		diags = append(diags, tdiag(file, 1, errors.NoTestFunctions()))
	}
	if needsTarget {
		var err error
		suite.Target, err = TestTargetOf(file)
		if err != nil {
			diags = append(diags, tdiag(file, 1, errors.TestTargetUnavailable(err)))
		}
	}
	return diags
}

func testEntry(src string, tests []entities.TestCase) string {
	var entry strings.Builder
	entry.WriteString(src)
	entry.WriteString("\nexport const __tests = {")
	for i, t := range tests {
		if i > 0 {
			entry.WriteString(", ")
		}
		fmt.Fprintf(&entry, "%s: %s", jsString(t.Name), t.Name)
	}
	entry.WriteString("};\n")
	return entry.String()
}

func bundleTests(root string, settings *entities.Settings, file, entry string) ([]byte, []entities.Diag) {
	opts := api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   entry,
			ResolveDir: filepath.Dir(file),
			Sourcefile: filepath.Base(file) + ".ts",
			Loader:     api.LoaderTS,
		},
		AbsWorkingDir: esbuildWorkDir(root),
		Bundle:        true,
		Write:         false,
		Outdir:        "out",
		Format:        api.FormatESModule,
		Platform:      api.PlatformBrowser,
		Target:        api.ES2022,
		Charset:       api.CharsetUTF8,
		LegalComments: api.LegalCommentsNone,
		LogLevel:      api.LogLevelSilent,
	}
	if settings != nil {
		opts.Plugins = []api.Plugin{libPlugin(loadLibs(settings))}
	}
	res := api.Build(opts)
	if diags := testBuildErrors(file, res.Errors); len(diags) > 0 {
		return nil, diags
	}
	var bundle []byte
	for _, f := range res.OutputFiles {
		if filepath.Ext(f.Path) == ".js" {
			bundle = f.Contents
		}
	}
	return bundle, nil
}

func testBuildErrors(file string, msgs []api.Message) []entities.Diag {
	var diags []entities.Diag
	for _, m := range msgs {
		pos := entities.Pos{File: file, Line: 1, Col: 1}
		if m.Location != nil {
			pos.Line, pos.Col = m.Location.Line, m.Location.Column+1
			if m.Location.File != "" && m.Location.File != filepath.Base(file)+".ts" {
				pos.File = m.Location.File
			}
		}
		err := errors.JS(m.Text)
		if q := reUnresolved.FindStringSubmatch(m.Text); q != nil {
			err = errors.JSUnresolved(m.Text, q[1])
		}
		diags = append(diags, diagAt(pos, err))
	}
	return diags
}

// testEnv replaces each get.Env("NAME") with its value, written as a JS string
// literal. Calls inside comments are ignored, and a call whose argument is not
// a plain double-quoted literal is reported, because the name has to be known
// at compile time. Values that are http(s) URLs also give back their origin:
// the test runtime sends requests for those origins to the local test server,
// so a test of a page that calls an API keeps working while it runs.
func testEnv(file, src string, env TestEnv) (string, []string, []entities.Diag) {
	comments := commentMask(src)
	total := 0
	for _, loc := range reEnvAny.FindAllStringIndex(src, -1) {
		if !comments[loc[0]] {
			total++
		}
	}
	if total == 0 {
		return src, nil, nil
	}
	var diags []entities.Diag
	var origins []string
	seen := map[string]bool{}
	var out strings.Builder
	last, strict := 0, 0
	for _, loc := range reEnvStrict.FindAllStringSubmatchIndex(src, -1) {
		if comments[loc[0]] {
			continue
		}
		strict++
		name := src[loc[2]:loc[3]]
		v, ok := env(name)
		if !ok {
			diags = append(diags, tdiag(file, lineAt(src, loc[0]), errors.EnvUndefined(name)))
		}
		if o := urlOrigin(v); o != "" && !seen[o] {
			seen[o] = true
			origins = append(origins, o)
		}
		out.WriteString(src[last:loc[0]])
		out.WriteString(jsString(v))
		last = loc[1]
	}
	if strict != total {
		diags = append(diags, tdiag(file, 1, errors.EnvNotLiteral()))
	}
	out.WriteString(src[last:])
	return out.String(), origins, diags
}

func urlOrigin(v string) string {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != schemeHTTPS) || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// testDecls rewrites `var x:regex = "pattern"` (or let, const) into
// `var x = __test.regex("pattern", ast, reason)`. The pattern may be written as
// "/abc/i", and its text is taken exactly as written, without processing
// escapes, so "\d+" is the regex \d+. regexAST prepares the pattern for Gen;
// when it uses something Gen cannot produce, reason says why and only
// Validate works. Declaring the same name twice, or using a template literal
// with ${}, is an error, and so is the old :index type, with a hint about how
// targets work now.
func testDecls(file, src string, mask []bool) (string, []entities.Diag) {
	var diags []entities.Diag
	var out strings.Builder
	last := 0
	seen := map[string]bool{}
	for _, m := range reTypedDecl.FindAllStringSubmatchIndex(src, -1) {
		if mask[m[0]] || last > m[0] {
			continue
		}
		end, err := regexLiteralEnd(src, m, seen)
		if err != nil {
			diags = append(diags, tdiag(file, lineAt(src, m[0]), err))
			continue
		}
		kw, name := src[m[2]:m[3]], src[m[4]:m[5]]
		seen[name] = true

		lit := src[m[1]+1 : end]
		ast, reason := regexAST(lit)
		astArg, reasonArg := "null", jsString(reason)
		if ast != "" {
			astArg, reasonArg = ast, `""`
		}
		out.WriteString(src[last:m[0]])
		out.WriteString(fmt.Sprintf("%s %s = __test.regex(%s, %s, %s)", kw, name, jsString(lit), astArg, reasonArg))
		last = end + 1
	}
	out.WriteString(src[last:])
	return out.String(), diags
}

func regexLiteralEnd(src string, m []int, seen map[string]bool) (end int, err error) {
	kw, name, typ := src[m[2]:m[3]], src[m[4]:m[5]], src[m[6]:m[7]]
	if typ == "index" {
		return 0, errors.IndexType()
	}
	at := m[1]
	if at >= len(src) || !isQuote(src[at]) {
		return 0, errors.RegexNeedsLiteral(name, kw)
	}
	end = skipJSString(src, at)
	if end < 0 || (src[at] == '`' && strings.Contains(src[at:end], "${")) {
		return 0, errors.RegexInterp(name)
	}
	if seen[name] {
		return 0, errors.RegexRedeclared(name)
	}
	return end, nil
}

type testFn struct {
	name   string
	params []string
	at     int
}

func testFuncs(src string, mask []bool) []testFn {
	var fns []testFn
	comments := commentMask(src)
	depth := 0
	for i := 0; i < len(src); i++ {
		if mask[i] {
			continue
		}
		switch src[i] {
		case '{':
			depth++
			continue
		case '}':
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		if fn, end, ok := topFuncAt(src, mask, comments, i); ok {
			fns = append(fns, fn)
			i = end
		}
	}
	return fns
}

func topFuncAt(src string, mask, comments []bool, i int) (fn testFn, end int, ok bool) {
	if !strings.HasPrefix(src[i:], "function") || (i > 0 && (isIdentChar(src[i-1]) || src[i-1] == '.')) {
		return testFn{}, 0, false
	}
	j := i + len("function")
	if j < len(src) && isIdentChar(src[j]) {
		return testFn{}, 0, false
	}
	j = skipFwd(src, j, " \t*")
	k := identEnd(src, j)
	name := src[j:k]
	if !isIdent(name) {
		return testFn{}, 0, false
	}
	if prev := prevSignificant(src, comments, i); prev != 0 && strings.IndexByte("=(,:?&|+-*/%<>![~", prev) >= 0 {
		return testFn{}, 0, false
	}
	k = skipFwd(src, k, " \t")
	if k >= len(src) || src[k] != '(' {
		return testFn{}, 0, false
	}
	end = matchParen(src, mask, k)
	if end < 0 {
		return testFn{}, 0, false
	}
	return testFn{name: name, params: paramNames(src[k+1 : end]), at: i}, end, true
}

func prevSignificant(src string, comments []bool, i int) byte {
	for {
		j := i - 1
		for j >= 0 && (comments[j] || src[j] == ' ' || src[j] == '\t' || src[j] == '\n' || src[j] == '\r') {
			j--
		}
		if j < 0 {
			return 0
		}
		w := j
		for w >= 0 && isIdentChar(src[w]) {
			w--
		}
		switch word := src[w+1 : j+1]; word {
		case "export", "async", "default":
			i = w + 1
			continue
		}
		return src[j]
	}
}

func paramNames(list string) []string {
	var names []string
	depth, start := 0, 0
	flush := func(end int) {
		p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(list[start:end]), "..."))
		if p == "" {
			return
		}
		n := 0
		for n < len(p) && isIdentChar(p[n]) {
			n++
		}
		names = append(names, p[:n])
	}
	for i := 0; i < len(list); i++ {
		switch list[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			depth--
		case ',':
			if depth == 0 {
				flush(i)
				start = i + 1
			}
		}
	}
	flush(len(list))
	return names
}

func matchParen(s string, mask []bool, open int) int {
	return matchPair(s, mask, open, '(', ')')
}
