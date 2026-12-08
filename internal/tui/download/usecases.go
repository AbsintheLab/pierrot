package download

import (
	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/settings"
	"github.com/spf13/cobra"
)

func exec(cmd *cobra.Command, links []string) error {
	root, cfg, err := settings.LoadPath("")
	if err != nil {
		return err
	}
	var pkgs []entities.LibPackage
	var lib entities.Lib
	err = bubbletea.Loading(func(progress bubbletea.Progress) (err error) {
		if len(links) == 0 {
			pkgs, err = download(cfg.Lib, progress)
		} else {
			pkgs, lib, err = add(cfg.Lib, links, progress)
		}
		return err
	})
	if err != nil {
		return err
	}
	if len(links) == 0 {
		printPackages(cmd.OutOrStdout(), pkgs)
		return nil
	}

	saveErr := settings.SaveLib(root, lib)
	if saveErr != nil && !errors.Is(saveErr, errors.ErrSaveUnsupported) {
		return saveErr
	}
	printPackages(cmd.OutOrStdout(), pkgs)
	if saveErr != nil {
		printLockNotSaved(cmd.OutOrStdout())
	}
	return nil
}
