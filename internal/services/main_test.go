package services

import (
	"errors"
	"os"
	"testing"
)

func TestMain(m *testing.M) {

	home, _ := os.MkdirTemp("", "pierrot-home")
	os.Setenv("PIERROT_HOME", home)
	defer os.RemoveAll(home)
	fontFetch = func(string, int64) ([]byte, error) { return nil, errors.New("sem rede nos testes") }
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
