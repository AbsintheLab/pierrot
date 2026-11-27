package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
)

// SingleFile prepara o modo de arquivo único (pierrot dev|build <arquivo>):
// entra na pasta do arquivo e devolve as configurações padrão, sem settings.json.
func SingleFile(arg string) (*entities.Settings, error) {
	abs, err := filepath.Abs(arg)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || !strings.HasSuffix(abs, ".pierrot") {
		return nil, fmt.Errorf("%s: esperava um arquivo .pierrot (para um projeto, rode sem argumento)", arg)
	}
	if err := os.Chdir(filepath.Dir(abs)); err != nil {
		return nil, err
	}
	s := &entities.Settings{}
	s.Dev.File = abs
	s.Prd.Build = "./build"
	s.Prd.Minify = true
	return s, nil
}
