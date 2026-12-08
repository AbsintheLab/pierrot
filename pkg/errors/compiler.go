package errors

import (
	stderrors "errors"
	"fmt"
	"strings"
)

func Diagnostics(lines []string) error {
	noun := "errors"
	if len(lines) == 1 {
		noun = "error"
	}
	return fmt.Errorf("%d %s:\n  %s", len(lines), noun, strings.Join(lines, "\n  "))
}

func EmbeddedRuntime() error {
	return stderrors.New("the runtime.js embedded in the binary is empty or invalid, so the binary was built wrong")
}

func LibNotCached(name, dir string) error {
	return fmt.Errorf("%q is in lib but missing from the package cache (%s): run `pierrot download`", name, dir)
}

func LibImport(spec string, err error) error {
	return fmt.Errorf("cannot import %q: %w", spec, err)
}

func NodeBuiltin(name string) error {
	return fmt.Errorf("%q is a Node.js built-in module and does not exist in the browser", name)
}

func LibDependencyMissing(name string) error {
	return fmt.Errorf("a library imports %q, which is not in lib: run `pierrot download %s`", name, name)
}

func LibOrLocalFile(spec string) error {
	return fmt.Errorf(`%q is not in lib (if it is one of your files, write "./%s": without the "./" it is treated as a package)`, spec, spec)
}

func LibMissing(name string) error {
	return fmt.Errorf("%q is not in lib: run `pierrot download %s`", name, name)
}

func LibNoPackageJSON() error {
	return stderrors.New("the installed library has no package.json")
}

func LibPackageJSON(err error) error {
	return fmt.Errorf("the package.json of the library is not valid JSON: %w", err)
}

func LibNotExported() error {
	return stderrors.New(`the library does not export this path (see "exports" in its package.json)`)
}

func LibNoEntry() error {
	return stderrors.New(`could not find the main file of the library (tried "browser", "module" and "main" from its package.json, then index.js)`)
}

func LibPathOutside(rel string) error {
	return fmt.Errorf("%s points outside the library folder", rel)
}

func LibFileMissing(rel string) error {
	return fmt.Errorf("the library has no file %s", rel)
}

func NoFontFaces(url string) error {
	return fmt.Errorf("the Google Fonts answer for %s has no @font-face rule", url)
}

func FontFaceNoURL() error {
	return stderrors.New("an @font-face rule from Google Fonts has no url() source")
}

func FontOutsideHost(url, host string) error {
	return fmt.Errorf("the font file %s is not served from %s", url, host)
}

func NotWoff2(url string) error {
	return fmt.Errorf("%s is not a woff2 font file", url)
}

func NotTestFile(name, suffix string) error {
	return fmt.Errorf("%s is not a test file: test file names end in %s", name, suffix)
}

func TestTargetMissing(stem, file string) error {
	return fmt.Errorf("there is no %s.pierrot (nor %s.html, %s.css and so on) next to %s for it to test", stem, stem, stem, file)
}

func RegexNeverMatches() error {
	return stderrors.New("the pattern can never match anything")
}

func RegexUnsupported() error {
	return stderrors.New("the pattern uses a construct that Gen cannot build a matching string for")
}

func SleepOutsideFunction() error {
	return stderrors.New("time.Sleep has to be called inside a function (function name() { ... })")
}
