package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
	api "github.com/evanw/esbuild/pkg/api"
)

type libSet struct {
	direct map[string]bool
	dirs   map[string]string
	modDir string
	err    error
}

func loadLibs(root string, settings *entities.Settings) *libSet {
	ls := &libSet{direct: map[string]bool{}, dirs: map[string]string{}}
	if len(*settings.GetLib()) == 0 {
		return ls
	}
	entries, err := settings.GetLib().Entries()
	if err != nil {
		ls.err = err
		return ls
	}
	base, err := utils.ModBase()
	if err != nil {
		ls.err = err
		return ls
	}
	ls.modDir = base + string(filepath.Separator)
	for _, e := range entries {
		ls.dirs[e.Name] = utils.ModDir(base, e.Name, e.Version)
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
			pb.OnResolve(api.OnResolveOptions{Filter: `^[^./\\]`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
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
				switch {
				case !known && nodeBuiltins[name]:
					return api.OnResolveResult{}, fmt.Errorf("%q é um módulo do Node e não existe no navegador", name)
				case !known && internal && args.Kind == api.ResolveJSDynamicImport:

					return api.OnResolveResult{Path: spec, External: true}, nil
				case !known && internal:
					return api.OnResolveResult{}, fmt.Errorf("a lib importa %q, que não está em lib: rode `pierrot get`", name)
				case !known && !internal && reLocalFile.MatchString(spec):
					return api.OnResolveResult{}, fmt.Errorf("%q não está em lib (se é um arquivo seu, escreva \"./%s\": sem o \"./\" ele é tratado como pacote)", spec, spec)
				case !known || (!internal && !ls.direct[name]):
					return api.OnResolveResult{}, fmt.Errorf("%q não está em lib: rode `pierrot get %s`", name, name)
				}
				if _, err := os.Stat(dir); err != nil {
					return api.OnResolveResult{}, fmt.Errorf("%q não está no cache (%s): rode `pierrot download`", name, dir)
				}
				file, err := resolveInPackage(dir, sub)
				if err != nil {
					return api.OnResolveResult{}, fmt.Errorf("%q: %w", spec, err)
				}
				return api.OnResolveResult{Path: file}, nil
			})
		},
	}
}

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
		return "", fmt.Errorf("lib sem package.json")
	}
	if err := json.Unmarshal(data, &pj); err != nil {
		return "", fmt.Errorf("package.json inválido: %w", err)
	}

	if pj.Exports != nil {
		target, ok := resolveExports(pj.Exports, sub, conds)
		if !ok {
			return "", fmt.Errorf("não é exportado pela lib (veja \"exports\" do package.json)")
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
	return "", fmt.Errorf("não achei o arquivo principal da lib")
}

func safeJoin(dir, rel string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	r, err := filepath.Rel(dir, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("caminho fora da lib: %s", rel)
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", fmt.Errorf("arquivo %s não existe na lib", rel)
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
	return "", fmt.Errorf("arquivo %s não existe na lib", rel)
}

func resolveExports(exports any, sub string, conds []string) (string, bool) {
	if m, ok := exports.(map[string]any); ok {
		isSubpaths := false
		for k := range m {
			isSubpaths = strings.HasPrefix(k, ".")
			break
		}
		if isSubpaths {
			if t, ok := m[sub]; ok {
				return resolveTarget(t, "", conds)
			}
			for k, t := range m {
				if star := strings.Index(k, "*"); star >= 0 {
					pre, suf := k[:star], k[star+1:]
					if strings.HasPrefix(sub, pre) && strings.HasSuffix(sub, suf) && len(sub) >= len(pre)+len(suf) {
						return resolveTarget(t, sub[len(pre):len(sub)-len(suf)], conds)
					}
				}
			}
			return "", false
		}
	}
	if sub != "." {
		return "", false
	}
	return resolveTarget(exports, "", conds)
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

		for _, c := range conds {
			if x, ok := v[c]; ok {
				if s, ok := resolveTarget(x, star, conds); ok {
					return s, true
				}
			}
		}
		if x, ok := v["require"]; ok {
			return resolveTarget(x, star, conds)
		}
	}
	return "", false
}
