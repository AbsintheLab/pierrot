package utils

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"gopkg.in/yaml.v3"
)

var settingsCandidates = []string{
	"settings.json",
	"settings.yaml",
	"settings.yml",
	"settings.xml",
}

// ErrNoSettings: a pasta não tem settings.json/yaml/yml/xml (não é um projeto).
var ErrNoSettings = errors.New("nenhum arquivo de settings encontrado")

func findSettingsFile(dir string) (string, error) {
	for _, name := range settingsCandidates {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("%w (%s)", ErrNoSettings, strings.Join(settingsCandidates, ", "))
}

func IsSettingsFile(name string) bool {
	base := filepath.Base(name)
	for _, c := range settingsCandidates {
		if base == c {
			return true
		}
	}
	return false
}

func LoadSettings() (*entities.Settings, error) { return LoadSettingsFrom(".") }

func LoadSettingsFrom(dir string) (*entities.Settings, error) {
	path, err := findSettingsFile(dir)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lendo %s: %w", path, err)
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
		err = fmt.Errorf("formato não suportado: %s", ext)
	}
	if err != nil {
		return nil, fmt.Errorf("decodificando %s: %w", path, err)
	}

	return &settings, nil
}
