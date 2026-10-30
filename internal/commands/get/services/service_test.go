package commands_get_services

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services/npm/npmtest"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

func directs(l entities.Lib) string {
	es, _ := l.Entries()
	var out []string
	for _, e := range es {
		if !e.Indirect {
			out = append(out, e.Name+"@"+e.Version)
		}
	}
	return strings.Join(out, ",")
}

func names(pkgs []string) string { return strings.Join(pkgs, ",") }

func TestGetInstallsWithDeps(t *testing.T) {
	f := npmtest.New(t)
	f.Add("@kurkle/color", "0.3.0", nil)
	f.Add("@kurkle/color", "0.3.4", nil, npmtest.File{Name: "package/dist/color.js", Body: "export default 1"})
	f.Add("@kurkle/color", "0.4.0", nil)
	f.Tags["@kurkle/color"] = "0.4.0"
	f.Add("chart.js", "4.5.0", map[string]string{"@kurkle/color": "^0.3.0"}, npmtest.File{Name: "package/dist/chart.js", Body: "export {}"})

	dir, s := npmtest.Project(t)
	res, err := NewGetService().Get(dir, s, []string{"chart.js@latest"})
	if err != nil {
		t.Fatal(err)
	}
	if directs(res.Lib) != "chart.js@4.5.0" {
		t.Errorf("libs: %v", res.Lib)
	}
	var got []string
	for _, p := range res.Packages {
		got = append(got, fmt.Sprintf("%s@%s:%v:%v", p.Name, p.Version, p.Direct, p.Downloaded))
	}
	if names(got) != "@kurkle/color@0.3.4:false:true,chart.js@4.5.0:true:true" {
		t.Errorf("pacotes: %v", got)
	}

	home := os.Getenv("PIERROT_HOME")
	for _, f := range []string{"pkg/mod/chart.js@4.5.0/dist/chart.js", "pkg/mod/@kurkle/color@0.3.4/dist/color.js", "pkg/mod/chart.js@4.5.0/.pierrot-sum"} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(f))); err != nil {
			t.Errorf("faltou %s", f)
		}
	}
	for _, bad := range []string{"node_modules", ".pierrot"} {
		if _, err := os.Stat(filepath.Join(dir, bad)); err == nil {
			t.Errorf("o projeto não deve ter %s", bad)
		}
	}

	loaded, _ := utils.LoadSettingsFrom(dir)
	if directs(loaded.Lib) != "chart.js@4.5.0" || loaded.Dev.Entry != "./src/main.pierrot" {
		t.Errorf("settings: %+v", loaded)
	}
	es, _ := loaded.Lib.Entries()
	if len(es) != 2 || es[0].Name != "chart.js" || es[0].Indirect || !strings.HasPrefix(es[0].Integrity, "sha512-") || es[1].Name != "@kurkle/color" || es[1].Version != "0.3.4" || !es[1].Indirect {
		t.Errorf("lock: %+v", es)
	}
	if _, err := os.Stat(filepath.Join(dir, "pierrot.sum")); err == nil {
		t.Error("não existe mais pierrot.sum")
	}

	before := f.TarGets.Load()
	res, err = NewGetService().Get(dir, loaded, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Packages {
		if p.Downloaded {
			t.Errorf("%s baixou de novo", p.Name)
		}
	}
	if f.TarGets.Load() != before {
		t.Error("não devia ter baixado tarball")
	}
}

func TestGetGithubPath(t *testing.T) {
	f := npmtest.New(t)
	f.Add("chart.js", "4.4.0", nil)
	f.Add("chart.js", "4.5.0", nil)
	f.GH["chartjs/Chart.js/HEAD"] = `{"name":"chart.js"}`
	f.GH["chartjs/Chart.js/v4.4.0"] = `{"name":"chart.js"}`

	dir, s := npmtest.Project(t)
	res, err := NewGetService().Get(dir, s, []string{"github.com/chartjs/Chart.js@latest"})
	if err != nil || directs(res.Lib) != "chart.js@4.5.0" {
		t.Fatalf("latest: %v %v", res, err)
	}
	loaded, _ := utils.LoadSettingsFrom(dir)
	res, err = NewGetService().Get(dir, loaded, []string{"github.com/chartjs/Chart.js@v4.4.0"})
	if err != nil || directs(res.Lib) != "chart.js@4.4.0" {
		t.Fatalf("tag (troca a versão): %v %v", res, err)
	}
	if _, err := NewGetService().Get(dir, loaded, []string{"github.com/chartjs/Chart.js@main"}); err == nil {
		t.Error("branch deveria ser erro")
	}
	if _, err := NewGetService().Get(dir, loaded, []string{"github.com/naoexiste/nada"}); err == nil || !strings.Contains(err.Error(), "package.json") {
		t.Errorf("repo sem package.json: %v", err)
	}
}

