// Package compiler turns .pierrot files into a static site.
//
// The work happens in stages. ParseFile splits one file into its script,
// template and style and parses each part. Load starts at the layout, parses
// every component it reaches through imports, finds the routes under pages/
// and loads the translations of set.I18N. Analyze checks the project as a
// whole: unknown components and props, types the checker can prove, missing
// translation keys. Build then produces every output in memory: one HTML file
// per route, bundled JavaScript and CSS, self-hosted fonts, the CSP, sitemap
// and the rewrite rules for dynamic routes.
//
// CompileSite chains those stages, and Run is the complete build used by the
// CLI, which outside dev mode also compresses and writes the site with the
// output package. CheckSource and CheckInProject serve the editor, and
// CompileTestFile compiles the *_test.pierrot files of `pierrot test`.
package compiler

import (
	"path/filepath"

	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/output"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
)

// CompileSite loads, analyzes and builds the project in memory. It stops at
// the first stage that finds problems and returns all of that stage's
// problems as one error, since later stages would only repeat them. The
// loaded project comes back too, because `pierrot test` needs it to find
// which URL serves a given .pierrot file. Nothing is written and the settings
// are used exactly as given.
func CompileSite(root string, cfg *entities.Settings) (*entities.Project, *entities.BuildResult, error) {
	return compileSite(root, cfg, nil)
}

func compileSite(root string, cfg *entities.Settings, s *stages) (*entities.Project, *entities.BuildResult, error) {
	project, diags := Load(root, cfg)
	s.next()
	diags = append(diags, Analyze(project)...)
	s.next()
	if err := JoinDiags(diags); err != nil {
		return nil, nil, err
	}
	result, diags := Build(project)
	s.next()
	if err := JoinDiags(diags); err != nil {
		return nil, nil, err
	}
	return project, result, nil
}

type stages struct {
	done, total int
	report      func(done, total int)
}

func (s *stages) next() {
	if s == nil || s.report == nil {
		return
	}
	s.done++
	s.report(s.done, s.total)
}

// Run is the complete build of the project in root, used by `pierrot build`
// and `pierrot dev`. In dev mode the settings go through settings.ForDev and
// nothing is written; the caller serves Compilation.Outputs from memory. In
// production the outputs get .gz/.br copies when prd.compress is on and are
// written to prd.build with output.Write, which also removes what the
// previous build left behind. progress may be nil; otherwise it is called
// after each stage: read, check and compile, plus compress and write outside
// dev mode.
func Run(root string, cfg *entities.Settings, devMode bool, progress func(done, total int)) (*entities.Compilation, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	s := &stages{total: 5, report: progress}
	if devMode {
		cfg = settings.ForDev(cfg)
		s.total = 3
	}

	project, res, err := compileSite(root, cfg, s)
	if err != nil {
		return nil, err
	}
	out := &entities.Compilation{
		Root:          root,
		Outputs:       res.Outputs,
		Warnings:      res.Warnings,
		Pages:         project.Pages,
		SourceSitemap: res.SourceSitemap,
	}
	if devMode {
		return out, nil
	}

	if cfg.GetPrd().GetCompress() {
		out.Outputs = append(out.Outputs, output.Compress(out.Outputs)...)
	}
	s.next()
	outDir, err := output.Dir(root, cfg)
	if err != nil {
		return nil, err
	}
	if err := output.Write(outDir, out.Outputs); err != nil {
		return nil, err
	}
	s.next()
	out.OutDir = outDir
	return out, nil
}
