package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestSingleFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "any-name.pierrot")
	src := "<script>\n set.Title(\"Solta\");\n let n = 0;\n function inc() { n = n + 1; }\n</script>\n<button @click={inc}>${n}</button>"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &entities.Settings{}
	s.Dev.File = file
	_, res, err := CompileSite(dir, s)
	if err != nil {
		t.Fatal(err)
	}
	var html string
	for _, o := range res.Outputs {
		if o.Name == "index.html" && o.Path == "" {
			html = string(o.Document)
		}
	}
	if !strings.Contains(html, "<title>Solta</title>") || !strings.Contains(html, "<button") {
		t.Fatalf("unexpected index.html: %s", html)
	}
}

func TestSingleFileMissingImportReportsRealPath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.pierrot")
	os.WriteFile(file, []byte("<script>\n import { X } from \"./missing.pierrot\";\n</script><X />"), 0o644)
	s := &entities.Settings{}
	s.Dev.File = file
	if _, _, err := CompileSite(dir, s); err == nil || !strings.Contains(err.Error(), "missing.pierrot") {
		t.Fatalf("expected the import error: %v", err)
	}
}
