package commands_test_services

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func requireBrowser(t *testing.T) {
	t.Helper()
	if _, err := findBrowser(""); err != nil {
		t.Skip("sem navegador Chromium neste ambiente")
	}
}

func run(t *testing.T, root string, settings *entities.Settings, opts entities.TestOptions) (*entities.TestSummary, string, error) {
	t.Helper()
	var out bytes.Buffer
	svc := &TestService{out: &out}
	if opts.Wait == 0 {
		opts.Wait = 600
	}
	if opts.Timeout == 0 {
		opts.Timeout = 20000
	}
	opts.Seed = 7
	sum, err := svc.Run(context.Background(), root, settings, opts)
	return sum, out.String(), err
}

const siteLayout = `<script>
    import { Home } from "./pages/home/index.pierrot";
    import { Login } from "./pages/login/index.pierrot";
    set.Default(Home);
</script>
<Page />`

func TestRunPierrotPageAndFunctions(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"src/main.pierrot":             siteLayout,
		"src/pages/home/index.pierrot": `<h1>Início</h1>`,
		"src/pages/login/index.pierrot": `<script>
    let nome = "";
    function entrar() { client.Redirect("/"); }
</script>
<input class="campo" @bind={nome}>
<button class="entrar" @click={entrar}>Entrar</button>
<p id="eco">${nome}</p>`,
		"src/pages/login/util.ts": `export const dobro = (n: number) => n * 2;`,
		"src/pages/login/index_test.pierrot": `<script>
import { dobro } from "./util.ts";
var codigo:regex = "/^[A-Z]{3}-\d{4}$/"

function Digita(page) {
    writte("ana").OnClass("campo");
    expect().toHaveText("ana").onId("eco");
    click().OnClass("entrar");
    expect().toBeOnUrl("/");
    expect().toHaveText("Início").onTag("h1");
}
function Falha(page) {
    expect().toHaveText("outra coisa").onId("eco");
}
function Funcoes() {
    expect(dobro(2)).toBe(4);
    for (let i = 0; i < 20; i++) expect(codigo.Validate(codigo.Gen())).toBeTrue();
    expect(codigo.Validate("abc")).toBeFalse();
}
function FuncaoQuebrada() {
    expect(dobro(2)).toBe(5);
}
</script>
`,
	})
	settings := &entities.Settings{}
	settings.Dev.Entry = "./src/main.pierrot"

	sum, out, err := run(t, root, settings, entities.TestOptions{Paths: []string{filepath.Join(root, "src")}})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Passed != 2 || sum.Failed != 2 || sum.Ok() {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}
	for _, want := range []string{"✓ Digita", "✓ Funcoes", "✗ Falha", "✗ FuncaoQuebrada", `esperado "outra coisa"`, "esperava 4 ser 5", "src/pages/login/index_test.pierrot"} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
}

func TestRunFilterAndEndpointAlias(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	t.Setenv("PIERROT_TEST_ENDPOINT", "http://meu-site.exemplo:8080")
	write(t, root, map[string]string{
		"card.html":  `<h1 id="t">Olá</h1><a id="l" href="/outra.html">ir</a>`,
		"outra.html": `<p>outra</p>`,
		"card_test.pierrot": `<script>
var base:string = get.Env("PIERROT_TEST_ENDPOINT")
function Alias(card) {
    click().OnId("l");
    expect().toBeOnUrl(base + "/outra.html");
}
function Ignorado() { expect(1).toBe(2) }
</script>
`,
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Filter: "^Alias$"})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Passed != 1 || sum.Failed != 0 || !sum.Ok() || strings.Contains(out, "Ignorado") {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}

	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Filter: "naoexiste"})
	if err != nil || sum.Ok() || !strings.Contains(sum.Aborted, "nenhum teste") {
		t.Fatalf("filtro vazio devia falhar: %+v %v\n%s", sum, err, out)
	}
}

