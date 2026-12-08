package compiler

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

func TestMain(m *testing.M) {
	home, _ := os.MkdirTemp("", "pierrot-home")
	os.Setenv("PIERROT_HOME", home)
	defer os.RemoveAll(home)
	fontFetch = func(u string, _ int64) ([]byte, error) {
		return nil, errors.HTTPStatus(u, http.StatusServiceUnavailable)
	}
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func ptr[T any](v T) *T { return &v }

func absent(s string, subs ...string) []string {
	var out []string
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			out = append(out, sub)
		}
	}
	return out
}

func present(s string, subs ...string) []string {
	var out []string
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			out = append(out, sub)
		}
	}
	return out
}
