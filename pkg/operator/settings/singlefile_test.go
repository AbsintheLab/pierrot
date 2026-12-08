package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSingleFileSettings(t *testing.T) {
	wd, _ := os.Getwd()
	dir := t.TempDir()
	file := filepath.Join(dir, "x.pierrot")
	os.WriteFile(file, []byte("<p>hi</p>"), 0o644)
	os.WriteFile(filepath.Join(dir, "x.txt"), nil, 0o644)

	s, err := SingleFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if s.Dev.File != file || !s.Prd.Minify || s.Prd.Build != "./build" {
		t.Errorf("settings: %+v", s)
	}
	if got, _ := os.Getwd(); got != wd {
		t.Errorf("should not change the process's working folder: %s", got)
	}
	for _, bad := range []string{dir, filepath.Join(dir, "x.txt"), filepath.Join(dir, "missing.pierrot")} {
		if _, err := SingleFile(bad); err == nil {
			t.Errorf("%s should fail", bad)
		}
	}
}
