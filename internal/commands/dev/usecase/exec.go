package usecase

import (
	"log"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/dev/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/dev/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	var s contracts.DevContract = services.NewDevService()

	settings, err := utils.LoadSettings()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := utils.InterruptContext()
	defer stop()

	if err := s.Serve(ctx, ".", settings); err != nil {
		log.Fatal(err)
	}
}
