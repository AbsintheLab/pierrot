package services

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	api "github.com/evanw/esbuild/pkg/api"
)

// Um `<nome>_test.pierrot` é um arquivo de teste: um <script> TypeScript que
// testa o arquivo `<nome>.pierrot` (ou .html, .css...) ao lado dele. Esta etapa:
//   - troca get.Env("X") pelo valor da variável de ambiente;
//   - troca `var x:regex = "padrão"` por uma chamada do runtime de teste (que dá
//     a x os métodos Gen e Validate);
//   - descobre as funções de topo (cada uma é um teste) e quais recebem o target;
//   - empacota tudo (com os imports) num módulo ES.
//
// As trocas mantêm o número de linhas, então os erros apontam a linha certa.

const TestFileSuffix = "_test.pierrot"

// IsEmptyTestFile diz se o arquivo de teste não tem nada (só espaços, linhas em
// branco ou BOM). É um arquivo reservado para testes futuros, não um erro: o
// `pierrot test` o ignora com um aviso em vez de falhar os outros arquivos.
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

func tdiag(file string, line int, msg string) entities.Diag {
	if line < 1 {
		line = 1
	}
	return entities.Diag{Pos: entities.Pos{File: file, Line: line, Col: 1}, Msg: msg}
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
		return "script"
	}
	return "file"
}

var targetExts = []string{".pierrot", ".html", ".htm", ".css", ".ts", ".tsx", ".js", ".mjs", ".jsx", ".svg"}

// TestTargetOf acha o arquivo que `x_test.pierrot` testa: o `x.*` ao lado dele
// (primeiro `x.pierrot`, depois `x.html`, `x.css`...).
func TestTargetOf(file string) (*entities.TestTarget, error) {
	base := filepath.Base(file)
	stem, ok := strings.CutSuffix(base, TestFileSuffix)
	if !ok || stem == "" {
		return nil, fmt.Errorf("%s não termina em %s", base, TestFileSuffix)
	}
	dir := filepath.Dir(file)
	for _, ext := range targetExts {
		p := filepath.Join(dir, stem+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return &entities.TestTarget{Path: p, Kind: targetKind(p)}, nil
		}
	}
	return nil, fmt.Errorf("não achei %s.pierrot (nem %s.html, %s.css...) ao lado de %s", stem, stem, stem, base)
}

