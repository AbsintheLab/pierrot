package test

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/compiler"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
	"github.com/AbsintheLab/pierrot/pkg/operator/output"
	api "github.com/evanw/esbuild/pkg/api"
)

const startupWait = 30 * time.Second

// run is the `pierrot test` loop. It finds the test files (empty ones are
// skipped with a warning) and compiles them with the operator under the
// loading bar, together with the site when some test opens a .pierrot page;
// only then does it start a local server and a headless Chromium on the
// runner page, so compile errors come out before any browser starts. The
// runner reports each suite, test and console line as an event, printed as it
// arrives, until it says it is done, the browser exits or stops answering, or
// ctx is cancelled. The summary has the counts and, when the run stopped
// early, the reason.
func run(ctx context.Context, out io.Writer, root string, cfg *entities.Settings, opts entities.TestOptions) (*entities.TestSummary, error) {
	files, skipped, err := testFiles(root, cfg, opts.Paths)
	p := &plan{root: root, cfg: cfg, seen: map[string]bool{},
		m: manifest{Wait: opts.Wait, Timeout: opts.Timeout, Seed: opts.Seed, Filter: opts.Filter, Origins: []string{}}}
	var suites []*entities.TestSuite
	if err == nil {
		err = bubbletea.Loading(func(progress bubbletea.Progress) (err error) {
			suites, err = p.prepare(files, progress)
			return err
		})
	}

	// after the loading bar, which clears the terminal when it ends
	for _, f := range skipped {
		fmt.Fprintf(out, "warning: %v\n", errors.EmptyTestFileSkipped(f))
	}
	if err != nil {
		return nil, err
	}

	browserPath, err := findBrowser(opts.Browser)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := newServer(p.m, suites, p.site, p.statics)
	srv.root, srv.host, srv.update = root, ln.Addr().String(), opts.UpdateSnapshots
	failures := srv.useScreenshotDirs(root, opts.KeepScreenshots)
	defer func() { _ = os.RemoveAll(failures) }()
	httpSrv := &http.Server{Handler: srv.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpSrv.Serve(ln) }()
	defer func() { _ = httpSrv.Close() }()

	started := time.Now()
	b, err := launchBrowser(browserPath, "http://"+ln.Addr().String()+"/__test/runner.html", opts.Headed)
	if err != nil {
		return nil, err
	}
	defer b.close()
	srv.setBrowser(b)

	rep := newReporter(out)
	rep.skipped = len(skipped)
	aborted := rep.follow(ctx, srv.events, b.exited, time.Duration(opts.Timeout)*time.Millisecond+startupWait)
	b.close()
	summary := &entities.TestSummary{Seed: opts.Seed, Files: rep.files, Passed: rep.passed, Failed: rep.failed,
		Aborted: abortReason(aborted, b.errorTail(), rep.passed+rep.failed, opts.Filter)}
	rep.summary(time.Since(started), opts.Seed, summary.Aborted)
	return summary, nil
}

func (r *reporter) follow(ctx context.Context, events <-chan map[string]any, exited <-chan struct{}, perEvent time.Duration) string {
	wait := startupWait
	for {
		select {
		case ev := <-events:
			wait = perEvent
			if done, aborted := r.event(ev); done {
				return aborted
			}
		case <-exited:

			// the "done" event may arrive together with the browser exit
			select {
			case ev := <-events:
				if str(ev, "type") == "done" {
					return ""
				}
			default:
			}
			return errors.BrowserClosed().Error()
		case <-time.After(wait):
			return errors.BrowserSilent(wait.Round(time.Second)).Error()
		case <-ctx.Done():
			return errors.Canceled().Error()
		}
	}
}

func abortReason(aborted, browserTail string, ran int, filter string) string {
	switch {
	case aborted != "" && browserTail != "":
		return aborted + "\n" + browserTail
	case aborted != "":
		return aborted
	case ran > 0:
		return ""
	case filter != "":
		return errors.NoTestNamed(filter).Error()
	}
	return errors.NoTestRan().Error()
}

func (s *server) useScreenshotDirs(root string, keep bool) string {
	s.shotDir, s.shotErr = home.ScreenshotDir(root)
	failDir, err := home.ScreenshotFailuresDir(root)
	if err != nil {
		return ""
	}
	s.failDir, s.keepFail = failDir, keep
	_ = os.RemoveAll(failDir)
	if keep {
		return ""
	}
	return failDir
}

