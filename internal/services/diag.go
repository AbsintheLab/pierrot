package services

import (
	"fmt"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

func JoinDiags(ds []entities.Diag) error {
	if len(ds) == 0 {
		return nil
	}
	lines := make([]string, len(ds))
	for i, d := range ds {
		lines[i] = d.Error()
	}
	return fmt.Errorf("%d erro(s):\n  %s", len(ds), strings.Join(lines, "\n  "))
}
