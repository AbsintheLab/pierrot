package commands_dev_contracts

import (
	"context"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

type DevContract interface {
	Serve(ctx context.Context, root string, settings *entities.Settings) error
}
