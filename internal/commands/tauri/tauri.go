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
		&cobra.Command{Use: "init", Short: "Cria o src-tauri/src/main.rs (o resto é gerado no cache)", Args: cobra.NoArgs, Run: usecase.ExecInit},
		&cobra.Command{Use: "dev [-- args do tauri]", Short: "Abre a janela com hot reload (serve o site e roda cargo tauri dev)", Run: usecase.ExecDev},
		&cobra.Command{Use: "types", Short: "Escreve em JSON as declarações TypeScript dos comandos Rust (usado pela extensão do VS Code)", Args: cobra.NoArgs, Run: usecase.ExecTypes},
		&cobra.Command{Use: "build [-- args do tauri]", Short: "Gera o instalador (build --tauri e cargo tauri build)", Run: usecase.ExecBuild},
	)
	tauriCmd.PersistentFlags().BoolP("verbose", "v", false, "mostra a saída completa do cargo tauri, sem limpar")
	commands.AddCommand(tauriCmd)
}