// CompileTestFile compila um arquivo `_test.pierrot`. settings pode ser nil
// (sem projeto Pierrot); com ele, libs do npm instaladas podem ser importadas.
func CompileTestFile(root string, settings *entities.Settings, file string, env TestEnv) (*entities.TestSuite, []entities.Diag) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, []entities.Diag{tdiag(file, 1, "não consegui ler o arquivo: "+err.Error())}
	}
	dir := filepath.Dir(file)
	suite := &entities.TestSuite{File: file}
	var diags []entities.Diag

	script, template, scriptLine, d := SplitScript(file, string(raw))
	diags = append(diags, d...)
	switch {
	case !strings.Contains(string(raw), "<script>"):
		diags = append(diags, tdiag(file, 1, "o arquivo de teste precisa de um bloco <script> com os testes"))
	case strings.TrimSpace(template) != "":
		diags = append(diags, tdiag(file, 1, "fora do <script> não pode haver nada: o arquivo de teste não tem template"))
	}
	if len(diags) > 0 {
		return nil, diags
	}
	// as linhas do script ficam nas mesmas linhas do arquivo
	src := strings.Repeat("\n", scriptLine-1) + script

	src, origins, d := testEnv(file, src, env)
	diags = append(diags, d...)
	suite.Origins = origins

	mask := jsMask(src)
	for _, m := range reGetOther.FindAllStringSubmatchIndex(src, -1) {
		if mask[m[0]] || src[m[2]:m[3]] == "Env" || (m[0] > 0 && (src[m[0]-1] == '.' || isIdentChar(src[m[0]-1]))) {
			continue
		}
		diags = append(diags, tdiag(file, lineAt(src, m[0]), "get."+src[m[2]:m[3]]+" não existe em arquivos de teste (só get.Env)"))
	}
	for _, m := range reSleepCall.FindAllStringIndex(src, -1) {
		if mask[m[0]] || (m[0] > 0 && (src[m[0]-1] == '.' || isIdentChar(src[m[0]-1]))) {
			continue
		}
		end := matchParen(src, mask, m[1]-1)
		if end < 0 || !reSleepUnit.MatchString(src[end+1:]) {
			diags = append(diags, tdiag(file, lineAt(src, m[0]), "time.Sleep precisa de uma unidade: time.Sleep(1).sec() (msec, sec, min, hr, day, week, month, year)"))
		}
	}

	src, d = testDecls(file, src, mask)
	diags = append(diags, d...)

	mask = jsMask(src)
	needsTarget := false
	for _, fn := range testFuncs(src, mask) {
		if strings.HasPrefix(fn.name, "_") {
			continue
		}
		t := entities.TestCase{Name: fn.name, Line: lineAt(src, fn.at), WithTarget: len(fn.params) > 0}
		if len(fn.params) > 1 {
			diags = append(diags, tdiag(file, t.Line, fn.name+" tem mais de um parâmetro; o único que existe é o target"))
		}
		needsTarget = needsTarget || t.WithTarget
		suite.Tests = append(suite.Tests, t)
	}
	if len(suite.Tests) == 0 && len(diags) == 0 {
		diags = append(diags, tdiag(file, 1, "nenhuma função de teste (cada função de topo é um teste; comece o nome com _ para ser só um auxiliar)"))
	}
	if needsTarget {
		suite.Target, err = TestTargetOf(file)
		if err != nil {
			diags = append(diags, tdiag(file, 1, "há testes que recebem o target, mas "+err.Error()))
		}
	}
	if len(diags) > 0 {
		return nil, diags
	}

	var entry strings.Builder
	entry.WriteString(src)
	entry.WriteString("\nexport const __tests = {")
	for i, t := range suite.Tests {
		if i > 0 {
			entry.WriteString(", ")
		}
		fmt.Fprintf(&entry, "%s: %s", jsString(t.Name), t.Name)
	}
	entry.WriteString("};\n")

	opts := api.BuildOptions{
		Stdin: &api.StdinOptions{
			Contents:   entry.String(),
			ResolveDir: dir,
			Sourcefile: filepath.Base(file) + ".ts",
			Loader:     api.LoaderTS,
		},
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
		opts.Plugins = []api.Plugin{libPlugin(loadLibs(root, settings))}
	}
	res := api.Build(opts)
	for _, m := range res.Errors {
		pos := entities.Pos{File: file, Line: 1, Col: 1}
		if m.Location != nil {
			pos.Line, pos.Col = m.Location.Line, m.Location.Column+1
			if m.Location.File != "" && m.Location.File != filepath.Base(file)+".ts" {
				pos.File = m.Location.File
			}
		}
		text := m.Text
		if q := reUnresolved.FindStringSubmatch(text); q != nil {
			text += fmt.Sprintf(` (se %q é um arquivo seu, escreva "./%s": sem o "./" ele é tratado como pacote do npm)`, q[1], q[1])
		}
		diags = append(diags, entities.Diag{Pos: pos, Msg: "JS: " + text})
	}
	if len(diags) > 0 {
		return nil, diags
	}
	for _, f := range res.OutputFiles {
		if filepath.Ext(f.Path) == ".js" {
			suite.Bundle = f.Contents
		}
	}
	return suite, nil
}

