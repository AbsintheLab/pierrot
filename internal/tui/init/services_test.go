package init

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/compiler"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
)

func TestInitCreatesAProjectThatBuilds(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	if err := createProject(dir, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/build/", ".env\n", ".env.*", "!.env.example", "*.pem", "*.key"} {
		if !strings.Contains(string(data), want) {
			t.Errorf(".gitignore without %q", want)
		}
	}
	root, cfg, err := settings.LoadPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	// no Google Fonts downloads in a test
	cfg.Prd.SelfHostFonts = &off
	res, err := compiler.Run(root, cfg, true, nil)
	if err != nil {
		t.Fatalf("the init project does not compile: %v", err)
	}
	for _, o := range res.Outputs {
		if o.Path == "" && o.Name == "index.html" && !strings.Contains(string(o.Document), "<title>site</title>") {
			t.Errorf("the title should be the folder name:\n%s", o.Document)
		}
	}
}

func TestInitNeverOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	home := filepath.Join(dir, "src", "pages", "home", "index.pierrot")
	if err := os.MkdirAll(filepath.Dir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home, []byte("MEU"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := createProject(dir, nil); err == nil {
		t.Fatal("expected an error: the file already exists")
	}
	if b, _ := os.ReadFile(home); string(b) != "MEU" {
		t.Errorf("the user's file was changed: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); err == nil {
		t.Error("wrote files even though there was a conflict")
	}
}
