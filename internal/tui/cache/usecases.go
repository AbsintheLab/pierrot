package cache

import (
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/spf13/cobra"
)

func exec(cmd *cobra.Command, _ []string) error {
	dirs, err := cacheDirs()
	if err != nil {
		return err
	}
	var freed int64
	err = bubbletea.Loading(func(progress bubbletea.Progress) (err error) {
		freed, err = clean(dirs, progress)
		return err
	})
	if err != nil {
		return err
	}
	printCleaned(cmd.OutOrStdout(), dirs, freed)
	return nil
}