func TestRunResizeTriggersMediaQueriesAndResetsBetweenTests(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"resp.html": `<style>
#menu { display: block }
@media (max-width: 600px) { #menu { display: none } }
</style><nav id="menu">menu</nav><p id="w"></p>
<script>w.textContent = innerWidth + "x" + innerHeight; addEventListener("resize", () => { w.textContent = innerWidth + "x" + innerHeight })</script>`,
		"resp_test.pierrot": `<script>
function Estreita(page) {
    expect().toBeVisible().onId("menu");
    page.Resize(500);
    expect().toBeHidden().onId("menu");
}
function ComAltura(page) {
    page.Resize(900, 400);
    expect().toHaveText("900x400").onId("w");
    expect().toBeVisible().onId("menu");
}
function NaoVaza(page) {
    expect().toBeVisible().onId("menu");
    expect().toHaveText(/^1280x/).onId("w");
}
function Invalido(page) {
    expect(() => page.Resize(0)).toThrow("largura");
    expect(() => page.Resize(800, 1.5)).toThrow("altura");
    expect(() => page.Resize("600")).toThrow("largura");
}
</script>
`,
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Ok() || sum.Passed != 4 {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunReportsCompileErrorsBeforeOpeningBrowser(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"a_test.pierrot": "<script>\nfunction T(x) {}\n</script>"})
	t.Setenv("PIERROT_BROWSER", "/caminho/que/nao/existe")
	_, _, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "a_test.pierrot:1") || !strings.Contains(err.Error(), "não achei a.pierrot") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"a_test.pierrot":                "",
		"sub/b_test.pierrot":            "",
		"sub/test.pierrot":              "",
		"sub/_test.pierrot":             "",
		"sub/page.pierrot":              "",
		"sub/c.txt":                     "",
		"node_modules/x/d_test.pierrot": "",
		".hidden/e_test.pierrot":        "",
		"build/f_test.pierrot":          "",
	})
	settings := &entities.Settings{}
	settings.Prd.Build = filepath.Join(root, "build")
	got, err := discover(root, settings, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range got {
		names = append(names, relTo(root, f))
	}
	if strings.Join(names, ",") != "a_test.pierrot,sub/b_test.pierrot" {
		t.Errorf("achou %v", names)
	}
	if _, err := discover(root, settings, []string{filepath.Join(root, "sub", "c.txt")}); err == nil {
		t.Error("arquivo que não é de teste devia dar erro")
	}
	if _, err := discover(root, settings, []string{filepath.Join(root, "nao-existe")}); err == nil {
		t.Error("caminho inexistente devia dar erro")
	}
}

func TestPierrotURL(t *testing.T) {
	p := &entities.Project{
		Root:  "/p",
		Entry: "/p/src/main.pierrot",
		Pages: []entities.Page{
			{Route: "/", File: "/p/src/pages/home/index.pierrot"},
			{Route: "404", File: "/p/src/pages/errors/index.pierrot"},
			{Route: "/post/[id]", File: "/p/src/pages/post/[id]/index.pierrot"},
			{Route: "/sobre", File: "/p/src/pages/sobre/index.pierrot"},
		},
	}
	for file, want := range map[string]string{
		"/p/src/main.pierrot":                  "/",
		"/p/src/pages/home/index.pierrot":      "/",
		"/p/src/pages/errors/index.pierrot":    "/404.html",
		"/p/src/pages/post/[id]/index.pierrot": "",
		"/p/src/pages/sobre/index.pierrot":     "/sobre",
	} {
		url, dyn, err := pierrotURL(p, file)
		if err != nil || url != want || dyn != strings.Contains(file, "[") {
			t.Errorf("%s → %q dyn=%v err=%v; queria %q", file, url, dyn, err, want)
		}
	}
	if _, _, err := pierrotURL(p, "/p/src/components/card.pierrot"); err == nil {
		t.Error("componente não é página, devia dar erro")
	}
}

func TestRunHoverActivatesRealCSSHover(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"menu.html": `<style>
body { margin: 0 }
#menu { width: 200px; height: 40px; background: #ccc }
#panel { visibility: hidden }
#menu:hover + #panel { visibility: visible }
#other { margin-top: 300px }
</style><div id="menu">Serviços</div><div id="panel">painel</div><div id="other">fora</div>`,
		"menu_test.pierrot": `<script>
function Abre(page) {
    expect().toBeHidden().onId("panel");
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    expect().toHaveCSS("visibility", "visible").onId("panel");
}
function Fecha(page) {
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    hover().OnId("other");
    expect().toBeHidden().onId("panel");
}
function Unhover(page) {
    hover().OnId("menu");
    expect().toBeVisible().onId("panel");
    unhover();
    expect().toBeHidden().onId("panel");
}
function NaoVaza(page) {
    // o teste anterior terminou com o mouse sobre #menu... não pode valer aqui
    expect().toBeHidden().onId("panel");
}
function SemSeletor(page) {
    hover();
}
function Inexistente(page) {
    hover().OnId("nao-existe");
}
</script>
`,
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✓ Abre", "✓ Fecha", "✓ Unhover", "✓ NaoVaza", "✗ SemSeletor", "falta dizer em qual elemento", "✗ Inexistente", "não encontrei #nao-existe"} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	if sum.Passed != 4 || sum.Failed != 2 {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}
}

