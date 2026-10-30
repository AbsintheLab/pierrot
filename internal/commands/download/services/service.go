package commands_download_services

import (
	"fmt"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services/npm"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

type DownloadService struct {
	npm *npm.Installer
}

func NewDownloadService() *DownloadService {
	return &DownloadService{npm: npm.NewInstaller()}
}

func (s *DownloadService) Download(root string, settings *entities.Settings) (*entities.LibResult, error) {
	entries, err := settings.GetLib().Entries()
	if err != nil {
		return nil, err
	}
	base, err := utils.ModBase()
	if err != nil {
		return nil, err
	}
	lock := map[string]entities.LockEntry{}
	for _, e := range entries {
		if !npm.ValidName(e.Name) {
			return nil, fmt.Errorf("lib: nome inválido %q", e.Name)
		}
		if _, ok := npm.ParseVersion(e.Version); !ok {
			return nil, fmt.Errorf("lib %q: versão %q inválida", e.Name, e.Version)
		}
		lock[e.Name] = e
	}
	res := &entities.LibResult{Lib: settings.GetLib().Clone()}
	for _, e := range entries {
		dir := utils.ModDir(base, e.Name, e.Version)
		if npm.IsInstalled(dir, e.Integrity) {
			res.Packages = append(res.Packages, entities.LibPackage{Name: e.Name, Version: e.Version, Integrity: e.Integrity, Direct: !e.Indirect, Dir: dir})
			continue
		}
		pkg, err := s.npm.Install(base, e.Name, e.Version, lock)
		if err != nil {
			return nil, err
		}
		pkg.Direct = !e.Indirect
		res.Packages = append(res.Packages, *pkg)
	}
	return res, nil
}
