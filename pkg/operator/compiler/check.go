package compiler

import (
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	api "github.com/evanw/esbuild/pkg/api"
)

// CheckSource checks one .pierrot file on its own, the way an editor needs it
// while the user types: the structure of the script, template and style
// blocks and the TypeScript syntax of the script, with every position mapped
// back to a line and column of the file. It does not load the project, so it
// cannot see unknown components or type errors; CheckInProject does that.
// Test files (*_test.pierrot) are only a script: an empty one is fine, and
// anything outside the <script> block is reported.
func CheckSource(path, src string) []entities.Diag {
	var diags []entities.Diag
	if strings.HasSuffix(path, TestFileSuffix) && IsEmptyTestFile(src) {
		return nil
	}
	script, template, scriptLine, d := SplitScript(path, src)
	if strings.HasSuffix(path, TestFileSuffix) {
		diags = append(diags, d...)
		if !strings.Contains(src, scriptTag) {
			diags = append(diags, diagAt(entities.Pos{File: path, Line: 1, Col: 1}, errors.TestFileNoScript()))
		} else if strings.TrimSpace(template) != "" {
			diags = append(diags, diagAt(entities.Pos{File: path, Line: 1, Col: 1}, errors.TestFileTemplate()))
		}
	} else {
		_, diags = ParseFile(path, []byte(src))
	}
	return append(diags, checkScriptSyntax(path, src, script, scriptLine)...)
}

const scriptTag = "<script>"

func checkScriptSyntax(path, src, script string, scriptLine int) []entities.Diag {
	if strings.TrimSpace(script) == "" {
		return nil
	}

	// esbuild counts columns from the start of the script, and on its first line
	// the script starts right after <script>.
	startCol := 1
	if at := strings.Index(src, scriptTag); at >= 0 {
		start := at + len(scriptTag)
		startCol = start - strings.LastIndexByte(src[:start], '\n')
	}
	res := api.Transform(script, api.TransformOptions{Loader: api.LoaderTS, Target: api.ES2022, LogLevel: api.LogLevelSilent})
	var diags []entities.Diag
	for _, m := range res.Errors {
		line, col, n := scriptLine, startCol, 0
		if m.Location != nil {
			line = scriptLine + m.Location.Line - 1
			col = m.Location.Column + 1
			if m.Location.Line == 1 {
				col += startCol - 1
			}
			n = m.Location.Length
		}
		diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: line, Col: col}, Msg: errors.JS(m.Text).Error(), Len: n})
	}
	return diags
}
