package services

import (
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

const modelsRS = `
use serde::{Deserialize, Serialize};

// #[derive(Serialize)] struct Comentado { a: u8 }
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Usuario {
    pub id: u32,
    pub nome_completo: String,
    pub email: Option<String>,
    #[serde(default)]
    pub ativo: bool,
    #[serde(rename = "papel_do_usuario")]
    pub papel: Papel,
    #[serde(skip)]
    pub senha_hash: String,
    pub amigos: Vec<Amigo>,
    pub dono: Box<Dono>,
}

#[derive(Serialize, Deserialize)]
pub struct Amigo { pub id: u32 }

#[derive(Serialize, Deserialize)]
pub struct Dono(pub Usuario);

#[derive(Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Papel { Admin, Membro, #[serde(rename = "conv")] Convidado }

#[derive(Serialize, Deserialize)]
pub enum Msg { Texto(String), Pos { x: i32 } }

#[derive(Serialize, Deserialize)]
pub struct Generico<T> { pub x: T }

#[derive(Serialize, Deserialize)]
pub struct Achatado {
    #[serde(flatten)]
    pub resto: Usuario,
}

pub struct SemSerde { pub a: u8 }

#[derive(Serialize, Deserialize)]
pub struct Id(pub u32);
`

func TestParseRustDefs(t *testing.T) {
	src := modelsRS
	defs := parseRustDefs(src, stripRust(src), "models.rs")
	by := map[string]*entities.RustDef{}
	for _, d := range defs {
		by[d.Name] = d
	}
	for _, bad := range []string{"Comentado", "SemSerde"} {
		if by[bad] != nil {
			t.Errorf("%s não tem derive de serde (ou está em comentário)", bad)
		}
	}
	u := by["Usuario"]
	if u == nil || u.Unsupported != "" {
		t.Fatalf("Usuario: %+v", u)
	}
	var keys []string
	opt := map[string]bool{}
	for _, f := range u.Type.Obj.Fields {
		keys = append(keys, f.Key)
		opt[f.Key] = f.Opt
	}
	if got, want := strings.Join(keys, ","), "id,nomeCompleto,email,ativo,papel_do_usuario,amigos,dono"; got != want {
		t.Errorf("campos = %s, quero %s (rename_all, rename e skip)", got, want)
	}
	if !opt["email"] || !opt["ativo"] || opt["id"] {
		t.Errorf("opcionais: %v", opt)
	}
	if p := by["Papel"]; p == nil || strings.Join(p.Type.Obj.Enum, ",") != "admin,membro,conv" {
		t.Errorf("Papel: %+v", p)
	}
	for _, name := range []string{"Msg", "Generico", "Achatado"} {
		if by[name] == nil || by[name].Unsupported == "" {
			t.Errorf("%s deveria ser não suportado", name)
		}
	}
	if id := by["Id"]; id == nil || id.Type.Kind != "number" || !id.Type.Int {
		t.Errorf("newtype Id deveria ser o número: %+v", id)
	}
}

func TestRenameRules(t *testing.T) {
	for _, c := range []struct{ in, rule, want string }{
		{"nome_completo", "camelCase", "nomeCompleto"},
		{"nome_completo", "PascalCase", "NomeCompleto"},
		{"nome_completo", "SCREAMING_SNAKE_CASE", "NOME_COMPLETO"},
		{"nome_completo", "kebab-case", "nome-completo"},
		{"MeuNome", "snake_case", "meu_nome"},
		{"MeuNome", "lowercase", "meunome"},
		{"Admin", "UPPERCASE", "ADMIN"},
	} {
		if got, ok := applyRename(c.in, c.rule); !ok || got != c.want {
			t.Errorf("applyRename(%q, %q) = %q, quero %q", c.in, c.rule, got, c.want)
		}
	}
}

const modelCommandsRS = `
use crate::models::{Usuario, Papel};

#[tauri::command]
pub fn buscar(id: u32) -> Result<Usuario, String> { todo!() }
#[tauri::command]
pub fn salvar(usuario: Usuario) -> u32 { 1 }
#[tauri::command]
pub fn listar() -> Vec<Usuario> { vec![] }
#[tauri::command]
pub fn mudar(papel: Papel, id: u32) {}
`

const modelsSmallRS = `
#[derive(Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Usuario { pub id: u32, pub nome_completo: String, pub email: Option<String>, pub papel: Papel }

#[derive(Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Papel { Admin, Membro }
`

const modelMain = `
mod commands; mod models;
fn main() { tauri::Builder::default().invoke_handler(tauri::generate_handler![commands::buscar, commands::salvar, commands::listar, commands::mudar]).run(tauri::generate_context!()).unwrap(); }
`

func modelProject(t *testing.T, script, template string) (*entities.BuildResult, []entities.Diag) {
	t.Helper()
	return projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\nimport { buscar, salvar, listar, mudar } from \"@tauri/commands.rs\";\nimport { Usuario, Papel } from \"@tauri/models.rs\";\n" + script + "\n</script>" + template,
		"src-tauri/src/main.rs":        modelMain,
		"src-tauri/src/commands.rs":    modelCommandsRS,
		"src-tauri/src/models.rs":      modelsSmallRS,
	}, nil)
}

