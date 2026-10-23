package download

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/download/usecase"
	"github.com/spf13/cobra"
)

var downloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Instala todas as libs anotadas em settings.lib",
	Long: `Instala em ~/pierrot/pkg/mod exatamente as libs que o settings.lib anota, nas
versões e com os hashes escritos lá. Não resolve nada de novo e não altera o
settings (para adicionar ou atualizar libs, use pierrot get). Libs que já estão
no cache não usam a rede. Rode depois de clonar o projeto ou trocar de máquina.`,
	Args: cobra.NoArgs,
	Run:  usecase.Exec,
}

func init() {
	commands.AddCommand(downloadCmd)
}
