package compiler

import (
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// SplitScript separates the <script> block from the rest of a .pierrot file.
// It returns the script, the remaining template and the line where the script
// starts, so errors inside the script can point at the real line. The block
// is replaced by as many newlines as it spanned, which keeps every position of
// the template on its original line. A file has at most one script block: a
// second one, or a <script> without </script>, is reported. Only the bare
// <script> tag is matched; one with attributes stays in the template, where
// the lexer rejects it.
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
			diags = append(diags, diagAt(entities.Pos{File: file, Line: lineAt(src, consumed+s), Col: 1}, errors.ScriptNotClosed()))
			break
		}
		blockStart := consumed + s
		blockEnd := consumed + s + e + len(closeTag)
		if first {
			script = src[blockStart+len(open) : blockStart+e]
			scriptLine = lineAt(src, blockStart+len(open))
			first = false
		} else {
			diags = append(diags, diagAt(entities.Pos{File: file, Line: lineAt(src, blockStart), Col: 1}, errors.ScriptTwice()))
		}
		out.WriteString(src[consumed:blockStart])
		out.WriteString(strings.Repeat("\n", strings.Count(src[blockStart:blockEnd], "\n")))
		consumed = blockEnd
		rest = src[consumed:]
	}
	out.WriteString(src[consumed:])
	return script, out.String(), scriptLine, diags
}

// SplitStyle lifts every <style> block out of the template and returns their
// CSS, skipping empty ones. Like SplitScript, each block is replaced by its
// newlines so positions in the template do not move. Only the bare <style> tag
// is matched: a <style> with attributes stays in the template and the lexer
// reports it, because the Content-Security-Policy of the generated page would
// block it anyway. A file may have any number of style blocks.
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
			diags = append(diags, diagAt(entities.Pos{File: file, Line: lineAt(src, blockStart), Col: 1}, errors.StyleNotClosed()))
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

