// Package home knows where Pierrot keeps the files that do not belong to a
// project: PIERROT_HOME, or ~/pierrot when the variable is not set. Libraries
// installed by `pierrot download` live in pkg/mod, one folder per
// name@version. cache/fonts keeps the Google Fonts downloaded by builds,
// cache/screenshots keeps the toMatchScreenshot baselines of each project, and
// cache/screenshot-failures keeps the captures of failed comparisons, but only
// when `pierrot test --keep-screenshots` asks for it. Nothing here creates
// folders; whoever writes into them does.
package home

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

func Dir() (string, error) {
	if h := os.Getenv("PIERROT_HOME"); h != "" {
		return filepath.Abs(h)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.UserHome(err)
	}
	return filepath.Join(home, "pierrot"), nil
}

func ModBase() (string, error) {
	h, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "pkg", "mod"), nil
}

func ModDir(base, name, version string) string {
	return filepath.Join(base, filepath.FromSlash(name)+"@"+version)
}

func FontCacheDir() (string, error) {
	h, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "fonts"), nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// ProjectKey names a project inside the cache. It is the folder name turned
// into a slug (lowercase letters, digits and dashes, at most 40 characters)
// followed by the first 8 hex digits of the sha256 of the absolute path. The
// hash keeps two projects with the same folder name from sharing screenshot
// baselines; the slug is only there so a person browsing the cache can tell
// which folder belongs to which project. A name with nothing usable in it
// becomes "projeto".
func ProjectKey(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	sum := sha256.Sum256([]byte(filepath.Clean(abs)))
	name := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-")
	if name == "" {
		name = "projeto"
	}
	if len(name) > 40 {
		name = name[:40]
	}
	return name + "-" + hex.EncodeToString(sum[:])[:8]
}

func ScreenshotDir(root string) (string, error) {
	h, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "screenshots", ProjectKey(root)), nil
}

func ScreenshotFailuresDir(root string) (string, error) {
	h, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "cache", "screenshot-failures", ProjectKey(root)), nil
}