const shotPage = `<style>
body { margin: 0; background: #fff }
#box { width: 120px; height: 60px; background: rgb(200, 30, 30) }
#tall { width: 100px; height: 1600px; background: linear-gradient(rgb(0,0,255), rgb(0,255,0)) }
#anim { width: 50px; height: 50px; background: red; animation: blink 1s infinite }
@keyframes blink { 50% { background: blue } }
</style><div id="box"></div><div id="tall"></div><div id="anim"></div>`

func shotTest(body string) string {
	return "<script>\n" + body + "\n</script>\n"
}

// isolatedHome aponta o cache do pierrot (baselines e falhas) para uma pasta do teste.
func isolatedHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("PIERROT_HOME", h)
	return h
}

// shotCache é onde os baselines do projeto ficam no cache.
func shotCache(t *testing.T, home, root string) string {
	t.Helper()
	return filepath.Join(home, "cache", "screenshots", utils.ProjectKey(root))
}

func failureCache(home, root string) string {
	return filepath.Join(home, "cache", "screenshot-failures", utils.ProjectKey(root))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestRunScreenshotLifecycle(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	home := isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function Caixa(page) {
    expect().toMatchScreenshot("caixa").onId("box");
}
function CaixaDeNovo(page) {
    expect().toMatchScreenshot("caixa").onId("box");
}
function Alta(page) {
    expect().toMatchScreenshot("alta").onId("tall");
}
function Pagina(page) {
    expect().toMatchScreenshot("pagina");
}
function SemAnimacao(page) {
    expect().toMatchScreenshot("anim").onId("anim");
    expect().toMatchScreenshot("anim").onId("anim");
}`),
	})
	dir := filepath.Join(shotCache(t, home, root), "s_test")

	// 1ª rodada: cria os baselines, no cache e nunca no projeto
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1000})
	if err != nil || !sum.Ok() || sum.Passed != 5 {
		t.Fatalf("1ª rodada: %+v %v\n%s", sum, err, out)
	}
	if !strings.Contains(out, "baseline criado") || !strings.Contains(out, "~/") && !strings.Contains(out, home) {
		t.Errorf("devia avisar que criou o baseline (e onde):\n%s", out)
	}
	for _, n := range []string{"caixa", "alta", "pagina", "anim"} {
		if !exists(filepath.Join(dir, n+".png")) {
			t.Errorf("faltou o baseline %s em %s", n, dir)
		}
	}
	if exists(filepath.Join(root, "__screenshots__")) {
		t.Error("nada pode ser gravado dentro do projeto")
	}
	// o baseline tem o tamanho do elemento; o da caixa alta passa da janela
	for n, want := range map[string][2]int{"caixa": {120, 60}, "alta": {100, 1600}} {
		f, err := os.Open(filepath.Join(dir, n+".png"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != want[0] || cfg.Height != want[1] {
			t.Errorf("baseline %s: %dx%d (%v), queria %v", n, cfg.Width, cfg.Height, err, want)
		}
	}
	// as capturas têm o conteúdo certo, não só o tamanho certo
	pixel := func(name string, x, y int) (r, g, b uint32) {
		t.Helper()
		f, err := os.Open(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ = img.At(x, y).RGBA()
		return r >> 8, g >> 8, b >> 8
	}
	if r, g, b := pixel("caixa", 60, 30); r < 190 || g > 40 || b > 40 {
		t.Errorf("a caixa devia ser vermelha, o pixel é (%d,%d,%d)", r, g, b)
	}
	if r, g, b := pixel("alta", 50, 3); b < 230 || g > 30 || r > 30 {
		t.Errorf("o topo da caixa alta devia ser azul, é (%d,%d,%d)", r, g, b)
	}
	if r, g, b := pixel("alta", 50, 1596); g < 230 || b > 30 || r > 30 {
		t.Errorf("a base da caixa alta devia ser verde (fora da janela), é (%d,%d,%d)", r, g, b)
	}

	// 2ª rodada: tudo igual, e o baseline persiste entre execuções
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1000})
	if err != nil || !sum.Ok() || sum.Passed != 5 || strings.Contains(out, "baseline criado") {
		t.Fatalf("2ª rodada: %+v %v\n%s", sum, err, out)
	}

	// a página muda: a caixa deixa de ser vermelha
	write(t, root, map[string]string{"s.html": strings.Replace(shotPage, "rgb(200, 30, 30)", "rgb(30, 30, 200)", 1)})
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^Caixa$"})
	if err != nil || sum.Ok() || sum.Failed != 1 {
		t.Fatalf("3ª rodada devia falhar: %+v %v\n%s", sum, err, out)
	}
	for _, want := range []string{"difere do baseline \"caixa\"", "7200 de 7200 pixels", "pierrot test -u", "pierrot test --keep-screenshots"} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	// sem --keep-screenshots a captura e o diff não existem: nada sobra depois dos testes
	if strings.Contains(out, ".actual.png") || strings.Contains(out, ".diff.png") {
		t.Errorf("sem a flag a saída não devia citar arquivos de falha:\n%s", out)
	}
	if exists(failureCache(home, root)) {
		t.Error("sem --keep-screenshots nada pode ficar na pasta de falhas")
	}

	// com --keep-screenshots, a captura e o diff ficam no cache e a saída diz onde
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^Caixa$", KeepScreenshots: true})
	if err != nil || sum.Ok() {
		t.Fatalf("com --keep-screenshots ainda devia falhar: %+v %v\n%s", sum, err, out)
	}
	fdir := filepath.Join(failureCache(home, root), "s_test")
	for _, n := range []string{"caixa.actual.png", "caixa.diff.png"} {
		if !exists(filepath.Join(fdir, n)) {
			t.Errorf("faltou %s em %s", n, fdir)
		}
		if !strings.Contains(out, n) {
			t.Errorf("a saída devia citar %s:\n%s", n, out)
		}
	}
	if strings.Contains(out, "para ver a diferença") {
		t.Errorf("com a flag não precisa da dica:\n%s", out)
	}
	// o baseline não é tocado por uma falha
	if r, _, _ := pixel("caixa", 60, 30); r < 190 {
		t.Error("o baseline mudou numa execução que falhou")
	}

	// a próxima execução sem a flag apaga o que a anterior guardou
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^Caixa$"})
	if err != nil || sum.Ok() {
		t.Fatalf("devia continuar falhando: %+v %v\n%s", sum, err, out)
	}
	if exists(failureCache(home, root)) {
		t.Error("uma execução sem --keep-screenshots tem que limpar as falhas guardadas")
	}

	// --update-snapshots regrava o baseline
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^Caixa$", UpdateSnapshots: true})
	if err != nil || !sum.Ok() || !strings.Contains(out, "baseline atualizado") {
		t.Fatalf("update: %+v %v\n%s", sum, err, out)
	}
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, Filter: "^Caixa"})
	if err != nil || !sum.Ok() {
		t.Fatalf("depois do update devia passar: %+v %v\n%s", sum, err, out)
	}
	if exists(filepath.Join(root, "__screenshots__")) {
		t.Error("nada pode ser gravado dentro do projeto")
	}
}

func TestRunScreenshotBaselinesAreSeparatePerProject(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	home := isolatedHome(t)
	mk := func(color string) string {
		root := t.TempDir()
		write(t, root, map[string]string{
			"s.html":         strings.Replace(shotPage, "rgb(200, 30, 30)", color, 1),
			"s_test.pierrot": shotTest(`function Caixa(page) { expect().toMatchScreenshot("caixa").onId("box"); }`),
		})
		return root
	}
	a, b := mk("rgb(200, 30, 30)"), mk("rgb(30, 30, 200)")
	for _, root := range []string{a, b} {
		if sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
			t.Fatalf("criar: %+v %v\n%s", sum, err, out)
		}
	}
	// dois projetos com o mesmo arquivo de teste não podem dividir baseline: o segundo não falha por causa do primeiro
	for _, root := range []string{a, b} {
		if sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
			t.Fatalf("conferir: %+v %v\n%s", sum, err, out)
		}
	}
	if shotCache(t, home, a) == shotCache(t, home, b) {
		t.Fatal("projetos diferentes têm a mesma pasta de cache")
	}
}

func TestRunScreenshotMissingBaselineFailsInCI(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "true")
	home := isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function Caixa(page) {
    expect().toMatchScreenshot("caixa").onId("box");
}`),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil || sum.Ok() || !strings.Contains(out, "não tem baseline") || !strings.Contains(out, "Restaure a pasta") {
		t.Fatalf("em CI sem baseline devia falhar dizendo como resolver: %+v %v\n%s", sum, err, out)
	}
	if exists(filepath.Join(shotCache(t, home, root), "s_test", "caixa.png")) {
		t.Error("em CI o baseline não pode ser criado em silêncio")
	}
	// -u cria mesmo em CI
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600, UpdateSnapshots: true})
	if err != nil || !sum.Ok() {
		t.Fatalf("com -u devia criar: %+v %v\n%s", sum, err, out)
	}
	// e, com o baseline restaurado do cache do pipeline, passa sem -u
	sum, out, err = run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil || !sum.Ok() {
		t.Fatalf("com o baseline no cache devia passar em CI: %+v %v\n%s", sum, err, out)
	}
}

