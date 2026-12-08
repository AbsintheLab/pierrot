package compiler

import (
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func JoinDiags(ds []entities.Diag) error {
	if len(ds) == 0 {
		return nil
	}
	lines := make([]string, len(ds))
	for i, d := range ds {
		lines[i] = d.Error()
	}
	return errors.Diagnostics(lines)
}

func diagAt(pos entities.Pos, err error) entities.Diag {
	return entities.Diag{Pos: pos, Msg: err.Error()}
}
