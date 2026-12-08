package init

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/spf13/cobra"
)

var cmd = &cobra.Command{
	Use:   "init <name>",
	Short: "Initialize a new Pierrot project structure",
	Long: `Creates the folder <name> with a minimal project: settings.json, .gitignore,
src/main.pierrot (the layout), the home and errors (404) pages and
src/assets/robots.txt. It never overwrites: if any file already exists, it
stops without writing anything. "pierrot init ." uses the current folder, and
its name as the title.`,
	Args: cobra.ExactArgs(1),
	RunE: exec,
}

func init() {
	tui.AddCommand(cmd)
}
