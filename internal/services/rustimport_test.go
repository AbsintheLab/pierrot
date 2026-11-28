package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

const mainRS = `
mod commands;
fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![commands::ola, commands::somar, commands::ler])
        .run(tauri::generate_context!()).unwrap();
}
`

const commandsRS = `
#[tauri::command]
pub fn ola(nome: String, vezes: u32) -> String { String::new() }
#[tauri::command]
pub fn somar(a: f64, b: f64) -> f64 { a + b }
#[tauri::command]
pub async fn ler(caminho: String, limite: Option<usize>) -> Result<String, String> { Ok(String::new()) }
#[tauri::command]
pub fn nao_registrado(x: i32) {}
`

func rustProject(t *testing.T, page string, dev bool) (*entities.BuildResult, []entities.Diag) {
	t.Helper()
	return projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": page,
		"src-tauri/src/main.rs":        mainRS,
		"src-tauri/src/commands.rs":    commandsRS,
	}, func(s *entities.Settings) { s.Prd.Dev = dev })
}

func combined(res *entities.BuildResult) string {
	var b strings.Builder
	for _, o := range res.Outputs {
		b.Write(o.Document)
	}
	return b.String()
}

func TestRustImportCompilesToInvoke(t *testing.T) {
	page := `<script>
    import { ola, somar as juntar, ler } from "@tauri/commands.rs";
    let msg = "";
    let total: number = 0;
    async function go() {
        msg = await ola("mundo", 3);
        total = await juntar(1.5, 2);
        msg = await ler("/etc/hostname");
    }
</script>
<button @click={go}>x</button><p>${msg}</p>`
	res, diags := rustProject(t, page, false)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	all := combined(res)
	for _, want := range []string{`("ola",{nome:"mundo",vezes:3})`, `("somar",{a:1.5,b:2})`, `("ler",{caminho:"/etc/hostname"})`, "connect-src http://ipc.localhost ipc:"} {
		if !strings.Contains(all, want) {
			t.Errorf("saída sem %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "@tauri") || strings.Contains(all, "tGuard") || strings.Contains(all, "esperado") {
		t.Errorf("o build de produção não deveria ter import nem guarda:\n%s", all)
	}
}

// No dev a chamada ganha a guarda de tipos em execução.
func TestRustImportDevGuard(t *testing.T) {
	res, diags := rustProject(t, `<script>
    import { ola } from "@tauri/commands.rs";
    let n = 2;
    async function go() { await ola("x", n); }
</script><button @click={go}>x</button>`, true)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	all := combined(res)
	if !strings.Contains(all, `{nome:"string",vezes:"uint"}`) || !strings.Contains(all, "esperado") {
		t.Errorf("dev sem a guarda de tipos:\n%s", all)
	}
}

func TestRustImportErrors(t *testing.T) {
	cases := map[string]struct{ script, want string }{
		"poucos argumentos":  {`import { ola } from "@tauri/commands.rs"; async function f() { await ola("x"); }`, "ola espera 2 argumentos (nome, vezes), recebeu 1"},
		"argumentos demais":  {`import { somar } from "@tauri/commands.rs"; async function f() { await somar(1, 2, 3); }`, "somar espera 2 argumentos"},
		"texto vira número":  {`import { somar } from "@tauri/commands.rs"; async function f() { await somar("1", 2); }`, "somar(a): esperado f64, recebeu um texto"},
		"número vira texto":  {`import { ola } from "@tauri/commands.rs"; async function f() { await ola(42, 1); }`, "ola(nome): esperado String, recebeu um número"},
		"negativo em u32":    {`import { ola } from "@tauri/commands.rs"; async function f() { await ola("x", -1); }`, "negativo"},
		"fracionário em u32": {`import { ola } from "@tauri/commands.rs"; async function f() { await ola("x", 1.5); }`, "não é inteiro"},
		"não cabe":           {`import { ler } from "@tauri/commands.rs"; async function f() { await ler("x", 3); } let q: u8 = 1;`, ""},
		"falta await":        {`import { ola, somar } from "@tauri/commands.rs"; async function f() { await somar(ola("x", 1), 2); }`, "Promise"},
		"variável tipada":    {`import { ola } from "@tauri/commands.rs"; let n: string = "a"; async function f() { await ola("x", n); }`, "ola(vezes): esperado u32, recebeu um texto"},
		"arquivo":            {`import { ola } from "@tauri/nada.rs"; ola("x", 1);`, `"@tauri/nada.rs" não existe`},
		"função":             {`import { sumir } from "@tauri/commands.rs"; sumir();`, "sumir não é um #[tauri::command]"},
		"registro":           {`import { nao_registrado } from "@tauri/commands.rs"; nao_registrado(1);`, "generate_handler"},
		"spread":             {`import { somar } from "@tauri/commands.rs"; const xs = [1, 2]; somar(...xs);`, "spread"},
		"anotação":           {`let n: number = "texto";`, "n: esperado number, recebeu um texto"},
		"atribuição":         {"import { ola } from \"@tauri/commands.rs\";\nlet n: number = 0;\nasync function f() {\n    n = await ola(\"x\", 1);\n}", "n: esperado number"},
	}
	for name, c := range cases {
		if c.want == "" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			_, diags := rustProject(t, "<script>\n"+strings.ReplaceAll(c.script, "; ", ";\n")+"\n</script><p>x</p>", false)
			if !hasDiag(diags, c.want) {
				t.Errorf("esperava erro com %q, veio %v", c.want, diags)
			}
		})
	}
}