func testFiles(root string, cfg *entities.Settings, paths []string) (files, skipped []string, err error) {
	if files, err = discover(root, cfg, paths); err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, errors.NoTestFiles(compiler.TestFileSuffix)
	}
	if files, skipped, err = dropEmpty(root, files); err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, skipped, errors.NoTestsToRun(skipped)
	}
	return files, skipped, nil
}

func (p *plan) prepare(files []string, progress bubbletea.Progress) ([]*entities.TestSuite, error) {
	total := len(files) + 1
	suites, err := compileSuites(p.root, p.cfg, files, func(done int) { progress.Report(done, total) })
	if err != nil {
		return nil, err
	}
	for i, su := range suites {
		if err := p.addSuite(i, su); err != nil {
			return nil, err
		}
	}
	progress.Report(total, total)
	return suites, nil
}

func compileSuites(root string, cfg *entities.Settings, files []string, compiled func(done int)) ([]*entities.TestSuite, error) {
	env := loadEnv(root, cfg)
	var suites []*entities.TestSuite
	var diags []entities.Diag
	for i, f := range files {
		su, d := compiler.CompileTestFile(root, cfg, f, env)
		suites = append(suites, su)
		diags = append(diags, d...)
		compiled(i + 1)
	}
	if len(diags) == 0 {
		return suites, nil
	}
	lines := make([]string, len(diags))
	for i, d := range diags {
		d.Pos.File = relTo(root, d.Pos.File)
		lines[i] = d.Error()
	}
	return nil, errors.Diagnostics(lines)
}

type plan struct {
	root string
	cfg  *entities.Settings
	m    manifest
	// origins already in the manifest
	seen    map[string]bool
	site    *output.Site
	project *entities.Project
	statics []*static
}

func (p *plan) addSuite(i int, su *entities.TestSuite) error {
	ms := manifestSuite{File: relTo(p.root, su.File), Bundle: fmt.Sprintf("/__test/suite/%d.js", i)}
	for _, t := range su.Tests {
		ms.Tests = append(ms.Tests, manifestTest{Name: t.Name, Target: t.WithTarget})
	}
	for _, o := range su.Origins {
		if !p.seen[o] {
			p.seen[o] = true
			p.m.Origins = append(p.m.Origins, o)
		}
	}
	if su.Target != nil {
		mt, err := p.target(ms.File, su.Target)
		if err != nil {
			return err
		}
		ms.Target = mt
	}
	p.m.Suites = append(p.m.Suites, ms)
	return nil
}

func (p *plan) target(suite string, tg *entities.TestTarget) (*manifestTarget, error) {
	mt := &manifestTarget{File: relTo(p.root, tg.Path), Kind: tg.Kind}
	if tg.Kind != "pierrot" {
		url, err := p.addStatic(tg)
		if err != nil {
			return nil, errors.InTestFile(suite, err)
		}
		mt.URL = url
		return mt, nil
	}
	if err := p.compileSite(suite, mt.File); err != nil {
		return nil, err
	}
	url, dynamic, err := pierrotURL(p.project, tg.Path)
	if err != nil {
		return nil, errors.InTestFile(suite, err)
	}
	mt.URL, mt.Dynamic = url, dynamic
	return mt, nil
}

func (p *plan) compileSite(suite, target string) error {
	if p.project != nil {
		return nil
	}
	if p.cfg == nil {
		return errors.TestNeedsProject(suite, target)
	}
	project, res, err := compiler.CompileSite(p.root, siteSettings(p.cfg))
	if err != nil {
		return errors.ProjectDoesNotCompile(err)
	}
	p.project, p.site = project, output.NewSite(res.Outputs)
	return nil
}

