package build

import (
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/operator"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/output"
)

func printOutputs(w io.Writer, res *operator.Result) {
	name := func(o entities.CodeOutput) string { return path.Join(filepath.ToSlash(o.Path), o.Name) }
	slices.SortFunc(res.Outputs, func(a, b entities.CodeOutput) int { return strings.Compare(name(a), name(b)) })

	total, totalGz := 0, 0
	fmt.Fprintf(w, "%8s  %8s  %s\n", "raw", "gzip", "file")
	for _, o := range res.Outputs {
		gz := output.GzipSize(o.Document)
		fmt.Fprintf(w, "%6d B  %6d B  %s\n", len(o.Document), gz, name(o))
		total += len(o.Document)
		totalGz += gz
	}
	fmt.Fprintf(w, "%6d B  %6d B  total in %s\n", total, totalGz, res.OutDir)
	for _, warn := range res.Warnings {
		fmt.Fprintln(w, "warning:", warn)
	}
}
