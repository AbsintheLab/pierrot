package utils

import (
	"fmt"
	"os"
	"path/filepath"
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
