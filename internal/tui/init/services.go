package init

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/templates"
)

const (
	pageFile   = "index.pierrot"
	stylesFile = "styles.css"
)

type projectFile struct {
	path    string
	content string
}

func projectFiles(dir string) []projectFile {
	src := filepath.Join(dir, "src")
	homeDir := filepath.Join(src, "pages", "home")
	errorsDir := filepath.Join(src, "pages", "errors")
	return []projectFile{
		{filepath.Join(dir, "settings.json"), templates.SettingsJson},
		{filepath.Join(dir, ".gitignore"), templates.Gitignore},
		{filepath.Join(src, "main.pierrot"), strings.ReplaceAll(templates.MainPierrot, "{{projectName}}", title(dir))},
		{filepath.Join(src, stylesFile), templates.StylesCss},
		{filepath.Join(src, "assets", "robots.txt"), templates.RobotsTxt},
		{filepath.Join(homeDir, pageFile), templates.HomeIndexPierrot},
		{filepath.Join(homeDir, stylesFile), templates.HomeStyleCss},
		{filepath.Join(errorsDir, pageFile), templates.ErrorsIndexPierrot},
		{filepath.Join(errorsDir, stylesFile), templates.ErrorStylesCss},
	}
}

func createProject(dir string, progress bubbletea.Progress) error {
	files := projectFiles(dir)
	if err := checkFree(files); err != nil {
		return err
	}
	for i, f := range files {
		if err := f.write(); err != nil {
			return err
		}
		progress.Report(i+1, len(files))
	}
	return nil
}

func checkFree(files []projectFile) error {
	for _, f := range files {
		if _, err := os.Stat(f.path); err == nil {
			return errors.ProjectFileExists(f.path)
		}
	}
	return nil
}

func (f projectFile) write() error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f.path, []byte(f.content), 0o644)
}

func title(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		return filepath.Base(abs)
	}
	return dir
}
