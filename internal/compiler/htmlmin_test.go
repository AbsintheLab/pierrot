package compiler

import "testing"

func TestMinifyHTMLIndentAndBlankLines(t *testing.T) {
	src := "<div>\n\t<p>oi</p>\n\n\t<p>tchau</p>\n</div>\n"
	want := "<div>\n<p>oi</p>\n<p>tchau</p>\n</div>"
	if got := MinifyHTML(src); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMinifyHTMLKeepsInlineSpaces(t *testing.T) {
	src := "<b>a</b> <i>b</i> e  <span>c</span>"
	if got := MinifyHTML(src); got != src {
		t.Fatalf("got %q, want %q", got, src)
	}
}

func TestMinifyHTMLRemovesComments(t *testing.T) {
	src := "<p>a</p><!-- some\nlixo --><p>b</p>"
	want := "<p>a</p><p>b</p>"
	if got := MinifyHTML(src); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMinifyHTMLPreservesRawTags(t *testing.T) {
	for _, src := range []string{
		"<pre>\n  code  \n\n  mais\n</pre>",
		"<textarea>\n  a\n</textarea>",
		"<script>\nvar x = 1;\n\nvar y = 2;\n</script>",
		"<style>\n.a {\n  color: red;\n}\n</style>",
	} {
		if got := MinifyHTML(src); got != src {
			t.Errorf("got %q, want %q", got, src)
		}
	}
}

func TestMinifyHTMLPreIsNotPrefix(t *testing.T) {
	// <president> não é <pre>: conteúdo minifica normal
	src := "<president>\n\ttexto\n</president>"
	want := "<president>\ntexto\n</president>"
	if got := MinifyHTML(src); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMinifyHTMLLeadingTrailing(t *testing.T) {
	src := "\n\t<p>a</p>\n"
	want := "<p>a</p>"
	if got := MinifyHTML(src); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
