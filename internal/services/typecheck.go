package services

import (
	"fmt"
	"regexp"
	"sort"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// rustLocals junta as funções Rust importadas por todos os arquivos do projeto.
// Conflitos (mesmo nome, destinos diferentes) já viram erro na análise.
func rustLocals(p *entities.Project) map[string]*entities.RustCmd {
	out := map[string]*entities.RustCmd{}
	paths := make([]string, 0, len(p.Files))
	for path := range p.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		locals, _, _ := resolveRustImports(p.Rust, p.Files[path].RustImports)
		for n, c := range locals {
			if _, ok := out[n]; !ok {
				out[n] = c
			}
		}
	}
	return out
}

// fileTypes é o ambiente de tipos e as funções Rust de um arquivo.
type fileTypes struct {
	env    *typeEnv
	locals map[string]*entities.RustCmd
	types  map[string]jt // structs/enums importados de @tauri/x.rs
}

// fileImports são as funções e tipos Rust que cada arquivo importa (resolvidos de antemão,
// porque as props de um componente usam os tipos importados pelo próprio componente).
type fileImports struct {
	locals map[string]*entities.RustCmd
	types  map[string]jt
	diags  []entities.Diag
}

func resolveAllImports(p *entities.Project) map[string]*fileImports {
	out := map[string]*fileImports{}
	for path, code := range p.Files {
		l, t, d := resolveRustImports(p.Rust, code.RustImports)
		out[path] = &fileImports{locals: l, types: t, diags: d}
	}
	return out
}

// analyzeTypes confere o <script> de um arquivo: imports de @tauri, chamadas de
// funções Rust, variáveis anotadas e atribuições a elas.
func analyzeTypes(p *entities.Project, path string, code *entities.CodeInput, global map[string]*entities.RustCmd, imp *fileImports) (*fileTypes, []entities.Diag) {
	at := entities.Pos{File: path, Line: 1, Col: 1}
	locals, diags := imp.locals, append([]entities.Diag{}, imp.diags...)
	for n, c := range locals {
		if g, ok := global[n]; ok && g != c {
			diags = append(diags, entities.Diag{Pos: at, Msg: n + " é importado de lugares diferentes em arquivos do projeto; use `as` para dar outro nome"})
		}
		if regexp.MustCompile(`\b(?:function|let|const|var|class)\s+` + regexp.QuoteMeta(n) + `\b`).MatchString(code.Script) {
			diags = append(diags, entities.Diag{Pos: at, Msg: n + " já existe neste arquivo (é importado de @tauri); use `as` para dar outro nome"})
		}
	}
	env := buildEnv(code.Script, code.Props, locals, imp.types)
	for _, m := range env.issues {
		diags = append(diags, entities.Diag{Pos: at, Msg: m})
	}
	for _, m := range checkRustCalls(code.Script, env, locals) {
		diags = append(diags, entities.Diag{Pos: at, Msg: m})
	}
	return &fileTypes{env: env, locals: locals, types: imp.types}, diags
}

// analyzeExprTypes confere as chamadas Rust de uma expressão do template.
func analyzeExprTypes(ft *fileTypes, pos entities.Pos, expr string) []entities.Diag {
	var diags []entities.Diag
	for _, m := range checkRustCalls(expr, ft.env, ft.locals) {
		diags = append(diags, entities.Diag{Pos: pos, Msg: m})
	}
	_, errs := inferExprFull(expr, ft.env.vars, ft.locals)
	for _, m := range errs {
		diags = append(diags, entities.Diag{Pos: pos, Msg: m})
	}
	return diags
}

// analyzeProps confere o tipo do que é passado a uma prop declarada com tipo
// (let titulo: string;). Só expressões {x}: textos fixos e Ref ficam de fora.
func analyzeProps(p *entities.Project, code *entities.CodeInput, n *entities.Node, ft *fileTypes, all map[string]*fileImports) []entities.Diag {
	var target *entities.CodeInput
	var targetTypes map[string]jt
	for _, imp := range code.Imports {
		if imp.Name == n.Tag {
			target = p.Files[imp.Path]
			if fi := all[imp.Path]; fi != nil {
				targetTypes = fi.types
			}
		}
	}
	if target == nil {
		return nil
	}
	var diags []entities.Diag
	for _, a := range n.Attrs {
		if a.Kind != entities.AttrExpr {
			continue
		}
		for _, pr := range target.Props {
			if pr.Name != a.Name || pr.Ref || pr.Type == "" {
				continue
			}
			want := parseTSType(pr.Type, targetTypes)
			have, errs := inferExprFull(a.Expr, ft.env.vars, ft.locals)
			for _, m := range errs {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: m})
			}
			if why := compat(have, want); why != "" {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: fmt.Sprintf("<%s />: a prop \"%s\" espera %s, recebeu %s", n.Tag, a.Name, typeLabel(want), why)})
			}
		}
	}
	return diags
}
