package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func testFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func noEnv(string) (string, bool) { return "", false }

// compileTest compila a_test.pierrot do diretório de fixture.
func compileTest(t *testing.T, files map[string]string, env TestEnv) (*entities.TestSuite, []entities.Diag) {
	t.Helper()
	dir := testFixture(t, files)
	if env == nil {
		env = noEnv
	}
	return CompileTestFile(dir, nil, filepath.Join(dir, "a_test.pierrot"), env)
}

func script(body string) string { return "<script>\n" + body + "\n</script>\n" }

func TestFindsTestsAndTargets(t *testing.T) {
	su, diags := compileTest(t, map[string]string{
		"a.html": "<h1>oi</h1>",
		"a_test.pierrot": script(`import { x } from "./util.ts";
let email:regex = "/^[a-z]{5,8}@murkio\.com$/";
// function Comentada(target) {}
const texto = "function Falsa(target) {}";

function PaginaA(pagina) {
    function interna(target) {}
    click().OnId("a");
}
async function Soma() { expect(x(1)).toBe(2); }
export function Exportada(t: any) {}
function _auxiliar() {}
const arrow = function Expressao() {};`),
		"util.ts": "export const x = (n: number) => n + 1;",
	}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var got []string
	for _, tc := range su.Tests {
		got = append(got, tc.Name+":"+map[bool]string{true: "alvo", false: "-"}[tc.WithTarget])
	}
	if want := "PaginaA:alvo Soma:- Exportada:alvo"; strings.Join(got, " ") != want {
		t.Errorf("testes = %q, queria %q", strings.Join(got, " "), want)
	}
	if su.Target == nil || su.Target.Kind != "html" || filepath.Base(su.Target.Path) != "a.html" {
		t.Errorf("target = %+v", su.Target)
	}
	js := string(su.Bundle)
	for _, s := range []string{`__test.regex(`, `murkio\\.com`, "__tests"} {
		if !strings.Contains(js, s) {
			t.Errorf("bundle sem %q", s)
		}
	}
	if strings.Contains(js, ":regex") {
		t.Error("a anotação de tipo regex ficou no bundle")
	}
}

func TestTargetIsOnlyRequiredByTestsThatReceiveIt(t *testing.T) {
	su, diags := compileTest(t, map[string]string{"a_test.pierrot": script("function Soma() {}")}, nil)
	if len(diags) > 0 || su.Target != nil {
		t.Fatalf("teste de funções não precisa de alvo: %v %+v", diags, su)
	}
	_, diags = compileTest(t, map[string]string{"a_test.pierrot": script("function Pagina(p) {}")}, nil)
	if !hasDiag(diags, "não achei a.pierrot") {
		t.Fatalf("faltou o erro do alvo: %v", diags)
	}
}

func TestTargetOfPrefersPierrotThenHTML(t *testing.T) {
	dir := testFixture(t, map[string]string{"x_test.pierrot": "", "x.css": "", "x.html": "", "y_test.pierrot": "", "y.css": ""})
	for file, want := range map[string]string{"x_test.pierrot": "x.html", "y_test.pierrot": "y.css"} {
		tg, err := TestTargetOf(filepath.Join(dir, file))
		if err != nil || filepath.Base(tg.Path) != want {
			t.Errorf("%s → %+v %v; queria %s", file, tg, err, want)
		}
	}
	os.WriteFile(filepath.Join(dir, "x.pierrot"), nil, 0o644)
	if tg, _ := TestTargetOf(filepath.Join(dir, "x_test.pierrot")); filepath.Base(tg.Path) != "x.pierrot" || tg.Kind != "pierrot" {
		t.Errorf("x.pierrot devia ganhar de x.html: %+v", tg)
	}
	if _, err := TestTargetOf(filepath.Join(dir, "x.pierrot")); err == nil {
		t.Error("arquivo sem _test no nome devia dar erro")
	}
}

func TestKeepsLineNumbers(t *testing.T) {
	_, diags := compileTest(t, map[string]string{
		"a_test.pierrot": "\n<script>\nvar e:regex = \"[a-z]\"\n\nfunction T() {\n  let a = ;\n}\n</script>\n",
	}, nil)
	if len(diags) != 1 || diags[0].Pos.Line != 6 {
		t.Fatalf("esperava 1 erro na linha 6, veio %v", diags)
	}
}

func TestFileShape(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"sem script":   {"<h1>oi</h1>", "precisa de um bloco <script>"},
		"com template": {"<script>function T() {}</script><h1>oi</h1>", "não tem template"},
		"dois scripts": {"<script>function T() {}</script><script>function U() {}</script>", "só pode haver um bloco"},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := compileTest(t, map[string]string{"a_test.pierrot": tc.src}, nil)
			if !hasDiag(diags, tc.want) {
				t.Fatalf("queria %q, veio %v", tc.want, diags)
			}
		})
	}
}

