package commands_tauri_services

import (
	"bytes"
	"context"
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
	"sort"
	"strings"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/tauri/contracts"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/ViitoJooj/pierrot/pkg/templates"
)

type TauriService struct{}

func NewTauriService() *TauriService { return &TauriService{} }

// MainRS é o único arquivo Rust do projeto; o resto o pierrot gera no cache.
const MainRS = "src-tauri/src/main.rs"

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		s = "app-" + s
	}
	return strings.TrimRight(s, "-")
}

func (s *TauriService) Init(root string) error {
	p := filepath.Join(root, filepath.FromSlash(MainRS))
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("%s já existe", MainRS)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, templates.TauriMainRS, 0o644)
}

func (s *TauriService) Generate(root string, settings *entities.Settings) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	mainRS := filepath.Join(absRoot, filepath.FromSlash(MainRS))
	if _, err := os.Stat(mainRS); err != nil {
		return "", fmt.Errorf("%s não encontrado: rode `pierrot tauri init` antes", MainRS)
	}
	cache, err := utils.TauriDir(absRoot)
	if err != nil {
		return "", err
	}
	tdir := filepath.Join(cache, "src-tauri")

	t := settings.GetTauri()
	name := firstNonEmpty(t.Name, settings.App.GetName(), filepath.Base(absRoot))
	version := firstNonEmpty(t.Version, settings.App.GetVersion(), "0.1.0")
	crate := slug(name)
	ident := firstNonEmpty(t.Identifier, "com.pierrot."+crate)
	width, height := orInt(t.Width, 1000), orInt(t.Height, 700)

	dev := settings.GetDev()
	host, port := firstNonEmpty(dev.GetHost(), "localhost"), firstNonEmpty(dev.GetPort(), "3000")
	dist := firstNonEmpty(settings.GetPrd().GetBuild(), "./build")
	if !filepath.IsAbs(dist) {
		dist = filepath.Join(absRoot, dist)
	}
	// com devUrl o Tauri não lê a pasta, mas confere que ela existe
	if err := os.MkdirAll(dist, 0o755); err != nil {
		return "", err
	}

	conf, _ := json.MarshalIndent(map[string]any{
		"$schema":     "https://schema.tauri.app/config/2",
		"productName": name,
		"version":     version,
		"identifier":  ident,
		"build":       map[string]any{"devUrl": "http://" + host + ":" + port, "frontendDist": dist},
		"app": map[string]any{
			"withGlobalTauri": true,
			"windows":         []any{map[string]any{"title": name, "width": width, "height": height}},
			"security":        map[string]any{"csp": nil},
		},
		"bundle": map[string]any{"active": true, "targets": "all", "icon": []string{"icons/icon.png"}},
	}, "", "  ")

	icon, err := iconBytes(absRoot, t.Icon)
	if err != nil {
		return "", err
	}
	files := map[string][]byte{
		"Cargo.toml":                cargoToml(crate, version, mainRS, t.Dependencies),
		"build.rs":                  templates.TauriBuildRS,
		"tauri.conf.json":           append(conf, '\n'),
		"capabilities/default.json": templates.TauriCapability,
		"icons/icon.png":            icon,
	}
	for rel, data := range files {
		if err := writeIfChanged(filepath.Join(tdir, filepath.FromSlash(rel)), data); err != nil {
			return "", err
		}
	}
	return cache, nil
}

func cargoToml(crate, version, mainRS string, deps map[string]string) []byte {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var b bytes.Buffer
	fmt.Fprintf(&b, "[package]\nname = %s\nversion = %s\nedition = \"2021\"\n\n", q(crate), q(version))
	fmt.Fprintf(&b, "[[bin]]\nname = %s\npath = %s\n\n", q(crate), q(mainRS))
	b.WriteString("[build-dependencies]\ntauri-build = \"2\"\n\n[dependencies]\ntauri = \"2\"\n")
	names := make([]string, 0, len(deps))
	for n := range deps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(&b, "%s = %s\n", q(n), depSpec(deps[n], q))
	}
	// binário menor: o preço é um build de release mais lento
	b.WriteString("\n[profile.release]\nopt-level = \"s\"\nlto = true\ncodegen-units = 1\npanic = \"abort\"\nstrip = true\n")
	return b.Bytes()
}

// depSpec converte o valor de tauri.dependencies para o lado direito do Cargo.toml:
// "0.12" vira "0.12"; "0.12 +json +stream" vira { version = "0.12", features = ["json", "stream"] };
// um texto que começa com { é usado como está (tabela TOML completa).
func depSpec(v string, q func(string) string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "{") {
		return v
	}
	fields := strings.Fields(v)
	if len(fields) <= 1 {
		return q(v)
	}
	var feats []string
	for _, f := range fields[1:] {
		feats = append(feats, q(strings.TrimPrefix(f, "+")))
	}
	return "{ version = " + q(fields[0]) + ", features = [" + strings.Join(feats, ", ") + "] }"
}

// writeIfChanged evita mexer no mtime: o cargo recompila tudo se o Cargo.toml
// ou o tauri.conf.json parecerem novos.
func writeIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// iconBytes: o PNG do settings, ou um provisório (o Tauri não compila sem ícone).
func iconBytes(root, configured string) ([]byte, error) {
	if configured != "" {
		p := configured
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("tauri.icon: %w", err)
		}
		if err := checkRGBA(data); err != nil {
			return nil, fmt.Errorf("tauri.icon (%s): %w", configured, err)
		}
		return data, nil
	}
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	c := color.RGBA{0x24, 0x2b, 0x3a, 0xff}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			img.Set(x, y, c)
		}
	}
	// o Tauri exige PNG RGBA, e o encoder grava RGB quando todos os pixels são opacos
	img.Set(0, 0, color.RGBA{})
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// checkRGBA confere o cabeçalho: o Tauri só aceita PNG com canal alfa (RGBA).
func checkRGBA(data []byte) error {
	const pngSig = "\x89PNG\r\n\x1a\n"
	if len(data) < 26 || string(data[:8]) != pngSig {
		return errors.New("não é um PNG")
	}
	if data[25] != 6 {
		return errors.New("o PNG precisa ter canal alfa (RGBA); exporte com transparência")
	}
	return nil
}

func (s *TauriService) Run(ctx context.Context, dir, sub string, args []string, opts contracts.RunOpts) error {
	if _, err := exec.LookPath("cargo"); err != nil {
		return errors.New("cargo não encontrado: instale o Rust (https://rustup.rs)")
	}
	if exec.Command("cargo", "tauri", "--version").Run() != nil {
		return errors.New("tauri-cli não encontrado: cargo install tauri-cli --version '^2'")
	}
	cmd := exec.CommandContext(ctx, "cargo", append([]string{"tauri", sub}, args...)...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if !opts.Verbose {
		f := logFilter{cache: dir, root: opts.Root}
		out, errw := &lineWriter{dst: os.Stdout, f: f}, &lineWriter{dst: os.Stderr, f: f}
		defer out.Flush()
		defer errw.Flush()
		cmd.Stdout, cmd.Stderr = out, errw
		// com a saída num pipe, o cargo e o tauri-cli desligariam as cores
		if st, err := os.Stderr.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			cmd.Env = append(os.Environ(), "CARGO_TERM_COLOR=always", "CLICOLOR_FORCE=1")
		}
	}
	cmd.Cancel = func() error {
		if cmd.Process.Signal(os.Interrupt) != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	// Ctrl+C vai para o grupo todo: o tauri-cli fecha a janela sozinho, então
	// aqui só esperamos ele sair.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	return cmd.Run()
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func orInt(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}
