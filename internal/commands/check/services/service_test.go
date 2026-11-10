package commands_check_services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesChecksEveryPierrotFileAndSkipsTheRest(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"src/ok.pierrot":           "<script>\nlet a = 1\n</script>\n<p>${a}</p>",
		"src/ruim.pierrot":         "<script>\nlet a = 1 let b = 2\n</script>",
		"src/ruim_test.pierrot":    "<script>\nfunction T() { let = ; }\n</script>",
		"build/gerado.pierrot":     "<script>let a = 1 let b</script>",
		"node_modules/x/y.pierrot": "<script>let a = 1 let b</script>",
		".git/z.pierrot":           "<script>let a = 1 let b</script>",
		"src/readme.txt":           "let a = 1 let b",
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	diags, err := NewCheckService().Files([]string{root}, []string{filepath.Join(root, "build")})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range diags {
		got = append(got, filepath.Base(d.Pos.File)+":"+string(rune('0'+d.Pos.Line)))
	}
	if strings.Join(got, ",") != "ruim.pierrot:2,ruim_test.pierrot:2" {
		t.Errorf("diags = %v", got)
	}
	if _, err := NewCheckService().Files([]string{filepath.Join(root, "nao-existe")}, nil); err == nil {
		t.Error("caminho inexistente devia dar erro")
	}
}
