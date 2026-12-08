// Package entities holds the data shared between the compiler and its callers.
// There is almost no logic here: the types describe a project as it is read
// from disk (Settings, Project, CodeInput and the template tree in Node), the
// problems found in it (Diag), the npm libraries pinned in settings.lib
// (LockEntry) and the files a build produces (CodeOutput, Compilation).
package entities

// Page is one route of the site and the .pierrot file that renders it.
//
// Route is the URL path ("/", "/about", "/post/[id]") or the literal "404" for
// the fallback page chosen with set.Fallback. Dynamic segments keep their
// brackets: the build writes them as real folders and emits rewrite rules so
// the host can serve /post/42 from post/[id]/index.html. With set.I18N the
// loader repeats every page once per language, sets Lang and prefixes Route
// with "/<lang>"; the "404" page keeps its name and gets one copy per language.
type Page struct {
	Route string
	File  string
	Lang  string
}

// Project is a loaded site: every .pierrot file reachable from the layout, the
// routes found under pages/ and the translation tables when set.I18N is used.
//
// Root is the project folder, where settings.json lives (or the folder of the
// file in single-file mode). Entry is the absolute path of the layout, taken
// from dev.entry and ./src/main.pierrot when that is empty; SrcDir is its
// folder and the base for pages/ and assets/. In single-file mode Entry is a
// virtual layout next to the file that only renders it as the "/" page. Files
// maps absolute paths to parsed files: the layout, every page and every
// component they import.
type Project struct {
	Root     string
	Settings *Settings
	Entry    string
	SrcDir   string
	Files    map[string]*CodeInput
	Pages    []Page
	I18n     *I18n
}

// Compilation is what compiler.Run returns: the compiled site, the routes it
// came from and, outside dev mode, where it was written.
//
// Output paths are relative to the build folder. A production build also adds
// the .gz and .br copies when prd.compress is on, and OutDir is the absolute
// build folder; in dev mode nothing touches the disk and OutDir is empty.
// Warnings are problems that do not stop the build, such as an unknown prd.csp
// value.
//
// SourceSitemap is set only when set.Sitemap points to a file the compiler
// generates. Its Path is the absolute path of that file inside src/, and
// `pierrot dev` writes it there after each build so the author can see the
// result without running a production build. It is nil when the sitemap file
// belongs to the author or when the layout has no set.Sitemap.
type Compilation struct {
	Root string

	OutDir string

	Outputs []CodeOutput

	Warnings []string

	Pages []Page

	SourceSitemap *CodeOutput
}

type BuildResult struct {
	Outputs  []CodeOutput
	Warnings []string

	SourceSitemap *CodeOutput
}
