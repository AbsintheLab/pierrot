package services

import (
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func SplitScript(file, src string) (script, template string, scriptLine int, diags []entities.Diag) {
	const open, closeTag = "<script>", "</script>"
	var out strings.Builder
	rest := src
	consumed := 0
	first := true
	for {
		s := strings.Index(rest, open)
		if s < 0 {
			break
		}
		e := strings.Index(rest[s:], closeTag)
		if e < 0 {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: lineAt(src, consumed+s), Col: 1}, Msg: "<script> sem </script>"})
			break
		}
		blockStart := consumed + s
		blockEnd := consumed + s + e + len(closeTag)
		if first {
			script = src[blockStart+len(open) : blockStart+e]
			scriptLine = lineAt(src, blockStart+len(open))
			first = false
		} else {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: lineAt(src, blockStart), Col: 1}, Msg: "só pode haver um bloco <script> por arquivo"})
		}
		out.WriteString(src[consumed:blockStart])
		out.WriteString(strings.Repeat("\n", strings.Count(src[blockStart:blockEnd], "\n")))
		consumed = blockEnd
		rest = src[consumed:]
	}
	out.WriteString(src[consumed:])
	return script, out.String(), scriptLine, diags
}

// SplitStyle tira os blocos <style> do template e devolve o CSS deles. As
// quebras de linha ficam, para as posições dos erros não mudarem.
func SplitStyle(file, src string) (css []string, template string, diags []entities.Diag) {
	const open, closeTag = "<style>", "</style>"
	var out strings.Builder
	consumed := 0
	for {
		s := strings.Index(src[consumed:], open)
		if s < 0 {
			break
		}
		blockStart := consumed + s
		e := strings.Index(src[blockStart:], closeTag)
		if e < 0 {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: file, Line: lineAt(src, blockStart), Col: 1}, Msg: "<style> sem </style>"})
			break
		}
		blockEnd := blockStart + e + len(closeTag)
		if body := src[blockStart+len(open) : blockStart+e]; strings.TrimSpace(body) != "" {
			css = append(css, body)
		}
		out.WriteString(src[consumed:blockStart])
		out.WriteString(strings.Repeat("\n", strings.Count(src[blockStart:blockEnd], "\n")))
		consumed = blockEnd
	}
	out.WriteString(src[consumed:])
	return css, out.String(), diags
}

func lineAt(src string, offset int) int {
	return 1 + strings.Count(src[:offset], "\n")
}

type lexer struct {
	file  string
	src   string
	i     int
	line  int
	col   int
	toks  []entities.Token
	diags []entities.Diag

	text    strings.Builder
	textPos entities.Pos
}

func (l *lexer) pos() entities.Pos { return entities.Pos{File: l.file, Line: l.line, Col: l.col} }

func (l *lexer) errf(p entities.Pos, msg string) {
	l.diags = append(l.diags, entities.Diag{Pos: p, Msg: msg})
}

func (l *lexer) eof() bool { return l.i >= len(l.src) }

func (l *lexer) adv(n int) {
	for k := 0; k < n && l.i < len(l.src); k++ {
		if l.src[l.i] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
		l.i++
	}
}

func (l *lexer) addText(s string) {
	if l.text.Len() == 0 {
		l.textPos = l.pos()
	}
	l.text.WriteString(s)
}

func (l *lexer) flushText() {
	if l.text.Len() == 0 {
		return
	}
	l.toks = append(l.toks, entities.Token{Kind: entities.TokText, Text: l.text.String(), Pos: l.textPos})
	l.text.Reset()
}

func Tokenize(file, src string, startLine int) ([]entities.Token, []entities.Diag) {
	if startLine < 1 {
		startLine = 1
	}
	l := &lexer{file: file, src: src, line: startLine, col: 1}
	atLineStart := true

	for !l.eof() {
		if atLineStart {
			atLineStart = false

			if strings.HasPrefix(l.src[l.i:], "//") {
				l.skipLine()
				atLineStart = true
				continue
			}
			if name, args, width, ok := directiveAt(l.src[l.i:]); ok {
				l.flushText()
				l.toks = append(l.toks, entities.Token{Kind: entities.TokDirective, Name: name, Text: args, Pos: l.pos()})
				l.adv(width)
				atLineStart = true
				continue
			}
		}

		c := l.src[l.i]
		switch {
		case c == '\n':
			l.addText("\n")
			l.adv(1)
			atLineStart = true

		case strings.HasPrefix(l.src[l.i:], "<!--"):
			start := l.pos()
			end := strings.Index(l.src[l.i:], "-->")
			if end < 0 {
				l.errf(start, "comentário <!-- sem -->")
				l.adv(len(l.src) - l.i)
			} else {
				l.adv(end + 3)
			}

		case c == '<' && l.i+1 < len(l.src) && isLetter(l.src[l.i+1]):
			l.flushText()
			l.tag()

		case c == '<' && strings.HasPrefix(l.src[l.i:], "</") && l.i+2 < len(l.src) && isLetter(l.src[l.i+2]):
			l.flushText()
			l.closeTag()

		case c == '$' && l.i+1 < len(l.src) && l.src[l.i+1] == '{':
			l.interp()

		default:

			l.addText(l.src[l.i : l.i+1])
			l.adv(1)
		}
	}
	l.flushText()
	return l.toks, l.diags
}

