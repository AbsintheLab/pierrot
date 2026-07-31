package compiler

import "testing"

func TestPurgeCSSDropsUnusedClass(t *testing.T) {
	css := `.usada{color:red}.morta{color:blue}`
	got := PurgeCSS(css, `<div class="usada"></div>`)
	want := `.usada{color:red}`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPurgeCSSClassInJS(t *testing.T) {
	css := `.aberto{display:block}`
	got := PurgeCSS(css, `<div></div>el.className = "aberto";`)
	if got != css {
		t.Fatalf("got %q, want %q", got, css)
	}
}

func TestPurgeCSSKeepsNonClassSelectors(t *testing.T) {
	css := `body{margin:0}#topo{color:red}[data-x]{color:blue}h1:hover{color:green}`
	if got := PurgeCSS(css, `<h1>oi</h1>`); got != css {
		t.Fatalf("got %q, want %q", got, css)
	}
}

func TestPurgeCSSSelectorList(t *testing.T) {
	css := `.usada,.morta{color:red}`
	got := PurgeCSS(css, `<p class="usada"></p>`)
	want := `.usada{color:red}`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPurgeCSSCompoundNeedsAll(t *testing.T) {
	// .a.b: as duas classes precisam existir
	css := `.a.b{color:red}`
	if got := PurgeCSS(css, `<p class="a"></p>`); got != "" {
		t.Fatalf("got %q, want vazio", got)
	}
	if got := PurgeCSS(css, `<p class="a b"></p>`); got != css {
		t.Fatalf("got %q, want %q", got, css)
	}
}

func TestPurgeCSSMediaRecursesAndCollapses(t *testing.T) {
	css := `@media (max-width:600px){.morta{color:red}}`
	if got := PurgeCSS(css, `<p></p>`); got != "" {
		t.Fatalf("got %q, want vazio", got)
	}
	css = `@media (max-width:600px){.usada{color:red}.morta{x:y}}`
	want := `@media (max-width:600px){.usada{color:red}}`
	if got := PurgeCSS(css, `<p class="usada"></p>`); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestPurgeCSSKeepsAtRules(t *testing.T) {
	css := `@keyframes gira{from{opacity:0}to{opacity:1}}@font-face{src:url(x.woff2)}@import "x.css";:root{--cor:red}`
	if got := PurgeCSS(css, `<p></p>`); got != css {
		t.Fatalf("got %q, want %q", got, css)
	}
}
