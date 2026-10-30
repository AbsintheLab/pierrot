package services

import (
	"strings"
	"testing"
)

func TestHandlerMayReturnPromise(t *testing.T) {
	code := `
function plain() { x++; }
function bare() { x++; return; }
function value() { return x; }
async function asyncFn() { await y; }
function withCall() { return fetch("/a"); }
const arrowBlock = () => { x++; };
const arrowAsync = async () => { await y; };
const arrowExpr = () => x++;
const arrowTyped = (a: number): void => { x += a; };
`
	for expr, want := range map[string]bool{
		"plain":        false,
		"bare":         false,
		"plain()":      false,
		"value":        true,
		"asyncFn":      true,
		"withCall":     true,
		"arrowBlock":   false,
		"arrowAsync":   true,
		"arrowExpr":    true,
		"arrowTyped":   false,
		"n++":          false,
		"x = 1":        false,
		"desconhecida": true,
		"fn(1, 2)":     true,
		"a.b.c()":      true,
	} {
		if got := handlerMayReturnPromise(code, expr); got != want {
			t.Errorf("handlerMayReturnPromise(%q) = %v, quer %v", expr, got, want)
		}
	}
}

func TestLeanModeForSimpleBindings(t *testing.T) {
	res := build(t, "<script>\n let count: number = 30;\n function inc() { count++; }\n</script><p>Faltam ${count}s</p><button @click={inc}>+</button>", nil)
	doc := page(t, res, "index.html")
	js := scriptOf(res, doc)
	for _, runtime := range []string{"try{", ".push(", "typeof", "binds"} {
		if strings.Contains(js, runtime) {
			t.Errorf("página simples não devia levar o runtime (%q): %s", runtime, js)
		}
	}
	if !strings.Contains(js, "textContent") || !strings.Contains(js, "addEventListener") || !strings.Contains(js, "getElementById") {
		t.Errorf("faltou o código direto: %s", js)
	}
	if strings.Contains(js, ".then") {
		t.Errorf("handler síncrono não precisa tratar Promise: %s", js)
	}
	if len(js) > 330 {
		t.Errorf("JS enxuto ficou com %d B: %s", len(js), js)
	}
}

func TestLeanModeKeepsPromiseHandlingForAsyncHandlers(t *testing.T) {
	res := build(t, "<script>\n let n = 0;\n async function load() { await Promise.resolve(); n++; }\n</script><p>${n}</p><button @click={load}>x</button>", nil)
	js := scriptOf(res, page(t, res, "index.html"))
	if !strings.Contains(js, ".then") || strings.Contains(js, "try{") {
		t.Errorf("handler async: enxuto, mas repinta quando a Promise termina: %s", js)
	}
}

func TestLeanModeFallsBackToRuntimeWhenItCannotBeProvenSafe(t *testing.T) {
	cases := map[string]string{
		"acesso a propriedade": "<script>\n let u = { n: 1 };\n function f(){ u.n++; }\n</script><p>${u.n}</p><button @click={f}>x</button>",
		"chamada na expressão": "<script>\n let n = 1;\n function f(){ n++; }\n</script><p>${String(n)}</p><button @click={f}>x</button>",
		"nome não declarado":   "<script>\n function f(){ }\n</script><p>${naoExiste}</p><button @click={f}>x</button>",
		"@if":                  "<script>\n let on = true;\n function f(){ on = !on; }\n</script>\n@if on\n<p>a</p>\n@end\n<button @click={f}>x</button>",
		"@for":                 "<script>\n let l = [1];\n function f(){ l.push(2); }\n</script><ul>\n@for x in l\n<li>${x}</li>\n@end\n</ul><button @click={f}>x</button>",
		"@bind":                "<script>\n let n = \"\";\n</script><input @bind={n}><p>${n}</p>",
		"atributo dinâmico":    "<script>\n let c = \"a\";\n function f(){ c = \"b\"; }\n</script><p class=\"x ${c}\">t</p><button @click={f}>x</button>",
		"Sleep genérico":       "<script>\n let n = 0;\n async function f(){ await time.Sleep(1); n++; }\n f();\n</script><p>${n}</p>",
	}
	for name, home := range cases {
		res := build(t, home, nil)
		doc := page(t, res, "index.html")
		js := scriptOf(res, doc)
		if !strings.Contains(js, "try{") && !strings.Contains(js, ".push(") {
			t.Errorf("%s: devia usar o runtime genérico: %s", name, js)
		}
	}
}

func TestLeanModeSleepRepaintsThroughThePageUpdate(t *testing.T) {
	res := build(t, "<script>\n let n = 3;\n async function tick() { while (n > 0) { time.Sleep(1).sec(); n--; } }\n tick();\n</script><p>${n}s</p>", nil)
	js := scriptOf(res, page(t, res, "index.html"))
	if strings.Contains(js, "try{") || strings.Contains(js, ".push(") {
		t.Errorf("o time.Sleep com unidade também funciona sem runtime: %s", js)
	}
	if !strings.Contains(js, "setTimeout") || !strings.Contains(js, "textContent") {
		t.Errorf("a espera repinta pela função da página: %s", js)
	}
}

func TestLeanTextConcatenationNeverAddsNumbers(t *testing.T) {
	res := build(t, "<script>\n let a = 1;\n let b = 2;\n function f(){ a++; b++; }\n</script><p>${a}${b}x</p><button @click={f}>x</button>", nil)
	js := scriptOf(res, page(t, res, "index.html"))

	if !strings.Contains(js, `""+`) && !strings.Contains(js, "`") {
		t.Errorf("a concatenação precisa começar por texto: %s", js)
	}
}
