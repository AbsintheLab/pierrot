package entities

type TokenKind int

const (
	TokText TokenKind = iota
	TokInterp
	TokDirective
	TokOpen
	TokClose
)

type Token struct {
	Kind        TokenKind
	Text        string
	Name        string
	Attrs       []Attr
	SelfClosing bool
	Pos         Pos
}
