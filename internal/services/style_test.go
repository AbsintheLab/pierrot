package services

import (
	"strings"
	"testing"
)

func TestStyleBlockEntersTheBuild(t *testing.T) {
	home := `<script>
    let nome = "x";
</script>
<input class="campo" placeholder="${nome}">
<style>
    .campo { background-color: black; }
    .sobra { color: red; }
</style>`
	for _, mangle := range []bool{false, true} {
		out, _ := mangle2(t, home, mangle)
		if !strings.Contains(out, "<style>") || !strings.Contains(out, "#000") {
			t.Fatalf("mangle=%v: o CSS do <style> não entrou na página:\n%s", mangle, out)
		}
		if strings.Contains(out, "red") {
			t.Fatalf("mangle=%v: classe sem uso devia ter sido removida:\n%s", mangle, out)
		}
	}
}

func mangle2(t *testing.T, home string, on bool) (string, struct{}) {
	t.Helper()
	out, _ := mangle(t, "", home, on)
	return out, struct{}{}
}

func TestStyleBlockWithoutClose(t *testing.T) {
	_, diags := projectWith(t, siteWith("", "<p>oi</p><style>p{color:red}", nil), nil)
	if !strings.Contains(diagText(diags), "<style> sem </style>") {
		t.Fatalf("esperava erro de <style> aberto, veio: %v", diags)
	}
}

func TestStyleLocalImport(t *testing.T) {
	home := "<p class=\"a\">oi</p>\n<style>\n@import \"./outro.css\";\n.a { color: red; }\n</style>"
	files := siteWith("", home, map[string]string{"src/pages/home/outro.css": ".a{margin:1px}"})
	res, diags := projectWith(t, files, nil)
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	out := page(t, res, "index.html")
	if !strings.Contains(out, "margin:1px") || strings.Contains(out, "@import") {
		t.Fatalf("o @import local devia entrar no bundle:\n%s", out)
	}
	files["src/pages/home/index.pierrot"] = strings.Replace(home, "outro.css", "falta.css", 1)
	_, diags = projectWith(t, files, nil)
	if !strings.Contains(diagText(diags), "arquivo importado não existe") {
		t.Fatalf("esperava erro de arquivo inexistente, veio %q", diagText(diags))
	}
}
