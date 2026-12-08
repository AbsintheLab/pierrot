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

// Node is one piece of a parsed template. Which fields matter depends on Kind:
//
//   - NodeText: Text is raw markup.
//   - NodeInterp: Text is the expression inside ${...}.
//   - NodeElement: an HTML tag with Tag, Attrs and Children.
//   - NodeComponent: a tag that starts with an uppercase letter and names an
//     imported .pierrot file; Attrs are the props passed to it. Components are
//     always self-closing.
//   - NodeIf: Text is the condition of @if, Children the branch used when it is
//     true and Else the @else branch.
//   - NodeFor: Children repeat once per item. Var is the loop variable and Text
//     the JavaScript expression that yields the items, built from
//     `@for x in list`, `@for i in 0...10` or a bare `@for`.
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

// Attr is one attribute of an element or component. Kind tells how it was
// written:
//
//   - AttrStatic: name="text" or name=text; Parts holds the literal value.
//   - AttrInterp: name="a ${b} c"; Parts alternates literal text and
//     expressions (Expr true).
//   - AttrExpr: name={expr}, with the expression in Expr.
//   - AttrEvent: @click={handler}, where @onClick means the same; Name is the
//     event without "@" or "on" and Expr is the handler.
//   - AttrBind: @bind={variable}, a two-way binding with the element's value.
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
