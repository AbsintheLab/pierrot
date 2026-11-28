package commands_dev_services

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViitoJooj/pierrot/internal/utils"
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

func watch(ctx context.Context, d *devServer) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	skip := func(path string) bool {
		rel, err := filepath.Rel(d.root, path)
		if err != nil {
			return true
		}
		if out := d.settings.Load().GetPrd().GetBuild(); out != "" && filepath.Clean(rel) == filepath.Clean(out) {
			return true
		}
		return ignoredDirs[filepath.Base(path)] && rel != "."
	}
	add := func(dir string) {
		filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.IsDir() {
				return nil
			}
			if skip(p) {
				return filepath.SkipDir
			}
			w.Add(p)
			return nil
		})
	}
	add(d.root)

	timer := time.NewTimer(debounce)
	timer.Stop()
	settingsChanged := false

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if isTempFile(ev.Name) {
				continue
			}
			if d.isSelfWrite(ev.Name) {
				continue
			}
			if ev.Has(fsnotify.Create) {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() && !skip(ev.Name) {
					add(ev.Name)
				}
			}
			if rel, err := filepath.Rel(d.root, ev.Name); err == nil {
				if out := d.settings.Load().GetPrd().GetBuild(); out != "" {
					o := filepath.Clean(out)
					if rel == o || strings.HasPrefix(rel, o+string(filepath.Separator)) {
						continue
					}
				}
			}
			if utils.IsSettingsFile(ev.Name) {
				settingsChanged = true
			}
			if ev.Has(fsnotify.Chmod) && !ev.Has(fsnotify.Write) {
				continue
			}
			timer.Reset(debounce)
		case <-timer.C:
			if settingsChanged {
				settingsChanged = false
				reloadSettings(d)
			}
			d.rebuild()
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			d.logf("erro no watcher: %v", err)
		}
	}
}

func reloadSettings(d *devServer) {
	if d.settings.Load().GetDev().File != "" {
		return // arquivo único: não há settings.json para recarregar
	}
	next, err := utils.LoadSettingsFrom(d.root)
	if err != nil {
		d.logf("aviso: settings inválido, mantendo o anterior: %v", err)
		return
	}
	old := d.settings.Load()
	if next.GetDev().GetHost() != old.GetDev().GetHost() || next.GetDev().GetPort() != old.GetDev().GetPort() {
		d.logf("aviso: host/porta mudaram, reinicie o dev para valer")
	}
	d.settings.Store(next)
}
