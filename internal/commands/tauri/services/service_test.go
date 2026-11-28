package commands_tauri_services

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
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

func project(t *testing.T) string {
	t.Helper()
	t.Setenv("PIERROT_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "meu-site")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// init cria só o main.rs: nada de tauri.conf.json, Cargo.toml nem .gitignore no projeto.
func TestInitCreatesOnlyMainRS(t *testing.T) {
	root := project(t)
	svc := NewTauriService()
	if err := svc.Init(root); err != nil {
		t.Fatal(err)
	}
	var files []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if len(files) != 1 || files[0] != MainRS {
		t.Fatalf("esperava só %s, veio %v", MainRS, files)
	}
	if err := svc.Init(root); err == nil {
		t.Error("segundo init deveria falhar")
	}
}

func TestGenerateMergesSettingsIntoCache(t *testing.T) {
	root := project(t)
	svc := NewTauriService()
	if err := svc.Init(root); err != nil {
		t.Fatal(err)
	}
	s := &entities.Settings{}
	s.Dev.Port = "4000"
	s.Prd.Build = "./dist"
	s.Tauri = entities.Tauri{Name: `Meu "App"`, Width: 800, Dependencies: map[string]string{"serde": "1 +derive", "rusqlite": "0.31", "reqwest": "0.12 +json +stream", "tokio": `{ version = "1", features = ["time"] }`}}

	cache, err := svc.Generate(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(cache, root) {
		t.Errorf("o cache deveria ficar fora do projeto: %s", cache)
	}
	raw, _ := os.ReadFile(filepath.Join(cache, "src-tauri", "tauri.conf.json"))
	var conf struct {
		ProductName string `json:"productName"`
		Identifier  string `json:"identifier"`
		Build       struct {
			DevUrl       string `json:"devUrl"`
			FrontendDist string `json:"frontendDist"`
		} `json:"build"`
		App struct {
			Windows []struct{ Width, Height int } `json:"windows"`
		} `json:"app"`
	}
	if err := json.Unmarshal(raw, &conf); err != nil {
		t.Fatalf("tauri.conf.json inválido: %v\n%s", err, raw)
	}
	if conf.ProductName != `Meu "App"` || conf.Identifier != "com.pierrot.meu-app" || conf.Build.DevUrl != "http://localhost:4000" {
		t.Errorf("conf errado: %+v", conf)
	}
	if conf.Build.FrontendDist != filepath.Join(root, "dist") {
		t.Errorf("frontendDist deveria ser a pasta de build do projeto: %s", conf.Build.FrontendDist)
	}
	if w := conf.App.Windows; len(w) != 1 || w[0].Width != 800 || w[0].Height != 700 {
		t.Errorf("janela: %+v", w)
	}
	cargo, _ := os.ReadFile(filepath.Join(cache, "src-tauri", "Cargo.toml"))
	for _, want := range []string{`name = "meu-app"`, `path = "` + filepath.Join(root, "src-tauri", "src", "main.rs") + `"`, `"rusqlite" = "0.31"`, `"serde" = { version = "1", features = ["derive"] }`, `"reqwest" = { version = "0.12", features = ["json", "stream"] }`, `"tokio" = { version = "1", features = ["time"] }`, "[profile.release]", "lto = true"} {
		if !strings.Contains(string(cargo), want) {
			t.Errorf("Cargo.toml sem %q:\n%s", want, cargo)
		}
	}
	if _, err := os.Stat(filepath.Join(cache, "src-tauri", "icons", "icon.png")); err != nil {
		t.Error("faltou o ícone")
	}

	// segunda geração não pode mexer nos arquivos: o cargo recompilaria tudo
	path := filepath.Join(cache, "src-tauri", "Cargo.toml")
	before, _ := os.Stat(path)
	if _, err := svc.Generate(root, s); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("Cargo.toml foi reescrito sem mudança")
	}
}

func TestGenerateNeedsInit(t *testing.T) {
	root := project(t)
	if _, err := NewTauriService().Generate(root, &entities.Settings{}); err == nil || !strings.Contains(err.Error(), "tauri init") {
		t.Fatalf("esperava pedir o init: %v", err)
	}
}

// O Tauri recusa ícone que não é RGBA ("icon ... is not RGBA"): o provisório e o do settings têm que passar.
func TestIconIsRGBA(t *testing.T) {
	data, err := iconBytes(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRGBA(data); err != nil {
		t.Fatalf("ícone provisório: %v", err)
	}

	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "rgb.png"), rgbPNG(t), 0o644)
	if _, err := iconBytes(root, "rgb.png"); err == nil || !strings.Contains(err.Error(), "RGBA") {
		t.Errorf("PNG sem alfa deveria dar erro claro: %v", err)
	}
	os.WriteFile(filepath.Join(root, "ok.png"), data, 0o644)
	if _, err := iconBytes(root, "ok.png"); err != nil {
		t.Errorf("PNG RGBA deveria passar: %v", err)
	}
	os.WriteFile(filepath.Join(root, "x.png"), []byte("nao sou png"), 0o644)
	if _, err := iconBytes(root, "x.png"); err == nil {
		t.Error("arquivo que não é PNG deveria dar erro")
	}
}

func rgbPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 0xff // tudo opaco: o encoder grava RGB
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
