package entities

// Settings is the content of settings.json (or .yaml, .yml, .xml). The dev
// block covers the dev server and where the sources start, prd covers how the
// production build is written, and lib pins the npm libraries.
type Settings struct {
	Dev Dev `json:"dev" yaml:"dev" xml:"dev"`
	Prd Prd `json:"prd" yaml:"prd" xml:"prd"`
	Lib Lib `json:"lib" yaml:"lib" xml:"lib"`
}

// Dev is the "dev" block.
//
// Entry is the layout file, ./src/main.pierrot when empty; its folder is the
// source root where pages/ and assets/ are looked up. Host and Port default to
// localhost:3000, and when the port is taken the dev server tries the next 20
// unless StrictPort is set. Open launches the browser once the server is up.
//
// Dotenv is the path of a .env file. Values read with get.Dotenv("NAME") end
// up in the published JavaScript, so the compiler warns when a name looks like
// a secret, and the .env file is never copied to the build from assets/.
//
// Proxy maps a path prefix of the dev server to another server, so the front
// end can call an API on its own origin and skip CORS: with
// {"/api": "http://localhost:8080"}, /api/v1/x reaches http://localhost:8080/v1/x
// (the prefix is removed before forwarding).
//
// File is never read from the settings file. `pierrot dev|build page.pierrot`
// sets it to turn on single-file mode, in which that one file is the site.
type Dev struct {
	Entry      string `json:"entry" yaml:"entry" xml:"entry"`
	Open       bool   `json:"open" yaml:"open" xml:"open"`
	Host       string `json:"host" yaml:"host" xml:"host"`
	Port       string `json:"port" yaml:"port" xml:"port"`
	StrictPort bool   `json:"strictPort" yaml:"strictPort" xml:"strictPort"`
	Dotenv     string `json:"dotenv" yaml:"dotenv" xml:"dotenv"`

	File string `json:"-" yaml:"-" xml:"-"`

	Proxy map[string]string `json:"proxy,omitempty" yaml:"proxy,omitempty" xml:"proxy,omitempty"`
}

// Prd is the "prd" block, which controls the production build.
//
// Build is the output folder, ./build when empty; it has to be inside the
// project and cannot be the project root. Minify shortens HTML, CSS and JS,
// and with it MangleNames (on unless set to false) renames classes and ids.
// InlineLimit is the size in bytes under which CSS and JS go inside the HTML
// instead of separate files: 0 means 1024 and a negative value turns inlining
// off. Compress writes .gz and .br copies of the text files larger than 256
// bytes, for hosts that serve precompressed files.
//
// SelfHostFonts (on unless set to false) downloads the Google Fonts the CSS
// imports and serves them from the site. FontSubset decides how much of each
// font is kept: "auto" asks Google for just the characters the site uses when
// all of its text is known at build time, "text" always does, and "latin"
// downloads Google's regular subsets that the text needs.
//
// CSP chooses where the Content-Security-Policy goes: "meta" (the default)
// puts it in every page and "headers" writes a _headers file for hosts that
// read one. ConnectSrc adds origins to connect-src for fetch, XHR and SSE;
// 'self' is added on its own when the code makes requests. Domain is the
// public origin of the site (https://example.com), needed for the absolute
// URLs of the sitemap.
type Prd struct {
	Build         string `json:"build" yaml:"build" xml:"build"`
	Minify        bool   `json:"minify" yaml:"minify" xml:"minify"`
	InlineLimit   int    `json:"inlineLimit" yaml:"inlineLimit" xml:"inlineLimit"`
	Compress      bool   `json:"compress" yaml:"compress" xml:"compress"`
	SelfHostFonts *bool  `json:"selfHostFonts" yaml:"selfHostFonts" xml:"selfHostFonts"`
	MangleNames   *bool  `json:"mangleNames" yaml:"mangleNames" xml:"mangleNames"`
	FontSubset    string `json:"fontSubset" yaml:"fontSubset" xml:"fontSubset"`
	CSP           string `json:"csp" yaml:"csp" xml:"csp"`

	ConnectSrc []string `json:"connectSrc,omitempty" yaml:"connectSrc,omitempty" xml:"connectSrc,omitempty"`
	Domain     string   `json:"domain" yaml:"domain" xml:"domain"`
}

// Lib is the "lib" block: one ParseLib line per npm package, direct ones
// first. `pierrot download <link>` rewrites it and `pierrot download` with no
// arguments installs exactly what it lists.
type Lib []string

func (e *Settings) GetDev() *Dev      { return &e.Dev }
func (e *Settings) GetPrd() *Prd      { return &e.Prd }
func (e *Settings) GetLib() *Lib      { return &e.Lib }
func (e *Dev) GetEntry() string       { return e.Entry }
func (e *Dev) GetOpen() bool          { return e.Open }
func (e *Dev) GetHost() string        { return e.Host }
func (e *Dev) GetPort() string        { return e.Port }
func (e *Dev) GetStrictPort() bool    { return e.StrictPort }
func (e *Dev) GetDotenv() string      { return e.Dotenv }
func (e *Prd) GetBuild() string       { return e.Build }
func (e *Prd) GetMinify() bool        { return e.Minify }
func (e *Prd) GetInlineLimit() int    { return e.InlineLimit }
func (e *Prd) GetCompress() bool      { return e.Compress }
func (e *Prd) GetSelfHostFonts() bool { return e.SelfHostFonts == nil || *e.SelfHostFonts }
func (e *Prd) GetMangleNames() bool   { return e.MangleNames == nil || *e.MangleNames }
func (e *Prd) GetFontSubset() string  { return e.FontSubset }
func (e *Prd) GetCSP() string         { return e.CSP }
func (e *Prd) GetDomain() string      { return e.Domain }
