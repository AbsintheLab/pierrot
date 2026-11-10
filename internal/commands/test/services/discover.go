package commands_test_services

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services"
)

// discover devolve os arquivos _test.pierrot pedidos: sem caminhos, todos os do projeto; um
// arquivo; ou todos os de uma pasta.
func discover(root string, settings *entities.Settings, paths []string) ([]string, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	skipDir := map[string]bool{"node_modules": true}
	if settings != nil {
		if b := settings.GetPrd().GetBuild(); b != "" {
			if abs, err := filepath.Abs(b); err == nil {
				skipDir[abs] = true
			}
		}
	}
	seen := map[string]bool{}
	var files []string
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("%s não existe", p)
		}
		if !info.IsDir() {
			if !isTestFile(abs) {
				return nil, fmt.Errorf("%s não é um arquivo de teste (nome terminado em %s)", p, services.TestFileSuffix)
			}
			if !seen[abs] {
				seen[abs] = true
				files = append(files, abs)
			}
			continue
		}
		filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != abs && (strings.HasPrefix(d.Name(), ".") || skipDir[d.Name()] || skipDir[path]) {
					return filepath.SkipDir
				}
				return nil
			}
			if isTestFile(path) && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(files)
	return files, nil
}

func isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, services.TestFileSuffix) && len(base) > len(services.TestFileSuffix)
}

// dropEmpty separa os arquivos vazios dos que têm conteúdo. Devolve os que
// ficam e, à parte, os ignorados (caminhos relativos à raiz).
func dropEmpty(root string, files []string) (keep, skipped []string, err error) {
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, fmt.Errorf("não consegui ler %s: %w", relTo(root, f), err)
		}
		if services.IsEmptyTestFile(string(raw)) {
			skipped = append(skipped, relTo(root, f))
			continue
		}
		keep = append(keep, f)
	}
	return keep, skipped, nil
}

func emptyFilesMessage(skipped []string) string {
	if len(skipped) == 1 {
		return skipped[0] + " está vazio"
	}
	return fmt.Sprintf("os %d arquivos de teste encontrados estão vazios", len(skipped))
}
