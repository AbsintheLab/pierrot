package commands_test_contracts

import (
	"context"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

type TestContract interface {
	Run(ctx context.Context, root string, settings *entities.Settings, opts entities.TestOptions) (*entities.TestSummary, error)
}
