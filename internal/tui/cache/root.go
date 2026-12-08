package cache

import (
	"github.com/AbsintheLab/pierrot/internal/tui"
	"github.com/spf13/cobra"
)

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "Manage Pierrot's cache in ~/pierrot/cache",
}

var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Delete Pierrot's cache (downloaded fonts, screenshot failures...)",
	Long: `Deletes what Pierrot keeps in ~/pierrot/cache and can rebuild on its own:
downloaded fonts, the failures kept by --keep-screenshots and folders left
over from older versions.

The screenshot baselines (cache/screenshots) stay, since toMatchScreenshot
compares against them, and so do the libraries (pkg/mod) that pierrot
download installs.`,
	Args: cobra.NoArgs,
	RunE: exec,
}

func init() {
	cacheCmd.AddCommand(cleanCmd)
	tui.AddCommand(cacheCmd)
}
