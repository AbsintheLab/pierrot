package cache

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
)

// baselines is the folder of the toMatchScreenshot baselines
// (home.ScreenshotDir). They are the reference of the tests, not a cache, so
// clean never deletes them.
const baselines = "screenshots"

func cacheDirs() ([]string, error) {
	dir, err := home.Dir()
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(dir, "cache")
	entries, err := os.ReadDir(cache)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if e.Name() != baselines {
			dirs = append(dirs, filepath.Join(cache, e.Name()))
		}
	}
	return dirs, nil
}

func clean(dirs []string, progress bubbletea.Progress) (int64, error) {
	var freed int64
	for i, d := range dirs {
		size := tui.DirSize(d)
		if err := os.RemoveAll(d); err != nil {
			return freed, err
		}
		freed += size
		progress.Report(i+1, len(dirs))
	}
	return freed, nil
}