// testEnv troca cada get.Env("NOME") pelo valor (como string JS). Chamadas
// em comentários são ignoradas. Valores que são URLs viram origens que o
// runtime redireciona para o servidor de teste.
func testEnv(file, src string, env TestEnv) (string, []string, []entities.Diag) {
	var diags []entities.Diag
	var origins []string
	seen := map[string]bool{}
	comments := commentMask(src)
	any := 0
	for _, loc := range reEnvAny.FindAllStringIndex(src, -1) {
		if !comments[loc[0]] {
			any++
		}
	}
	if any == 0 {
		return src, nil, nil
	}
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
			diags = append(diags, tdiag(file, lineAt(src, loc[0]), fmt.Sprintf("get.Env(%q): a variável não está definida (nem no ambiente, nem no arquivo dev.dotenv)", name)))
		}
		if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			if o := u.Scheme + "://" + u.Host; !seen[o] {
				seen[o] = true
				origins = append(origins, o)
			}
		}
		out.WriteString(src[last:loc[0]])
		out.WriteString(jsString(v))
		last = loc[1]
	}
	if strict != any {
		diags = append(diags, tdiag(file, 1, `get.Env só aceita uma string literal entre aspas duplas: get.Env("NOME")`))
	}
	out.WriteString(src[last:])
	return out.String(), origins, diags
}

// testDecls reescreve as declarações `var x:regex = "..."`.
func testDecls(file, src string, mask []bool) (string, []entities.Diag) {
	var diags []entities.Diag
	var out strings.Builder
	last := 0
	seen := map[string]bool{}
	for _, m := range reTypedDecl.FindAllStringSubmatchIndex(src, -1) {
		if mask[m[0]] || last > m[0] {
			continue
		}
		kw, name, typ := src[m[2]:m[3]], src[m[4]:m[5]], src[m[6]:m[7]]
		line := lineAt(src, m[0])
		if typ == "index" {
			diags = append(diags, tdiag(file, line, "o tipo index não existe: o alvo do teste é o arquivo de mesmo nome ao lado deste (sem _test), e a função de teste o recebe como parâmetro"))
			continue
		}
		at := m[1]
		if at >= len(src) || (src[at] != '"' && src[at] != '\'' && src[at] != '`') {
			diags = append(diags, tdiag(file, line, fmt.Sprintf("%s:regex só aceita uma string literal entre aspas: %s %s:regex = \"...\"", name, kw, name)))
			continue
		}
		end := skipJSString(src, at)
		if end < 0 || (src[at] == '`' && strings.Contains(src[at:end], "${")) {
			diags = append(diags, tdiag(file, line, name+":regex só aceita uma string literal, sem ${}"))
			continue
		}
		if seen[name] {
			diags = append(diags, tdiag(file, line, name+" já foi declarado como :regex"))
			continue
		}
		seen[name] = true
		// o texto entre as aspas, sem processar escapes: "\d+" é o regex \d+
		lit := src[at+1 : end]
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

type testFn struct {
	name   string
	params []string
	at     int
}

// testFuncs lista as funções declaradas no topo do arquivo, com os nomes
// dos parâmetros.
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
		if depth != 0 || !strings.HasPrefix(src[i:], "function") || (i > 0 && (isIdentChar(src[i-1]) || src[i-1] == '.')) {
			continue
		}
		j := i + len("function")
		if j < len(src) && isIdentChar(src[j]) {
			continue
		}
		for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '*') {
			j++
		}
		k := j
		for k < len(src) && isIdentChar(src[k]) {
			k++
		}
		name := src[j:k]
		if !isIdent(name) {
			continue
		}
		if prev := prevSignificant(src, comments, i); prev != 0 && strings.IndexByte("=(,:?&|+-*/%<>![~", prev) >= 0 {
			continue
		}
		for k < len(src) && (src[k] == ' ' || src[k] == '\t') {
			k++
		}
		if k >= len(src) || src[k] != '(' {
			continue
		}
		end := matchParen(src, mask, k)
		if end < 0 {
			continue
		}
		fns = append(fns, testFn{name: name, params: paramNames(src[k+1 : end]), at: i})
		i = end
	}
	return fns
}

// prevSignificant devolve o último caractere antes de i que não é espaço nem
// comentário, ignorando as palavras export, async e default.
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

// matchParen devolve a posição do ')' que fecha o '(' em open, ou -1.
func matchParen(s string, mask []bool, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		if mask[j] {
			continue
		}
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}