// O que não dá para provar errado não pode virar erro.
func TestRustCallsNoFalsePositives(t *testing.T) {
	page := `<script>
    import { ola, somar, ler } from "@tauri/commands.rs";
    let a = 1;
    let desconhecido;
    let lista = [1, 2];
    function dobro(x) { return x * 2; }
    async function f(texto: string, outro) {
        await ola(texto, a + 1);
        await ola(desconhecido, desconhecido);
        await somar(dobro(2), lista.length);
        await somar(a > 1 ? 1 : 2, Math.max(1, 2));
        await ler("x", undefined);
        await ler("x", null);
        await ola(outro, 7);
        await ola(` + "`oi ${a}`" + `, 1);
    }
</script><p>x</p>`
	if _, diags := rustProject(t, page, false); len(diags) > 0 {
		t.Fatalf("falso positivo: %v", diags)
	}
}

func TestRustImportWithoutTauriDir(t *testing.T) {
	_, diags := projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\nimport { ola } from \"@tauri/commands.rs\";\n</script><p>x</p>",
	}, nil)
	if !hasDiag(diags, "pierrot tauri init") {
		t.Fatalf("esperava pedir o init: %v", diags)
	}
}

func TestRustImportBadSyntax(t *testing.T) {
	_, diags := rustProject(t, "<script>\nimport ola from \"@tauri/commands.rs\";\n</script><p>x</p>", false)
	if !hasDiag(diags, `import { funcao } from "@tauri/arquivo.rs"`) {
		t.Fatalf("esperava a dica de sintaxe: %v", diags)
	}
}

func TestPropTypesAreChecked(t *testing.T) {
	files := func(use string) map[string]string {
		return map[string]string{
			"src/main.pierrot":             "<script>\n import { Home } from \"./pages/home/index.pierrot\";\n set.Default(Home);\n</script><Page />",
			"src/pages/home/index.pierrot": "<script>\n import { Card } from \"../../card.pierrot\";\n let n: number = 1;\n let s: string = \"a\";\n</script>" + use,
			"src/card.pierrot":             "<script>\n let titulo: string;\n</script><h1>${titulo}</h1>",
		}
	}
	if _, d := projectWith(t, files(`<Card titulo={n} />`), nil); !hasDiag(d, `a prop "titulo" espera string, recebeu um número`) {
		t.Errorf("esperava erro de prop: %v", d)
	}
	if _, d := projectWith(t, files(`<Card titulo={s} />`), nil); len(d) > 0 {
		t.Errorf("prop correta não pode dar erro: %v", d)
	}
	if _, d := projectWith(t, files(`<Card titulo="fixo" />`), nil); len(d) > 0 {
		t.Errorf("texto fixo não é conferido: %v", d)
	}
}
