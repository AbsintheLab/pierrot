package utils

import (
	"bytes"

	"github.com/ViitoJooj/pierrot/pkg/templates"
)

func FormatPierrotMainFile(projectName string) []byte {
	template := templates.MainPIERROT
	placeholder := []byte("{{projectName}}")
	formatted := bytes.ReplaceAll(template, placeholder, []byte(projectName))
	return formatted
}
