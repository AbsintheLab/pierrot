package commands_init_services

import (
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
		{"main.pierrot", sourceFolder, utils.FormatPierrotMainFile(projectName)},
		{"styles.css", sourceFolder, templates.StylesCss},
		{"robots.txt", assetsFolder, templates.RobotsTXT},
		{"index.pierrot", homeFolder, templates.HomeIndexPIERROT},
		{"styles.css", homeFolder, templates.HomeStyleCSS},
		{"index.pierrot", errorsFolder, templates.ErrorsIndexPIERROT},
		{"styles.css", errorsFolder, templates.ErrorsStyleCSS},
	}

	for _, file := range files {
		targetPath := filepath.Join(file.path, file.name)
		if err := os.WriteFile(targetPath, file.content, 0644); err != nil {
			return err
		}
	}

	return nil
}
