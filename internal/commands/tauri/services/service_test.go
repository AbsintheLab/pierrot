package commands_tauri_services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Meu App!": "meu-app", "9lives": "app-9lives", "": "app", "ok": "ok"} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, quero %q", in, got, want)
		}
	}
}

func TestInitCreatesTauriProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "meu-site")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &entities.Settings{}
	s.Dev.Port = "4000"
	s.Prd.Build = "./dist"
	s.App.Name = `Meu "App"`
	svc := NewTauriService()
	if err := svc.Init(root, s); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Cargo.toml", "build.rs", "src/main.rs", "capabilities/default.json", ".gitignore", "icons/icon.png"} {
		if _, err := os.Stat(filepath.Join(root, "src-tauri", filepath.FromSlash(f))); err != nil {
			t.Errorf("faltou src-tauri/%s", f)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(root, "src-tauri", "tauri.conf.json"))
	var conf struct {
		ProductName string `json:"productName"`
		Build       struct {
			DevUrl       string `json:"devUrl"`
			FrontendDist string `json:"frontendDist"`
		} `json:"build"`
	}
	if err := json.Unmarshal(raw, &conf); err != nil {
		t.Fatalf("tauri.conf.json inválido: %v\n%s", err, raw)
	}
	if conf.ProductName != `Meu "App"` || conf.Build.DevUrl != "http://localhost:4000" || conf.Build.FrontendDist != "../dist" {
		t.Errorf("conf errado: %+v", conf)
	}
	cargo, _ := os.ReadFile(filepath.Join(root, "src-tauri", "Cargo.toml"))
	if !strings.Contains(string(cargo), `name = "meu-app"`) {
		t.Errorf("Cargo.toml sem o nome: %s", cargo)
	}
	if err := svc.Init(root, s); err == nil {
		t.Error("segundo init deveria falhar")
	}
}

func TestRunNeedsInit(t *testing.T) {
	if err := NewTauriService().Run(t.TempDir(), "dev", nil); err == nil || !strings.Contains(err.Error(), "tauri init") {
		t.Fatalf("esperava pedir o init: %v", err)
	}
}
