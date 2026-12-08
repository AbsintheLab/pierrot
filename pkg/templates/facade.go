// Package templates holds the files that `pierrot init` writes into a new
// project: settings.json, .gitignore, the layout, a home page, a 404 page and
// robots.txt. They are embedded in the binary. In the layout (MainPierrot) the
// placeholder {{projectName}} is replaced by the name of the project folder
// before the file is written.
package templates

import (
	_ "embed"
)

//go:embed settings.json
var SettingsJson string

//go:embed main.pierrot
var MainPierrot string

//go:embed robots.txt
var RobotsTxt string

//go:embed errors.pierrot
var ErrorsIndexPierrot string

//go:embed errors.css
var ErrorStylesCss string

//go:embed home.pierrot
var HomeIndexPierrot string

//go:embed home.css
var HomeStyleCss string

//go:embed styles.css
var StylesCss string

//go:embed gitignore
var Gitignore string
