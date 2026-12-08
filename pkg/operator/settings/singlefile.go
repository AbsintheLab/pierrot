package settings

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// SingleFile builds the settings for single-file mode, used by
// `pierrot dev page.pierrot` and `pierrot build page.pierrot`. There is no
// settings file: Dev.File holds the absolute path of the page, the project root
// is its folder and the production build goes to ./build next to it, minified.
// The working directory is not changed, so callers pass that root along
// themselves. Folders and files without the .pierrot extension are rejected
// with a hint to run the command without arguments for a full project.
func SingleFile(arg string) (*entities.Settings, error) {
	abs, err := filepath.Abs(arg)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || !strings.HasSuffix(abs, ".pierrot") {
		return nil, errors.NotPierrotFile(arg)
	}
	s := &entities.Settings{}
	s.Dev.File = abs
	s.Prd.Build = "./build"
	s.Prd.Minify = true
	return s, nil
}