func (p *plan) addStatic(tg *entities.TestTarget) (string, error) {
	n := len(p.statics)
	st := &static{dir: filepath.Dir(tg.Path), mem: map[string][]byte{}}
	base := filepath.Base(tg.Path)
	url := fmt.Sprintf("/__test/f/%d/%s", n, base)
	switch tg.Kind {
	case "css":
		st.mem["__test.html"] = []byte(`<!doctype html><meta charset="utf-8"><title>` + base + `</title><link rel="stylesheet" href="` + base + `"><body>`)
		url = fmt.Sprintf("/__test/f/%d/__test.html", n)
	case "script":
		js, err := bundleScript(tg.Path)
		if err != nil {
			return "", err
		}
		st.mem["__test.js"] = js
		st.mem["__test.html"] = []byte(`<!doctype html><meta charset="utf-8"><title>` + base + `</title><body><script src="__test.js"></script>`)
		url = fmt.Sprintf("/__test/f/%d/__test.html", n)
	}
	p.statics = append(p.statics, st)
	return url, nil
}

func loadEnv(root string, cfg *entities.Settings) compiler.TestEnv {
	dotenv := map[string]string{}
	if cfg != nil && cfg.Dev.Dotenv != "" {
		p := cfg.Dev.Dotenv
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		if data, err := os.ReadFile(p); err == nil {
			dotenv = compiler.ParseDotenv(string(data))
		}
	}
	return func(name string) (string, bool) {
		if v, ok := os.LookupEnv(name); ok {
			return v, true
		}
		v, ok := dotenv[name]
		return v, ok
	}
}

func siteSettings(s *entities.Settings) *entities.Settings {
	c := *s
	mangle := false
	// tests find elements by class and id, so the names stay as written
	c.Prd.MangleNames = &mangle
	c.Prd.Compress = false
	return &c
}

func pierrotURL(p *entities.Project, file string) (url string, dynamic bool, err error) {
	file = filepath.Clean(file)
	if file == filepath.Clean(p.Entry) {
		return "/", false, nil
	}
	for _, pg := range p.Pages {
		if filepath.Clean(pg.File) != file {
			continue
		}
		switch {
		case pg.Route == "404":
			return "/404.html", false, nil
		case strings.Contains(pg.Route, "["):
			return "", true, nil
		}
		return pg.Route, false, nil
	}
	return "", false, errors.NotARoute(relTo(p.Root, file))
}

func bundleScript(path string) ([]byte, error) {
	res := api.Build(api.BuildOptions{
		EntryPoints: []string{path},
		Bundle:      true,
		Write:       false,
		Outdir:      "out",
		Format:      api.FormatIIFE,
		Platform:    api.PlatformBrowser,
		Target:      api.ES2022,
		LogLevel:    api.LogLevelSilent,
	})
	if len(res.Errors) > 0 {
		return nil, errors.BundleScript(path, res.Errors[0].Text)
	}
	for _, f := range res.OutputFiles {
		if filepath.Ext(f.Path) == ".js" {
			return f.Contents, nil
		}
	}
	return nil, errors.BundleNoOutput(path)
}

func relTo(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return path
}

func discover(root string, cfg *entities.Settings, paths []string) ([]string, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	found := map[string]bool{}
	for _, p := range paths {
		if err := findTests(p, buildDir(root, cfg), found); err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(found)), nil
}

func findTests(p, buildDir string, found map[string]bool) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return errors.TestPathMissing(p)
	}
	if !info.IsDir() {
		if !isTestFile(abs) {
			return errors.NotTestFile(p, compiler.TestFileSuffix)
		}
		found[abs] = true
		return nil
	}
	return filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
		switch {
		// an unreadable folder: carry on with the others
		case err != nil:
			return nil
		case d.IsDir() && path != abs && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || path == buildDir):
			return filepath.SkipDir
		case !d.IsDir() && isTestFile(path):
			found[path] = true
		}
		return nil
	})
}

func buildDir(root string, cfg *entities.Settings) string {
	if cfg == nil || cfg.Prd.Build == "" {
		return ""
	}
	if filepath.IsAbs(cfg.Prd.Build) {
		return filepath.Clean(cfg.Prd.Build)
	}
	return filepath.Join(root, cfg.Prd.Build)
}

func isTestFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasSuffix(base, compiler.TestFileSuffix) && len(base) > len(compiler.TestFileSuffix)
}

func dropEmpty(root string, files []string) (keep, skipped []string, err error) {
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, errors.ReadTestFile(relTo(root, f), err)
		}
		if compiler.IsEmptyTestFile(string(raw)) {
			skipped = append(skipped, relTo(root, f))
			continue
		}
		keep = append(keep, f)
	}
	return keep, skipped, nil
}
