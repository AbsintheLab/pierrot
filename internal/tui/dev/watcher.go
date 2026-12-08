package dev

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
	"github.com/fsnotify/fsnotify"
)

const debounce = 90 * time.Millisecond

var ignoredDirs = map[string]bool{
	".git": true, "node_modules": true, ".pierrot": true,
	".svelte-kit": true, ".astro": true, "dist": true,
}

func isTempFile(name string) bool {
	base := filepath.Base(name)
	return strings.HasSuffix(base, "~") || strings.HasSuffix(base, ".swp") ||
		strings.HasSuffix(base, ".swx") || strings.HasSuffix(base, ".tmp") ||
		strings.HasPrefix(base, ".#") || (strings.HasPrefix(base, "#") && strings.HasSuffix(base, "#"))
}

// watch rebuilds the project when something in it changes. It watches every
// folder under the root except the build folder and the usual tool folders
// (.git, node_modules, dist...), adds folders created later, and ignores
// editor temporary files, chmod-only events and the sitemap the dev server
// writes itself. Changes are debounced: the build starts 90 ms after the last
// event, so saving many files at once gives a single build. A change to the
// settings file reloads it first, since the build folder may have moved.
func watch(ctx context.Context, d *devServer) error {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer func() { _ = fw.Close() }()
	w := &watcher{d: d, fw: fw}
	w.addTree(d.root)

	timer := time.NewTimer(debounce)
	timer.Stop()
	settingsChanged := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-fw.Events:
			if !ok {
				return nil
			}
			if w.wantsBuild(ev) {
				settingsChanged = settingsChanged || settings.IsFile(ev.Name)
				timer.Reset(debounce)
			}
		case <-timer.C:
			if settingsChanged {
				settingsChanged = false
				d.reloadSettings()
			}
			d.rebuild()
		case err, ok := <-fw.Errors:
			if !ok {
				return nil
			}
			d.logf("error: %v", errors.Watcher(err))
		}
	}
}

type watcher struct {
	d  *devServer
	fw *fsnotify.Watcher
}

func (w *watcher) wantsBuild(ev fsnotify.Event) bool {
	if isTempFile(ev.Name) || w.d.isSelfWrite(ev.Name) {
		return false
	}
	if ev.Has(fsnotify.Create) {
		if st, err := os.Stat(ev.Name); err == nil && st.IsDir() && !w.skip(ev.Name) {
			w.addTree(ev.Name)
		}
	}
	if w.inBuildDir(ev.Name) {
		return false
	}
	return !ev.Has(fsnotify.Chmod) || ev.Has(fsnotify.Write)
}

func (w *watcher) addTree(dir string) {
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return nil
		}
		if w.skip(p) {
			return filepath.SkipDir
		}
		_ = w.fw.Add(p)
		return nil
	})
}

func (w *watcher) skip(dir string) bool {
	rel, err := filepath.Rel(w.d.root, dir)
	if err != nil {
		return true
	}
	if out := w.d.settings.Load().Prd.Build; out != "" && filepath.Clean(rel) == filepath.Clean(out) {
		return true
	}
	return ignoredDirs[filepath.Base(dir)] && rel != "."
}

func (w *watcher) inBuildDir(file string) bool {
	out := w.d.settings.Load().Prd.Build
	rel, err := filepath.Rel(w.d.root, file)
	if out == "" || err != nil {
		return false
	}
	o := filepath.Clean(out)
	return rel == o || strings.HasPrefix(rel, o+string(filepath.Separator))
}

func (d *devServer) reloadSettings() {
	old := d.settings.Load()
	// single-file mode has no settings file to reload
	if old.Dev.File != "" {
		return
	}
	next, err := settings.LoadFrom(d.root)
	if err != nil {
		return
	}
	if next.Dev.Host != old.Dev.Host || next.Dev.Port != old.Dev.Port {
		d.warn(errors.DevAddressChanged())
	}
	d.settings.Store(next)
}
