package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// Um .pierrot solto, com qualquer nome, vira o site inteiro: sem main.pierrot,
// sem pastas, sem settings.
func TestSingleFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "qualquer-nome.pierrot")
	src := "<script>\n set.Title(\"Solta\");\n let n = 0;\n function inc() { n = n + 1; }\n</script>\n<button @click={inc}>${n}</button>"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &entities.Settings{}
	s.Dev.File = file
	res, err := CompileProject(dir, s)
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
		t.Fatalf("index.html inesperado: %s", html)
	}
}

func TestSingleFileMissingImportReportsRealPath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.pierrot")
	os.WriteFile(file, []byte("<script>\n import { X } from \"./nada.pierrot\";\n</script><X />"), 0o644)
	s := &entities.Settings{}
	s.Dev.File = file
	if _, err := CompileProject(dir, s); err == nil || !strings.Contains(err.Error(), "nada.pierrot") {
		t.Fatalf("esperava erro do import: %v", err)
	}
}
