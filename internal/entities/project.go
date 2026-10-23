package entities

type Page struct {
	Route string
	File  string
}

type Project struct {
	Root     string
	Settings *Settings
	Entry    string
	SrcDir   string
	Files    map[string]*CodeInput
	Pages    []Page
}

type BuildResult struct {
	Outputs  []CodeOutput
	Warnings []string
}
