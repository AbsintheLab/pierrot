package compiler

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func Load(root string, settings *entities.Settings) (*entities.Project, []entities.Diag) {
	return LoadOverlay(root, settings, nil)
}

// LoadOverlay reads a project starting at its layout (dev.entry, or
// ./src/main.pierrot) and parses every file the layout reaches through
// component imports, reporting files that cannot be read and import cycles
// with the whole chain. It then builds the routes: "/" is the component given
// to set.Default, "404" the one given to set.Fallback, and every
// pages/<path>/index.pierrot becomes /<path>. Last come the translations of
// set.I18N, which repeat each route per language.
//
// overlay replaces the content of files, by absolute path, with text that is
// not on disk yet, as an editor needs. In single-file mode the layout is a
// virtual file that imports the page and renders it as "/".
func LoadOverlay(root string, settings *entities.Settings, overlay map[string][]byte) (*entities.Project, []entities.Diag) {
	entry := settings.GetDev().GetEntry()
	if entry == "" {
		entry = "./src/main.pierrot"
	}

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

	ld := &loader{p: p, root: root, overlay: overlay, entrySrc: entrySrc, onStack: map[string]bool{}}
	ld.visit(p.Entry, entities.Pos{File: p.Entry, Line: 1, Col: 1})
	layout := p.Files[p.Entry]
	if layout == nil {
		return p, ld.diags
	}
	ld.routes(layout, single != "")
	ld.diags = append(ld.diags, loadI18N(p, layout)...)
	return p, ld.diags
}

type loader struct {
	p        *entities.Project
	root     string
	overlay  map[string][]byte
	entrySrc []byte
	diags    []entities.Diag
	chain    []string
	onStack  map[string]bool
}

func (ld *loader) visit(path string, from entities.Pos) {
	if ld.onStack[path] {
		loop := append(append([]string{}, ld.chain...), path)
		ld.diags = append(ld.diags, diagAt(from, errors.ImportCycle(rel(ld.root, loop))))
		return
	}
	if _, done := ld.p.Files[path]; done {
		return
	}
	src, err := ld.read(path)
	if err != nil {
		ld.diags = append(ld.diags, diagAt(from, errors.ReadSource(rel(ld.root, []string{path})[0], err)))
		return
	}
	code, d := ParseFile(path, src)
	ld.diags = append(ld.diags, d...)
	ld.p.Files[path] = code
	ld.checkImported(path, code)

	ld.onStack[path] = true
	ld.chain = append(ld.chain, path)
	for _, imp := range code.Imports {
		ld.visit(imp.Path, imp.Pos)
	}
	ld.chain = ld.chain[:len(ld.chain)-1]
	delete(ld.onStack, path)
}

func (ld *loader) read(path string) ([]byte, error) {
	src, err := os.ReadFile(path)
	if o, ok := ld.overlay[path]; ok {
		src, err = o, nil
	}
	if ld.entrySrc != nil && path == ld.p.Entry {
		src, err = ld.entrySrc, nil
	}
	return src, err
}

func (ld *loader) checkImported(path string, code *entities.CodeInput) {
	for _, f := range append(append([]string{}, code.CSS...), code.Scripts...) {
		if strings.HasPrefix(f, inlineCSSMark) {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			ld.diags = append(ld.diags, diagAt(entities.Pos{File: path, Line: 1, Col: 1}, errors.ImportMissing(rel(ld.root, []string{f})[0])))
		}
	}
}

func (ld *loader) routes(layout *entities.CodeInput, single bool) {
	p := ld.p
	defaultFile, fallbackFile := metaImport(layout, "Default"), metaImport(layout, "Fallback")
	if defaultFile == "" {
		ld.diags = append(ld.diags, diagAt(entities.Pos{File: p.Entry, Line: 1, Col: 1}, errors.NoDefaultPage()))
	} else {
		p.Pages = append(p.Pages, entities.Page{Route: "/", File: defaultFile})
	}
	if fallbackFile != "" {
		p.Pages = append(p.Pages, entities.Page{Route: "404", File: fallbackFile})
	}

	pagesDir := filepath.Join(p.SrcDir, "pages")
	if single {
		// single-file mode has no pages folder: the walk below finds nothing
		pagesDir = ""
	}
	for _, pg := range findPages(pagesDir, defaultFile, fallbackFile) {
		ld.visit(pg.File, entities.Pos{File: pg.File, Line: 1, Col: 1})
		p.Pages = append(p.Pages, pg)
	}
}

func metaImport(layout *entities.CodeInput, key string) string {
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

func findPages(pagesDir, defaultFile, fallbackFile string) []entities.Page {
	var found []entities.Page

	// The callback never fails: a missing pages folder only means there are no
	// extra routes.
	_ = filepath.WalkDir(pagesDir, func(path string, d fs.DirEntry, err error) error {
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
	return found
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
