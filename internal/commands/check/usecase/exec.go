package usecase

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/check/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/check/services"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

type jsonDiag struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Len  int    `json:"len"`
	Msg  string `json:"msg"`
}

func Exec(cmd *cobra.Command, args []string) {
	var s contracts.CheckContract = services.NewCheckService()
	asJSON, _ := cmd.Flags().GetBool("json")
	stdin, _ := cmd.Flags().GetBool("stdin")

	var diags []entities.Diag
	if stdin {
		if len(args) != 1 {
			fail(fmt.Errorf("--stdin precisa do caminho do arquivo: pierrot check --stdin <arquivo>"))
		}
		path, err := filepath.Abs(args[0])
		if err != nil {
			fail(err)
		}
		src, err := io.ReadAll(os.Stdin)
		if err != nil {
			fail(err)
		}
		diags = s.Source(path, src)
	} else {
		var skip []string
		if settings, err := utils.LoadSettings(); err == nil {
			if b := settings.GetPrd().GetBuild(); b != "" {
				skip = append(skip, b)
			}
		}
		var err error
		if diags, err = s.Files(args, skip); err != nil {
			fail(err)
		}
	}

	if asJSON {
		out := make([]jsonDiag, 0, len(diags))
		for _, d := range diags {
			out = append(out, jsonDiag{d.Pos.File, d.Pos.Line, d.Pos.Col, d.Len, d.Msg})
		}
		json.NewEncoder(os.Stdout).Encode(out)
	} else {
		for _, d := range diags {
			fmt.Println(d)
		}
	}
	if len(diags) > 0 && !(asJSON && stdin) {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
