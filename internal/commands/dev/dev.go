package dev

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/dev/usecase"
	"github.com/spf13/cobra"
)

var devCmd = &cobra.Command{
	Use:   "dev [arquivo.pierrot]",
	Short: "Start the Pierrot dev server (com um arquivo .pierrot, roda só ele)",
	Args:  cobra.MaximumNArgs(1),
	Run:   usecase.Exec,
}

func init() {
	devCmd.Flags().Bool("no-open", false, "não abre o navegador (o Tauri abre a própria janela)")
	devCmd.Flags().Bool("strict-port", false, "falha se a porta estiver ocupada, em vez de usar a próxima")
	commands.AddCommand(devCmd)
}
