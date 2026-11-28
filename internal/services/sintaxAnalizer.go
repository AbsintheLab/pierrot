package services

import (
	"html"
	"regexp"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

var (
	reIdentPath    = regexp.MustCompile(`^[A-Za-z_$][\w$]*(\.[A-Za-z_$][\w$]*)*$`)
	reDotenvAny    = regexp.MustCompile(`get\.Dotenv\(`)
	reDotenvStrict = regexp.MustCompile(`get\.Dotenv\(\s*"[^"\\]*"\s*\)`)
)

var urlAttrs = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true,
	"xlink:href": true, "poster": true, "data": true, "cite": true,
}

var stringMeta = map[string]bool{
	"Title": true, "Description": true, "Charset": true,
	"Icon": true, "Robots": true, "Llms": true, "I18N": true, "Sitemap": true,
}

func unsafeURL(v string) bool {

	v = html.UnescapeString(v)
	var b strings.Builder
	for _, r := range v {
		if r > ' ' && r != 0x7f {
			b.WriteRune(r)
		}
	}
	s := strings.ToLower(b.String())
	i := strings.IndexAny(s, ":/?#")
	if i < 0 || s[i] != ':' {
		return false
	}
	switch s[:i] {
	case "http", "https", "mailto", "tel":
		return false
	}
	return true
}

func Analyze(p *entities.Project) []entities.Diag {
	var diags []entities.Diag
	diags = append(diags, analyzeSitemap(p)...)
	paths := make([]string, 0, len(p.Files))
	for path := range p.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	global := rustLocals(p)
	imports := resolveAllImports(p)
	for _, path := range paths {
		code := p.Files[path]
		diags = append(diags, analyzeMeta(code)...)
		ft, td := analyzeTypes(p, path, code, global, imports[path])
		diags = append(diags, td...)
		if n := len(reDotenvAny.FindAllString(code.Script, -1)); n != len(reDotenvStrict.FindAllString(code.Script, -1)) {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: `get.Dotenv só aceita uma string literal entre aspas duplas: get.Dotenv("NOME")`})
		}
		if reI18nWord.MatchString(code.Script) {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: "i18n só funciona no template (${i18n.chave}); no <script> use texto fixo"})
		}
		for _, bad := range unknownAPI(code.Script) {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: bad + " não existe (get: Path, Param, Status, Dotenv; client: Redirect; time: Sleep; tauri: Invoke)"})
		}
		walkNodes(code.Template, func(n *entities.Node) {
			exprs := []string{}
			if n.Kind == entities.NodeInterp || n.Kind == entities.NodeIf || n.Kind == entities.NodeFor {
				exprs = append(exprs, n.Text)
			}
			for _, a := range n.Attrs {
				exprs = append(exprs, a.Expr)
				for _, p := range a.Parts {
					if p.Expr {
						exprs = append(exprs, p.Text)
					}
				}
			}
			for _, x := range exprs {
				diags = append(diags, analyzeExprTypes(ft, n.Pos, x)...)
				for _, bad := range unknownAPI(x) {
					diags = append(diags, entities.Diag{Pos: n.Pos, Msg: bad + " não existe (get: Path, Param, Status, Dotenv; client: Redirect; time: Sleep; tauri: Invoke)"})
				}
			}
			diags = append(diags, analyzeI18n(p, code, n)...)
			switch n.Kind {
			case entities.NodeComponent:
				diags = append(diags, analyzeComponent(p, code, n)...)
				diags = append(diags, analyzeProps(p, code, n, ft, imports)...)
			case entities.NodeElement:
				diags = append(diags, analyzeElement(n)...)
			}
		})
	}
	return diags
}

func analyzeMeta(code *entities.CodeInput) []entities.Diag {
	var diags []entities.Diag
	at := entities.Pos{File: code.Source, Line: 1, Col: 1}
	for key, val := range code.Meta {
		switch {
		case stringMeta[key]:
			if len(val) < 2 || val[0] != '"' || val[len(val)-1] != '"' {
				diags = append(diags, entities.Diag{Pos: at, Msg: "set." + key + " só aceita uma string literal entre aspas duplas"})
			} else if key == "Sitemap" {
				if _, _, msg := sitemapSource(code); msg != "" {
					diags = append(diags, entities.Diag{Pos: at, Msg: msg})
				}
			}
		case key == "Default" || key == "Fallback":
			ok := false
			for _, imp := range code.Imports {
				ok = ok || imp.Name == val
			}
			if !ok {
				diags = append(diags, entities.Diag{Pos: at, Msg: "set." + key + "(" + val + "): " + val + " não foi importado"})
			}
		default:
			diags = append(diags, entities.Diag{Pos: at, Msg: "set." + key + " não existe"})
		}
	}
	return diags
}

