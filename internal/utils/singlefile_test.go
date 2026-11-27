package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSingleFile(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	dir := t.TempDir()
	file := filepath.Join(dir, "x.pierrot")
	os.WriteFile(file, []byte("<p>oi</p>"), 0o644)
	os.WriteFile(filepath.Join(dir, "x.txt"), nil, 0o644)

	s, err := SingleFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if s.Dev.File != file || !s.Prd.Minify || s.Prd.Build != "./build" {
		t.Errorf("settings: %+v", s)
	}
	if got, _ := os.Getwd(); got != dir {
		t.Errorf("deveria entrar na pasta do arquivo: %s", got)
	}
	for _, bad := range []string{dir, filepath.Join(dir, "x.txt"), filepath.Join(dir, "nao-existe.pierrot")} {
		if _, err := SingleFile(bad); err == nil {
			t.Errorf("%s deveria falhar", bad)
		}
	}
}
