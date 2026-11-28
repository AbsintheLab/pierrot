package commands

import (
	"os"

	"github.com/spf13/cobra"
)

// Version é a versão do CLI (pierrot --version).
const Version = "0.0.1"

var rootCmd = &cobra.Command{
	Use:     "pierrot",
	Version: Version,
	Short:   "A high-performance and lightweight web framework CLI",
	Long: `Pierrot is a modern, lightweight web framework designed for maximum performance, 
perfect SEO, and lightning-fast builds with minimal resource consumption. 

This CLI allows you to initialize, develop, and build your Pierrot applications efficiently.`,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func AddCommand(cmd *cobra.Command) {
	rootCmd.AddCommand(cmd)
}
