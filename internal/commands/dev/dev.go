package dev

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/dev/usecase"
	"github.com/spf13/cobra"
)

var devCmd = &cobra.Command{
	Use:   "dev",
	Short: "Start the Pierrot dev server",
	Run:   usecase.Exec,
}

func init() {
	commands.AddCommand(devCmd)
}
