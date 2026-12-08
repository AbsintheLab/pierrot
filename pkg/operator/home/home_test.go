package home

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestProjectKey(t *testing.T) {
	a := ProjectKey("/home/ana/trabalho/site")
	if a != ProjectKey("/home/ana/trabalho/site/") || a != ProjectKey("/home/ana/trabalho/./site") {
		t.Errorf("the key has to be stable for the same project: %s", a)
	}
	if a == ProjectKey("/home/bia/trabalho/site") {
		t.Errorf("folders with the same name in different places cannot share the key: %s", a)
	}
	if !strings.HasPrefix(a, "site-") {
		t.Errorf("the key should start with the folder name: %s", a)
	}
	safe := regexp.MustCompile(`^[a-z0-9-]+$`)
	for _, root := range []string{"/p/Meu Site (v2)", "/p/../../etc", "/p/ação-ü", "/", "/p/" + strings.Repeat("x", 200)} {
		k := ProjectKey(root)
		if !safe.MatchString(k) || len(k) > 60 {
			t.Errorf("%q → %q is not a safe folder name", root, k)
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
		t.Errorf("baselines in %s", shots)
	}
	if filepath.Base(filepath.Dir(fails)) != "screenshot-failures" || shots == fails {
		t.Errorf("failures in %s", fails)
	}
}

func TestModBase(t *testing.T) {
	t.Setenv("PIERROT_HOME", "/h/pierrot")
	got, err := ModBase()
	home, _ := filepath.Abs("/h/pierrot")
	// on Windows the path gains the drive letter
	if err != nil || got != filepath.Join(home, "pkg", "mod") {
		t.Errorf("ModBase: %q %v", got, err)
	}
	if ModDir("/b", "@k/c", "1.0.0") != filepath.Join("/b", "@k", "c@1.0.0") {
		t.Error("ModDir with a scope")
	}
}