func analyzeComponent(p *entities.Project, code *entities.CodeInput, n *entities.Node) []entities.Diag {
	var diags []entities.Diag
	if n.Tag == "Page" {
		if code.Source != p.Entry {
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "<Page /> só pode ser usado no layout (main.pierrot)"})
		}
		return diags
	}
	var target *entities.CodeInput
	for _, imp := range code.Imports {
		if imp.Name == n.Tag {
			target = p.Files[imp.Path]
		}
	}
	if target == nil {
		return []entities.Diag{{Pos: n.Pos, Msg: "tag <" + n.Tag + " /> não corresponde a nenhum componente importado"}}
	}
	props := map[string]bool{}
	passed := map[string]bool{}
	for _, a := range n.Attrs {
		if a.Kind != entities.AttrEvent {
			passed[a.Name] = true
		}
	}
	for _, pr := range target.Props {
		props[pr.Name] = true
		if pr.Ref && !passed[pr.Name] {
			diags = append(diags, entities.Diag{Pos: n.Pos, Msg: "<" + n.Tag + " /> precisa da prop \"" + pr.Name + "\" (Ref): passe uma variável, " + pr.Name + "={variavel}"})
		}
	}
	refs := map[string]bool{}
	for _, pr := range target.Props {
		refs[pr.Name] = pr.Ref
	}
	for _, a := range n.Attrs {
		switch {
		case props[a.Name] && refs[a.Name] && (a.Kind != entities.AttrExpr || !reIdentPath.MatchString(a.Expr)):
			diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "a prop \"" + a.Name + "\" de <" + n.Tag + " /> é Ref e precisa de uma variável: " + a.Name + "={variavel}"})
		case a.Kind == entities.AttrEvent:
			// @evento num componente é repassado ao(s) elemento(s) raiz dele
		case a.Kind == entities.AttrBind:
			diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "componentes não aceitam @" + a.Name + "; passe a variável como prop Ref"})
		case !props[a.Name]:
			diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "<" + n.Tag + " /> não declara a prop \"" + a.Name + "\" (declare com: let " + a.Name + ": tipo;)"})
		}
	}
	return diags
}

func analyzeElement(n *entities.Node) []entities.Diag {
	var diags []entities.Diag
	tag := strings.ToLower(n.Tag)
	for _, a := range n.Attrs {
		name := strings.ToLower(a.Name)
		switch a.Kind {
		case entities.AttrStatic, entities.AttrInterp, entities.AttrExpr:
			if strings.HasPrefix(name, "on") {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "atributo " + a.Name + " é JS inline e a CSP o bloqueia; use @" + strings.TrimPrefix(name, "on") + "={funcao}"})
			}
			if urlAttrs[name] && a.Kind == entities.AttrStatic && unsafeURL(a.Literal()) {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: a.Name + "=\"" + a.Literal() + "\" usa um esquema de URL bloqueado (só http, https, mailto, tel e caminhos relativos)"})
			}
			if name == "srcdoc" {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "srcdoc não é permitido (HTML dentro de atributo)"})
			}
			if a.Kind == entities.AttrExpr {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: a.Name + "={...} só vale em componentes; em tags HTML use aspas com ${...}"})
			}
		case entities.AttrEvent:
			if a.Expr == "" {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "@" + a.Name + "={} está vazio"})
			}
		case entities.AttrBind:
			if !reIdentPath.MatchString(a.Expr) {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "@bind precisa de uma variável: @bind={nome}"})
			}
			if tag != "input" && tag != "textarea" && tag != "select" {
				diags = append(diags, entities.Diag{Pos: a.Pos, Msg: "@bind só funciona em <input>, <textarea> e <select>"})
			}
		}
	}
	return diags
}

func walkNodes(nodes []*entities.Node, fn func(*entities.Node)) {
	for _, n := range nodes {
		fn(n)
		walkNodes(n.Children, fn)
		walkNodes(n.Else, fn)
	}
}

// analyzeI18n confere o uso de ${i18n.chave}: só sozinho, só como texto ou
// valor de atributo, e a chave precisa existir em todos os idiomas.
func analyzeI18n(p *entities.Project, code *entities.CodeInput, n *entities.Node) []entities.Diag {
	var diags []entities.Diag
	bad := func(pos entities.Pos, where string) {
		diags = append(diags, entities.Diag{Pos: pos, Msg: "i18n não pode ser usado " + where + "; use ${i18n.chave} sozinho no texto ou no valor de um atributo"})
	}
	key := func(pos entities.Pos, expr string) {
		if !reI18nWord.MatchString(expr) {
			return
		}
		if _, ok := i18nKeyOf(expr); !ok {
			bad(pos, "dentro de uma expressão ("+strings.TrimSpace(expr)+")")
			return
		}
		diags = append(diags, checkI18n(p, code, &entities.Node{Pos: pos}, expr)...)
	}
	switch n.Kind {
	case entities.NodeInterp:
		key(n.Pos, n.Text)
	case entities.NodeIf, entities.NodeFor:
		if reI18nWord.MatchString(n.Text) {
			bad(n.Pos, "em @if/@for")
		}
	}
	for _, a := range n.Attrs {
		switch a.Kind {
		case entities.AttrInterp:
			for _, part := range a.Parts {
				if part.Expr {
					key(a.Pos, part.Text)
				}
			}
		case entities.AttrExpr:
			key(a.Pos, a.Expr)
		case entities.AttrEvent, entities.AttrBind:
			if reI18nWord.MatchString(a.Expr) {
				bad(a.Pos, "em @"+a.Name)
			}
		}
	}
	return diags
}
