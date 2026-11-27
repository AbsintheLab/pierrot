package commands_tauri

import (
	"github.com/ViitoJooj/pierrot/internal/commands"
	"github.com/ViitoJooj/pierrot/internal/commands/tauri/usecase"
	"github.com/spf13/cobra"
)

var tauriCmd = &cobra.Command{
	Use:   "tauri",
	Short: "Roda o projeto como app desktop com Tauri",
}

func init() {
	tauriCmd.AddCommand(
		&cobra.Command{Use: "init", Short: "Cria o src-tauri/ no projeto", Args: cobra.NoArgs, Run: usecase.ExecInit},
		&cobra.Command{Use: "dev [-- args do tauri]", Short: "Abre a janela com hot reload (pierrot dev + cargo tauri dev)", Run: usecase.Run("dev")},
		&cobra.Command{Use: "build [-- args do tauri]", Short: "Gera o instalador (pierrot build + cargo tauri build)", Run: usecase.Run("build")},
	)
	commands.AddCommand(tauriCmd)
}
