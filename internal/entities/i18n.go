package entities

// I18n guarda os pacotes de idioma carregados de set.I18N: um arquivo .json
// por idioma, com as chaves aninhadas já achatadas em "grupo.chave".
type I18n struct {
	Dir     string
	Langs   []string
	Default string
	Tables  map[string]map[string]string
}
