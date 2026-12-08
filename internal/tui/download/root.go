package download

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/spf13/cobra"
)

var cmd = &cobra.Command{
	Use:   "download [link...]",
	Short: "Install the libraries in settings.lib, or add a library to the project",
	Long: `Without arguments, installs into ~/pierrot/pkg/mod exactly the libraries that
settings.lib lists, at the versions and with the hashes written there.
Libraries already in the cache do not touch the network. Run it after cloning
the project or moving to another machine.

With a link, installs the library and its dependencies and adds it to
settings.lib:

  pierrot download chart.js
  pierrot download chart.js@4
  pierrot download github.com/chartjs/Chart.js@latest`,
	Args: cobra.ArbitraryArgs,
	RunE: exec,
}

func init() {
	tui.AddCommand(cmd)
}