func TestRustStructsTyped(t *testing.T) {
	ok := map[string]string{
		"retorno tipado": "let u: Usuario;\nasync function f() {\n    u = await buscar(1);\n}",
		"campo certo":    "let nome: string = \"\";\nasync function f() {\n    const u = await buscar(1);\n    nome = u.nomeCompleto;\n}",
		"literal certo":  "async function f() {\n    await salvar({ id: 1, nomeCompleto: \"Ana\", papel: \"admin\" });\n}",
		"opcional":       "async function f() {\n    await salvar({ id: 1, nomeCompleto: \"Ana\", email: \"a@b.c\", papel: \"membro\" });\n}",
		"spread":         "let base = { id: 1 };\nasync function f() {\n    await salvar({ ...base, nomeCompleto: \"Ana\", papel: \"admin\" });\n}",
		"lista":          "async function f() {\n    const l = await listar();\n    const n: number = l[0].id + 1;\n}",
		"enum":           "async function f() {\n    await mudar(\"admin\", 1);\n}",
		"variável":       "let papel: Papel = \"membro\";\nasync function f() {\n    await mudar(papel, 1);\n}",
		"desconhecido":   "let algo;\nasync function f() {\n    await salvar(algo);\n}",
	}
	for name, script := range ok {
		t.Run("ok/"+name, func(t *testing.T) {
			if _, diags := modelProject(t, script, "<p>x</p>"); len(diags) > 0 {
				t.Errorf("não deveria dar erro: %v", diags)
			}
		})
	}
	bad := map[string]struct{ script, template, want string }{
		"falta campo":        {"async function f() {\n    await salvar({ id: 1, papel: \"admin\" });\n}", "<p>x</p>", `um objeto sem o campo "nomeCompleto"`},
		"campo extra":        {"async function f() {\n    await salvar({ id: 1, nomeCompleto: \"A\", papel: \"admin\", idade: 3 });\n}", "<p>x</p>", `o campo "idade", que não existe em Usuario`},
		"nome em snake":      {"async function f() {\n    await salvar({ id: 1, nome_completo: \"A\", papel: \"admin\" });\n}", "<p>x</p>", "nome_completo"},
		"tipo do campo":      {"async function f() {\n    await salvar({ id: \"1\", nomeCompleto: \"A\", papel: \"admin\" });\n}", "<p>x</p>", "em que id é um texto"},
		"variante":           {"async function f() {\n    await mudar(\"dono\", 1);\n}", "<p>x</p>", `o texto "dono", que não é uma variante de Papel ("admin" | "membro")`},
		"campo inexistente":  {"async function f() {\n    const u = await buscar(1);\n    const n = u.nome;\n}", "<p>x</p>", `o campo "nome" não existe em Usuario`},
		"retorno x anotação": {"let n: number = 0;\nasync function f() {\n    n = (await buscar(1)).nomeCompleto;\n}", "<p>x</p>", "n: esperado number, recebeu um texto"},
		"anotação x retorno": {"let u: Usuario;\nasync function f() {\n    u = await salvar({ id: 1, nomeCompleto: \"A\", papel: \"admin\" });\n}", "<p>x</p>", "u: esperado Usuario, recebeu um número"},
		"template":           {"let u: Usuario;", "<p>${u.nomee}</p>", `o campo "nomee" não existe em Usuario`},
		"lista literal":      {"async function f() {\n    await salvar([1]);\n}", "<p>x</p>", "uma lista"},
	}
	for name, c := range bad {
		t.Run("erro/"+name, func(t *testing.T) {
			_, diags := modelProject(t, c.script, c.template)
			if !hasDiag(diags, c.want) {
				t.Errorf("esperava erro com %q, veio %v", c.want, diags)
			}
		})
	}
}

func TestRustTypeImportErrors(t *testing.T) {
	_, diags := projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\nimport { Nada } from \"@tauri/models.rs\";\n</script><p>x</p>",
		"src-tauri/src/main.rs":        modelMain,
		"src-tauri/src/commands.rs":    modelCommandsRS,
		"src-tauri/src/models.rs":      modelsRS,
	}, nil)
	if !hasDiag(diags, "não é um #[tauri::command] nem um struct/enum") {
		t.Errorf("esperava erro de import inexistente: %v", diags)
	}
	_, diags = projectWith(t, map[string]string{
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<script>\nimport { Msg } from \"@tauri/models.rs\";\n</script><p>x</p>",
		"src-tauri/src/main.rs":        modelMain,
		"src-tauri/src/models.rs":      modelsRS,
	}, nil)
	if !hasDiag(diags, "enum com variantes que carregam dados") {
		t.Errorf("esperava motivo de enum não suportado: %v", diags)
	}
}

func TestPropWithRustStruct(t *testing.T) {
	files := func(use string) map[string]string {
		return map[string]string{
			"src/main.pierrot":             layout,
			"src/pages/home/index.pierrot": "<script>\nimport { Card } from \"../../card.pierrot\";\nimport { Usuario } from \"@tauri/models.rs\";\nlet u: Usuario;\nlet n: number = 1;\n</script>" + use,
			"src/card.pierrot":             "<script>\nimport { Usuario } from \"@tauri/models.rs\";\nlet usuario: Usuario;\n</script><h1>${usuario.nomeCompleto}</h1>",
			"src-tauri/src/main.rs":        modelMain,
			"src-tauri/src/commands.rs":    modelCommandsRS,
			"src-tauri/src/models.rs":      modelsSmallRS,
		}
	}
	if _, d := projectWith(t, files(`<Card usuario={u} />`), nil); len(d) > 0 {
		t.Errorf("prop correta: %v", d)
	}
	if _, d := projectWith(t, files(`<Card usuario={n} />`), nil); !hasDiag(d, `a prop "usuario" espera Usuario, recebeu um número`) {
		t.Errorf("esperava erro de prop: %v", d)
	}
}
