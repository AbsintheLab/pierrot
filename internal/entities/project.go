package entities

type Page struct {
	Route string
	File  string
	Lang  string
}

type Project struct {
	Root     string
	Settings *Settings
	Entry    string
	SrcDir   string
	Files    map[string]*CodeInput
	Pages    []Page
	I18n     *I18n
}

type BuildResult struct {
	Outputs  []CodeOutput
	Warnings []string
}
