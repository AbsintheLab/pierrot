package services

import (
	"strings"
	"testing"
)

const sampleRust = `
use tauri::State;
// #[tauri::command] fn comentado(a: String) {}
/* #[tauri::command] fn bloco(a: String) {} */
const S: &str = "#[tauri::command] fn dentro_de_string(a: u8) {}";

#[tauri::command]
pub fn ola(nome: String, vezes: u32) -> String { format!("{nome}").repeat(vezes as usize) }

#[tauri::command(rename_all = "snake_case")]
pub async fn ler_arquivo<'a>(
    caminho_do_arquivo: &'a str,
    limite: Option<usize>,
    estado: State<'_, Db>,
    app: tauri::AppHandle,
) -> Result<Vec<String>, String> {
    Ok(vec![])
}

#[tauri::command]
#[allow(dead_code)]
pub(crate) fn lista(itens: Vec<f64>, mapa: std::collections::HashMap<String, i32>, par: (u8, u8)) {}

#[command]
fn com_where<T>(x: T) -> T where T: Clone { x }

#[tauri::command]
fn desestrutura((a, b): (i32, i32)) {}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            ola,
            commands::ler_arquivo, // comentário
            lista,
        ])
        .run(tauri::generate_context!())
        .unwrap();
}
`

func TestParseRust(t *testing.T) {
	cmds, handlers, _ := parseRust(sampleRust, "main.rs")
	got := map[string]int{}
	for _, c := range cmds {
		got[c.Name]++
	}
	for _, want := range []string{"ola", "ler_arquivo", "lista", "com_where", "desestrutura"} {
		if got[want] != 1 {
			t.Errorf("comando %s: achei %d vezes", want, got[want])
		}
	}
	for _, bad := range []string{"comentado", "bloco", "dentro_de_string"} {
		if got[bad] != 0 {
			t.Errorf("%s está em comentário/string e não deveria contar", bad)
		}
	}
	if strings.Join(handlers, ",") != ",ola,ler_arquivo,lista" {
		t.Errorf("generate_handler: %v", handlers)
	}

	byName := map[string]string{}
	for _, c := range cmds {
		var ps []string
		for _, p := range c.Params {
			ps = append(ps, p.Key+":"+p.Type.Name)
		}
		byName[c.Name] = strings.Join(ps, "|") + " -> " + c.Ret.Name
	}
	if want := "nome:String|vezes:u32 -> String"; byName["ola"] != want {
		t.Errorf("ola = %q", byName["ola"])
	}
	// State e AppHandle são injetados; snake_case mantém o nome; Result<T,E> vira T
	if want := "caminho_do_arquivo:&'a str|limite:Option<usize> -> Result<Vec<String>, String>"; byName["ler_arquivo"] != want {
		t.Errorf("ler_arquivo = %q", byName["ler_arquivo"])
	}
	for _, c := range cmds {
		switch c.Name {
		case "ler_arquivo":
			if !c.Params[1].Type.Opt || c.Ret.Kind != "array" || c.Ret.Elem.Kind != "string" {
				t.Errorf("tipos de ler_arquivo: %+v ret=%+v", c.Params, c.Ret)
			}
		case "lista":
			if len(c.Params) != 3 || c.Params[0].Type.Kind != "array" || c.Params[1].Type.Kind != "object" || c.Params[2].Type.Kind != "array" {
				t.Errorf("tipos de lista: %+v", c.Params)
			}
			if c.Ret.Kind != "void" {
				t.Errorf("lista sem retorno deveria ser void: %+v", c.Ret)
			}
		case "desestrutura":
			if c.Unsupported == "" {
				t.Error("padrão de desestruturação deveria ficar como não suportado")
			}
		}
	}
}

func TestRustToJ(t *testing.T) {
	for in, want := range map[string]string{
		"String": "string", "&str": "string", "&'a mut str": "string", "PathBuf": "string",
		"bool": "boolean", "f64": "number", "u8": "number", "Vec<u8>": "array", "[i32; 4]": "array",
		"Option<String>": "string", "Result<u32, String>": "number", "()": "void", "MinhaStruct": "",
	} {
		if got := rustToJ(in).Kind; got != want {
			t.Errorf("rustToJ(%q) = %q, quero %q", in, got, want)
		}
	}
	if j := rustToJ("u8"); !j.Int || j.Signed || j.Bits != 8 {
		t.Errorf("u8: %+v", j)
	}
}
