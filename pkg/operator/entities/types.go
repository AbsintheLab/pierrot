package entities

// JType is a type the compiler can prove for an expression, used to check the
// props and calls in templates. An empty Kind means unknown, and unknown never
// produces an error: the checker only complains about what it is sure of.
//
// Kind is one of string, number, boolean, array, object, null or void. Elem is
// the item type of an array and Opt marks T | null (or undefined). Name is the
// type as the author wrote it (string, number[], regex) and only shows up in
// messages. Obj and Items keep the fields of an object literal and the items of
// an array literal, so each one can be checked on its own.
type JType struct {
	Kind string
	Elem *JType
	Opt  bool

	Name string

	Obj *ObjType

	Items []JType
}

type ObjField struct {
	Key  string
	Type JType
}

type ObjType struct {
	Fields []ObjField
}