func TestRunScreenshotToleranceSizeAndValidation(t *testing.T) {
	requireBrowser(t)
	t.Setenv("CI", "")
	isolatedHome(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"s.html": shotPage,
		"s_test.pierrot": shotTest(`
function Cria(page) {
    expect().toMatchScreenshot("caixa").onId("box");
}`),
	})
	if sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600}); err != nil || !sum.Ok() {
		t.Fatalf("setup: %+v %v\n%s", sum, err, out)
	}
	// o elemento muda de tamanho
	write(t, root, map[string]string{
		"s.html": strings.Replace(shotPage, "width: 120px; height: 60px", "width: 130px; height: 60px", 1),
		"s_test.pierrot": shotTest(`
function Tamanho(page) {
    expect().toMatchScreenshot("caixa").onId("box");
}
function ToleraTudo(page) {
    expect().toMatchScreenshot("caixa", { maxDiffRatio: 1 }).onId("box");
}
function NomeRuim(page) {
    expect().toMatchScreenshot("../fora").onId("box");
}
function RazaoRuim(page) {
    expect().toMatchScreenshot("caixa", { maxDiffRatio: 2 }).onId("box");
}
function Inexistente(page) {
    expect().toMatchScreenshot("x").onId("nao-existe");
}`),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 600})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✗ Tamanho", "tamanho diferente: baseline 120x60, atual 130x60", "✗ NomeRuim", "espera um nome", "✗ RazaoRuim", "entre 0 e 1", "✗ Inexistente", "não encontrei #nao-existe"} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	// com maxDiffRatio 1 o tamanho diferente ainda reprova: não é questão de pixels
	if strings.Contains(out, "✓ ToleraTudo") {
		t.Errorf("tamanho diferente nunca devia passar:\n%s", out)
	}
	if sum.Failed != 5 {
		t.Errorf("falhou %d, queria 5\n%s", sum.Failed, out)
	}
	if _, err := os.Stat(filepath.Join(root, "..", "fora.png")); err == nil {
		t.Error("o nome não pode escapar da pasta de screenshots")
	}
}

