package templates

import (
	_ "embed"
)

//go:embed settings.json.tmpl
var SettingsJSON []byte

//go:embed main.pierrot.tmpl
var MainPIERROT []byte

//go:embed robots.txt.tmpl
var RobotsTXT []byte

//go:embed errorsIndex.pierrot.tmpl
var ErrorsIndexPIERROT []byte

//go:embed errorsStyles.css.tmpl
var ErrorsStyleCSS []byte

//go:embed homeIndex.pierrot.tmpl
var HomeIndexPIERROT []byte

//go:embed homeStyles.css.tmpl
var HomeStyleCSS []byte

//go:embed styles.css.tmpl
var StylesCss []byte

//go:embed gitignore.tmpl
var Gitignore []byte
