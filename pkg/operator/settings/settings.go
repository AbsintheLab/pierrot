// Package settings reads and writes a project's settings file. The file can be
// settings.json, settings.yaml, settings.yml or settings.xml, looked up in that
// order, and the folder that holds it is the project root. errors.ErrNoSettings
// means a folder has none of them, which callers use to tell "this is not a
// project" apart from a settings file that exists but is broken. The package
// also builds the settings for single-file mode (SingleFile) and for `pierrot
// dev` (ForDev), and edits the lib block in place (SaveLib).
package settings

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"gopkg.in/yaml.v3"
)

var settingsCandidates = []string{
	"settings.json",
	"settings.yaml",
	"settings.yml",
	"settings.xml",
}

func findSettingsFile(dir string) (string, error) {
	for _, name := range settingsCandidates {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.NoSettings(dir, settingsCandidates)
}

func IsFile(name string) bool {
	base := filepath.Base(name)
	for _, c := range settingsCandidates {
		if base == c {
			return true
		}
	}
	return false
}

func Load() (*entities.Settings, error) { return LoadFrom(".") }

func LoadFrom(dir string) (*entities.Settings, error) {
	path, err := findSettingsFile(dir)
	if err != nil {
		return nil, err
	}
	return LoadFile(path)
}

// LoadPath reads a project's settings and tells where its root is. path is
// either the settings file or the project folder, where the file is looked up
// as in LoadFrom; an empty path means the current folder. The returned root is
// absolute: the folder itself, or the folder that holds the file. Errors from
// reading or decoding the file name the file, so a typo in settings.json
// points straight at it.
func LoadPath(path string) (root string, settings *entities.Settings, err error) {
	if path == "" {
		path = "."
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, errors.ProjectPath(path, err)
	}
	if info.IsDir() {
		settings, err = LoadFrom(abs)
		return abs, settings, err
	}
	settings, err = LoadFile(abs)
	return filepath.Dir(abs), settings, err
}

func LoadFile(path string) (*entities.Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.ReadSettings(path, err)
	}

	var settings entities.Settings

	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".json":
		err = json.Unmarshal(data, &settings)
	case ".yaml", ".yml":
		err = yaml.Unmarshal(data, &settings)
	case ".xml":
		err = xml.Unmarshal(data, &settings)
	default:
		err = errors.SettingsFormat(ext)
	}
	if err != nil {
		return nil, errors.DecodeSettings(path, err)
	}

	return &settings, nil
}
