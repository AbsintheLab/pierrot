package usecase

import (
	"fmt"
	"os"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/get/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/get/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	var s contracts.GetContract = services.NewGetService()

	settings, err := utils.LoadSettings()
	if err != nil {
		fail(err)
	}
	root, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	res, err := s.Get(root, settings, args)
	if err != nil {
		fail(err)
	}
	if len(res.Packages) == 0 {
		fmt.Println("nenhuma lib em settings.lib")
	}
	for _, p := range res.Packages {
		state := "no cache"
		if p.Downloaded {
			state = fmt.Sprintf("baixado (%d KB)", (p.Size+1023)/1024)
		}
		kind := "  "
		if p.Direct {
			kind = "* "
		}
		fmt.Printf("%s%s@%s  %s\n", kind, p.Name, p.Version, state)
	}
	for _, n := range res.Notes {
		fmt.Println("aviso:", n)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
