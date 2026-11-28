package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func PierrotHome() (string, error) {
	if h := os.Getenv("PIERROT_HOME"); h != "" {
		return filepath.Abs(h)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("não achei a pasta do usuário (defina PIERROT_HOME): %w", err)
	}
	return filepath.Join(home, "pierrot"), nil
}

func ModBase() (string, error) {
	h, err := PierrotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "pkg", "mod"), nil
}

func ModDir(base, name, version string) string {
	return filepath.Join(base, filepath.FromSlash(name)+"@"+version)
}

func FontCacheDir() (string, error) {
	h, err := PierrotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "fonts"), nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// ProjectKey identifica um projeto no cache: o nome da pasta e um pedaço do hash
// do caminho absoluto, para duas pastas com o mesmo nome não se misturarem.
func ProjectKey(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	sum := sha256.Sum256([]byte(filepath.Clean(abs)))
	name := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-")
	if name == "" {
		name = "projeto"
	}
	if len(name) > 40 {
		name = name[:40]
	}
	return name + "-" + hex.EncodeToString(sum[:])[:8]
}

// ScreenshotDir é onde ficam os baselines de toMatchScreenshot de um projeto.
// Persistem entre execuções, como o cache de fontes, e não vão para o projeto.
func ScreenshotDir(root string) (string, error) {
	h, err := PierrotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "screenshots", ProjectKey(root)), nil
}

// ScreenshotFailuresDir é onde `pierrot test --keep-screenshots` deixa a captura
// e o diff das falhas. Sem a flag nada é gravado aqui.
func ScreenshotFailuresDir(root string) (string, error) {
	h, err := PierrotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "screenshot-failures", ProjectKey(root)), nil
}

// TauriDir é onde o pierrot gera o tauri.conf.json, o Cargo.toml e o target/ do
// Rust de um projeto: no cache, fora do projeto.
func TauriDir(root string) (string, error) {
	h, err := PierrotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "tauri", ProjectKey(root)), nil
}
