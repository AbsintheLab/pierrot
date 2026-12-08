// Package operator is the core of Pierrot. It reads a project, or a single
// .pierrot file, checks it and produces the files of the site; the CLI commands
// are thin loops around it. The real work happens in the subpackages: settings
// reads the project, compiler parses and builds it, output writes or serves the
// result, npm installs libraries and home knows where shared files live.
//
// FileCompiler and TreeCompiler are the two entry points. With devMode false
// they do what `pierrot build` needs: production settings, optional .gz/.br
// copies and the files written to prd.build. With devMode true they do what
// `pierrot dev` needs: readable output, the CSP in a <meta> tag and nothing
// written to disk, so the caller can serve Result.Outputs from memory.
package operator

import (
	"path/filepath"

	"github.com/AbsintheLab/pierrot/pkg/operator/compiler"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
)

type Result = entities.Compilation

// FileCompiler compiles one .pierrot file as if it were a whole site with a
// single page at "/", the mode used by `pierrot build page.pierrot` and
// `pierrot dev page.pierrot`. There is no settings file, no layout and no
// pages folder; the project root is the folder of the file, and outside dev
// mode the build goes to a build folder next to it. progress may be nil;
// otherwise it is called after each stage of compiler.Run.
func FileCompiler(filePath string, devMode bool, progress func(done, total int)) (*Result, error) {
	cfg, err := settings.SingleFile(filePath)
	if err != nil {
		return nil, err
	}
	return compiler.Run(filepath.Dir(cfg.Dev.File), cfg, devMode, progress)
}

// TreeCompiler compiles the project described by a settings file. settingsPath
// is either the file (settings.json, .yaml, .yml or .xml) or the project
// folder, where the file is looked up; an empty path means the current folder.
// The project root is the folder that holds the settings file. A folder
// without one returns settings.ErrNoSettings. progress may be nil; otherwise
// it is called after each stage of compiler.Run.
func TreeCompiler(settingsPath string, devMode bool, progress func(done, total int)) (*Result, error) {
	root, cfg, err := settings.LoadPath(settingsPath)
	if err != nil {
		return nil, err
	}
	return compiler.Run(root, cfg, devMode, progress)
}
