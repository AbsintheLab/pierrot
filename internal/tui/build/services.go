package build

import (
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/operator"
)

func compile(args []string, progress bubbletea.Progress) (*operator.Result, error) {
	if len(args) == 1 {
		return operator.FileCompiler(args[0], false, progress)
	}
	return operator.TreeCompiler("", false, progress)
}
