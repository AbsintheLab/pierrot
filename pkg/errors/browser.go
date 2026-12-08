package errors

import (
	stderrors "errors"
	"fmt"
)

func BrowserNotFound(name string) error {
	return fmt.Errorf("browser %q not found: give the path or command name of a Chromium-based browser (--browser or PIERROT_BROWSER)", name)
}

func NoChromium() error {
	return stderrors.New("no Chromium-based browser found (Chrome, Chromium, Edge or Brave): install one, or point to it with --browser or PIERROT_BROWSER")
}

func BrowserStart(path string, err error) error {
	return fmt.Errorf("could not start the browser %s: %w", path, err)
}

func BrowserNotReady() error {
	return stderrors.New("the browser is not ready yet")
}

func BrowserDisconnected(err error) error {
	return fmt.Errorf("lost the connection to the browser: %w", err)
}

func BrowserTimeout(method string) error {
	return fmt.Errorf("the browser did not answer %s in time", method)
}

func DevToolsPort() error {
	return stderrors.New("the browser did not open its DevTools port within 10 seconds (hover, click, key presses and screenshots need it)")
}

func DevToolsConnect(err error) error {
	return fmt.Errorf("could not connect to the DevTools protocol of the browser: %w", err)
}

func DevToolsTabs(err error) error {
	return fmt.Errorf("could not list the browser tabs through DevTools: %w", err)
}

func DevToolsCall(message string) error {
	return fmt.Errorf("the browser refused a DevTools command: %s", message)
}

func RunnerTabMissing() error {
	return stderrors.New("the test runner tab is not open in the browser")
}

func HostNotAllowed(host string) error {
	return fmt.Errorf("host %q is not allowed: the test server only answers requests sent to its own address", host)
}

func OriginNotAllowed(origin string) error {
	return fmt.Errorf("origin %q is not allowed: only pages served by the test server can drive the test browser", origin)
}

func BadRequest() error {
	return stderrors.New("the request body is not the JSON this endpoint expects")
}

func HoverFailed(err error) error {
	return fmt.Errorf("hover failed: %w", err)
}

func ClickFailed(err error) error {
	return fmt.Errorf("click failed: %w", err)
}

func InvalidKey() error {
	return stderrors.New("invalid key: the key name and code take up to 32 characters, the text up to 8")
}

func KeyPressFailed(err error) error {
	return fmt.Errorf("key press failed: %w", err)
}

func UnknownTestFile() error {
	return stderrors.New("unknown test file: it is not part of this run")
}

func ScreenshotName() error {
	return stderrors.New("invalid screenshot name: use letters, digits, '.', '-' and '_', up to 80 characters, starting with a letter or digit")
}

func CaptureRegion(width, height float64) error {
	return fmt.Errorf("invalid capture region (%gx%g): width and height go from 1 to 10000 pixels", width, height)
}

func MaxDiffRatio(ratio float64) error {
	return fmt.Errorf("maxDiffRatio has to be between 0 and 1, got %g", ratio)
}

func WindowSize() error {
	return stderrors.New("invalid window size: width and height go from 1 to 10000 pixels")
}

func ScreenshotFailed(err error) error {
	return fmt.Errorf("screenshot failed: %w", err)
}

func ScreenshotCache(err error) error {
	if err == nil {
		return stderrors.New("could not find the screenshot cache folder")
	}
	return fmt.Errorf("could not find the screenshot cache folder: %w", err)
}

func SnapshotPath(test string) error {
	return fmt.Errorf("invalid test path %s: its screenshots would land outside the screenshot folder", test)
}

func BaselineNotPNG(path string, err error) error {
	return fmt.Errorf("the baseline %s is not a valid PNG (delete it or run `pierrot test -u` to take it again): %w", path, err)
}

func ScreenshotNotPNG(err error) error {
	return fmt.Errorf("the screenshot taken by the browser is not a valid PNG: %w", err)
}
