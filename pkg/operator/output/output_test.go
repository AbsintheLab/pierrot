package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func out(path, name, body string) entities.CodeOutput {
	return entities.CodeOutput{Path: path, Name: name, Document: []byte(body)}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestWriteRemovesStaleGeneratedFilesOnly(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "build")

	v1 := []entities.CodeOutput{out("", "index.html", "a"), out("assets", "x.txt", "x"), out("_pierrot", "old.js", "j")}
	if err := Write(outDir, v1); err != nil {
		t.Fatal(err)
	}

	mine := filepath.Join(outDir, "CNAME")
	os.WriteFile(mine, []byte("site"), 0o644)

	v2 := []entities.CodeOutput{out("", "index.html", "b"), out("_pierrot", "new.js", "k")}
	if err := Write(outDir, v2); err != nil {
		t.Fatal(err)
	}

	if exists(filepath.Join(outDir, "assets", "x.txt")) || exists(filepath.Join(outDir, "assets")) {
		t.Error("the old file (and the empty folder) should have been deleted")
	}
	if exists(filepath.Join(outDir, "_pierrot", "old.js")) {
		t.Error("the old asset should have been deleted")
	}
	if !exists(filepath.Join(outDir, "_pierrot", "new.js")) || !exists(mine) {
		t.Error("the new file and the user's file have to stay")
	}
	if b, _ := os.ReadFile(filepath.Join(outDir, "index.html")); string(b) != "b" {
		t.Errorf("index.html = %q", b)
	}
}

func TestWriteIgnoresUntrustedManifest(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "build")
	os.MkdirAll(outDir, 0o755)
	victim := filepath.Join(root, "secret.txt")
	os.WriteFile(victim, []byte("do not delete"), 0o644)
	os.WriteFile(filepath.Join(outDir, manifestName), []byte(`["../secret.txt","/etc/hostname","a/../../secret.txt"]`), 0o644)

	if err := Write(outDir, []entities.CodeOutput{out("", "index.html", "a")}); err != nil {
		t.Fatal(err)
	}
	if !exists(victim) {
		t.Fatal("the manifest made the build delete a file outside the build folder")
	}
}

func TestWriteWithoutManifestCleansOnlyAssetsDir(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "build")
	os.MkdirAll(filepath.Join(outDir, "_pierrot"), 0o755)
	os.WriteFile(filepath.Join(outDir, "_pierrot", "legacy.js"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(outDir, "other.txt"), []byte("y"), 0o644)

	if err := Write(outDir, []entities.CodeOutput{out("", "index.html", "a")}); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(outDir, "_pierrot", "legacy.js")) || !exists(filepath.Join(outDir, "other.txt")) {
		t.Error("without a manifest only _pierrot is cleaned")
	}
}

func TestOutputDirMustBeInsideProject(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{".", "..", "../outside", root} {
		s := &entities.Settings{}
		s.Prd.Build = bad
		if _, err := Dir(root, s); err == nil {
			t.Errorf("prd.build %q should be refused", bad)
		}
	}
	s := &entities.Settings{}
	got, err := Dir(root, s)
	if err != nil || got != filepath.Join(root, "build") {
		t.Errorf("default = %q, %v", got, err)
	}
}
