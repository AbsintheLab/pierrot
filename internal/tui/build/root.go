package build

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/spf13/cobra"
)

var cmd = &cobra.Command{
	Use:   "build [file.pierrot]",
	Short: "Compile the project into minimal, static files (given a .pierrot file, compile only that file)",
	Args:  cobra.MaximumNArgs(1),
	RunE:  exec,
}

func init() {
	tui.AddCommand(cmd)
}
