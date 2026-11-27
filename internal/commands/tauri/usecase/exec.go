package usecase

import (
	"fmt"
	"log"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/tauri/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/tauri/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func newService() contracts.TauriContract { return services.NewTauriService() }

func ExecInit(cmd *cobra.Command, args []string) {
	settings, err := utils.LoadSettings()
	if err != nil {
		log.Fatal(err)
	}
	if err := newService().Init(".", settings); err != nil {
		log.Fatal(err)
	}
	fmt.Println("src-tauri/ criado. Rode `pierrot tauri dev`.")
	fmt.Println("Ícone provisório: troque com `cargo tauri icon <imagem.png>` (e liste os arquivos em bundle.icon).")
}

func Run(sub string) func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, args []string) {
		if err := newService().Run(".", sub, args); err != nil {
			log.Fatal(err)
		}
	}
}
