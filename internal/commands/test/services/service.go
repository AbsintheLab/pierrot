package commands_test_services

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services"
	"github.com/ViitoJooj/pierrot/internal/utils"
	api "github.com/evanw/esbuild/pkg/api"
)

type TestService struct {
	out io.Writer
}

func NewTestService() *TestService { return &TestService{out: os.Stdout} }

const startupWait = 30 * time.Second

// Run compila os arquivos _test.pierrot, serve os alvos num servidor local e roda os testes
// num navegador sem janela. Os erros de compilação saem antes de abrir o
// navegador.
func (s *TestService) Run(ctx context.Context, root string, settings *entities.Settings, opts entities.TestOptions) (*entities.TestSummary, error) {
	files, err := discover(root, settings, opts.Paths)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("nenhum arquivo *%s encontrado", services.TestFileSuffix)
	}

	// Um arquivo vazio é um espaço reservado para testes futuros: não impede os
	// outros de rodarem. Só é erro quando não sobra nenhum arquivo para rodar.
	files, skipped, err := dropEmpty(root, files)
	if err != nil {
		return nil, err
	}
	for _, f := range skipped {
		fmt.Fprintf(s.out, "aviso: %s está vazio, ignorado\n", f)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("nenhum teste para rodar: %s", emptyFilesMessage(skipped))
	}

	env := loadEnv(root, settings)
	var suites []*entities.TestSuite
	var diags []entities.Diag
	for _, f := range files {
		su, d := services.CompileTestFile(root, settings, f, env)
		suites = append(suites, su)
		diags = append(diags, d...)
	}
	if len(diags) > 0 {
		lines := make([]string, len(diags))
		for i, d := range diags {
			d.Pos.File = relTo(root, d.Pos.File)
			lines[i] = d.Error()
		}
		return nil, fmt.Errorf("%d erro(s):\n  %s", len(diags), strings.Join(lines, "\n  "))
	}

	m := manifest{Wait: opts.Wait, Timeout: opts.Timeout, Seed: opts.Seed, Filter: opts.Filter, Origins: []string{}}
	seenOrigin := map[string]bool{}
	var statics []*static
	var site_ *site
	var project *entities.Project
	for i, su := range suites {
		ms := manifestSuite{File: relTo(root, su.File), Bundle: fmt.Sprintf("/__test/suite/%d.js", i)}
		for _, t := range su.Tests {
			ms.Tests = append(ms.Tests, manifestTest{Name: t.Name, Target: t.WithTarget})
		}
		for _, o := range su.Origins {
			if !seenOrigin[o] {
				seenOrigin[o] = true
				m.Origins = append(m.Origins, o)
			}
		}
		if tg := su.Target; tg != nil {
			mt := manifestTarget{File: relTo(root, tg.Path), Kind: tg.Kind}
			switch tg.Kind {
			case "pierrot":
				if project == nil {
					if settings == nil {
						return nil, fmt.Errorf("%s: %s é um .pierrot, mas não há settings.json neste diretório", ms.File, mt.File)
					}
					var res *entities.BuildResult
					project, res, err = services.CompileSite(root, siteSettings(settings))
					if err != nil {
						return nil, fmt.Errorf("o projeto não compilou:\n%w", err)
					}
					site_ = newSite(res.Outputs)
				}
				url, dynamic, err := pierrotURL(project, tg.Path)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", ms.File, err)
				}
				mt.URL, mt.Dynamic = url, dynamic
			default:
				st := &static{dir: filepath.Dir(tg.Path), mem: map[string][]byte{}}
				base := filepath.Base(tg.Path)
				mt.URL = fmt.Sprintf("/__test/f/%d/%s", len(statics), base)
				switch tg.Kind {
				case "css":
					st.mem["__test.html"] = []byte(`<!doctype html><meta charset="utf-8"><title>` + base + `</title><link rel="stylesheet" href="` + base + `"><body>`)
					mt.URL = fmt.Sprintf("/__test/f/%d/__test.html", len(statics))
				case "script":
					js, err := bundleScript(tg.Path)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", ms.File, err)
					}
					st.mem["__test.js"] = js
					st.mem["__test.html"] = []byte(`<!doctype html><meta charset="utf-8"><title>` + base + `</title><body><script src="__test.js"></script>`)
					mt.URL = fmt.Sprintf("/__test/f/%d/__test.html", len(statics))
				}
				statics = append(statics, st)
			}
			ms.Target = &mt
		}
		m.Suites = append(m.Suites, ms)
	}

	browserPath, err := findBrowser(opts.Browser)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := newServer(m, suites, site_, statics)
	srv.root, srv.host, srv.update = root, ln.Addr().String(), opts.UpdateSnapshots
	srv.shotDir, srv.shotErr = utils.ScreenshotDir(root)
	if failDir, err := utils.ScreenshotFailuresDir(root); err == nil {
		srv.failDir, srv.keepFail = failDir, opts.KeepScreenshots
		// o que sobrou de uma execução anterior nunca deve se passar por falha desta; e sem
		// --keep-screenshots nada fica depois que os testes acabam
		os.RemoveAll(failDir)
		if !opts.KeepScreenshots {
			defer os.RemoveAll(failDir)
		}
	}
	httpSrv := &http.Server{Handler: srv.handler(), ReadHeaderTimeout: 10 * time.Second}
	go httpSrv.Serve(ln)
	defer httpSrv.Close()

	started := time.Now()
	b, err := launchBrowser(browserPath, "http://"+ln.Addr().String()+"/__test/runner.html", opts.Headed)
	if err != nil {
		return nil, err
	}
	defer b.close()
	srv.setBrowser(b)

	rep := newReporter(s.out)
	rep.skipped = len(skipped)
	summary := &entities.TestSummary{Seed: opts.Seed}
	wait := startupWait
	perEvent := time.Duration(opts.Timeout)*time.Millisecond + startupWait
