package usecase

import (
	"fmt"
	"os"
	"time"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/test/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/test/services"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	var testService contracts.TestContract = services.NewTestService()

	root, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	// sem settings.json ainda dá para testar funções, .html e .css soltos
	settings, _ := utils.LoadSettings()

	opts := entities.TestOptions{Paths: args}
	opts.Wait, _ = cmd.Flags().GetInt("wait")
	opts.Timeout, _ = cmd.Flags().GetInt("timeout")
	opts.Browser, _ = cmd.Flags().GetString("browser")
	opts.Headed, _ = cmd.Flags().GetBool("headed")
	opts.Filter, _ = cmd.Flags().GetString("filter")
	opts.Seed, _ = cmd.Flags().GetInt64("seed")
	opts.UpdateSnapshots, _ = cmd.Flags().GetBool("update-snapshots")
	opts.KeepScreenshots, _ = cmd.Flags().GetBool("keep-screenshots")
	if opts.Seed == 0 {
		opts.Seed = time.Now().UnixNano() % 1_000_000_000
	}

	ctx, stop := utils.InterruptContext()
	defer stop()

	summary, err := testService.Run(ctx, root, settings, opts)
	if err != nil {
		stop()
		fail(err)
	}
	if !summary.Ok() {
		stop()
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
