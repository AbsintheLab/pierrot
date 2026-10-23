package entities

type Settings struct {
	App App `json:"app" yaml:"app" xml:"app"`
	Dev Dev `json:"dev" yaml:"dev" xml:"dev"`
	Prd Prd `json:"prd" yaml:"prd" xml:"prd"`
	Lib Lib `json:"lib" yaml:"lib" xml:"lib"`
}

type App struct {
	Name         string       `json:"name" yaml:"name" xml:"name"`
	Version      string       `json:"version" yaml:"version" xml:"version"`
	License      string       `json:"license" yaml:"license" xml:"license"`
	Organization Organization `json:"organization" yaml:"organization" xml:"organization"`
}

type Organization struct {
	Name  string `json:"name" yaml:"name" xml:"name"`
	Email string `json:"email" yaml:"email" xml:"email"`
}

type Dev struct {
	Entry      string `json:"entry" yaml:"entry" xml:"entry"`
	Open       bool   `json:"open" yaml:"open" xml:"open"`
	Host       string `json:"host" yaml:"host" xml:"host"`
	Port       string `json:"port" yaml:"port" xml:"port"`
	StrictPort bool   `json:"strictPort" yaml:"strictPort" xml:"strictPort"`
	Dotenv     string `json:"dotenv" yaml:"dotenv" xml:"dotenv"`
}

type Prd struct {
	Build             string `json:"build" yaml:"build" xml:"build"`
	RequirePerfectSEO bool   `json:"requirePerfectSEO" yaml:"requirePerfectSEO" xml:"requirePerfectSEO"`
	MDThis            bool   `json:"mdthis" yaml:"mdthis" xml:"mdthis"`
	Minify            bool   `json:"minify" yaml:"minify" xml:"minify"`
	InlineLimit       int    `json:"inlineLimit" yaml:"inlineLimit" xml:"inlineLimit"`
	Compress          bool   `json:"compress" yaml:"compress" xml:"compress"`
	SelfHostFonts     *bool  `json:"selfHostFonts" yaml:"selfHostFonts" xml:"selfHostFonts"`
	MangleNames       *bool  `json:"mangleNames" yaml:"mangleNames" xml:"mangleNames"`
	FontSubset        string `json:"fontSubset" yaml:"fontSubset" xml:"fontSubset"`
	CSP               string `json:"csp" yaml:"csp" xml:"csp"`
}

type Lib []string

func (e *Settings) GetDev() *Dev                  { return &e.Dev }
func (e *Settings) SetDev(value Dev)              { e.Dev = value }
func (e *Settings) GetPrd() *Prd                  { return &e.Prd }
func (e *Settings) SetPrd(value Prd)              { e.Prd = value }
func (e *Settings) GetLib() *Lib                  { return &e.Lib }
func (e *Settings) SetLib(value Lib)              { e.Lib = value }
func (e *App) GetName() string                    { return e.Name }
func (e *App) SetName(value string)               { e.Name = value }
func (e *App) GetVersion() string                 { return e.Version }
func (e *App) SetVersion(value string)            { e.Version = value }
func (e *App) GetLicense() string                 { return e.License }
func (e *App) SetLicense(value string)            { e.License = value }
func (e *App) GetOrganization() *Organization     { return &e.Organization }
func (e *App) SetOrganization(value Organization) { e.Organization = value }
func (e *Organization) GetName() string           { return e.Name }
func (e *Organization) SetName(value string)      { e.Name = value }
func (e *Organization) GetEmail() string          { return e.Email }
func (e *Organization) SetEmail(value string)     { e.Email = value }
func (e *Dev) GetEntry() string                   { return e.Entry }
func (e *Dev) SetEntry(value string)              { e.Entry = value }
func (e *Dev) GetOpen() bool                      { return e.Open }
func (e *Dev) SetOpen(value bool)                 { e.Open = value }
func (e *Dev) GetHost() string                    { return e.Host }
func (e *Dev) SetHost(value string)               { e.Host = value }
func (e *Dev) GetPort() string                    { return e.Port }
func (e *Dev) SetPort(value string)               { e.Port = value }
func (e *Dev) GetStrictPort() bool                { return e.StrictPort }
func (e *Dev) SetStrictPort(value bool)           { e.StrictPort = value }
func (e *Dev) GetDotenv() string                  { return e.Dotenv }
func (e *Dev) SetDotenv(value string)             { e.Dotenv = value }
func (e *Prd) GetBuild() string                   { return e.Build }
func (e *Prd) SetBuild(value string)              { e.Build = value }
func (e *Prd) GetRequirePerfectSEO() bool         { return e.RequirePerfectSEO }
func (e *Prd) SetRequirePerfectSEO(value bool)    { e.RequirePerfectSEO = value }
func (e *Prd) GetMinify() bool                    { return e.Minify }
func (e *Prd) SetMinify(value bool)               { e.Minify = value }
func (e *Prd) GetInlineLimit() int                { return e.InlineLimit }
func (e *Prd) SetInlineLimit(value int)           { e.InlineLimit = value }
func (e *Prd) GetCompress() bool                  { return e.Compress }
func (e *Prd) GetSelfHostFonts() bool             { return e.SelfHostFonts == nil || *e.SelfHostFonts }
func (e *Prd) SetSelfHostFonts(value bool)        { e.SelfHostFonts = &value }
func (e *Prd) GetMangleNames() bool               { return e.MangleNames == nil || *e.MangleNames }
func (e *Prd) GetFontSubset() string              { return e.FontSubset }
func (e *Prd) SetFontSubset(value string)         { e.FontSubset = value }
func (e *Prd) GetCSP() string                     { return e.CSP }
func (e *Prd) SetCSP(value string)                { e.CSP = value }
func (e *Prd) SetMangleNames(value bool)          { e.MangleNames = &value }
func (e *Prd) SetCompress(value bool)             { e.Compress = value }
func (e *Prd) GetMDThis() bool                    { return e.MDThis }
func (e *Prd) SetMDThis(value bool)               { e.MDThis = value }
