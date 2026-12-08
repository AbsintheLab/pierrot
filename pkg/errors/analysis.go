package errors

import (
	stderrors "errors"
	"fmt"
	"strings"
)

const i18nAlone = "use ${i18n.key} on its own, in text or in an attribute value"

func UnknownAPI(name string) error {
	return fmt.Errorf("%s does not exist (get: Path, Param, Status, Dotenv; client: Redirect; time: Sleep)", name)
}

func DotenvNotLiteral() error {
	return stderrors.New(`get.Dotenv only takes a string literal in double quotes: get.Dotenv("NAME")`)
}

func DotenvUndefined(name string) error {
	return fmt.Errorf("get.Dotenv(%q): the variable is not in the .env file", name)
}

func DotenvUnreadable(path string) error {
	return fmt.Errorf("dev.dotenv points to %s, but the file could not be read", path)
}

func SetNeedsString(key string) error {
	return fmt.Errorf("set.%s only takes a string literal in double quotes", key)
}

func SetNotImported(key, name string) error {
	return fmt.Errorf("set.%s(%s): %s is not imported", key, name, name)
}

func UnknownSet(key string) error {
	return fmt.Errorf("set.%s does not exist", key)
}

func PageOutsideLayout() error {
	return stderrors.New("<Page /> can only be used in the layout (main.pierrot)")
}

func LayoutWithoutPage() error {
	return stderrors.New("the layout needs a <Page /> to hold the pages")
}

func NoDefaultPage() error {
	return stderrors.New("the layout is missing set.Default(Component), the page of the route /")
}

func UnknownComponent(tag string) error {
	return fmt.Errorf("<%s /> does not match any imported component", tag)
}

func MissingRefProp(tag, prop string) error {
	return fmt.Errorf(`<%s /> needs the prop "%s" (Ref): pass a variable, %s={variable}`, tag, prop, prop)
}

func RefPropNeedsVariable(tag, prop string) error {
	return fmt.Errorf(`the prop "%s" of <%s /> is a Ref and needs a variable: %s={variable}`, prop, tag, prop)
}

func BindOnComponent(name string) error {
	return fmt.Errorf("components do not take @%s: pass the variable as a Ref prop", name)
}

func UndeclaredProp(tag, prop string) error {
	return fmt.Errorf(`<%s /> does not declare the prop "%s" (declare it with: let %s: type;)`, tag, prop, prop)
}

func NoRootForEvent(tag, event string) error {
	return fmt.Errorf("<%s /> has no root element to receive @%s", tag, event)
}

func EmptyEvent(name string) error {
	return fmt.Errorf("@%s={} is empty", name)
}

func InlineHandler(attr, event string) error {
	return fmt.Errorf("the attribute %s is inline JS, which the CSP blocks: use @%s={function}", attr, event)
}

func BlockedURLScheme(attr, value string) error {
	return fmt.Errorf(`%s="%s" uses a blocked URL scheme (only http, https, mailto, tel and relative paths are allowed)`, attr, value)
}

func Srcdoc() error {
	return stderrors.New("srcdoc is not allowed (HTML inside an attribute)")
}

func ExprAttrOnElement(name string) error {
	return fmt.Errorf("%s={...} only works on components; on HTML tags, use quotes with ${...}", name)
}

func BindNeedsVariable() error {
	return stderrors.New("@bind needs a variable: @bind={name}")
}

func BindOnWrongTag() error {
	return stderrors.New("@bind only works on <input>, <textarea> and <select>")
}

func Redeclared(name, file string) error {
	return fmt.Errorf("%q is already declared in %s: the scripts of a page share one scope, so rename one of them", name, file)
}

func PropType(tag, prop, want, got string) error {
	return fmt.Errorf("<%s />: the prop %q expects %s, got %s", tag, prop, want, got)
}

func TypeMismatch(name, want, got string) error {
	return fmt.Errorf("%s: expected %s, got %s", name, want, got)
}

func I18nInScript() error {
	return stderrors.New("i18n only works in the template (${i18n.key}); in the <script>, use plain text")
}

func I18nInDirective() error {
	return fmt.Errorf("i18n cannot be used in @if or @for; %s", i18nAlone)
}

func I18nInExpression(expr string) error {
	return fmt.Errorf("i18n cannot be used inside an expression (%s); %s", expr, i18nAlone)
}

func I18nInEvent(name string) error {
	return fmt.Errorf("i18n cannot be used in @%s; %s", name, i18nAlone)
}

func I18nNotSet(expr string) error {
	return fmt.Errorf(`%s: add set.I18N("./i18n") to main.pierrot to use translations`, expr)
}

func I18nDir(dir string, err error) error {
	return fmt.Errorf("set.I18N(%q): could not read the language folder: %w", dir, err)
}

func I18nLangName(lang string) error {
	return fmt.Errorf("%q is not a valid language name (use something like pt-br.json or en.json)", lang)
}

func I18nJSON(err error) error {
	return fmt.Errorf("invalid JSON: %w (look for a comma left at the end of an object)", err)
}

func I18nEmpty(dir string) error {
	return fmt.Errorf("set.I18N(%q): the folder has no .json language file", dir)
}

func I18nGroup(key, lang string) error {
	return fmt.Errorf("i18n.%s is a group in %s.json: use one of its keys (i18n.%s.<key>)", key, lang, key)
}

func I18nMissingKey(key, lang string) error {
	return fmt.Errorf("i18n.%s does not exist in %s.json", key, lang)
}

func DomainNotURL(domain string) error {
	return fmt.Errorf(`prd.domain (%s): use the full URL of the site, like "https://murkio.com"`, domain)
}

func DomainWithPath(domain string) error {
	return fmt.Errorf(`prd.domain (%s): give only the domain, without a path (for example "https://murkio.com")`, domain)
}

func SitemapPath(path string) error {
	return fmt.Errorf(`set.Sitemap(%s): use the path of the file, like "./assets/sitemap.xml"`, path)
}

func SitemapNeedsDomain() error {
	return stderrors.New(`set.Sitemap needs "domain" under prd in the settings (for example "https://murkio.com")`)
}

func ImportCycle(chain []string) error {
	return fmt.Errorf("circular import: %s", strings.Join(chain, " → "))
}

func ReadSource(path string, err error) error {
	return fmt.Errorf("could not read %s: %w", path, err)
}

func ImportMissing(path string) error {
	return fmt.Errorf("the imported file %s does not exist", path)
}

func JS(text string) error {
	return fmt.Errorf("JS: %s", text)
}

func JSUnresolved(text, path string) error {
	return fmt.Errorf(`JS: %s (if %q is one of your files, write "./%s": without the "./" it is treated as an npm package)`, text, path, path)
}

func CSS(text string) error {
	return fmt.Errorf("CSS: %s", text)
}
