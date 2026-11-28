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
	// Rust é o que o pierrot leu do src-tauri/src (nil se a pasta não existe).
	Rust *RustIndex
}

type BuildResult struct {
	Outputs  []CodeOutput
	Warnings []string
	// SourceSitemap é o sitemap gerado, com a marca de arquivo gerado, para o
	// pierrot dev gravar em set.Sitemap (Path é o caminho absoluto no src).
	// Fica nil quando o arquivo é do autor ou quando não há set.Sitemap.
	SourceSitemap *CodeOutput
}
