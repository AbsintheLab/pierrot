package services

import (
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	api "github.com/evanw/esbuild/pkg/api"
)

// CheckSource confere um arquivo .pierrot sem compilar o projeto: estrutura
// (script, template, <style>) e a sintaxe do TypeScript do <script>, com as
// posições no próprio arquivo. É o que o editor mostra enquanto se digita.
// Arquivos *_test.pierrot só têm o <script>.
func CheckSource(path, src string) []entities.Diag {
	var diags []entities.Diag
	if strings.HasSuffix(path, TestFileSuffix) && IsEmptyTestFile(src) {
		return nil
	}
	script, template, scriptLine, d := SplitScript(path, src)
	if strings.HasSuffix(path, TestFileSuffix) {
		diags = append(diags, d...)
		if !strings.Contains(src, "<script>") {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: "o arquivo de teste precisa de um bloco <script> com os testes"})
		} else if strings.TrimSpace(template) != "" {
			diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: 1, Col: 1}, Msg: "fora do <script> não pode haver nada: o arquivo de teste não tem template"})
		}
	} else {
		_, diags = ParseFile(path, []byte(src))
	}
	return append(diags, checkScriptSyntax(path, src, script, scriptLine)...)
}

func checkScriptSyntax(path, src, script string, scriptLine int) []entities.Diag {
	if strings.TrimSpace(script) == "" {
		return nil
	}
	// coluna em que o script começa na primeira linha dele
	startCol := 1
	if at := strings.Index(src, "<script>"); at >= 0 {
		start := at + len("<script>")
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
		diags = append(diags, entities.Diag{Pos: entities.Pos{File: path, Line: line, Col: col}, Msg: "JS: " + m.Text, Len: n})
	}
	return diags
}
