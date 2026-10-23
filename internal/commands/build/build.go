package build

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/build/usecase"
	"github.com/spf13/cobra"
)

var buildCmd = &cobra.Command{
	Use:   "build",
	Short: "Compile the project into minimal, static files",
	Run:   usecase.Exec,
}

func init() {
	commands.AddCommand(buildCmd)
}
