package services

import (
	"errors"
	"path/filepath"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

// findProject sobe as pastas a partir de dir até achar um settings.json (ou yaml/xml).
func findProject(dir string) (string, *entities.Settings) {
	for {
		s, err := utils.LoadSettingsFrom(dir)
		if err == nil {
			return dir, s
		}
		if !errors.Is(err, utils.ErrNoSettings) {
			return "", nil // settings inválido: não dá para analisar o projeto
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// CheckInProject faz a análise completa (imports de @tauri, tipos, props) de um
// arquivo do projeto, usando o texto do editor. ok é false quando o arquivo não
// está num projeto ou não é alcançado a partir do main.pierrot.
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
