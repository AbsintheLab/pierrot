package services

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func Load(root string, settings *entities.Settings) (*entities.Project, []entities.Diag) {
	return LoadOverlay(root, settings, nil)
}

// LoadOverlay é o Load com o texto de alguns arquivos vindo da memória (o editor),
// por caminho absoluto, no lugar do que está no disco.
func LoadOverlay(root string, settings *entities.Settings, overlay map[string][]byte) (*entities.Project, []entities.Diag) {
	entry := settings.GetDev().GetEntry()
	if entry == "" {
		entry = "./src/main.pierrot"
	}
	// Arquivo único: um layout só com <Page /> (que não existe em disco) aponta
	// para o arquivo, que vira a página "/".
	single := settings.GetDev().File
	var entrySrc []byte
	if single != "" {
		entry = filepath.Join(filepath.Dir(single), ".pierrot-single")
		entrySrc = []byte(fmt.Sprintf("<script>\nimport { Single } from %q;\nset.Default(Single);\n</script><Page />", "./"+filepath.Base(single)))
	}
	p := &entities.Project{
		Root:     root,
		Settings: settings,
		Entry:    absPath(root, entry),
		Files:    map[string]*entities.CodeInput{},
	}
	p.SrcDir = filepath.Dir(p.Entry)

	var diags []entities.Diag
	var chain []string
	onStack := map[string]bool{}

	var visit func(path string, from entities.Pos)
	visit = func(path string, from entities.Pos) {
		if onStack[path] {
			loop := append(append([]string{}, chain...), path)
			diags = append(diags, entities.Diag{Pos: from, Msg: "import circular: " + strings.Join(rel(root, loop), " → ")})
			return
		}
		if _, done := p.Files[path]; done {
			return
		}
		src, err := os.ReadFile(path)
		if o, ok := overlay[path]; ok {
			src, err = o, nil
		}
		if entrySrc != nil && path == p.Entry {
			src, err = entrySrc, nil
		}
		if err != nil {
			diags = append(diags, entities.Diag{Pos: from, Msg: fmt.Sprintf("não consegui ler %s: %v", rel(root, []string{path})[0], err)})
			return
		}
		code, d := ParseFile(path, src)
		diags = append(diags, d...)
		p.Files[path] = code

		for _, f := range append(append([]string{}, code.Css...), code.Scripts...) {
			if strings.HasPrefix(f, inlineCSSMark) {
				continue
			}
			if _, err := os.Stat(f); err != nil {
				diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: "arquivo importado não existe: " + rel(root, []string{f})[0]})
			}
		}

		onStack[path] = true
		chain = append(chain, path)
		for _, imp := range code.Imports {
			visit(imp.Path, imp.Pos)
		}
		chain = chain[:len(chain)-1]
		delete(onStack, path)
	}
	visit(p.Entry, entities.Pos{File: p.Entry, Line: 1, Col: 1})

	layout := p.Files[p.Entry]
	if layout == nil {
		return p, diags
	}

	resolve := func(key string) string {
		name, ok := layout.Meta[key]
		if !ok {
			return ""
		}
		for _, imp := range layout.Imports {
			if imp.Name == name {
				return imp.Path
			}
		}
		return ""
	}
	defaultFile, fallbackFile := resolve("Default"), resolve("Fallback")
	if defaultFile == "" {
		diags = append(diags, entities.Diag{Pos: entities.Pos{File: p.Entry, Line: 1, Col: 1}, Msg: "falta set.Default(Componente) no layout (página da rota /)"})
	} else {
		p.Pages = append(p.Pages, entities.Page{Route: "/", File: defaultFile})
	}
	if fallbackFile != "" {
		p.Pages = append(p.Pages, entities.Page{Route: "404", File: fallbackFile})
	}

	pagesDir := filepath.Join(p.SrcDir, "pages")
	if single != "" {
		pagesDir = "" // sem pasta de páginas: WalkDir falha e nada é encontrado
	}
	var found []entities.Page
	filepath.WalkDir(pagesDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "index.pierrot" {
			return nil
		}
		if path == defaultFile || path == fallbackFile {
			return nil
		}
		dir, _ := filepath.Rel(pagesDir, filepath.Dir(path))
		found = append(found, entities.Page{Route: "/" + filepath.ToSlash(dir), File: path})
		return nil
	})
	sort.Slice(found, func(i, j int) bool { return found[i].Route < found[j].Route })
	for _, pg := range found {
		visit(pg.File, entities.Pos{File: pg.File, Line: 1, Col: 1})
		p.Pages = append(p.Pages, pg)
	}
	diags = append(diags, loadI18N(p, layout)...)
	p.Rust = loadRust(root)
	return p, diags
}

func rel(root string, paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		if r, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(r, "..") {
			out[i] = r
		} else {
			out[i] = p
		}
	}
	return out
}
