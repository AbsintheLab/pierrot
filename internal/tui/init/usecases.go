package init

import (
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/spf13/cobra"
)

func exec(_ *cobra.Command, args []string) error {
	return bubbletea.Loading(func(progress bubbletea.Progress) error {
		return createProject(args[0], progress)
	})
}
