package commands_tauri_contracts

import (
	"context"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

type TauriContract interface {
	// Init cria o src-tauri/src/main.rs (o único arquivo Rust do projeto).
	Init(root string) error
	// Generate escreve o tauri.conf.json, o Cargo.toml e o resto no cache e
	// devolve a pasta onde rodar o cargo tauri.
	Generate(root string, settings *entities.Settings) (dir string, err error)
	// Run executa `cargo tauri <sub> <args...>` em dir; cancelar ctx interrompe.
	Run(ctx context.Context, dir, sub string, args []string, opts RunOpts) error
}

// RunOpts controla a saída do cargo tauri.
type RunOpts struct {
	Root    string // raiz do projeto: os caminhos dele saem relativos
	Verbose bool   // mostra a saída completa, sem limpar
}