func (l *lexer) skipLine() {
	n := strings.IndexByte(l.src[l.i:], '\n')
	if n < 0 {
		l.adv(len(l.src) - l.i)
		return
	}
	l.adv(n + 1)
}

func directiveAt(s string) (name, args string, width int, ok bool) {
	j := 0
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j >= len(s) || s[j] != '@' {
		return
	}
	lineEnd := strings.IndexByte(s[j:], '\n')
	var line string
	if lineEnd < 0 {
		line = s[j:]
		width = len(s)
	} else {
		line = s[j : j+lineEnd]
		width = j + lineEnd + 1
	}
	line = strings.TrimRight(line, "\r")
	for _, d := range []string{"endif", "end", "else", "if", "for", "break"} {
		rest, found := strings.CutPrefix(line, "@"+d)
		if !found {
			continue
		}
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue
		}
		return d, strings.TrimSpace(rest), width, true
	}
	return
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isNameChar(c byte) bool {
	return isLetter(c) || c >= '0' && c <= '9' || c == '-' || c == '_' || c == ':' || c == '.'
}

func (l *lexer) interp() {
	start := l.pos()
	end := matchBrace(l.src, l.i+1)
	if end < 0 {
		l.errf(start, "${ sem } correspondente")
		l.addText("${")
		l.adv(2)
		return
	}
	l.flushText()
	l.toks = append(l.toks, entities.Token{Kind: entities.TokInterp, Text: l.src[l.i+2 : end], Pos: start})
	l.adv(end + 1 - l.i)
}

func (l *lexer) closeTag() {
	start := l.pos()
	l.adv(2)
	n := l.i
	for n < len(l.src) && isNameChar(l.src[n]) {
		n++
	}
	name := l.src[l.i:n]
	l.adv(n - l.i)
	for !l.eof() && l.src[l.i] != '>' {
		l.adv(1)
	}
	l.adv(1)
	l.toks = append(l.toks, entities.Token{Kind: entities.TokClose, Name: name, Pos: start})
}

func (l *lexer) skipSpaces() {
	for !l.eof() && (l.src[l.i] == ' ' || l.src[l.i] == '\t' || l.src[l.i] == '\n' || l.src[l.i] == '\r') {
		l.adv(1)
	}
}

func (l *lexer) tag() {
	start := l.pos()
	l.adv(1)
	n := l.i
	for n < len(l.src) && isNameChar(l.src[n]) {
		n++
	}
	name := l.src[l.i:n]
	l.adv(n - l.i)

	tok := entities.Token{Kind: entities.TokOpen, Name: name, Pos: start}
	for {
		l.skipSpaces()
		if l.eof() {
			l.errf(start, "tag <"+name+" sem > de fechamento")
			break
		}
		if strings.HasPrefix(l.src[l.i:], "/>") {
			tok.SelfClosing = true
			l.adv(2)
			break
		}
		if l.src[l.i] == '>' {
			l.adv(1)
			break
		}
		attr, ok := l.attr()
		if !ok {
			l.adv(1)
			continue
		}
		tok.Attrs = append(tok.Attrs, attr)
	}
	l.toks = append(l.toks, tok)

	lower := strings.ToLower(name)
	if (lower == "script" || lower == "style") && !tok.SelfClosing {
		if lower == "style" {
			l.errf(start, "<style> com atributos não é permitido (bloqueado pela CSP); use <style> sem atributos ou import \"./arquivo.css\" no <script>")
		} else {
			l.errf(start, "<script> dentro do template não é permitido (bloqueado pela CSP); use import \"./arquivo\" no <script>")
		}
		if end := strings.Index(strings.ToLower(l.src[l.i:]), "</"+lower); end >= 0 {
			l.adv(end)
		}
	}
}

