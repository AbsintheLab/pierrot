package commands_check_services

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

type CheckService struct{}

func NewCheckService() *CheckService { return &CheckService{} }

func (s *CheckService) Source(path string, src []byte) []entities.Diag {
	diags := services.CheckSource(path, string(src))
	// dentro de um projeto, também a análise completa (tipos, imports de @tauri)
	if more, ok := services.CheckInProject(path, src); ok {
		seen := map[string]bool{}
		for _, d := range diags {
			seen[d.Error()] = true
		}
		for _, d := range more {
			if !seen[d.Error()] {
				diags = append(diags, d)
			}
		}
	}
	return diags
}

func (s *CheckService) Files(paths []string, skipDirs []string) ([]entities.Diag, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	skip := map[string]bool{}
	for _, d := range skipDirs {
		if abs, err := filepath.Abs(d); err == nil {
			skip[abs] = true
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
				if path != abs && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || skip[path]) {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) == ".pierrot" && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(files)
	var diags []entities.Diag
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		diags = append(diags, s.Source(f, src)...)
	}
	return diags, nil
}