func (l *lexer) errf(p entities.Pos, err error) {
	l.diags = append(l.diags, diagAt(p, err))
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

// Tokenize splits a template into tokens for buildTree. startLine is the line
// of the first character, so a template cut out of a larger file keeps real
// line numbers. At the start of a line, // turns the whole line into a comment
// (even inside <pre>) and @if, @for, @else, @end, @endif and @break become
// directives. Everywhere else the lexer reads tags with their attributes,
// ${...} expressions, <!-- --> comments, which are dropped, and plain text.
// A <script> or <style> tag inside the template is an error, since the CSP of
// the page would block it.
func Tokenize(file, src string, startLine int) ([]entities.Token, []entities.Diag) {
	if startLine < 1 {
		startLine = 1
	}
	l := &lexer{file: file, src: src, line: startLine, col: 1}
	atLineStart := true
	for !l.eof() {
		if atLineStart && l.lineStart() {
			continue
		}
		atLineStart = l.step()
	}
	l.flushText()
	return l.toks, l.diags
}

func (l *lexer) lineStart() bool {
	if strings.HasPrefix(l.src[l.i:], "//") {
		l.skipLine()
		return true
	}
	if name, args, width, ok := directiveAt(l.src[l.i:]); ok {
		l.flushText()
		l.toks = append(l.toks, entities.Token{Kind: entities.TokDirective, Name: name, Text: args, Pos: l.pos()})
		l.adv(width)
		return true
	}
	return false
}

func (l *lexer) step() bool {
	c := l.src[l.i]
	switch {
	case c == '\n':
		l.addText("\n")
		l.adv(1)
		return true
	case strings.HasPrefix(l.src[l.i:], "<!--"):
		l.comment()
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
	return false
}

func (l *lexer) comment() {
	start := l.pos()
	end := strings.Index(l.src[l.i:], "-->")
	if end < 0 {
		l.errf(start, errors.CommentNotClosed())
		l.adv(len(l.src) - l.i)
		return
	}
	l.adv(end + 3)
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

const (
	tagScript = "script"
	tagStyle  = "style"

	attrStyle = "style"
)

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isNameChar(c byte) bool {
	return isLetter(c) || c >= '0' && c <= '9' || c == '-' || c == '_' || c == ':' || c == '.'
}

func (l *lexer) interp() {
	start := l.pos()
	end := matchBrace(l.src, l.i+1)
	if end < 0 {
		l.errf(start, errors.InterpNotClosed())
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
	name := l.tagName()
	for !l.eof() && l.src[l.i] != '>' {
		l.adv(1)
	}
	l.adv(1)
	l.toks = append(l.toks, entities.Token{Kind: entities.TokClose, Name: name, Pos: start})
}

func (l *lexer) tagName() string {
	n := l.i
	for n < len(l.src) && isNameChar(l.src[n]) {
		n++
	}
	name := l.src[l.i:n]
	l.adv(n - l.i)
	return name
}

func (l *lexer) skipSpaces() {
	for !l.eof() && (l.src[l.i] == ' ' || l.src[l.i] == '\t' || l.src[l.i] == '\n' || l.src[l.i] == '\r') {
		l.adv(1)
	}
}

func (l *lexer) tag() {
	start := l.pos()
	l.adv(1)
	tok := entities.Token{Kind: entities.TokOpen, Name: l.tagName(), Pos: start}
	l.tagAttrs(&tok, start)
	l.toks = append(l.toks, tok)
	l.rawContent(strings.ToLower(tok.Name), tok.SelfClosing, start)
}

func (l *lexer) tagAttrs(tok *entities.Token, start entities.Pos) {
	for {
		l.skipSpaces()
		switch {
		case l.eof():
			l.errf(start, errors.TagNotClosed(tok.Name))
			return
		case strings.HasPrefix(l.src[l.i:], "/>"):
			tok.SelfClosing = true
			l.adv(2)
			return
		case l.src[l.i] == '>':
			l.adv(1)
			return
		}
		if attr, ok := l.attr(); ok {
			tok.Attrs = append(tok.Attrs, attr)
		} else {
			l.adv(1)
		}
	}
}

func (l *lexer) rawContent(lower string, selfClosing bool, start entities.Pos) {
	if (lower != tagScript && lower != tagStyle) || selfClosing {
		return
	}
	if lower == tagStyle {
		l.errf(start, errors.StyleWithAttributes())
	} else {
		l.errf(start, errors.ScriptInTemplate())
	}
	if end := strings.Index(strings.ToLower(l.src[l.i:]), "</"+lower); end >= 0 {
		l.adv(end)
	}
}

func (l *lexer) attr() (entities.Attr, bool) {
	start := l.pos()
	n := l.i
	for n < len(l.src) && !isAttrNameEnd(l.src[n]) {
		n++
	}
	name := l.src[l.i:n]
	if name == "" {
		return entities.Attr{}, false
	}
	l.adv(n - l.i)

	attr := entities.Attr{Name: name, Pos: start}
	hadValue := l.eatEquals()
	isEvent := strings.HasPrefix(name, "@")
	if isEvent {
		attr.Name, attr.Kind = eventAttr(name[1:])
	}
	if !hadValue {
		if isEvent {
			l.errf(start, errors.EventNeedsValue(attr.Name))
		}
		return attr, true
	}
	if l.eof() {
		return attr, true
	}
	switch l.src[l.i] {
	case '{':
		l.braceValue(&attr, name, isEvent)
	case '"', '\'':
		l.quotedValue(&attr, name, isEvent)
	default:
		l.bareValue(&attr, name)
	}
	return attr, true
}

func isAttrNameEnd(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '=' || c == '>' || c == '/'
}

func (l *lexer) eatEquals() bool {
	si, sline, scol := l.i, l.line, l.col
	l.skipSpaces()
	if !l.eof() && l.src[l.i] == '=' {
		l.adv(1)
		l.skipSpaces()
		return true
	}
	l.i, l.line, l.col = si, sline, scol
	return false
}

func eventAttr(name string) (string, entities.AttrKind) {
	if name == "bind" {
		return name, entities.AttrBind
	}
	if len(name) > 2 && name[:2] == "on" && name[2] >= 'A' && name[2] <= 'Z' {
		name = strings.ToLower(name[2:])
	}
	return name, entities.AttrEvent
}

func (l *lexer) braceValue(attr *entities.Attr, name string, isEvent bool) {
	end := matchBrace(l.src, l.i)
	if end < 0 {
		l.errf(attr.Pos, errors.AttrBraceNotClosed(name))
		l.adv(len(l.src) - l.i)
		return
	}
	attr.Expr = strings.TrimSpace(l.src[l.i+1 : end])
	if !isEvent {
		attr.Kind = entities.AttrExpr
	}
	l.adv(end + 1 - l.i)
}

func (l *lexer) quotedValue(attr *entities.Attr, name string, isEvent bool) {
	end := closingQuote(l.src, l.i)
	if end < 0 {
		l.errf(attr.Pos, errors.AttrQuoteNotClosed(name))
		l.adv(len(l.src) - l.i)
		return
	}
	raw := l.src[l.i+1 : end]
	l.adv(end + 1 - l.i)
	if isEvent {
		l.errf(attr.Pos, errors.EventNeedsBraces(attr.Name))
		return
	}
	attr.Parts = splitParts(raw)
	attr.Kind = interpKind(attr.Parts)
}

func (l *lexer) bareValue(attr *entities.Attr, name string) {
	n := l.i
	for n < len(l.src) && strings.IndexByte(" \t\r\n>", l.src[n]) < 0 && !strings.HasPrefix(l.src[n:], "/>") {
		n++
	}
	raw := l.src[l.i:n]
	if strings.Contains(raw, "${") {
		l.errf(attr.Pos, errors.AttrNeedsQuotes(name, raw))
	}
	attr.Parts = []entities.Part{{Text: raw}}
	l.adv(n - l.i)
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
