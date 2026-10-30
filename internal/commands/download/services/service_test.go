package commands_download_services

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

func names(pkgs []string) string { return strings.Join(pkgs, ",") }

func TestDownloadFromSettings(t *testing.T) {
	f := npmtest.New(t)
	f.Add("dep", "1.0.0", nil, npmtest.File{Name: "package/d.js", Body: "export const d = 1"})
	f.Add("app", "1.0.0", map[string]string{"dep": "^1.0.0"}, npmtest.File{Name: "package/a.js", Body: "export const a = 1"})

	dir, s := npmtest.Project(t)
	s.Lib = entities.Lib{f.LibLine("app", "1.0.0", false), f.LibLine("dep", "1.0.0", true)}
	if err := utils.SaveLib(dir, s.Lib); err != nil {
		t.Fatal(err)
	}
	loaded, _ := utils.LoadSettingsFrom(dir)
	before, _ := os.ReadFile(filepath.Join(dir, "settings.json"))

	os.RemoveAll(os.Getenv("PIERROT_HOME"))
	f.Add("dep", "1.5.0", nil)
	res, err := NewDownloadService().Download(dir, loaded)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range res.Packages {
		got = append(got, fmt.Sprintf("%s@%s:%v", p.Name, p.Version, p.Downloaded))
	}
	if names(got) != "app@1.0.0:true,dep@1.0.0:true" {
		t.Errorf("pacotes: %v", got)
	}
	home := os.Getenv("PIERROT_HOME")
	for _, p := range []string{"pkg/mod/app@1.0.0/a.js", "pkg/mod/dep@1.0.0/d.js"} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(p))); err != nil {
			t.Errorf("faltou %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "pkg", "mod", "dep@1.5.0")); err == nil {
		t.Error("download não resolve versões novas")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if string(before) != string(after) {
		t.Error("download não pode alterar o settings")
	}

	before2 := f.TarGets.Load()
	f.Srv.Close()
	res, err = NewDownloadService().Download(dir, loaded)
	if err != nil {
		t.Fatalf("offline: %v", err)
	}
	for _, p := range res.Packages {
		if p.Downloaded {
			t.Errorf("%s baixou de novo", p.Name)
		}
	}
	if f.TarGets.Load() != before2 {
		t.Error("não devia ter baixado tarball")
	}
}

func TestDownloadRejectsWrongHash(t *testing.T) {
	f := npmtest.New(t)
	f.Add("lib", "1.0.0", nil)
	dir, s := npmtest.Project(t)
	_ = dir
	s.Lib = entities.Lib{"lib@1.0.0[sha512-hash-errado]"}
	if _, err := NewDownloadService().Download(dir, s); err == nil || !strings.Contains(err.Error(), "integridade") {
		t.Errorf("hash errado: %v", err)
	}
	if _, serr := os.Stat(filepath.Join(os.Getenv("PIERROT_HOME"), "pkg", "mod", "lib@1.0.0")); serr == nil {
		t.Error("não pode instalar com hash que não bate")
	}
	s.Lib = entities.Lib{"lib@1.0.0"}
	if _, err := NewDownloadService().Download(dir, s); err == nil {
		t.Error("linha sem hash")
	}
	s.Lib = nil
	if res, err := NewDownloadService().Download(dir, s); err != nil || len(res.Packages) != 0 {
		t.Errorf("lib vazia: %v %v", res, err)
	}
}
