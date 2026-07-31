package compiler

import (
	"fmt"
	"strings"
)

// ProcessTSChunk resolve, num arquivo .ts/.js importado por um .pierrot,
// export/import de nível de módulo: declarações exportadas (function, const,
// let, var, class, interface, type...) perdem o "export " e viram idênticas
// ao que já funciona hoje sem export (tudo cai no mesmo escopo global do
// script clássico da página — não há bundler real nem module scope, então
// não há binding de import pra resolver, só remover a sintaxe). Import de
// outro .ts/.js do projeto (bare ou nomeado) tem a linha removida e o
// caminho devolvido em imports, para o caller incluir esse arquivo como seu
// próprio chunk antes deste. Formas que não têm como virar identificador
// global sem module real (default anônimo, import * as ns, alias "as",
// re-export "export {x} from", specifier não-relativo) viram erro em vez de
// quebrar silenciosamente no browser.
func ProcessTSChunk(code string) (out string, imports []string, errs []string) {
	var keep []string
	inTemplate, inComment := false, false
	for line := range strings.SplitSeq(code, "\n") {
		if inTemplate || inComment {
			keep = append(keep, line)
			inTemplate, inComment = scanLineState(line, inTemplate, inComment)
			continue
		}

		t := strings.TrimSpace(line)
		act, replacement, imp, errMsg := classifyLine(t)
		switch act {
		case actDrop:
			if imp != "" {
				imports = append(imports, imp)
			}
		case actError:
			errs = append(errs, errMsg)
		case actReplace:
			keep = append(keep, replacement)
			inTemplate, inComment = scanLineState(replacement, inTemplate, inComment)
		default: // actKeep
			keep = append(keep, line)
			inTemplate, inComment = scanLineState(line, inTemplate, inComment)
		}
	}
	return strings.Join(keep, "\n"), imports, errs
}

// scanLineState atualiza um heurístico simples de "estamos dentro de um
// template literal multi-linha / comentário de bloco?" pra não confundir um
// "export"/"import" que é conteúdo literal de string/comentário com uma
// declaração de verdade. Não é um lexer completo (não escapa crase nem
// entende ${} aninhado) — mesmo nível de tolerância que scan.go já assume
// pra get.Dotenv(...) dentro de string.
func scanLineState(line string, inTemplate, inComment bool) (bool, bool) {
	if strings.Count(line, "`")%2 == 1 {
		inTemplate = !inTemplate
	}
	if inTemplate {
		return inTemplate, inComment
	}
	if inComment {
		if strings.Contains(line, "*/") {
			inComment = false
		}
		return inTemplate, inComment
	}
	if idx := strings.LastIndex(line, "/*"); idx >= 0 && !strings.Contains(line[idx:], "*/") {
		inComment = true
	}
	return inTemplate, inComment
}

type lineAction int

const (
	actKeep    lineAction = iota // mantém a linha original
	actReplace                   // mantém, mas com replacement no lugar do original
	actDrop                      // remove a linha (import resolvido ou virou no-op)
	actError                     // remove a linha e gera erro de compilação
)

// classifyLine decide o que fazer com uma linha de top-level de um chunk
// .ts/.js: import (bare, nomeado, type), export (declaração, default
// nomeado, lista, re-export) ou nenhum dos dois (mantém como está)
func classifyLine(t string) (act lineAction, replacement, imp, errMsg string) {
	if path, ok := parseFileImport(t); ok {
		if isRelativeTSorJS(path) {
			return actDrop, "", path, ""
		}
		return actError, "", "", fmt.Sprintf("import %q: só são suportados imports relativos (./ ou ../) de arquivos .ts ou .js", path)
	}
	if rest, ok := cutKeyword(t, "import"); ok {
		a, i, e := classifyImportRest(t, rest)
		return a, "", i, e
	}
	if rest, ok := cutKeyword(t, "export"); ok {
		a, r, e := classifyExportRest(rest)
		return a, r, "", e
	}
	return actKeep, "", "", ""
}

