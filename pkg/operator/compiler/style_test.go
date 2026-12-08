package compiler

import (
	"strings"
	"testing"
)

func TestStyleBlockEntersTheBuild(t *testing.T) {
	home := `<script>
    let name = "x";
</script>
<input class="field" placeholder="${name}">
<style>
    .field { background-color: black; }
    .unused { color: red; }
</style>`
	for _, mangle := range []bool{false, true} {
		out, _ := mangle2(t, home, mangle)
		if !strings.Contains(out, "<style>") || !strings.Contains(out, "#000") {
			t.Fatalf("mangle=%v: the <style> CSS did not get into the page:\n%s", mangle, out)
		}
		if strings.Contains(out, "red") {
			t.Fatalf("mangle=%v: an unused class should have been removed:\n%s", mangle, out)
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
	if !strings.Contains(diagText(diags), "<style> is never closed") {
		t.Fatalf("expected an error for the unclosed <style>, got: %v", diags)
	}
}

func TestStyleLocalImport(t *testing.T) {
	home := "<p class=\"a\">oi</p>\n<style>\n@import \"./other.css\";\n.a { color: red; }\n</style>"
	files := siteWith("", home, map[string]string{"src/pages/home/other.css": ".a{margin:1px}"})
	res, diags := projectWith(t, files, nil)
	if len(diags) > 0 {
		t.Fatal(diagText(diags))
	}
	out := page(t, res, "index.html")
	if !strings.Contains(out, "margin:1px") || strings.Contains(out, "@import") {
		t.Fatalf("the local @import should get into the bundle:\n%s", out)
	}
	files["src/pages/home/index.pierrot"] = strings.Replace(home, "other.css", "missing.css", 1)
	_, diags = projectWith(t, files, nil)
	if !strings.Contains(diagText(diags), "imported file") {
		t.Fatalf("expected a missing file error, got %q", diagText(diags))
	}
}
