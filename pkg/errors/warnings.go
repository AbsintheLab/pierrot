package errors

import (
	stderrors "errors"
	"fmt"
)

func UnknownCSPMode(mode string) error {
	return fmt.Errorf(`prd.csp %q does not exist (use "meta" or "headers"); using "meta"`, mode)
}

func CSPHeadersOnly() error {
	return stderrors.New(`prd.csp = "headers": the policy only applies on hosts that read the _headers file (Netlify, Cloudflare Pages); elsewhere the pages have no policy`)
}

func RootFileKept(name string) error {
	return fmt.Errorf("kept the project's own %s, so the rewrites for the dynamic routes were not generated", name)
}

func UnusedRootAttr(route, attr string) error {
	return fmt.Errorf("%s: no CSS or JS of the page uses the attribute %s, so it was left out of the HTML", route, attr)
}

func FontNotLoaded(font string) error {
	return fmt.Errorf("the font %q is used in the CSS but never loaded (no @font-face and no Google Fonts), so the browser uses the next one in the list", font)
}

func FontHostingFailed(url string, err error) error {
	return fmt.Errorf("could not host the fonts from %s (%w), so the site loads them from Google", url, err)
}

func UnknownFontSubset(mode string) error {
	return fmt.Errorf(`prd.fontSubset %q does not exist (use "auto", "text" or "latin"); using "auto"`, mode)
}

func IconMissing(path string) error {
	return fmt.Errorf("set.Icon(%q): file not found, so the page has no icon", path)
}

func EnvFileSkipped(name string) error {
	return fmt.Errorf("assets/%s was not copied to the build: .env files are never published", name)
}

func AssetMissing(path string) error {
	return fmt.Errorf("file not found: %s", path)
}

func DotenvSecret(name string) error {
	return fmt.Errorf("get.Dotenv(%q): the value ends up in the published JS, where any visitor can read it, and the name looks like a secret (SECRET, TOKEN, PASSWORD, PRIVATE or KEY)", name)
}
