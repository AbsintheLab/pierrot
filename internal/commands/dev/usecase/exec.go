package usecase

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := s.Serve(ctx, ".", settings); err != nil {
		log.Fatal(err)
	}
}