func TestDiagnostics(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"tipo index", "var a:index = \"./a.html\"\nfunction T() {}", "o tipo index não existe"},
		{"regex não literal", "var a:regex = foo + 'x'\nfunction T() {}", "string literal"},
		{"dois parâmetros", "function T(a, b) {}", "mais de um parâmetro"},
		{"declaração repetida", "var a:regex = \"x\"\nvar a:regex = \"y\"\nfunction T() {}", "já foi declarado"},
		{"sem testes", "const a = 1", "nenhuma função de teste"},
		{"get.Env sem literal", "const a = get.Env(nome)\nfunction T() {}", "string literal"},
		{"get.Env sem variável", "const a = get.Env(\"NAO_EXISTE\")\nfunction T() {}", "não está definida"},
		{"get desconhecido", "const a = get.Path(1)\nfunction T() {}", "get.Path não existe"},
		{"sleep sem unidade", "function T() { time.Sleep(1) }", "precisa de uma unidade"},
		{"erro de sintaxe", "function T() { let = ; }", "JS:"},
		{"import inexistente", "import x from \"./nada.ts\"\nfunction T() { x }", "nada.ts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, diags := compileTest(t, map[string]string{"a.html": "x", "a_test.pierrot": script(tc.src)}, nil)
			if !hasDiag(diags, tc.want) {
				t.Fatalf("queria um erro com %q, veio %v", tc.want, diags)
			}
		})
	}
}

