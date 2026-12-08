package entities

// I18n holds the translations loaded from the folder passed to set.I18N.
//
// Each JSON file in Dir is one language and is named after it (pt-br.json,
// en.json). Nested objects are flattened, so {"menu": {"about": "Sobre"}}
// becomes the key "menu.about", which a template reads as ${i18n.menu.about}.
// Langs is sorted, Default is the first of them, and Tables maps each language
// to its keys.
type I18n struct {
	Dir     string
	Langs   []string
	Default string
	Tables  map[string]map[string]string
}
