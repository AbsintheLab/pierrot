package commands_build_contracts

import "github.com/ViitoJooj/pierrot/internal/entities"

type BuildProjectContract interface {
	Compile(root string, settings *entities.Settings) (outputs []entities.CodeOutput, warnings []string, err error)
	OutputDir(root string, settings *entities.Settings) (string, error)
	Write(outDir string, outputs []entities.CodeOutput) error
}
