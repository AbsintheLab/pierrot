package commands_tauri_contracts

import "github.com/ViitoJooj/pierrot/internal/entities"

type TauriContract interface {
	// Init cria o src-tauri/ dentro de um projeto Pierrot existente.
	Init(root string, settings *entities.Settings) error
	// Run executa `cargo tauri <sub> <args...>` na raiz do projeto.
	Run(root, sub string, args []string) error
}
