package get

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/get/usecase"
	"github.com/spf13/cobra"
)

var getCmd = &cobra.Command{
	Use:   "get [pacote[@versão]...]",
	Short: "Instala libs npm no cache do usuário e registra em settings.lib",
	Long: `Instala libs npm (com as dependências) em ~/pierrot/pkg/mod, sem node_modules
no projeto, e registra o lock (versões e hashes) em settings.lib.

  pierrot get chart.js
  pierrot get chart.js@4
  pierrot get github.com/chartjs/Chart.js@latest
  pierrot get                 (reresolve e instala o que está em settings.lib)
  pierrot download            (instala exatamente o que o settings anota)`,
	Run: usecase.Exec,
}

func init() {
	commands.AddCommand(getCmd)
}