func TestGetRangesAndTags(t *testing.T) {
	f := npmtest.New(t)
	for _, v := range []string{"3.9.1", "4.1.0", "4.5.0", "5.0.0"} {
		f.Add("lib", v, nil)
	}
	f.Tags["lib"] = "5.0.0"
	for spec, want := range map[string]string{"lib": "lib@5.0.0", "lib@4": "lib@4.5.0", "lib@^4.1.0": "lib@4.5.0", "lib@~3.9": "lib@3.9.1", "lib@4.1.0": "lib@4.1.0"} {
		dir, s := npmtest.Project(t)
		res, err := NewGetService().Get(dir, s, []string{spec})
		if err != nil || directs(res.Lib) != want {
			t.Errorf("%s: %v %v (esperava %s)", spec, res, err, want)
		}
	}
	dir, s := npmtest.Project(t)
	if _, err := NewGetService().Get(dir, s, []string{"lib@9"}); err == nil {
		t.Error("versão inexistente")
	}
	if _, err := NewGetService().Get(dir, s, []string{"nao-existe"}); err == nil || !strings.Contains(err.Error(), "não existe") {
		t.Errorf("pacote inexistente: %v", err)
	}
	if _, err := NewGetService().Get(dir, s, []string{"../../etc"}); err == nil {
		t.Error("nome inválido")
	}
}

func TestGetConflict(t *testing.T) {
	f := npmtest.New(t)
	f.Add("c", "1.0.0", nil)
	f.Add("c", "2.0.0", nil)
	f.Add("a", "1.0.0", map[string]string{"c": "^1.0.0"})
	f.Add("b", "1.0.0", map[string]string{"c": "^2.0.0"})
	dir, s := npmtest.Project(t)
	_, err := NewGetService().Get(dir, s, []string{"a", "b"})
	if err == nil || !strings.Contains(err.Error(), "conflito de versões em c") {
		t.Errorf("conflito: %v", err)
	}
	if loaded, _ := utils.LoadSettingsFrom(dir); len(loaded.Lib) != 0 {
		t.Error("não grava lock quando falha")
	}
}

func TestGetRejectsTamperedAndUnsupported(t *testing.T) {
	f := npmtest.New(t)
	f.Add("ok", "1.0.0", nil)
	f.Pkgs["ok"]["1.0.0"] = npmtest.FakeVer{Files: f.Pkgs["ok"]["1.0.0"].Files, Evil: true}
	dir, s := npmtest.Project(t)
	if _, err := NewGetService().Get(dir, s, []string{"ok"}); err == nil || !strings.Contains(err.Error(), "não bate") {
		t.Errorf("integridade: %v", err)
	}
	if _, serr := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "pkg", "mod", "ok@1.0.0")); serr == nil {
		t.Error("pacote adulterado não pode ficar no cache")
	}

	f.Add("git", "1.0.0", map[string]string{"x": "github:user/x"})
	if _, err := NewGetService().Get(dir, s, []string{"git"}); err == nil || !strings.Contains(err.Error(), "não suporta") {
		t.Errorf("dependência git: %v", err)
	}

	f.Add("locked", "1.0.0", nil)
	s.Lib = entities.Lib{"locked@1.0.0[sha512-outra]"}
	if _, err := NewGetService().Get(dir, s, []string{"locked"}); err == nil || !strings.Contains(err.Error(), "registrada em lib") {
		t.Errorf("lock: %v", err)
	}
}

func TestGetKeepsLockedTransitive(t *testing.T) {
	f := npmtest.New(t)
	f.Add("dep", "1.0.0", nil)
	f.Add("app", "1.0.0", map[string]string{"dep": "^1.0.0"})
	dir, s := npmtest.Project(t)
	if _, err := NewGetService().Get(dir, s, []string{"app"}); err != nil {
		t.Fatal(err)
	}
	f.Add("dep", "1.1.0", nil)
	loaded, _ := utils.LoadSettingsFrom(dir)
	f.Add("other", "1.0.0", nil)
	res, err := NewGetService().Get(dir, loaded, []string{"other"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Packages {
		if p.Name == "dep" && p.Version != "1.0.0" {
			t.Errorf("dep mudou sozinha para %s", p.Version)
		}
	}
}
