package commands_build_services

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services"
	"github.com/andybalholm/brotli"
)

type BuildService struct{}

func NewBuildService() *BuildService {
	return &BuildService{}
}

func (s *BuildService) Compile(root string, settings *entities.Settings) ([]entities.CodeOutput, []string, error) {
	result, err := services.CompileProject(root, settings)
	if err != nil {
		return nil, nil, err
	}
	outputs := result.Outputs
	if settings.GetPrd().GetCompress() && !settings.GetPrd().GetTauri() {
		outputs = append(outputs, compressAll(outputs)...)
	}
	return outputs, result.Warnings, nil
}

var compressible = map[string]bool{".html": true, ".js": true, ".css": true, ".txt": true, ".svg": true, ".json": true, ".xml": true}

func compressAll(outputs []entities.CodeOutput) []entities.CodeOutput {
	var extra []entities.CodeOutput
	for _, o := range outputs {
		if len(o.Document) <= 256 || !compressible[strings.ToLower(filepath.Ext(o.Name))] {
			continue
		}
		var gz bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
		zw.Write(o.Document)
		zw.Close()
		if gz.Len() < len(o.Document) {
			extra = append(extra, entities.CodeOutput{Name: o.Name + ".gz", Path: o.Path, Document: gz.Bytes()})
		}
		var br bytes.Buffer
		bw := brotli.NewWriterLevel(&br, brotli.BestCompression)
		bw.Write(o.Document)
		bw.Close()
		if br.Len() < len(o.Document) {
			extra = append(extra, entities.CodeOutput{Name: o.Name + ".br", Path: o.Path, Document: br.Bytes()})
		}
	}
	return extra
}

func (s *BuildService) OutputDir(root string, settings *entities.Settings) (string, error) {
	outDir := settings.GetPrd().GetBuild()
	if outDir == "" {
		outDir = "./build"
	}
	outDir, err := filepath.Abs(outDir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, outDir); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("prd.build (%s) precisa ser uma pasta dentro do projeto, diferente da raiz", outDir)
	}
	return outDir, nil
}

const manifestName = ".pierrot-manifest"

func readManifest(outDir string) ([]string, bool) {
	data, err := os.ReadFile(filepath.Join(outDir, manifestName))
	if err != nil {
		return nil, false
	}
	var files []string
	if json.Unmarshal(data, &files) != nil {
		return nil, false
	}
	return files, true
}

func inside(rel string) bool {
	return rel != "" && !filepath.IsAbs(rel) && filepath.ToSlash(filepath.Clean(rel)) == rel && !strings.HasPrefix(rel, "../") && rel != ".."
}

func (s *BuildService) Write(outDir string, outputs []entities.CodeOutput) error {
	prev, hasManifest := readManifest(outDir)
	if !hasManifest {
		if err := os.RemoveAll(filepath.Join(outDir, "_pierrot")); err != nil {
			return err
		}
	}

	written := make([]string, 0, len(outputs))
	keep := map[string]bool{}
	for _, o := range outputs {
		dest := filepath.Join(outDir, filepath.FromSlash(o.Path), o.Name)
		rel, err := filepath.Rel(outDir, dest)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("destino fora da pasta de build: %s/%s", o.Path, o.Name)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, o.Document, 0o644); err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		written = append(written, rel)
		keep[rel] = true
	}

	for _, rel := range prev {
		if keep[rel] || !inside(rel) {
			continue
		}
		path := filepath.Join(outDir, filepath.FromSlash(rel))
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}

		for dir := filepath.Dir(path); dir != outDir && strings.HasPrefix(dir, outDir); dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}

	sort.Strings(written)
	data, _ := json.Marshal(written)
	return os.WriteFile(filepath.Join(outDir, manifestName), data, 0o644)
}
