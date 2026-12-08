package download

import (
	"fmt"
	"io"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

func printPackages(w io.Writer, pkgs []entities.LibPackage) {
	if len(pkgs) == 0 {
		fmt.Fprintln(w, "no libraries in settings.lib")
		return
	}
	for _, p := range pkgs {
		state := "cached"
		if p.Downloaded {
			state = fmt.Sprintf("downloaded (%d KB)", (p.Size+1023)/1024)
		}
		kind := "  "
		if p.Direct {
			kind = "* "
		}
		fmt.Fprintf(w, "%s%s@%s  %s\n", kind, p.Name, p.Version, state)
	}
}

func printLockNotSaved(w io.Writer) {
	fmt.Fprintln(w, "warning:", errors.LockNotSaved())
}
