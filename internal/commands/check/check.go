package check

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/check/usecase"
	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check [caminho...]",
	Short: "Confere a sintaxe dos arquivos .pierrot, sem compilar",
	Long: `Aponta erros de estrutura e de sintaxe do <script> (como um ";" que falta)
com a linha e a coluna do próprio arquivo. É o que a extensão do VS Code usa.

  pierrot check                          (todos os .pierrot do projeto)
  pierrot check src/pages/home           (uma pasta ou um arquivo)
  pierrot check --stdin --json a.pierrot (lê o conteúdo da entrada padrão)

Sai com código 1 quando encontra erros.`,
	Args: cobra.ArbitraryArgs,
	Run:  usecase.Exec,
}

func init() {
	checkCmd.Flags().Bool("stdin", false, "lê o conteúdo do arquivo da entrada padrão (o argumento é o caminho dele)")
	checkCmd.Flags().Bool("json", false, "saída em JSON")
	commands.AddCommand(checkCmd)
}
