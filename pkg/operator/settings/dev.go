package settings

import "github.com/AbsintheLab/pierrot/pkg/operator/entities"

// ForDev returns a copy of the settings tuned for `pierrot dev`: no
// minification, nothing inlined, no compression and the CSP in a <meta> tag.
// The output stays readable, and since every stylesheet is a separate file the
// dev server can swap CSS without reloading the page. ConnectSrc is dropped
// because in dev the API is reached through dev.proxy on the same origin, so
// production origins have no business in the dev policy. The caller's settings
// are left untouched.
func ForDev(settings *entities.Settings) *entities.Settings {
	s := *settings
	s.Prd.Minify = false
	s.Prd.InlineLimit = -1
	s.Prd.Compress = false
	s.Prd.CSP = "meta"

	s.Prd.ConnectSrc = nil
	return &s
}
