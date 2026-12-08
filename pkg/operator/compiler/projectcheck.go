package compiler

import (
	"path/filepath"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
)

func findProject(dir string) (string, *entities.Settings) {
	for {
		s, err := settings.LoadFrom(dir)
		if err == nil {
			return dir, s
		}
		// a broken settings file means there is no project to analyze
		if !errors.Is(err, errors.ErrNoSettings) {
			return "", nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// CheckInProject runs the full analysis (types, props, components) for one
// file of a project, using src as the file's text instead of what is on disk,
// so an editor can check unsaved changes. The project is found by walking up
// from the file's folder to the first folder with a settings file. Only the
// diagnostics of this file are returned. ok is false when the file is outside
// a project, the settings are broken or the layout never reaches the file; the
// caller should then fall back to CheckSource.
func CheckInProject(path string, src []byte) (diags []entities.Diag, ok bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, false
	}
	abs = filepath.Clean(abs)
	root, settings := findProject(filepath.Dir(abs))
	if settings == nil {
		return nil, false
	}
	p, _ := LoadOverlay(root, settings, map[string][]byte{abs: src})
	if p.Files[abs] == nil {
		return nil, false
	}
	for _, d := range Analyze(p) {
		if filepath.Clean(d.Pos.File) == abs {
			diags = append(diags, d)
		}
	}
	return diags, true
}
