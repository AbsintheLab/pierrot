package compiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
	api "github.com/evanw/esbuild/pkg/api"
)

// libSet is the part of settings.lib the bundler needs: where each pinned
// package lives under PIERROT_HOME/pkg/mod and which packages are direct. A
// broken lib block is kept in err and reported the first time a bare import
// has to be resolved, so a project that never imports a package is not
// affected by it.
type libSet struct {
	direct map[string]bool
	dirs   map[string]string
	modDir string
	err    error
}

func loadLibs(settings *entities.Settings) *libSet {
	ls := &libSet{direct: map[string]bool{}, dirs: map[string]string{}}
	if len(*settings.GetLib()) == 0 {
		return ls
	}
	entries, err := settings.GetLib().Entries()
	if err != nil {
		ls.err = err
		return ls
	}
	base, err := home.ModBase()
	if err != nil {
		ls.err = err
		return ls
	}
	ls.modDir = base + string(filepath.Separator)
	for _, e := range entries {
		ls.dirs[e.Name] = home.ModDir(base, e.Name, e.Version)
		if !e.Indirect {
			ls.direct[e.Name] = true
		}
	}
	return ls
}

func (ls *libSet) fromLib(importer string) bool {
	return ls.modDir != "" && strings.HasPrefix(filepath.Clean(importer)+string(filepath.Separator), ls.modDir)
}

func splitSpec(spec string) (name, sub string) {
	parts := strings.Split(spec, "/")
	n := 1
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		n = 2
	}
	name = strings.Join(parts[:n], "/")
	sub = "."
	if len(parts) > n {
		sub = "./" + strings.Join(parts[n:], "/")
	}
	return
}

var reLocalFile = regexp.MustCompile(`\.(?:ts|mjs|js)$`)

var nodeBuiltins = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain events
		fs http http2 https inspector module net os path perf_hooks process punycode querystring readline repl stream string_decoder
		sys timers tls trace_events tty url util v8 vm wasi worker_threads zlib sqlite test`) {
		nodeBuiltins[n] = true
	}
}

func libPlugin(ls *libSet) api.Plugin {
	return api.Plugin{
		Name: "pierrot-libs",
		Setup: func(pb api.PluginBuild) {
			pb.OnResolve(api.OnResolveOptions{Filter: `^[^./\\]`}, ls.resolve)
		},
	}
}

// resolve is the esbuild hook for bare imports such as "chart.js" or
// "@kurkle/color/dist/color.js". The project may import only its direct
// libraries, while code inside a library may also import that library's
// dependencies, the indirect entries of the lock; that is how the lock stands
// in for a node_modules tree. Anything outside the lock is an error that says
// how to add it, except a dynamic import() made by a library, which is left
// for the browser. A package that is in the lock but missing from the cache
// asks for `pierrot download`. Specifiers with a scheme and the runtime's own
// pierrot:runtime are left to esbuild.
func (ls *libSet) resolve(args api.OnResolveArgs) (api.OnResolveResult, error) {
	spec := args.Path
	if spec == "pierrot:runtime" || strings.Contains(spec, ":") || filepath.IsAbs(spec) {
		return api.OnResolveResult{}, nil
	}
	name, sub := splitSpec(spec)
	internal := ls.fromLib(args.Importer)
	if ls.err != nil {
		return api.OnResolveResult{}, ls.err
	}
	dir, known := ls.dirs[name]
	if !known || (!internal && !ls.direct[name]) {
		return unknownLib(spec, name, known, internal, args.Kind)
	}
	if _, err := os.Stat(dir); err != nil {
		return api.OnResolveResult{}, errors.LibNotCached(name, dir)
	}
	file, err := resolveInPackage(dir, sub)
	if err != nil {
		return api.OnResolveResult{}, errors.LibImport(spec, err)
	}
	return api.OnResolveResult{Path: file}, nil
}

func unknownLib(spec, name string, known, internal bool, kind api.ResolveKind) (api.OnResolveResult, error) {
	switch {
	case !known && nodeBuiltins[name]:
		return api.OnResolveResult{}, errors.NodeBuiltin(name)
	case !known && internal && kind == api.ResolveJSDynamicImport:
		return api.OnResolveResult{Path: spec, External: true}, nil
	case !known && internal:
		return api.OnResolveResult{}, errors.LibDependencyMissing(name)
	case !known && !internal && reLocalFile.MatchString(spec):
		return api.OnResolveResult{}, errors.LibOrLocalFile(spec)
	}
	return api.OnResolveResult{}, errors.LibMissing(name)
}

// resolveInPackage finds the file for sub ("." or "./path") inside an
// installed package, reading package.json the way bundlers do for browsers.
// When "exports" exists, only what it exports can be imported: subpath keys
// and * patterns are matched, and conditions are tried in the order browser,
// import, module, default, with require as the last resort. Without "exports"
// a subpath is looked up as written (also trying .js, .mjs, .cjs, .json and
// index files), and the root of the package is browser (when it is a string),
// module, main or index.js. A path that would leave the package is rejected.
func resolveInPackage(dir, sub string) (string, error) {
	conds := []string{"browser", "import", "module", "default"}
	var pj struct {
		Exports any    `json:"exports"`
		Module  string `json:"module"`
		Main    string `json:"main"`
		Browser any    `json:"browser"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", errors.LibNoPackageJSON()
	}
	if err := json.Unmarshal(data, &pj); err != nil {
		return "", errors.LibPackageJSON(err)
	}

	if pj.Exports != nil {
		target, ok := resolveExports(pj.Exports, sub, conds)
		if !ok {
			return "", errors.LibNotExported()
		}
		return safeJoin(dir, target)
	}
	if sub != "." {
		return tryFile(dir, strings.TrimPrefix(sub, "./"))
	}
	var candidates []string
	if s, ok := pj.Browser.(string); ok {
		candidates = append(candidates, s)
	}
	candidates = append(candidates, pj.Module, pj.Main, "index.js")
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if f, err := tryFile(dir, c); err == nil {
			return f, nil
		}
	}
	return "", errors.LibNoEntry()
}