const focusPage = `<style>
button:focus-visible, a:focus-visible, input:focus-visible, select:focus-visible { outline: 3px solid red }
#panel { display: none }
#menu:focus-within #panel { display: block }
</style>
<button id="b1">um</button>
<button id="dis" disabled>x</button>
<div style="visibility:hidden"><button id="hid">oculto</button></div>
<a id="link" href="#alvo">link</a>
<input id="txt">
<select id="sel"><option value="a">a<option value="b">b<option value="c">c</select>
<input type="radio" name="r" id="r1" checked><input type="radio" name="r" id="r2"><input type="radio" name="r" id="r3">
<div id="menu"><button id="mt">menu</button><div id="panel"><button id="pi">item</button></div></div>
<button id="act">ativar</button>
<div id="semfoco">nada</div>
<p id="log"></p>
<script>
document.addEventListener("keydown", (e) => { log.textContent += "[" + e.key + ":" + e.isTrusted + "]" });
act.onclick = () => { log.textContent += "(click)" };
</script>`

func TestRunFocusAndRealKeyboard(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"f.html": focusPage,
		"f_test.pierrot": shotTest(`
function FocusSemClicar(page) {
    focus().OnId("b1");
    expect().toBeFocused().onId("b1");
    expect().toHaveCSS("outline-style", "solid").onId("b1");
}
function FocusAbreMenuPorFocusWithin(page) {
    expect().toBeHidden().onId("panel");
    focus().OnId("mt");
    expect().toBeVisible().onId("panel");
    unfocus();
    expect().toBeHidden().onId("panel");
}
function UnfocusTiraOFoco(page) {
    focus().OnId("txt");
    expect().toHaveCount(1).onSelector(":focus");
    unfocus();
    expect().toHaveCount(0).onSelector(":focus");
}
function TabSegueAOrdemRealDeFoco(page) {
    press("Tab");
    expect().toBeFocused().onId("b1");
    press("Tab");
    expect().toBeFocused().onId("link");
    press("Tab");
    expect().toBeFocused().onId("txt");
    press("Tab");
    expect().toBeFocused().onId("sel");
    press("Tab");
    expect().toBeFocused().onId("r1");
    press("Tab");
    expect().toBeFocused().onId("mt");
    expect().toBeVisible().onId("panel");
    press("Tab");
    expect().toBeFocused().onId("pi");
    press("Tab");
    expect().toBeFocused().onId("act");
}
function ShiftTabVolta(page) {
    focus().OnId("act");
    press("Shift+Tab");
    // o painel só abre com o foco dentro do menu: #pi não é focável a partir de fora
    expect().toBeFocused().onId("mt");
    press("Shift+Tab");
    expect().toBeFocused().onId("r1");
}
function TabVariasVezes(page) {
    press("Tab", 3);
    expect().toBeFocused().onId("txt");
}
function TeclasSaoConfiaveis(page) {
    focus().OnId("b1");
    press("Tab");
    press("x");
    expect().toHaveText("[Tab:true][x:true]").onId("log");
}
function EnterESpacoAtivamBotao(page) {
    focus().OnId("act");
    press("Enter");
    expect().toHaveText("[Enter:true](click)").onId("log");
    press("Space");
    expect().toHaveText("[Enter:true](click)[ :true](click)").onId("log");
}
function EnterSegueLink(page) {
    focus().OnId("link");
    press("Enter");
    expect().toBeOnUrl(/#alvo$/);
}
function DigitaNoCampo(page) {
    focus().OnId("txt");
    press("h");
    press("i");
    expect().toHaveValue("hi").onId("txt");
    press("Shift+h");
    expect().toHaveValue("hiH").onId("txt");
    press("Backspace");
    expect().toHaveValue("hi").onId("txt");
}
function SetasNoSelect(page) {
    focus().OnId("sel");
    press("ArrowDown");
    expect().toHaveValue("b").onId("sel");
    press("ArrowDown");
    expect().toHaveValue("c").onId("sel");
    press("ArrowUp");
    expect().toHaveValue("b").onId("sel");
}
function SetasNoGrupoDeRadio(page) {
    focus().OnId("r1");
    press("ArrowDown");
    expect().toExist().onSelector("#r2:checked");
    press("ArrowDown");
    expect().toExist().onSelector("#r3:checked");
}
function FocoNaoVazaEntreTestes(page) {
    expect().toHaveCount(0).onSelector(":focus");
}
function FocusEmDivSemTabindex(page) {
    focus().OnId("semfoco");
}
function Desabilitado(page) {
    focus().OnId("dis");
}
function TeclaDesconhecida(page) {
    press("Foo");
}
function ModificadorDesconhecido(page) {
    press("Hyper+a");
}
function RepeticaoInvalida(page) {
    press("a", 0);
}`),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"✗ FocusEmDivSemTabindex", "não pode receber foco",
		"✗ Desabilitado", "está desabilitado",
		"✗ TeclaDesconhecida", "tecla desconhecida",
		"✗ ModificadorDesconhecido", "modificador desconhecido",
		"✗ RepeticaoInvalida", "inteiro de 1 a 1000",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	if sum.Failed != 5 || sum.Passed != 13 {
		t.Fatalf("passou %d (queria 13), falhou %d (queria 5)\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunKeyboardWaitsForCSSTransitions(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"m.html": `<style>
/* o painel só fica visível 0,4s depois do foco: Tab antes disso pula o item */
#panel { visibility: hidden; transition: visibility 0s linear .4s }
#menu:focus-within #panel { visibility: visible }
@keyframes pulse { to { opacity: .5 } }
#pulse { animation: pulse 1s infinite }
</style><div id="pulse">infinito</div>
<div id="menu"><button id="mt">menu</button><div id="panel"><button id="item">item</button></div></div><button id="depois">depois</button>`,
		"m_test.pierrot": shotTest(`
function TabEntraNoMenuLogoAposOFoco(page) {
    focus().OnId("mt");
    press("Tab");
    expect().toBeFocused().onId("item");
    press("Tab");
    expect().toBeFocused().onId("depois");
}
function HoverTambemEspera(page) {
    hover().OnId("mt");
    unhover();
}`),
	})
	// várias rodadas: sem a espera o Tab pulava o item de forma intermitente
	for i := 0; i < 3; i++ {
		sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 1500})
		if err != nil || !sum.Ok() || sum.Passed != 2 {
			t.Fatalf("rodada %d: %+v %v\n%s", i, sum, err, out)
		}
	}
}

func TestRunRealClick(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"c.html": `<style>
body { margin: 0 }
button:focus-visible { outline: 3px solid red }
#cobre { position: fixed; left: 0; top: 80px; width: 300px; height: 40px; background: #0006 }
#alvo { position: absolute; top: 80px; left: 10px }
</style>
<button id="b">botão</button> <input id="i"> <input type="checkbox" id="c"> <a id="l" href="#ok">link</a>
<button id="alvo">coberto</button><div id="cobre"></div><p id="log"></p>
<script>
for (const t of ["mousedown", "mouseup", "click"]) document.addEventListener(t, (e) => { log.textContent += "[" + t + ":" + e.isTrusted + "]" }, true);
</script>`,
		"c_test.pierrot": shotTest(`
function CliqueRealEhConfiavel(page) {
    click().OnId("b").Real();
    expect().toHaveText("[mousedown:true][mouseup:true][click:true]").onId("log");
}
function CliqueSimuladoNaoEh(page) {
    click().OnId("b");
    expect().toContainText("[click:false]").onId("log");
}
function MouseNaoMostraFocusVisibleNoBotao(page) {
    click().OnId("b").Real();
    expect().toBeFocused().onId("b");
    expect().toHaveCSS("outline-style", "none").onId("b");
}
function ClickSimuladoMostraFocusVisible(page) {
    // a diferença que justifica o .Real(): o clique simulado faz o botão parecer focado por teclado
    click().OnId("b");
    expect().toBeFocused().onId("b");
    expect().toHaveCSS("outline-style", "solid").onId("b");
}
function CliqueRealFocaOCampo(page) {
    click().OnId("i").Real();
    expect().toBeFocused().onId("i");
    press("o");
    press("i");
    expect().toHaveValue("oi").onId("i");
}
function CliqueRealMarcaCheckbox(page) {
    click().OnId("c").Real();
    expect().toExist().onSelector("#c:checked");
    click().OnId("c").Real();
    expect().toNotExist().onSelector("#c:checked");
}
function CliqueRealSegueLink(page) {
    click().OnId("l").Real();
    expect().toBeOnUrl(/#ok$/);
}
function CoberturaImpedeOCliqueReal(page) {
    click().OnId("alvo").Real();
}
function CoberturaNaoImpedeOSimulado(page) {
    click().OnId("alvo");
    expect().toContainText("[click:false]").onId("log");
}
function PonteiroVoltaAoComecarOutroTeste(page) {
    expect().toHaveText("").onId("log");
}`),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 800})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✗ CoberturaImpedeOCliqueReal", "#alvo está coberto por <div#cobre>", "o clique de verdade cairia nele"} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	if sum.Failed != 1 || sum.Passed != 9 {
		t.Fatalf("passou %d (queria 9), falhou %d (queria 1)\n%s", sum.Passed, sum.Failed, out)
	}
}

func TestRunSkipsEmptyTestFilesInsteadOfFailingEverything(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	write(t, root, map[string]string{
		"ok_test.pierrot":        shotTest("function Soma() { expect(1 + 1).toBe(2) }"),
		"vazio_test.pierrot":     "",
		"espacos_test.pierrot":   "  \n\t\n",
		"sub/bom_test.pierrot":   "\ufeff\n",
		"sub/outro_test.pierrot": shotTest("function Dobro() { expect(2 * 2).toBe(4) }"),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err != nil {
		t.Fatalf("arquivos vazios não podem derrubar a execução: %v", err)
	}
	if !sum.Ok() || sum.Passed != 2 || sum.Failed != 0 {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}
	for _, want := range []string{
		"aviso: vazio_test.pierrot está vazio, ignorado",
		"aviso: espacos_test.pierrot está vazio, ignorado",
		"aviso: sub/bom_test.pierrot está vazio, ignorado",
		"✓ Soma", "✓ Dobro", "Ignorados: 3 arquivo(s) vazio(s)", "Arquivos: 2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
}

func TestRunWithOnlyEmptyTestFilesIsAnError(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"a_test.pierrot": "", "b_test.pierrot": "\n"})
	_, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "nenhum teste para rodar") || !strings.Contains(err.Error(), "os 2 arquivos de teste") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "aviso: a_test.pierrot está vazio") {
		t.Errorf("devia avisar de cada arquivo:\n%s", out)
	}

	write(t, root, map[string]string{"a_test.pierrot": ""})
	_, _, err = run(t, root, nil, entities.TestOptions{Paths: []string{filepath.Join(root, "a_test.pierrot")}})
	if err == nil || !strings.Contains(err.Error(), "a_test.pierrot está vazio") {
		t.Fatalf("um arquivo só: err = %v", err)
	}
}

func TestRunEmptyFileDoesNotHideRealCompileErrors(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"vazio_test.pierrot": "",
		"ruim_test.pierrot":  "<h1>sem script</h1>",
	})
	_, _, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "ruim_test.pierrot:1") || !strings.Contains(err.Error(), "precisa de um bloco <script>") {
		t.Fatalf("o erro de verdade tem que continuar aparecendo: %v", err)
	}
	if strings.Contains(err.Error(), "vazio_test.pierrot") {
		t.Errorf("o arquivo vazio não é erro: %v", err)
	}
}

func TestRunScriptWithoutTestsStillFails(t *testing.T) {
	// <script> sem nenhuma função de teste costuma ser engano (tudo começando com _): continua sendo erro
	root := t.TempDir()
	write(t, root, map[string]string{"x_test.pierrot": "<script>\n</script>\n"})
	_, _, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}})
	if err == nil || !strings.Contains(err.Error(), "nenhuma função de teste") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunToHaveNoBrokenAssets(t *testing.T) {
	requireBrowser(t)
	root := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`
	write(t, root, map[string]string{
		"bom.svg":   svg,
		"bom.html":  `<style>.a { background: url(/bom.svg) }</style><img src="bom.svg" alt=""><div class="a">x</div>`,
		"ruim.html": `<img src="falta.svg" alt=""><img src="bom.svg" alt="">`,
		"css.html":  `<style>.a { background: url(/falta-no-css.png); width: 5px; height: 5px }</style><div class="a">x</div>`,
		"bom_test.pierrot": shotTest(`
function SemQuebradas(page) {
    expect().toHaveNoBrokenAssets();
}`),
		"ruim_test.pierrot": shotTest(`
function ImagemQuebrada(page) {
    expect().toHaveNoBrokenAssets();
}`),
		"css_test.pierrot": shotTest(`
function RecursoDoCssQuebrado(page) {
    expect().toHaveNoBrokenAssets();
}`),
	})
	sum, out, err := run(t, root, nil, entities.TestOptions{Paths: []string{root}, Wait: 700})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"✓ SemQuebradas",
		"✗ ImagemQuebrada", "1 recurso(s) quebrado(s): falta.svg",
		"✗ RecursoDoCssQuebrado", "/falta-no-css.png (HTTP 404)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("saída sem %q:\n%s", want, out)
		}
	}
	if sum.Passed != 1 || sum.Failed != 2 {
		t.Fatalf("passou %d, falhou %d\n%s", sum.Passed, sum.Failed, out)
	}
}
