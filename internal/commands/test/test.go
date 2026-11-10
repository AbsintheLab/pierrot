package test

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/test/usecase"
	"github.com/spf13/cobra"
)

var testCmd = &cobra.Command{
	Use:   "test [caminho...]",
	Short: "Roda os testes dos arquivos *_test.pierrot",
	Long: `Roda os testes escritos em arquivos <nome>_test.pierrot, num navegador Chromium
sem janela. Cada um testa o arquivo de mesmo nome ao lado dele (<nome>.pierrot,
<nome>.html...).

  pierrot test                                  (todos os testes do projeto)
  pierrot test src/pages/login                  (os de uma pasta)
  pierrot test src/pages/login/index_test.pierrot   (um arquivo)

Cada função de topo do arquivo de teste é um teste. Funções que recebem o
target (function nome(target) { ... }) testam a página; as sem parâmetro testam
funções TypeScript. Veja docs/testes.md.`,
	Args: cobra.ArbitraryArgs,
	Run:  usecase.Exec,
}

func init() {
	f := testCmd.Flags()
	f.Int("wait", 5000, "ms que ações e expect esperam o elemento ou estado")
	f.Int("timeout", 60000, "ms máximos por teste")
	f.String("browser", "", "navegador Chromium a usar (também: PIERROT_BROWSER)")
	f.Bool("headed", false, "abre a janela do navegador")
	f.StringP("filter", "t", "", "roda só os testes cujo nome casa com este regex")
	f.BoolP("update-snapshots", "u", false, "regrava os baselines de toMatchScreenshot com a captura atual")
	f.Bool("keep-screenshots", false, "guarda a captura e o diff das falhas de toMatchScreenshot em ~/pierrot/cache (por padrão nada sobra)")
	f.Int64("seed", 0, "semente dos valores gerados por Gen() (padrão: aleatória)")
	commands.AddCommand(testCmd)
}
