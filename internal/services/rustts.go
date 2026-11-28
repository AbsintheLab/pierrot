package services

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// RustTSExport é um nome que um módulo @tauri/x.rs exporta, para o autocompletar do editor.
type RustTSExport struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // function | type
	Detail string `json:"detail"`
}

// RustTS são as declarações TypeScript dos .rs do projeto, para o editor.
type RustTS struct {
	// Files: caminho relativo do .ts (commands.ts, sub/x.ts) → código. _types.ts tem os structs e enums.
	Files map[string]string `json:"files"`
	// Modules: caminho do .rs (commands.rs) → o que ele exporta.
	Modules map[string][]RustTSExport `json:"modules"`
}

var tsReserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields("break case catch class const continue debugger default delete do else enum export extends false finally for function if import in instanceof new null return super switch this throw true try typeof var void while with yield let static await async") {
		tsReserved[w] = true
	}
}

var reTSIdent = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)

// LoadRustIndex lê os .rs de src-tauri/src do projeto (nil se a pasta não existe).
func LoadRustIndex(root string) *entities.RustIndex { return loadRust(root) }

func tsType(t entities.JType, prefix string) string {
	var s string
	switch {
	case t.Obj != nil && t.Obj.Name != "" && !t.Obj.Lit:
		s = prefix + t.Obj.Name
	case t.Kind == "string":
		s = "string"
	case t.Kind == "number":
		s = "number"
	case t.Kind == "boolean":
		s = "boolean"
	case t.Kind == "void":
		s = "void"
	case t.Kind == "array":
		el := "any"
		if t.Elem != nil {
			el = tsType(*t.Elem, prefix)
		}
		if strings.ContainsAny(el, " |") {
			el = "(" + el + ")"
		}
		s = el + "[]"
	case t.Kind == "object":
		s = "Record<string, any>"
	default:
		s = "any"
	}
	if t.Opt && s != "any" && s != "void" {
		s += " | null"
	}
	return s
}

func tsKey(k string) string {
	if reTSIdent.MatchString(k) {
		return k
	}
	b, _ := json.Marshal(k)
	return string(b)
}

func tsParamName(n string) string {
	if tsReserved[n] {
		return "_" + n
	}
	return n
}

// tsFunction: export declare function ola(nome: string, vezes: number): Promise<string>;
func tsFunction(c *entities.RustCmd, prefix string) (decl, sig string) {
	// Option no meio da lista não pode virar "?": só os finais ficam opcionais
	trailing := len(c.Params)
	for trailing > 0 && c.Params[trailing-1].Type.Opt {
		trailing--
	}
	parts := make([]string, len(c.Params))
	for i, p := range c.Params {
		q := ""
		if i >= trailing {
			q = "?"
		}
		parts[i] = tsParamName(p.Name) + q + ": " + tsType(p.Type, prefix)
	}
	ret := tsType(c.Ret, prefix)
	sig = "(" + strings.Join(parts, ", ") + "): Promise<" + ret + ">"
	return "export declare function " + c.Name + sig + ";", sig
}

// BuildRustTS gera as declarações TypeScript de todos os comandos e tipos do índice.
func BuildRustTS(idx *entities.RustIndex) RustTS {
	out := RustTS{Files: map[string]string{}, Modules: map[string][]RustTSExport{}}
	if idx == nil {
		return out
	}
	files := make([]string, 0, len(idx.Cmds))
	for f := range idx.Cmds {
		files = append(files, f)
	}
	sort.Strings(files)

	count := map[string]int{}
	for _, f := range files {
		for _, d := range idx.Defs[f] {
			count[d.Name]++
		}
	}
	var types strings.Builder
	types.WriteString("// gerado pelo pierrot a partir de src-tauri/src; não edite\n")
	for _, f := range files {
		for _, d := range idx.Defs[f] {
			if d.Unsupported != "" || count[d.Name] != 1 {
				continue
			}
			switch {
			case d.Type.Obj != nil && d.Type.Obj.Enum != nil:
				vs := make([]string, len(d.Type.Obj.Enum))
				for i, v := range d.Type.Obj.Enum {
					b, _ := json.Marshal(v)
					vs[i] = string(b)
				}
				if len(vs) == 0 {
					vs = []string{"never"}
				}
				fmt.Fprintf(&types, "export type %s = %s;\n", d.Name, strings.Join(vs, " | "))
			case d.Type.Obj != nil:
				fmt.Fprintf(&types, "export interface %s {\n", d.Name)
				for _, fl := range d.Type.Obj.Fields {
					q := ""
					if fl.Opt {
						q = "?"
					}
					fmt.Fprintf(&types, "  %s%s: %s;\n", tsKey(fl.Key), q, tsType(fl.Type, ""))
				}
				types.WriteString("}\n")
			default:
				fmt.Fprintf(&types, "export type %s = %s;\n", d.Name, tsType(d.Type, ""))
			}
		}
	}
	out.Files["_types.ts"] = types.String()

	for _, f := range files {
		rel, err := filepath.Rel(idx.Dir, f)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		var b strings.Builder
		up := strings.Repeat("../", strings.Count(rel, "/"))
		fmt.Fprintf(&b, "import type * as T from \"%s_types\";\n", "./"+up)
		var exports []RustTSExport
		var reexport []string
		for _, d := range idx.Defs[f] {
			if d.Unsupported == "" && count[d.Name] == 1 {
				reexport = append(reexport, d.Name)
				exports = append(exports, RustTSExport{Name: d.Name, Kind: "type", Detail: "tipo do Rust"})
			}
		}
		if len(reexport) > 0 {
			fmt.Fprintf(&b, "export type { %s } from \"%s_types\";\n", strings.Join(reexport, ", "), "./"+up)
		}
		for _, c := range idx.Cmds[f] {
			if c.Unsupported != "" {
				continue
			}
			decl, _ := tsFunction(c, "T.")
			b.WriteString(decl + "\n")
			_, shortSig := tsFunction(c, "")
			exports = append(exports, RustTSExport{Name: c.Name, Kind: "function", Detail: shortSig})
		}
		out.Files[strings.TrimSuffix(rel, ".rs")+".ts"] = b.String()
		out.Modules[rel] = exports
	}
	return out
}