loop:
	for {
		select {
		case ev := <-srv.events:
			wait = perEvent
			switch str(ev, "type") {
			case "suite":
				rep.suite(str(ev, "file"))
			case "log":
				rep.log(ev)
			case "test":
				rep.test(ev)
			case "suite-error":
				rep.suiteError(ev)
			case "fatal":
				summary.Aborted = "erro no runner de testes"
				rep.errorBody(ev["error"])
				break loop
			case "done":
				break loop
			}
		case <-b.exited:
			summary.Aborted = "o navegador fechou antes de terminar"
			select {
			case ev := <-srv.events:
				// eventos que chegaram junto com o fechamento
				if str(ev, "type") == "done" {
					summary.Aborted = ""
				}
			default:
			}
			break loop
		case <-time.After(wait):
			summary.Aborted = fmt.Sprintf("nenhuma resposta do navegador em %s", wait.Round(time.Second))
			break loop
		case <-ctx.Done():
			summary.Aborted = "cancelado"
			break loop
		}
	}
	b.close()
	if summary.Aborted != "" {
		if tail := b.errorTail(); tail != "" {
			summary.Aborted += "\n" + tail
		}
	}
	summary.Files, summary.Passed, summary.Failed = rep.files, rep.passed, rep.failed
	if summary.Aborted == "" && rep.passed+rep.failed == 0 {
		summary.Aborted = "nenhum teste rodou"
		if opts.Filter != "" {
			summary.Aborted = fmt.Sprintf("nenhum teste tem o nome %q", opts.Filter)
		}
	}
	rep.summary(time.Since(started), opts.Seed, summary.Aborted)
	return summary, nil
}

func loadEnv(root string, settings *entities.Settings) services.TestEnv {
	dotenv := map[string]string{}
	if settings != nil {
		if p := settings.GetDev().GetDotenv(); p != "" {
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, p)
			}
			if data, err := os.ReadFile(p); err == nil {
				dotenv = services.ParseDotenv(string(data))
			}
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

// siteSettings: o site de teste sai com os nomes de classes e ids intactos,
// porque os testes os usam (.OnClass("campo")).
func siteSettings(s *entities.Settings) *entities.Settings {
	c := *s
	c.Prd.SetMangleNames(false)
	c.Prd.SetCompress(false)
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
	return "", false, fmt.Errorf("%s não é uma página nem o layout do projeto (só páginas em src/pages/*/index.pierrot, o fallback e o layout viram rota)", relTo(p.Root, file))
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
		return nil, fmt.Errorf("JS: %s", res.Errors[0].Text)
	}
	for _, f := range res.OutputFiles {
		if filepath.Ext(f.Path) == ".js" {
			return f.Contents, nil
		}
	}
	return nil, fmt.Errorf("o esbuild não gerou saída para %s", path)
}

func relTo(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return path
}
