package utils

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestProjectKey(t *testing.T) {
	a := ProjectKey("/home/ana/trabalho/site")
	if a != ProjectKey("/home/ana/trabalho/site/") || a != ProjectKey("/home/ana/trabalho/./site") {
		t.Errorf("a chave tem que ser estável para o mesmo projeto: %s", a)
	}
	if a == ProjectKey("/home/bia/trabalho/site") {
		t.Errorf("pastas com o mesmo nome em lugares diferentes não podem dividir a chave: %s", a)
	}
	if !strings.HasPrefix(a, "site-") {
		t.Errorf("a chave devia começar com o nome da pasta: %s", a)
	}
	safe := regexp.MustCompile(`^[a-z0-9-]+$`)
	for _, root := range []string{"/p/Meu Site (v2)", "/p/../../etc", "/p/ação-ü", "/", "/p/" + strings.Repeat("x", 200)} {
		k := ProjectKey(root)
		if !safe.MatchString(k) || len(k) > 60 {
			t.Errorf("%q → %q não é um nome de pasta seguro", root, k)
		}
	}
}

func TestScreenshotDirsLiveUnderThePierrotHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PIERROT_HOME", home)
	shots, err := ScreenshotDir("/p/site")
	if err != nil {
		t.Fatal(err)
	}
	fails, err := ScreenshotFailuresDir("/p/site")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(shots)) != filepath.Join(home, "cache") || filepath.Base(filepath.Dir(shots)) != "screenshots" {
		t.Errorf("baselines em %s", shots)
	}
	if filepath.Base(filepath.Dir(fails)) != "screenshot-failures" || shots == fails {
		t.Errorf("falhas em %s", fails)
	}
}
