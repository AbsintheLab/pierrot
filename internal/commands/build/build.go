package build

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/build/usecase"
	"github.com/spf13/cobra"
)

var buildCmd = &cobra.Command{
	Use:   "build [arquivo.pierrot]",
	Short: "Compile the project into minimal, static files (com um arquivo .pierrot, compila só ele)",
	Args:  cobra.MaximumNArgs(1),
	Run:   usecase.Exec,
}

func init() {
	buildCmd.Flags().Bool("tauri", false, "build para app desktop: sem 404.html, sitemap, regras de hospedagem nem .gz/.br")
	commands.AddCommand(buildCmd)
}
