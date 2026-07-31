package compiler

import "testing"

func TestProcessTSChunkStripsExportFunction(t *testing.T) {
	src := "export function foo() {\n\treturn 1;\n}"
	want := "function foo() {\n\treturn 1;\n}"
	out, imports, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(imports) != 0 || len(errs) != 0 {
		t.Fatalf("unexpected imports=%v errs=%v", imports, errs)
	}
}

func TestProcessTSChunkStripsExportConstLetVar(t *testing.T) {
	for _, kw := range []string{"const", "let", "var"} {
		src := "export " + kw + " x = 1;"
		want := kw + " x = 1;"
		out, _, errs := ProcessTSChunk(src)
		if out != want {
			t.Fatalf("%s: got %q, want %q", kw, out, want)
		}
		if len(errs) != 0 {
			t.Fatalf("%s: unexpected errs=%v", kw, errs)
		}
	}
}

func TestProcessTSChunkStripsExportClass(t *testing.T) {
	src := "export class Foo {\n\tbar() {}\n}"
	want := "class Foo {\n\tbar() {}\n}"
	out, _, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkStripsExportAsyncFunction(t *testing.T) {
	src := "export async function foo() {}"
	want := "async function foo() {}"
	out, _, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkNamedDefaultExportFunction(t *testing.T) {
	src := "export default function Foo() {}"
	want := "function Foo() {}"
	out, _, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkNamedDefaultExportClass(t *testing.T) {
	src := "export default class Foo {}"
	want := "class Foo {}"
	out, _, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkTypeOnlyExportPassThrough(t *testing.T) {
	for _, src := range []string{
		"export interface Foo {}",
		"export type Foo = string;",
	} {
		out, _, errs := ProcessTSChunk(src)
		want := src[len("export "):]
		if out != want {
			t.Fatalf("%s: got %q, want %q", src, out, want)
		}
		if len(errs) != 0 {
			t.Fatalf("%s: unexpected errs=%v", src, errs)
		}
	}
}

func TestProcessTSChunkPlainExportListIsNoOp(t *testing.T) {
	src := "let a = 1;\nlet b = 2;\nexport { a, b };"
	want := "let a = 1;\nlet b = 2;"
	out, imports, errs := ProcessTSChunk(src)
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if len(imports) != 0 || len(errs) != 0 {
		t.Fatalf("unexpected imports=%v errs=%v", imports, errs)
	}
}

func TestProcessTSChunkBareImportResolved(t *testing.T) {
	src := `import "./util.ts";`
	out, imports, errs := ProcessTSChunk(src)
	if out != "" {
		t.Fatalf("got %q, want empty", out)
	}
	if len(imports) != 1 || imports[0] != "./util.ts" {
		t.Fatalf("got imports=%v", imports)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkNamedImportResolved(t *testing.T) {
	src := `import { a, b } from "./util.ts";`
	out, imports, errs := ProcessTSChunk(src)
	if out != "" {
		t.Fatalf("got %q, want empty", out)
	}
	if len(imports) != 1 || imports[0] != "./util.ts" {
		t.Fatalf("got imports=%v", imports)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkTypeOnlyImportIsNoOp(t *testing.T) {
	src := `import type { Foo } from "./types.ts";`
	out, imports, errs := ProcessTSChunk(src)
	if out != "" {
		t.Fatalf("got %q, want empty", out)
	}
	if len(imports) != 0 || len(errs) != 0 {
		t.Fatalf("unexpected imports=%v errs=%v", imports, errs)
	}
}

func TestProcessTSChunkTransitiveImports(t *testing.T) {
	src := "import { a } from \"./a.ts\";\nimport { b } from \"./b.ts\";\nfunction use() { a(); b(); }"
	out, imports, errs := ProcessTSChunk(src)
	if len(imports) != 2 || imports[0] != "./a.ts" || imports[1] != "./b.ts" {
		t.Fatalf("got imports=%v", imports)
	}
	if out != "function use() { a(); b(); }" {
		t.Fatalf("got %q", out)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errs=%v", errs)
	}
}

func TestProcessTSChunkErrors(t *testing.T) {
	cases := []string{
		`import Foo from "./x.ts";`,
		`import * as ns from "./x.ts";`,
		`import { a as b } from "./x.ts";`,
		`export { a as b };`,
		`export * from "./x.ts";`,
		`export { a } from "./x.ts";`,
		`import "lodash";`,
		`import { x } from "somepkg";`,
		`export default 42;`,
		`export default () => {};`,
		`export default function() {}`,
	}
	for _, src := range cases {
		_, _, errs := ProcessTSChunk(src)
		if len(errs) != 1 {
			t.Fatalf("%s: got %d errs, want 1: %v", src, len(errs), errs)
		}
	}
}

func TestProcessTSChunkIgnoresExportInsideTemplateLiteral(t *testing.T) {
	src := "const x = `\nexport fake\n`;"
	out, imports, errs := ProcessTSChunk(src)
	if out != src {
		t.Fatalf("got %q, want unchanged %q", out, src)
	}
	if len(imports) != 0 || len(errs) != 0 {
		t.Fatalf("unexpected imports=%v errs=%v", imports, errs)
	}
}

func TestProcessTSChunkIgnoresImportInsideBlockComment(t *testing.T) {
	src := "/*\nimport fake from \"./x\";\n*/\nfunction real() {}"
	out, imports, errs := ProcessTSChunk(src)
	if out != src {
		t.Fatalf("got %q, want unchanged %q", out, src)
	}
	if len(imports) != 0 || len(errs) != 0 {
		t.Fatalf("unexpected imports=%v errs=%v", imports, errs)
	}
}
