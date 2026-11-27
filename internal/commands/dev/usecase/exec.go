package usecase

import (
	"log"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/dev/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/dev/services"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	var s contracts.DevContract = services.NewDevService()

	settings, err := loadSettings(args)
	if err != nil {
		log.Fatal(err)
	}
	if noOpen, _ := cmd.Flags().GetBool("no-open"); noOpen {
		settings.GetDev().SetOpen(false)
	}
	if strict, _ := cmd.Flags().GetBool("strict-port"); strict {
		settings.GetDev().SetStrictPort(true)
	}
	ctx, stop := utils.InterruptContext()
	defer stop()

	if err := s.Serve(ctx, ".", settings); err != nil {
		log.Fatal(err)
	}
}

// loadSettings: com um arquivo .pierrot como argumento, roda só ele (sem projeto).
func loadSettings(args []string) (*entities.Settings, error) {
	if len(args) == 1 {
		return utils.SingleFile(args[0])
	}
	return utils.LoadSettings()
}