func TestIgnoresDeclarationsInCommentsAndStrings(t *testing.T) {
	su, diags := compileTest(t, map[string]string{
		"a_test.pierrot": script("// var a:index = \"./nao-existe\"\nconst s = 'var b:regex = x';\n/* get.Env(\"NAO_EXISTE\") time.Sleep(1) */\nfunction T() {}"),
	}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if su.Target != nil {
		t.Errorf("target = %+v", su.Target)
	}
}

func TestEnvCalls(t *testing.T) {
	env := func(name string) (string, bool) {
		return map[string]string{"ENDPOINT": "http://localhost:3000/app", "NOME": "valor\"com aspas"}[name], name == "ENDPOINT" || name == "NOME"
	}
	su, diags := compileTest(t, map[string]string{
		"a_test.pierrot": script("const e = get.Env(\"ENDPOINT\"); const n = get.Env( \"NOME\" );\nfunction T() { expect(e).toBe(n) }"),
	}, env)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if len(su.Origins) != 1 || su.Origins[0] != "http://localhost:3000" {
		t.Errorf("origens = %v", su.Origins)
	}
	js := string(su.Bundle)
	if !strings.Contains(js, `"http://localhost:3000/app"`) || !(strings.Contains(js, `"valor\"com aspas"`) || strings.Contains(js, `'valor"com aspas'`)) {
		t.Errorf("valores não entraram escapados no bundle:\n%s", js)
	}
}

func TestRegexRawString(t *testing.T) {
	// "\d" dentro da string do arquivo de teste é o regex \d, não o caractere "d"
	su, diags := compileTest(t, map[string]string{"a_test.pierrot": script("var r:regex = \"^\\d{3}$\"\nfunction T() {}")}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if !strings.Contains(string(su.Bundle), `"^\\d{3}$"`) {
		t.Errorf("o \\d virou outra coisa:\n%s", su.Bundle)
	}
}

func TestSplitRegexLiteral(t *testing.T) {
	for in, want := range map[string][2]string{
		"/^a$/":       {"^a$", ""},
		"/^a$/i":      {"^a$", "i"},
		"[a-z]":       {"[a-z]", ""},
		"a/b":         {"a/b", ""},
		"/a/b/":       {"a/b", ""},
		"/abc":        {"/abc", ""},
		"/x/notflags": {"/x/notflags", ""},
	} {
		p, f := splitRegexLiteral(in)
		if p != want[0] || f != want[1] {
			t.Errorf("splitRegexLiteral(%q) = %q, %q; queria %q, %q", in, p, f, want[0], want[1])
		}
	}
}

func TestRegexAST(t *testing.T) {
	for _, pat := range []string{`/^[a-z]{5,8}@murkio\.com$/`, `[a-z]`, `(\d{5})-(\d{3})|abc`, `/^hello$/i`, `a*b+c?`, `.`, `\w+\s\W`} {
		if ast, reason := regexAST(pat); ast == "" || reason != "" {
			t.Errorf("%s: ast=%q reason=%q", pat, ast, reason)
		}
	}
	for _, pat := range []string{`(?=a)b`, `(a)\1`, `[`} {
		if ast, reason := regexAST(pat); ast != "" || reason == "" {
			t.Errorf("%s devia ser rejeitado: ast=%q reason=%q", pat, ast, reason)
		}
	}
}

func TestCheckSourcePointsAtTheFileLine(t *testing.T) {
	src := "<h1>x</h1>\n<script>\n    let a = 1\n    let b = 2 let c = 3\n</script>\n"
	diags := CheckSource("/p/a.pierrot", src)
	if len(diags) != 1 {
		t.Fatalf("diags = %v", diags)
	}
	d := diags[0]
	if d.Pos.Line != 4 || d.Pos.Col != 15 || !strings.Contains(d.Msg, `Expected ";"`) {
		t.Errorf("pos = %v, msg = %q", d.Pos, d.Msg)
	}
	// o erro na mesma linha do <script>
	diags = CheckSource("/p/a.pierrot", "<script>let a = 1 let b = 2</script>")
	if len(diags) != 1 || diags[0].Pos.Line != 1 || diags[0].Pos.Col != 19 {
		t.Errorf("mesma linha: %v", diags)
	}
	// sem ponto e vírgula mas válido (ASI) não é erro
	if d := CheckSource("/p/a.pierrot", "<script>\nlet a = 1\nlet b = 2\n</script>\n<p>${a}</p>"); len(d) != 0 {
		t.Errorf("ASI: %v", d)
	}
}

func TestCheckSourceTestFiles(t *testing.T) {
	ok := "<script>\nvar e:regex = \"a\"\nfunction T(page) { click().OnId(\"x\") }\n</script>\n"
	if d := CheckSource("/p/a_test.pierrot", ok); len(d) != 0 {
		t.Errorf("arquivo de teste válido: %v", d)
	}
	if d := CheckSource("/p/a_test.pierrot", "<script>function T() {}</script><h1>x</h1>"); !hasDiag(d, "não tem template") {
		t.Errorf("template em arquivo de teste: %v", d)
	}
	if d := CheckSource("/p/a_test.pierrot", "<script>\nfunction T() { let = ; }\n</script>"); len(d) != 1 || d[0].Pos.Line != 2 {
		t.Errorf("sintaxe: %v", d)
	}
}

func TestEmptyTestFileIsNotAnError(t *testing.T) {
	for name, src := range map[string]string{
		"vazio":       "",
		"só espaços":  "   \t ",
		"linhas":      "\n\n\r\n  \n",
		"só o BOM":    "\ufeff",
		"BOM e linha": "\ufeff\n",
	} {
		if !IsEmptyTestFile(src) {
			t.Errorf("%s: devia ser vazio", name)
		}
		if d := CheckSource("/p/a_test.pierrot", src); len(d) != 0 {
			t.Errorf("%s: o editor não devia marcar erro, marcou %v", name, d)
		}
	}
	// qualquer conteúdo deixa de ser vazio e volta a ser conferido como antes
	for name, src := range map[string]string{
		"comentário":       "// por fazer",
		"sem script":       "<h1>oi</h1>",
		"script vazio":     "<script></script>",
		"script com teste": "<script>function T() {}</script>",
	} {
		if IsEmptyTestFile(src) {
			t.Errorf("%s: não devia ser vazio", name)
		}
	}
	if d := CheckSource("/p/a_test.pierrot", "<h1>oi</h1>"); !hasDiag(d, "precisa de um bloco <script>") {
		t.Errorf("arquivo sem script e com conteúdo continua sendo erro: %v", d)
	}
	// só vale para arquivos de teste: uma página .pierrot vazia segue o caminho normal
	if IsEmptyTestFile("x") {
		t.Error("x não é vazio")
	}
}
