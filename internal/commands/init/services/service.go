package commands_init_services

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/ViitoJooj/pierrot/pkg/templates"
)

type ProjectService struct{}

func NewProjectService() *ProjectService {
	return &ProjectService{}
}

func (s *ProjectService) CreateFolders(projectName string) error {
	folders := []string{
		filepath.Join(projectName, "src", "assets"),
		filepath.Join(projectName, "src", "pages", "home"),
		filepath.Join(projectName, "src", "pages", "errors"),
	}

	for _, folder := range folders {
		if err := os.MkdirAll(folder, 0755); err != nil {
			return err
		}
	}

	return nil
}

func (s *ProjectService) CreateFiles(projectName string) error {
	sourceFolder := filepath.Join(projectName, "src")
	assetsFolder := filepath.Join(sourceFolder, "assets")
	homeFolder := filepath.Join(sourceFolder, "pages", "home")
	errorsFolder := filepath.Join(sourceFolder, "pages", "errors")

	files := []struct {
		name    string
		path    string
		content []byte
	}{
		{"settings.json", projectName, templates.SettingsJSON},
		{".gitignore", projectName, templates.Gitignore},
		{"main.pierrot", sourceFolder, utils.FormatPierrotMainFile(title(projectName))},
		{"styles.css", sourceFolder, templates.StylesCss},
		{"robots.txt", assetsFolder, templates.RobotsTXT},
		{"index.pierrot", homeFolder, templates.HomeIndexPIERROT},
		{"styles.css", homeFolder, templates.HomeStyleCSS},
		{"index.pierrot", errorsFolder, templates.ErrorsIndexPIERROT},
		{"styles.css", errorsFolder, templates.ErrorsStyleCSS},
	}

	// nunca sobrescreve: confere tudo antes de gravar o primeiro arquivo
	for _, file := range files {
		targetPath := filepath.Join(file.path, file.name)
		if _, err := os.Stat(targetPath); err == nil {
			return fmt.Errorf("%s já existe; rode o init numa pasta nova ou vazia", targetPath)
		}
	}

	for _, file := range files {
		targetPath := filepath.Join(file.path, file.name)
		if err := os.WriteFile(targetPath, file.content, 0644); err != nil {
			return err
		}
	}

	return nil
}

// title é o nome da pasta do projeto (funciona para "." e para caminhos).
func title(projectName string) string {
	if abs, err := filepath.Abs(projectName); err == nil {
		return filepath.Base(abs)
	}
	return projectName
}

// CreateDesktop cria o projeto para app desktop (pierrot tauri init em pasta vazia):
// sem o que só serve a web (título e descrição de SEO, robots.txt, página 404).
func (s *ProjectService) CreateDesktop(projectName string) error {
	src := filepath.Join(projectName, "src")
	home := filepath.Join(src, "pages", "home")
	if err := os.MkdirAll(home, 0755); err != nil {
		return err
	}
	for _, f := range []struct {
		dir, name string
		content   []byte
	}{
		{projectName, "settings.json", templates.SettingsJSON},
		{projectName, ".gitignore", templates.Gitignore},
		{src, "main.pierrot", templates.MainDesktopPIERROT},
		{src, "styles.css", templates.StylesCss},
		{home, "index.pierrot", templates.HomeIndexPIERROT},
		{home, "styles.css", templates.HomeStyleCSS},
	} {
		if err := os.WriteFile(filepath.Join(f.dir, f.name), f.content, 0644); err != nil {
			return err
		}
	}
	return nil
}
