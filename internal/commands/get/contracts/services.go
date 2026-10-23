package commands_get_contracts

import "github.com/ViitoJooj/pierrot/internal/entities"

type GetContract interface {
	Get(root string, settings *entities.Settings, specs []string) (*entities.LibResult, error)
}
