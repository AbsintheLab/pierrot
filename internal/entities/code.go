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
	// Ref marca a prop declarada como Ref<tipo>: a página passa o nome de uma
	// variável sua (prop={nome}) e o componente a liga com @bind.
	Ref bool
}

type CodeOutput struct {
	Name     string
	Path     string
	Document Document
}

type Document []byte
