package entities

type TokenKind int

const (
	TokText TokenKind = iota
	TokInterp
	TokDirective
	TokOpen
	TokClose
)

// Token is what the lexer hands to the parser. TokText is plain markup,
// TokInterp a ${...} expression and TokOpen/TokClose an opening or closing tag
// (SelfClosing marks <x />). TokDirective is a line that starts with @if, @for,
// @else, @end or @break: Name is the directive and Text its arguments.
type Token struct {
	Kind        TokenKind
	Text        string
	Name        string
	Attrs       []Attr
	SelfClosing bool
	Pos         Pos
}
