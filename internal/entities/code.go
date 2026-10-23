package entities

type CodeInput struct {
	Source   string
	Imports  []Import
	Css      []string
	Scripts  []string
	Meta     map[string]string
	Props    []Prop
	Script   string
	Template []*Node
}

type Import struct {
	Name string
	Path string
	Pos  Pos
}

type Prop struct {
	Name string
	Type string
}

type CodeOutput struct {
	Name     string
	Path     string
	Document Document
}

type Document []byte
