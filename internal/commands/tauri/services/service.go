package commands_tauri_services

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/pkg/templates"
)

type TauriService struct{}

func NewTauriService() *TauriService { return &TauriService{} }

const confPath = "src-tauri/tauri.conf.json"

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = "app-" + s
	}
	return strings.TrimRight(s, "-")
}

func (s *TauriService) Init(root string, settings *entities.Settings) error {
	conf := filepath.Join(root, filepath.FromSlash(confPath))
	if _, err := os.Stat(conf); err == nil {
		return fmt.Errorf("%s já existe", confPath)
	}
	name := settings.App.GetName()
	if name == "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		name = filepath.Base(abs)
	}
	quoted, _ := json.Marshal(name)
	dev := settings.GetDev()
	host, port := dev.GetHost(), dev.GetPort()
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "3000"
	}
	dist := strings.TrimPrefix(filepath.ToSlash(settings.GetPrd().GetBuild()), "./")
	if dist == "" {
		dist = "build"
	}
	r := strings.NewReplacer("{{name}}", string(quoted), "{{slug}}", slug(name), "{{host}}", host, "{{port}}", port, "{{dist}}", dist)

	files := []struct {
		path string
		data []byte
	}{
		{confPath, templates.TauriConf},
		{"src-tauri/Cargo.toml", templates.TauriCargo},
		{"src-tauri/build.rs", templates.TauriBuildRS},
		{"src-tauri/src/main.rs", templates.TauriMainRS},
		{"src-tauri/capabilities/default.json", templates.TauriCapability},
		{"src-tauri/.gitignore", templates.TauriGitignore},
	}
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(r.Replace(string(f.data))), 0644); err != nil {
			return err
		}
	}
	return writeIcon(filepath.Join(root, "src-tauri", "icons", "icon.png"))
}

// writeIcon grava um ícone provisório: o Tauri não compila sem icons/icon.png.
// Para o ícone de verdade (e o .ico/.icns do bundle) use `cargo tauri icon <png>`.
func writeIcon(path string) error {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	c := color.RGBA{0x24, 0x2b, 0x3a, 0xff}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			img.Set(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func (s *TauriService) Run(root, sub string, args []string) error {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(confPath))); err != nil {
		return errors.New("src-tauri/ não encontrado: rode `pierrot tauri init` antes")
	}
	if _, err := exec.LookPath("cargo"); err != nil {
		return errors.New("cargo não encontrado: instale o Rust (https://rustup.rs)")
	}
	if exec.Command("cargo", "tauri", "--version").Run() != nil {
		return errors.New("tauri-cli não encontrado: cargo install tauri-cli --version '^2'")
	}
	cmd := exec.Command("cargo", append([]string{"tauri", sub}, args...)...)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C vai para o grupo todo: o tauri-cli encerra o `pierrot dev` e a
	// janela sozinho, então aqui só esperamos ele sair.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	return cmd.Run()
}
