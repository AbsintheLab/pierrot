package cache

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanKeepsBaselinesAndLibs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PIERROT_HOME", home)
	files := map[string]int{
		"cache/fonts/a.woff2":                  1000,
		"cache/screenshot-failures/p/x.png":    500,
		"cache/tauri/desktop/target/app":       24,
		"cache/screenshots/p/hero.png":         300,
		"pkg/mod/chart.js@4.5.0/dist/chart.js": 200,
	}
	for name, size := range files {
		p := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dirs, err := cacheDirs()
	if err != nil {
		t.Fatal(err)
	}
	var reports []string
	freed, err := clean(dirs, func(done, total int) { reports = append(reports, fmt.Sprintf("%d/%d", done, total)) })
	if err != nil || freed != 1524 {
		t.Fatalf("freed %d (%v), expected 1524", freed, err)
	}
	if strings.Join(reports, " ") != "1/3 2/3 3/3" {
		t.Errorf("progress: %v", reports)
	}
	for name := range files {
		_, err := os.Stat(filepath.Join(home, filepath.FromSlash(name)))
		kept := strings.HasPrefix(name, "cache/screenshots/") || strings.HasPrefix(name, "pkg/")
		if kept != (err == nil) {
			t.Errorf("%s: kept=%v, should keep=%v", name, err == nil, kept)
		}
	}
}

func TestCleanWithoutCache(t *testing.T) {
	t.Setenv("PIERROT_HOME", t.TempDir())
	if dirs, err := cacheDirs(); err != nil || dirs != nil {
		t.Fatalf("without a cache there is nothing to delete: %v %v", dirs, err)
	}
}