// classifyImportRest trata o que vem depois de "import " (t é a linha
// inteira, só pra mensagem de erro)
func classifyImportRest(t, rest string) (act lineAction, imp, errMsg string) {
	if _, ok := cutKeyword(rest, "type"); ok {
		// import type {...} / import type X: erasado pelo loader TS, não
		// existe em runtime, não precisa puxar o arquivo
		return actDrop, "", ""
	}
	switch {
	case strings.HasPrefix(rest, "*"):
		return actError, "", fmt.Sprintf("import: %q — import * as namespace não é suportado, use import nomeado ({ nome })", t)
	case strings.HasPrefix(rest, "{"):
		path, aliased, ok := parseTSNamedImport(rest)
		switch {
		case !ok:
			return actError, "", fmt.Sprintf("import: forma de import não reconhecida: %q", t)
		case aliased:
			return actError, "", fmt.Sprintf("import %q: import com alias (\"as\") não é suportado", path)
		case !isRelativeTSorJS(path):
			return actError, "", fmt.Sprintf("import %q: só são suportados imports relativos (./ ou ../) de arquivos .ts ou .js", path)
		default:
			return actDrop, path, ""
		}
	default:
		return actError, "", fmt.Sprintf("import: %q — import default de valor não é suportado, use import nomeado ({ nome })", t)
	}
}

// classifyExportRest trata o que vem depois de "export "
func classifyExportRest(rest string) (act lineAction, replacement, errMsg string) {
	if r2, ok := cutKeyword(rest, "default"); ok {
		if matchNamedFunctionOrClass(r2) {
			return actReplace, r2, ""
		}
		return actError, "", "export default: exportação anônima não é suportada, dê um nome à função ou classe"
	}
	switch {
	case strings.HasPrefix(rest, "{"):
		close := strings.IndexByte(rest, '}')
		if close < 0 {
			return actError, "", "export: forma de export não reconhecida"
		}
		inner := rest[1:close]
		trailer := strings.TrimSpace(rest[close+1:])
		switch {
		case strings.HasPrefix(trailer, "from"):
			return actError, "", "export {...} from: re-export não é suportado, importe e re-exporte manualmente"
		case strings.Contains(inner, " as "):
			return actError, "", "export { ... as ... }: export com alias não é suportado"
		default:
			// nomes já são declaração própria do arquivo em outro lugar;
			// a lista em si não precisa existir no bundle final
			return actDrop, "", ""
		}
	case strings.HasPrefix(rest, "*"):
		return actError, "", "export * from: re-export não é suportado"
	default:
		// function/async function/const/let/var/class/interface/type/enum/
		// declare/namespace/abstract class...: só perde o "export ", o
		// resto já é idêntico ao que funciona hoje sem export (interface e
		// type são erasados pelo loader TS de qualquer forma)
		return actReplace, rest, ""
	}
}

// isRelativeTSorJS exige caminho relativo (./ ou ../) de arquivo .ts/.js:
// só isso pode ser resolvido dentro do projeto (pacote npm não existe aqui)
func isRelativeTSorJS(path string) bool {
	if !strings.HasPrefix(path, "./") && !strings.HasPrefix(path, "../") {
		return false
	}
	return strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".js")
}

// parseTSNamedImport casa `{ a, b } from "path";` (rest já começa em "{",
// sem o "import "). Não precisa devolver os nomes: uma vez que o chunk do
// arquivo importado entra no bundle, os nomes já existem como globais —
// só interessa saber se path é válido e se tem alias (não suportado)
func parseTSNamedImport(rest string) (path string, aliased, ok bool) {
	close := strings.IndexByte(rest, '}')
	if close < 0 {
		return "", false, false
	}
	inner := rest[1:close]
	aliased = strings.Contains(inner, " as ")
	tail, fromOK := cutKeyword(strings.TrimSpace(rest[close+1:]), "from")
	if !fromOK || len(tail) < 2 || tail[0] != '"' {
		return "", false, false
	}
	end := strings.IndexByte(tail[1:], '"')
	if end < 0 {
		return "", false, false
	}
	path = tail[1 : 1+end]
	if !trailerOK(tail[end+2:]) {
		return "", false, false
	}
	return path, aliased, true
}

// matchNamedFunctionOrClass informa se s (o que vem depois de "export
// default ") é uma function/class NOMEADA — só essas podem virar
// identificador global; valor, arrow function e function/class anônima não
func matchNamedFunctionOrClass(s string) bool {
	s = strings.TrimSpace(s)
	if r, ok := strings.CutPrefix(s, "async"); ok && (r == "" || isSpaceByte(r[0])) {
		s = strings.TrimSpace(r)
	}
	switch {
	case strings.HasPrefix(s, "function*"):
		s = strings.TrimSpace(s[len("function*"):])
	case strings.HasPrefix(s, "function "):
		s = strings.TrimSpace(s[len("function"):])
	case strings.HasPrefix(s, "class "):
		s = strings.TrimSpace(s[len("class"):])
	default:
		return false
	}
	return s != "" && (isAlpha(s[0]) || s[0] == '_' || s[0] == '$')
}
