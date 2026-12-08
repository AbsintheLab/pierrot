package entities

// CodeInput is one parsed .pierrot file.
//
// The parser pulls out of the <script> block the lines it understands on its
// own and keeps them here instead of in Script:
//
//   - `import "./x.css"` goes to CSS and `import "./x.ts"` (or .js, .mjs) goes
//     to Scripts, both as absolute paths;
//   - `import { A, B } from "./c.pierrot"` becomes one Import per name;
//   - a line with a single set.X(...) call goes to Meta, keyed by X and holding
//     the raw argument text, quotes included;
//   - a top-level `let name: type` with no value declares a Prop.
//
// Script is the TypeScript that is left, with relative import paths rewritten
// to absolute ones so esbuild can bundle it from any folder. Template is the
// markup outside the script and style blocks, already parsed into a tree.
type CodeInput struct {
	Source   string
	Imports  []Import
	CSS      []string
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

// Prop is a component input, declared in the script as `let name: type`.
//
// When the type is written as Ref<T>, the component does not receive a copy of
// a value. The parent passes the name of one of its own variables (prop={name})
// and the component can bind it with @bind, so an input inside the component
// writes straight into the parent's variable. Type holds T without the Ref<>.
type Prop struct {
	Name string
	Type string

	Ref bool
}

// CodeOutput is one file produced by the build. Path is its folder relative to
// the build root ("" for the root, "_pierrot" for bundled CSS and JS) and Name
// is the file name. The one exception is Compilation.SourceSitemap, whose Path
// is the absolute path of the file inside src/.
type CodeOutput struct {
	Name     string
	Path     string
	Document Document
}

type Document []byte
