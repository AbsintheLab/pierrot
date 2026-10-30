package entities

import "fmt"

type Pos struct {
	File string
	Line int
	Col  int
}

func (p Pos) String() string { return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Col) }

type NodeKind int

const (
	NodeText NodeKind = iota
	NodeInterp
	NodeElement
	NodeIf
	NodeFor
	NodeComponent
)

type Node struct {
	Kind     NodeKind
	Tag      string
	Text     string
	Var      string
	Attrs    []Attr
	Children []*Node
	Else     []*Node
	Pos      Pos
}

type AttrKind int

const (
	AttrStatic AttrKind = iota
	AttrInterp
	AttrExpr
	AttrEvent
	AttrBind
)

type Part struct {
	Expr bool
	Text string
}

type Attr struct {
	Name  string
	Kind  AttrKind
	Parts []Part
	Expr  string
	Pos   Pos
}

func (a Attr) Literal() string {
	s := ""
	for _, p := range a.Parts {
		s += p.Text
	}
	return s
}
