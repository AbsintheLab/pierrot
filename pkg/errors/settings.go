package errors

import (
	stderrors "errors"
	"fmt"
	"strings"
)

func NoSettings(dir string, candidates []string) error {
	return fmt.Errorf("%w in %s (looked for %s): run the command from the project folder, or create a project with `pierrot init`", ErrNoSettings, dir, strings.Join(candidates, ", "))
}

func ProjectPath(path string, err error) error {
	return fmt.Errorf("cannot open the project at %s: %w", path, err)
}

func ReadSettings(path string, err error) error {
	return fmt.Errorf("could not read the settings file %s: %w", path, err)
}

func SettingsFormat(ext string) error {
	return fmt.Errorf("settings files ending in %q are not supported: use .json, .yaml, .yml or .xml", ext)
}

func DecodeSettings(path string, err error) error {
	return fmt.Errorf("could not parse the settings file %s: %w", path, err)
}

func EditSettings(path string, err error) error {
	return fmt.Errorf("could not save the lib list into %s: %w", path, err)
}

func SettingsNotJSONObject() error {
	return stderrors.New("the file is not a JSON object (it has to start with {)")
}

func SettingsNotYAMLMap() error {
	return stderrors.New("the file is not a YAML mapping (it has to hold key: value pairs at the top level)")
}

func NotPierrotFile(arg string) error {
	return fmt.Errorf("%s is not a .pierrot file: pass a single .pierrot file, or run the command without arguments to use the whole project", arg)
}

func BuildDir(dir string) error {
	return fmt.Errorf("prd.build points to %s, but the build folder has to be a folder inside the project other than the project root", dir)
}

func OutsideBuildDir(path, name string) error {
	return fmt.Errorf("refusing to write %s/%s: the file would land outside the build folder", path, name)
}

func LibEntry(entry string) error {
	return fmt.Errorf(`invalid lib entry %q: expected "name@version[sha512-…]", with " indirect" at the end when the package is only there as a dependency of another one`, entry)
}

func LibDuplicate(name string) error {
	return fmt.Errorf("lib lists %q more than once: keep a single entry per package", name)
}

func LibEntryName(name string) error {
	return fmt.Errorf("lib has an entry with an invalid npm package name: %q", name)
}

func LibEntryVersion(name, version string) error {
	return fmt.Errorf("lib pins %q to %q, which is not an exact version like 1.2.3", name, version)
}

func UserHome(err error) error {
	return fmt.Errorf("could not find the user's home folder, where Pierrot keeps its packages and cache (set PIERROT_HOME to choose a folder): %w", err)
}
