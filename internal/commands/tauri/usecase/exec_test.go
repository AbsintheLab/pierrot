package usecase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

func TestLoadOrScaffold(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)

	empty := t.TempDir()
	os.Chdir(empty)
	if _, err := loadOrScaffold(); err != nil {
		t.Fatalf("pasta vazia deveria criar o projeto: %v", err)
	}
	for _, f := range []string{"settings.json", "src/main.pierrot", "src/pages/home/index.pierrot"} {
		if _, err := os.Stat(filepath.Join(empty, f)); err != nil {
			t.Errorf("faltou %s", f)
		}
	}
	// app desktop: nada de SEO, robots nem página 404
	main, _ := os.ReadFile(filepath.Join(empty, "src", "main.pierrot"))
	for _, web := range []string{"set.Title", "set.Description", "set.Robots", "set.Charset", "set.Fallback"} {
		if strings.Contains(string(main), web) {
			t.Errorf("main.pierrot do desktop não deveria ter %s", web)
		}
	}
	for _, f := range []string{"src/assets/robots.txt", "src/pages/errors"} {
		if _, err := os.Stat(filepath.Join(empty, f)); err == nil {
			t.Errorf("não deveria existir %s", f)
		}
	}
	// e o projeto compila
	settings, err := utils.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.CompileProject(empty, settings); err != nil {
		t.Errorf("o projeto gerado deveria compilar: %v", err)
	}

	// pasta com arquivos e sem settings: não cria nada por cima
	busy := t.TempDir()
	os.WriteFile(filepath.Join(busy, "algo.txt"), nil, 0o644)
	os.Chdir(busy)
	if _, err := loadOrScaffold(); err == nil {
		t.Fatal("pasta com arquivos e sem settings deveria dar erro")
	}
	if _, err := os.Stat(filepath.Join(busy, "settings.json")); err == nil {
		t.Error("não deveria ter criado settings.json")
	}
}