func (l *lexer) attr() (entities.Attr, bool) {
	start := l.pos()
	n := l.i
	for n < len(l.src) {
		c := l.src[n]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '=' || c == '>' || c == '/' {
			break
		}
		n++
	}
	name := l.src[l.i:n]
	if name == "" {
		return entities.Attr{}, false
	}
	l.adv(n - l.i)

	attr := entities.Attr{Name: name, Pos: start}
	hadValue := false

	si, sline, scol := l.i, l.line, l.col
	l.skipSpaces()
	if !l.eof() && l.src[l.i] == '=' {
		l.adv(1)
		l.skipSpaces()
		hadValue = true
	} else {
		l.i, l.line, l.col = si, sline, scol
	}

	isEvent := strings.HasPrefix(name, "@")
	if isEvent {
		attr.Name = name[1:]
		if attr.Name == "bind" {
			attr.Kind = entities.AttrBind
		} else {
			// @onClick vale o mesmo que @click (o nome do evento não leva o "on")
			if n := attr.Name; len(n) > 2 && n[:2] == "on" && n[2] >= 'A' && n[2] <= 'Z' {
				attr.Name = strings.ToLower(n[2:])
			}
			attr.Kind = entities.AttrEvent
		}
	}

	if !hadValue {
		if isEvent {
			l.errf(start, "@"+attr.Name+" precisa de um valor: @"+attr.Name+"={...}")
		}
		return attr, true
	}
	if l.eof() {
		return attr, true
	}

	switch c := l.src[l.i]; c {
	case '{':
		end := matchBrace(l.src, l.i)
		if end < 0 {
			l.errf(start, "{ sem } no atributo "+name)
			l.adv(len(l.src) - l.i)
			return attr, true
		}
		attr.Expr = strings.TrimSpace(l.src[l.i+1 : end])
		if !isEvent {
			attr.Kind = entities.AttrExpr
		}
		l.adv(end + 1 - l.i)
	case '"', '\'':
		end := closingQuote(l.src, l.i)
		if end < 0 {
			l.errf(start, "aspas sem fechamento no atributo "+name)
			l.adv(len(l.src) - l.i)
			return attr, true
		}
		raw := l.src[l.i+1 : end]
		l.adv(end + 1 - l.i)
		if isEvent {
			l.errf(start, "@"+attr.Name+" usa chaves: @"+attr.Name+"={...}")
			return attr, true
		}
		attr.Parts = splitParts(raw)
		attr.Kind = entities.AttrStatic
		for _, p := range attr.Parts {
			if p.Expr {
				attr.Kind = entities.AttrInterp
			}
		}
	default:
		n := l.i
		for n < len(l.src) && !strings.ContainsRune(" \t\r\n>", rune(l.src[n])) && !strings.HasPrefix(l.src[n:], "/>") {
			n++
		}
		raw := l.src[l.i:n]
		if strings.Contains(raw, "${") {
			l.errf(start, name+"="+raw+" precisa de aspas para usar ${...}: "+name+"=\""+raw+"\"")
		}
		attr.Parts = []entities.Part{{Text: raw}}
		l.adv(n - l.i)
	}
	return attr, true
}

func splitParts(s string) []entities.Part {
	var parts []entities.Part
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			break
		}
		end := matchBrace(s, i+1)
		if end < 0 {
			break
		}
		if i > 0 {
			parts = append(parts, entities.Part{Text: s[:i]})
		}
		parts = append(parts, entities.Part{Expr: true, Text: strings.TrimSpace(s[i+2 : end])})
		s = s[end+1:]
	}
	if s != "" || len(parts) == 0 {
		parts = append(parts, entities.Part{Text: s})
	}
	return parts
}

func closingQuote(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		if s[j] == q {
			return j
		}
		if s[j] == '$' && j+1 < len(s) && s[j+1] == '{' {
			if end := matchBrace(s, j+1); end >= 0 {
				j = end
			}
		}
	}
	return -1
}

func matchBrace(s string, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		switch s[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j
			}
		case '"', '\'', '`':
			end := skipJSString(s, j)
			if end < 0 {
				return -1
			}
			j = end
		}
	}
	return -1
}

func skipJSString(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == q:
			return j
		case q == '`' && s[j] == '$' && j+1 < len(s) && s[j+1] == '{':
			end := matchBrace(s, j+1)
			if end < 0 {
				return -1
			}
			j = end
		}
	}
	return -1
}