func safeJoin(dir, rel string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	r, err := filepath.Rel(dir, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", errors.LibPathOutside(rel)
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", errors.LibFileMissing(rel)
	}
	return p, nil
}

func tryFile(dir, rel string) (string, error) {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "./")
	for _, ext := range []string{"", ".js", ".mjs", ".cjs", ".json", "/index.js", "/index.mjs"} {
		if f, err := safeJoin(dir, rel+ext); err == nil {
			return f, nil
		}
	}
	return "", errors.LibFileMissing(rel)
}

func resolveExports(exports any, sub string, conds []string) (string, bool) {
	if m, ok := exports.(map[string]any); ok && isSubpathMap(m) {
		return resolveSubpath(m, sub, conds)
	}
	if sub != "." {
		return "", false
	}
	return resolveTarget(exports, "", conds)
}

func isSubpathMap(m map[string]any) bool {
	for k := range m {
		return strings.HasPrefix(k, ".")
	}
	return false
}

func resolveSubpath(m map[string]any, sub string, conds []string) (string, bool) {
	if t, ok := m[sub]; ok {
		return resolveTarget(t, "", conds)
	}
	for k, t := range m {
		if star, ok := matchStar(k, sub); ok {
			return resolveTarget(t, star, conds)
		}
	}
	return "", false
}

func matchStar(pattern, sub string) (string, bool) {
	star := strings.Index(pattern, "*")
	if star < 0 {
		return "", false
	}
	pre, suf := pattern[:star], pattern[star+1:]
	if !strings.HasPrefix(sub, pre) || !strings.HasSuffix(sub, suf) || len(sub) < len(pre)+len(suf) {
		return "", false
	}
	return sub[len(pre) : len(sub)-len(suf)], true
}

func resolveTarget(t any, star string, conds []string) (string, bool) {
	switch v := t.(type) {
	case string:
		if !strings.HasPrefix(v, "./") {
			return "", false
		}
		return strings.ReplaceAll(v, "*", star), true
	case []any:
		for _, x := range v {
			if s, ok := resolveTarget(x, star, conds); ok {
				return s, true
			}
		}
	case map[string]any:
		return conditionTarget(v, star, conds)
	}
	return "", false
}

func conditionTarget(m map[string]any, star string, conds []string) (string, bool) {
	for _, c := range conds {
		x, ok := m[c]
		if !ok {
			continue
		}
		if s, ok := resolveTarget(x, star, conds); ok {
			return s, true
		}
	}
	if x, ok := m["require"]; ok {
		return resolveTarget(x, star, conds)
	}
	return "", false
}
