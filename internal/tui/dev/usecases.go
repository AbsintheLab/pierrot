package dev

import (
	"path/filepath"

	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/operator"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
	"github.com/spf13/cobra"
)

func exec(cmd *cobra.Command, args []string) error {
	root, cfg, compile, err := load(args)
	if err != nil {
		return err
	}
	if noOpen, _ := cmd.Flags().GetBool("no-open"); noOpen {
		cfg.Dev.Open = false
	}
	if strict, _ := cmd.Flags().GetBool("strict-port"); strict {
		cfg.Dev.StrictPort = true
	}
	ln, err := listen(cfg.Dev.Host, cfg.Dev.Port, cfg.Dev.StrictPort)
	if err != nil {
		return err
	}
	d := newDevServer(root, cfg, compile, logf)
	if err := d.firstBuild(); err != nil {
		_ = ln.Close()
		return err
	}
	ctx, stop := tui.InterruptContext()
	defer stop()
	return serve(ctx, ln, d)
}

func load(args []string) (root string, cfg *entities.Settings, compile compileFunc, err error) {
	if len(args) == 1 {
		if cfg, err = settings.SingleFile(args[0]); err != nil {
			return "", nil, nil, err
		}
		file := cfg.Dev.File
		return filepath.Dir(file), cfg, func(p bubbletea.Progress) (*operator.Result, error) { return operator.FileCompiler(file, true, p) }, nil
	}
	if root, cfg, err = settings.LoadPath(""); err != nil {
		return "", nil, nil, err
	}
	return root, cfg, func(p bubbletea.Progress) (*operator.Result, error) { return operator.TreeCompiler(root, true, p) }, nil
}
