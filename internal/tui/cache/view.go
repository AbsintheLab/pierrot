package cache

import (
	"fmt"
	"io"

	"github.com/AbsintheLab/pierrot/internal/tui"
)

func printCleaned(w io.Writer, dirs []string, freed int64) {
	if len(dirs) == 0 {
		fmt.Fprintln(w, "the cache is already empty")
		return
	}
	for _, d := range dirs {
		fmt.Fprintln(w, "deleted:", d)
	}
	fmt.Fprintf(w, "%s freed\n", tui.HumanSize(freed))
}
