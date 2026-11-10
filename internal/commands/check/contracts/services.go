package commands_check_contracts

import "github.com/ViitoJooj/pierrot/internal/entities"

type CheckContract interface {
	// Source confere um arquivo cujo conteúdo já foi lido (do editor, por exemplo).
	Source(path string, src []byte) []entities.Diag
	// Files confere os .pierrot de cada caminho (arquivo ou pasta).
	Files(paths []string, skipDirs []string) ([]entities.Diag, error)
}
