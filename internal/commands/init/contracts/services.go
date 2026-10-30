package commands_init_contracts

type InitProjectContract interface {
	CreateFolders(projectName string) error
	CreateFiles(projectName string) error
}
