package commands_init_services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitCreatesGitignore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	s := NewProjectService()
	if err := s.CreateFolders(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateFiles(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/build/", ".env\n", ".env.*", "!.env.example", "*.pem", "*.key"} {
		if !strings.Contains(string(data), want) {
			t.Errorf(".gitignore sem %q", want)
		}
	}
}
