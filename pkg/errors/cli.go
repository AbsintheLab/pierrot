package errors

import (
	stderrors "errors"
	"fmt"
	"time"
)

func ProjectFileExists(path string) error {
	return fmt.Errorf("%s already exists: run `pierrot init` in a new or empty folder, so no file gets overwritten", path)
}

func InvalidPort(port string) error {
	return fmt.Errorf("%q is not a valid port: use a number from 0 to 65535", port)
}

func PortInUse(port string, err error) error {
	return fmt.Errorf("port %s is in use and dev.strictPort is on, so the next ports are not tried: %w", port, err)
}

func NotCompiledYet() error {
	return stderrors.New("the project has not compiled yet")
}

func MethodNotAllowed(method, allowed string) error {
	return fmt.Errorf("method %s is not allowed here: use %s", method, allowed)
}

func PathNotFound(path string) error {
	return fmt.Errorf("404: nothing is served at %s", path)
}

func NoStreaming() error {
	return stderrors.New("this connection does not support streaming, which live reload needs")
}

func NoTestFiles(suffix string) error {
	return fmt.Errorf("no *%s files found: a test file sits next to what it tests, as index_test.pierrot next to index.pierrot", suffix)
}

func NoTestsToRun(empty []string) error {
	if len(empty) == 1 {
		return fmt.Errorf("no tests to run: %s is empty", empty[0])
	}
	return fmt.Errorf("no tests to run: all %d test files found are empty", len(empty))
}

func TestPathMissing(path string) error {
	return fmt.Errorf("%s does not exist", path)
}

func ReadTestFile(path string, err error) error {
	return fmt.Errorf("could not read the test file %s: %w", path, err)
}

func InTestFile(file string, err error) error {
	return fmt.Errorf("test file %s: %w", file, err)
}

func TestNeedsProject(file, target string) error {
	return fmt.Errorf("%s tests %s, a .pierrot file, but this folder has no settings file: run `pierrot test` from the project root", file, target)
}

func ProjectDoesNotCompile(err error) error {
	return fmt.Errorf("the project does not compile, so its pages cannot be tested:\n%w", err)
}

func NotARoute(file string) error {
	return fmt.Errorf("%s is neither a page nor the project layout: only pages in src/pages/*/index.pierrot, the fallback page and the layout become routes", file)
}

func BundleScript(path, text string) error {
	return fmt.Errorf("could not bundle %s: %s", path, text)
}

func BundleNoOutput(path string) error {
	return fmt.Errorf("esbuild produced no JavaScript for %s", path)
}

func OpenBrowser(err error) error {
	return fmt.Errorf("could not open the browser: %w", err)
}

func WriteSitemap(err error) error {
	return fmt.Errorf("could not write the sitemap: %w", err)
}

func Watcher(err error) error {
	return fmt.Errorf("the file watcher failed: %w", err)
}

func DevAddressChanged() error {
	return stderrors.New("dev.host or dev.port changed: restart pierrot dev to use the new address")
}

func ProxyTarget(prefix, target string) error {
	return fmt.Errorf("dev.proxy %q: %q is not a valid target (expected a URL like http://localhost:8080), so the prefix is not proxied", prefix, target)
}

func ProxyPrefix(prefix string) error {
	return fmt.Errorf("dev.proxy %q: the prefix has to start with / and cannot end with /, so it is not proxied", prefix)
}

func LockNotSaved() error {
	return stderrors.New("Pierrot does not edit XML settings, so the new lib entries were not saved: use JSON or YAML")
}

func EmptyTestFileSkipped(file string) error {
	return fmt.Errorf("%s is empty, so it was skipped", file)
}

func BrowserClosed() error {
	return stderrors.New("the browser closed before the tests finished")
}

func BrowserSilent(wait time.Duration) error {
	return fmt.Errorf("no answer from the browser in %s", wait)
}

func Canceled() error {
	return stderrors.New("the run was canceled")
}

func NoTestNamed(filter string) error {
	return fmt.Errorf("no test has a name matching %q", filter)
}

func NoTestRan() error {
	return stderrors.New("no test ran")
}

func RunnerFailed() error {
	return stderrors.New("the test runner failed")
}

func BaselineMissingInCI(dir string) error {
	return fmt.Errorf("the CI variable is set and this project has no baseline in the cache yet: restore the folder %s from the pipeline cache, or create the baselines with `pierrot test -u`", dir)
}

func SnapshotSize(want, got string) error {
	return fmt.Errorf("different size: baseline %s, current %s", want, got)
}
