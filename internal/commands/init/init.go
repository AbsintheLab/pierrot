package commands_init

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/init/usecase"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init <project-name>",
	Short: "Initialize a new Pierrot project structure",
	Args:  cobra.ExactArgs(1),
	Run:   usecase.Exec,
}

func init() {
	commands.AddCommand(initCmd)
}
