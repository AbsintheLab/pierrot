package commands_build_services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func out(path, name, body string) entities.CodeOutput {
	return entities.CodeOutput{Path: path, Name: name, Document: []byte(body)}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestWriteRemovesStaleGeneratedFilesOnly(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "build")
	s := NewBuildService()

	v1 := []entities.CodeOutput{out("", "index.html", "a"), out("assets", "x.txt", "x"), out("_pierrot", "old.js", "j")}
	if err := s.Write(outDir, v1); err != nil {
		t.Fatal(err)
	}

	mine := filepath.Join(outDir, "CNAME")
	os.WriteFile(mine, []byte("site"), 0o644)

	v2 := []entities.CodeOutput{out("", "index.html", "b"), out("_pierrot", "new.js", "k")}
	if err := s.Write(outDir, v2); err != nil {
		t.Fatal(err)
	}

	if exists(filepath.Join(outDir, "assets", "x.txt")) || exists(filepath.Join(outDir, "assets")) {
		t.Error("arquivo antigo (e a pasta vazia) devia ter sido apagado")
	}
	if exists(filepath.Join(outDir, "_pierrot", "old.js")) {
		t.Error("asset antigo devia ter sido apagado")
	}
	if !exists(filepath.Join(outDir, "_pierrot", "new.js")) || !exists(mine) {
		t.Error("arquivo novo e arquivo do usuário precisam continuar")
	}
	if b, _ := os.ReadFile(filepath.Join(outDir, "index.html")); string(b) != "b" {
		t.Errorf("index.html = %q", b)
	}
}

func TestWriteIgnoresUntrustedManifest(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "build")
	os.MkdirAll(outDir, 0o755)
	victim := filepath.Join(root, "segredo.txt")
	os.WriteFile(victim, []byte("não apague"), 0o644)
	os.WriteFile(filepath.Join(outDir, manifestName), []byte(`["../segredo.txt","/etc/hostname","a/../../segredo.txt"]`), 0o644)

	if err := NewBuildService().Write(outDir, []entities.CodeOutput{out("", "index.html", "a")}); err != nil {
		t.Fatal(err)
	}
	if !exists(victim) {
		t.Fatal("o manifesto levou o build a apagar um arquivo fora da pasta de build")
	}
}

func TestWriteWithoutManifestCleansOnlyAssetsDir(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "build")
	os.MkdirAll(filepath.Join(outDir, "_pierrot"), 0o755)
	os.WriteFile(filepath.Join(outDir, "_pierrot", "legacy.js"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(outDir, "other.txt"), []byte("y"), 0o644)

	if err := NewBuildService().Write(outDir, []entities.CodeOutput{out("", "index.html", "a")}); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(outDir, "_pierrot", "legacy.js")) || !exists(filepath.Join(outDir, "other.txt")) {
		t.Error("sem manifesto só _pierrot é limpo")
	}
}
