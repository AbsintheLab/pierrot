package dev

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/spf13/cobra"
)

var cmd = &cobra.Command{
	Use:   "dev [file.pierrot]",
	Short: "Start the Pierrot dev server (given a .pierrot file, serve only that file)",
	Args:  cobra.MaximumNArgs(1),
	RunE:  exec,
}

func init() {
	cmd.Flags().Bool("no-open", false, "do not open the browser")
	cmd.Flags().Bool("strict-port", false, "fail if the port is in use instead of trying the next one")
	tui.AddCommand(cmd)
}
