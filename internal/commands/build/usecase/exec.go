package usecase

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/build/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/build/services"
	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	var buildService contracts.BuildProjectContract = services.NewBuildService()

	var settings *entities.Settings
	var err error
	if len(args) == 1 {
		settings, err = utils.SingleFile(args[0])
	} else {
		settings, err = utils.LoadSettings()
	}
	if err != nil {
		fail(err)
	}
	if t, _ := cmd.Flags().GetBool("tauri"); t {
		settings.GetPrd().Tauri = true
	}
	root, err := os.Getwd()
	if err != nil {
		fail(err)
	}

	outputs, warnings, err := buildService.Compile(root, settings)
	if err != nil {
		fail(err)
	}
	outDir, err := buildService.OutputDir(root, settings)
	if err != nil {
		fail(err)
	}
	if err := buildService.Write(outDir, outputs); err != nil {
		fail(err)
	}

	sort.Slice(outputs, func(i, j int) bool {
		return filepath.Join(outputs[i].Path, outputs[i].Name) < filepath.Join(outputs[j].Path, outputs[j].Name)
	})
	total, totalGz := 0, 0
	fmt.Printf("%8s  %8s  %s\n", "bruto", "gzip", "arquivo")
	for _, o := range outputs {
		gz := gzipSize(o.Document)
		fmt.Printf("%6d B  %6d B  %s\n", len(o.Document), gz, filepath.ToSlash(filepath.Join(o.Path, o.Name)))
		total += len(o.Document)
		totalGz += gz
	}
	fmt.Printf("%6d B  %6d B  total em %s\n", total, totalGz, outDir)
	for _, w := range warnings {
		fmt.Println("aviso:", w)
	}
}

func gzipSize(data []byte) int {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(data)
	zw.Close()
	if buf.Len() > len(data) {
		return len(data)
	}
	return buf.Len()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
