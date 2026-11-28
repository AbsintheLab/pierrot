package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBuildRustTS(t *testing.T) {
	root := writeProject(t, map[string]string{
		"src-tauri/src/main.rs":     mainRS,
		"src-tauri/src/commands.rs": modelCommandsRS + "\n#[tauri::command]\npub fn tudo(a: String, lista: Vec<Option<u8>>, b: Option<u32>, c: Option<String>) -> Option<Usuario> { None }\n#[tauri::command]\npub fn meio(a: Option<u32>, b: String) {}\n",
		"src-tauri/src/models.rs":   modelsSmallRS,
	})
	ts := BuildRustTS(LoadRustIndex(root))

	types := ts.Files["_types.ts"]
	for _, want := range []string{
		"export interface Usuario {",
		"  id: number;",
		"  nomeCompleto: string;",
		"  email?: string | null;",
		"  papel: Papel;",
		`export type Papel = "admin" | "membro";`,
	} {
		if !strings.Contains(types, want) {
			t.Errorf("_types.ts sem %q:\n%s", want, types)
		}
	}
	cmds := ts.Files["commands.ts"]
	for _, want := range []string{
		`import type * as T from "./_types";`,
		"export declare function buscar(id: number): Promise<T.Usuario>;",
		"export declare function salvar(usuario: T.Usuario): Promise<number>;",
		"export declare function listar(): Promise<T.Usuario[]>;",
		"export declare function mudar(papel: T.Papel, id: number): Promise<void>;",
		// só os Option do final viram "?"; um no meio fica "number | null"
		"export declare function tudo(a: string, lista: (number | null)[], b?: number | null, c?: string | null): Promise<T.Usuario | null>;",
		"export declare function meio(a: number | null, b: string): Promise<void>;",
	} {
		if !strings.Contains(cmds, want) {
			t.Errorf("commands.ts sem %q:\n%s", want, cmds)
		}
	}
	if !strings.Contains(ts.Files["models.ts"], `export type { Usuario, Papel } from "./_types";`) && !strings.Contains(ts.Files["models.ts"], `export type { Papel, Usuario } from "./_types";`) {
		t.Errorf("models.ts não reexporta os tipos:\n%s", ts.Files["models.ts"])
	}
	var names []string
	for _, e := range ts.Modules["commands.rs"] {
		names = append(names, e.Name+":"+e.Kind)
	}
	if got := strings.Join(names, ","); !strings.Contains(got, "buscar:function") || !strings.Contains(got, "tudo:function") {
		t.Errorf("módulo commands.rs: %s", got)
	}
}

func TestBuildRustTSNoRust(t *testing.T) {
	if ts := BuildRustTS(LoadRustIndex(t.TempDir())); len(ts.Files) != 0 {
		t.Errorf("sem src-tauri não há declarações: %v", ts.Files)
	}
}

// O editor manda o texto não salvo: a análise do projeto tem que usá-lo, e só devolver erros do arquivo.
func TestCheckInProject(t *testing.T) {
	root := writeProject(t, map[string]string{
		"settings.json":                `{"dev":{"entry":"./src/main.pierrot"}}`,
		"src/main.pierrot":             layout,
		"src/pages/home/index.pierrot": "<p>disco</p>",
		"src-tauri/src/main.rs":        modelMain,
		"src-tauri/src/commands.rs":    modelCommandsRS,
		"src-tauri/src/models.rs":      modelsSmallRS,
	})
	page := filepath.Join(root, "src/pages/home/index.pierrot")
	bad := "<script>\nimport { buscar } from \"@tauri/commands.rs\";\nasync function f() {\n    await buscar(\"x\");\n}\n</script><p>x</p>"
	diags, ok := CheckInProject(page, []byte(bad))
	if !ok {
		t.Fatal("o arquivo está no projeto")
	}
	if !hasDiag(diags, "buscar(id): esperado u32, recebeu um texto") {
		t.Errorf("faltou o erro de tipo no texto do editor: %v", diags)
	}
	for _, d := range diags {
		if filepath.Clean(d.Pos.File) != page {
			t.Errorf("só deveria vir erro do arquivo aberto: %v", d)
		}
	}
	good := "<script>\nimport { buscar } from \"@tauri/commands.rs\";\nasync function f() {\n    await buscar(1);\n}\n</script><p>x</p>"
	if diags, _ := CheckInProject(page, []byte(good)); len(diags) > 0 {
		t.Errorf("texto correto não deveria dar erro: %v", diags)
	}
	if _, ok := CheckInProject(filepath.Join(root, "solto.pierrot"), []byte("<p>x</p>")); ok {
		t.Error("arquivo que o main.pierrot não alcança não é analisado")
	}
	if _, ok := CheckInProject(filepath.Join(t.TempDir(), "x.pierrot"), []byte("<p>x</p>")); ok {
		t.Error("fora de um projeto não há análise")
	}
}
