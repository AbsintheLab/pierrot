package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func TestSaveLibJSON(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{
    "dev": {
        "entry": "./src/main.pierrot",
        "port": "3000"
    },
    "prd": {
        "build": "./build"
    }
}
`), 0o644)
	if err := SaveLib(dir, entities.Lib{"chart.js@4.5.0[sha512-a]", "@kurkle/color@0.3.4[sha512-b] indirect"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	want := `{
    "dev": {
        "entry": "./src/main.pierrot",
        "port": "3000"
    },
    "prd": {
        "build": "./build"
    },
    "lib": [
        "chart.js@4.5.0[sha512-a]",
        "@kurkle/color@0.3.4[sha512-b] indirect"
    ]
}
`
	if string(got) != want {
		t.Errorf("JSON:\n%s", got)
	}

	if err := SaveLib(dir, entities.Lib{"chart.js@4.6.0[sha512-c]"}); err != nil {
		t.Fatal(err)
	}
	s, err := LoadFrom(dir)
	if err != nil || len(s.Lib) != 1 || s.Lib[0] != "chart.js@4.6.0[sha512-c]" || s.Prd.Build != "./build" {
		t.Errorf("reloaded: %+v %v", s, err)
	}
	if err := SaveLib(dir, entities.Lib{}); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "settings.json"))
	if !strings.Contains(string(got), `"lib": []`) {
		t.Errorf("empty lib: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json.tmp")); err == nil {
		t.Error("the temporary file was left over")
	}
}

func TestSaveLibYAML(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte("# my project\ndev:\n  entry: ./src/main.pierrot # entry\nprd:\n  build: ./build\n"), 0o644)
	if err := SaveLib(dir, entities.Lib{"chart.js@4.5.0[sha512-a]"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.yaml"))
	if !strings.Contains(string(b), "# my project") || !strings.Contains(string(b), "# entry") {
		t.Errorf("lost a comment:\n%s", b)
	}
	s, err := LoadFrom(dir)
	if err != nil || len(s.Lib) != 1 || s.Lib[0] != "chart.js@4.5.0[sha512-a]" || s.Dev.Entry != "./src/main.pierrot" {
		t.Errorf("reloaded: %+v %v", s, err)
	}
}

func TestSaveLibXML(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.xml"), []byte("<settings></settings>"), 0o644)
	if err := SaveLib(dir, entities.Lib{}); !errors.Is(err, errors.ErrSaveUnsupported) {
		t.Errorf("XML: %v", err)
	}
}
