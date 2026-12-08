package build

import (
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/operator"
	"github.com/spf13/cobra"
)

func exec(cmd *cobra.Command, args []string) error {
	var res *operator.Result
	err := bubbletea.Loading(func(progress bubbletea.Progress) (err error) {
		res, err = compile(args, progress)
		return err
	})
	if err != nil {
		return err
	}
	printOutputs(cmd.OutOrStdout(), res)
	return nil
}
