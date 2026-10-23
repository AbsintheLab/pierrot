package usecase

import (
	"fmt"
	"os"

	contracts "github.com/ViitoJooj/pierrot/internal/commands/init/contracts"
	services "github.com/ViitoJooj/pierrot/internal/commands/init/services"
	"github.com/spf13/cobra"
)

func Exec(cmd *cobra.Command, args []string) {
	projectName := args[0]
	var projectService contracts.InitProjectContract = services.NewProjectService()

	fmt.Printf("Creating project %s...\n", projectName)

	if err := projectService.CreateFolders(projectName); err != nil {
		fmt.Printf("Error creating folders: %v\n", err)
		os.Exit(1)
	}

	if err := projectService.CreateFiles(projectName); err != nil {
		fmt.Printf("Error creating files: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Project initialized successfully!")
}
