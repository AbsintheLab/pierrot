package utils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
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
	s, err := LoadSettingsFrom(dir)
	if err != nil || len(s.Lib) != 1 || s.Lib[0] != "chart.js@4.6.0[sha512-c]" || s.Prd.Build != "./build" {
		t.Errorf("recarregado: %+v %v", s, err)
	}
	if err := SaveLib(dir, entities.Lib{}); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "settings.json"))
	if !strings.Contains(string(got), `"lib": []`) {
		t.Errorf("lib vazia: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json.tmp")); err == nil {
		t.Error("sobrou o temporário")
	}
}

func TestSaveLibYAML(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte("# meu projeto\ndev:\n  entry: ./src/main.pierrot # entrada\nprd:\n  build: ./build\n"), 0o644)
	if err := SaveLib(dir, entities.Lib{"chart.js@4.5.0[sha512-a]"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.yaml"))
	if !strings.Contains(string(b), "# meu projeto") || !strings.Contains(string(b), "# entrada") {
		t.Errorf("perdeu comentário:\n%s", b)
	}
	s, err := LoadSettingsFrom(dir)
	if err != nil || len(s.Lib) != 1 || s.Lib[0] != "chart.js@4.5.0[sha512-a]" || s.Dev.Entry != "./src/main.pierrot" {
		t.Errorf("recarregado: %+v %v", s, err)
	}
}

func TestSaveLibXML(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.xml"), []byte("<settings></settings>"), 0o644)
	if err := SaveLib(dir, entities.Lib{}); err != ErrSaveUnsupported {
		t.Errorf("XML: %v", err)
	}
}

func TestLibEntries(t *testing.T) {
	l := entities.NewLib([]entities.LockEntry{
		{Name: "zeta", Version: "1.0.0", Integrity: "sha512-z"},
		{Name: "@kurkle/color", Version: "0.3.4", Integrity: "sha512-b", Indirect: true},
		{Name: "chart.js", Version: "4.5.0", Integrity: "sha512-aaa=="},
	})
	want := entities.Lib{"chart.js@4.5.0[sha512-aaa==]", "zeta@1.0.0[sha512-z]", "@kurkle/color@0.3.4[sha512-b] indirect"}
	if strings.Join(l, "|") != strings.Join(want, "|") {
		t.Errorf("ordem: %v", l)
	}
	es, err := l.Entries()
	if err != nil || len(es) != 3 || es[2].Name != "@kurkle/color" || !es[2].Indirect || es[0].Version != "4.5.0" || es[0].Integrity != "sha512-aaa==" {
		t.Errorf("entradas: %+v %v", es, err)
	}
	for _, bad := range []string{"", "chart.js", "chart.js@4.5.0", "chart.js@4.5.0[md5-x]", "chart.js[sha512-a]", "@4.5.0[sha512-a]", "a@1.0.0[sha512-a] extra", "a@[sha512-a]"} {
		if _, err := (entities.Lib{bad}).Entries(); err == nil {
			t.Errorf("%q deveria ser inválido", bad)
		}
	}
	if _, err := (entities.Lib{"a@1.0.0[sha512-a]", "a@2.0.0[sha512-b]"}).Entries(); err == nil {
		t.Error("nome repetido")
	}
}

func TestModBase(t *testing.T) {
	t.Setenv("PIERROT_HOME", "/h/pierrot")
	got, err := ModBase()
	if err != nil || filepath.ToSlash(got) != "/h/pierrot/pkg/mod" {
		t.Errorf("ModBase: %q %v", got, err)
	}
	if ModDir("/b", "@k/c", "1.0.0") != filepath.Join("/b", "@k", "c@1.0.0") {
		t.Error("ModDir com escopo")
	}
}
