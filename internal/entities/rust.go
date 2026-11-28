package entities

// JType é um tipo que o compilador consegue provar. Kind vazio é "desconhecido":
// nunca gera erro, porque o compilador não pode afirmar que está errado.
type JType struct {
	Kind string // string, number, boolean, array, object, null, void, promise
	Elem *JType // array: tipo dos itens; promise: o que o await devolve
	Opt  bool   // Option<T> no Rust: pode ser omitido ou null

	// number
	Int, Signed bool
	Bits        int
	HasVal      bool
	Val         float64

	// Name é o tipo como o autor escreveu (u32, Vec<String>, regex), para as mensagens.
	Name string

	// Ref é o nome de um tipo próprio (struct/enum) ainda não resolvido.
	Ref string
	// Obj descreve um struct/enum do Rust (Kind object/string) ou um objeto literal.
	Obj *ObjType
	// Str é o valor de um texto literal ("Admin"), para conferir variantes de enum.
	HasStr bool
	Str    string
	// Items são os itens de uma lista literal, para conferir um por um.
	Items []JType
}

type ObjField struct {
	Key  string // nome no JSON (já com rename/rename_all do serde)
	Type JType
	Opt  bool // pode faltar (Option, default, skip_serializing_if)
}

// ObjType é um struct (Fields) ou um enum só de variantes simples (Enum).
type ObjType struct {
	Name   string
	Fields []ObjField
	Enum   []string
	// Lit: veio de um objeto literal {a: 1}; Open: tem spread ou campos que não deu
	// para ler, então campos que faltam não são erro.
	Lit, Open bool
}

// RustDef é um struct/enum com serde achado em um .rs.
type RustDef struct {
	Name        string
	Type        JType
	Unsupported string // por que o compilador não sabe usar este tipo; vazio se está tudo certo
}

// RustParam é um parâmetro de um #[tauri::command] que vem do JS (State,
// AppHandle e Window, que o Tauri injeta, não entram).
type RustParam struct {
	Name string // nome no Rust
	Key  string // chave no objeto do invoke (camelCase, ou como o rename_all mandar)
	Type JType
}

type RustCmd struct {
	Name   string
	File   string
	Params []RustParam
	Ret    JType
	// Unsupported explica por que o compilador não sabe chamar o comando
	// (rename_all exótico, padrão de desestruturação...); vazio quando está tudo certo.
	Unsupported string
}

// RustIndex é o que o pierrot leu de src-tauri/src/**/*.rs.
type RustIndex struct {
	Dir  string                // src-tauri/src (absoluto)
	Cmds map[string][]*RustCmd // por caminho absoluto do arquivo
	Defs map[string][]*RustDef // structs e enums, por caminho absoluto do arquivo
	// Registered são os nomes em generate_handler![...]; HasHandler diz se algum foi achado.
	Registered map[string]bool
	HasHandler bool
}

// RustImport é `import { Name as Local } from "@tauri/Spec"` no <script>.
type RustImport struct {
	Name  string
	Local string
	Spec  string // caminho depois de @tauri/, ex.: commands.rs
	Pos   Pos
}
