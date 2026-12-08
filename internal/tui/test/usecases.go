package test

import (
	"os"
	"time"

	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
	"github.com/spf13/cobra"
)

func exec(cmd *cobra.Command, args []string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}

	// without settings, functions and loose .html or .css files can still be tested
	cfg, err := settings.LoadFrom(root)
	if err != nil && !errors.Is(err, errors.ErrNoSettings) {
		return err
	}

	ctx, stop := tui.InterruptContext()
	defer stop()
	summary, err := run(ctx, cmd.OutOrStdout(), root, cfg, options(cmd, args))
	if err != nil {
		return err
	}
	if !summary.Ok() {
		stop()
		// the report already showed what failed
		os.Exit(1)
	}
	return nil
}

func options(cmd *cobra.Command, paths []string) entities.TestOptions {
	f := cmd.Flags()
	opts := entities.TestOptions{Paths: paths}
	opts.Wait, _ = f.GetInt("wait")
	opts.Timeout, _ = f.GetInt("timeout")
	opts.Browser, _ = f.GetString("browser")
	opts.Headed, _ = f.GetBool("headed")
	opts.Filter, _ = f.GetString("filter")
	opts.Seed, _ = f.GetInt64("seed")
	opts.UpdateSnapshots, _ = f.GetBool("update-snapshots")
	opts.KeepScreenshots, _ = f.GetBool("keep-screenshots")
	if opts.Seed == 0 {
		opts.Seed = time.Now().UnixNano() % 1_000_000_000
	}
	return opts
}
