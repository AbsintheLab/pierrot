package commands_get_services

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services/npm"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

type GetService struct {
	npm *npm.Installer
}

func NewGetService() *GetService {
	return &GetService{npm: npm.NewInstaller()}
}

func (s *GetService) parseSpec(spec string) (name, ver string, err error) {
	spec = strings.TrimSpace(spec)
	if rest, ok := strings.CutPrefix(spec, "github.com/"); ok {
		path, v, _ := strings.Cut(rest, "@")
		parts := strings.Split(path, "/")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "", "", fmt.Errorf("use github.com/dono/repo[@versão]: %q", spec)
		}
		ref := "HEAD"
		if v != "" && v != "latest" {
			if _, ok := npm.ParseVersion(v); !ok {
				return "", "", fmt.Errorf("versão %q inválida: no GitHub só tags de versão (v1.2.3) são aceitas, ou use o nome npm com um range", v)
			}
			ref = v
		}
		name, err = npm.GithubPackageName(parts[0], parts[1], ref)
		if err != nil {
			return "", "", err
		}
		return name, strings.TrimPrefix(v, "v"), nil
	}
	name = spec
	if i := strings.LastIndex(spec, "@"); i > 0 {
		name, ver = spec[:i], spec[i+1:]
	}
	if !npm.ValidName(name) {
		return "", "", fmt.Errorf("nome de pacote inválido: %q", name)
	}
	return name, ver, nil
}

func pickVersion(p *npm.Packument, spec string) (string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		spec = "latest"
	}
	if t, ok := p.DistTags[spec]; ok {
		return t, nil
	}
	if _, ok := p.Versions[spec]; ok {
		return spec, nil
	}
	rng, err := npm.ParseRange(spec)
	if err != nil {
		return "", fmt.Errorf("%s: %q não é versão, tag nem range", p.Name, spec)
	}
	v, ok := npm.Highest(p.VersionList(), rng)
	if !ok {
		return "", fmt.Errorf("%s: nenhuma versão satisfaz %q", p.Name, spec)
	}
	return v, nil
}

func (s *GetService) Get(root string, settings *entities.Settings, specs []string) (*entities.LibResult, error) {
	entries, err := settings.GetLib().Entries()
	if err != nil {
		return nil, err
	}
	lock := map[string]entities.LockEntry{}
	direct := map[string]string{}
	order := []string{}
	for _, e := range entries {
		if !npm.ValidName(e.Name) {
			return nil, fmt.Errorf("lib: nome inválido %q", e.Name)
		}
		if _, ok := npm.ParseVersion(e.Version); !ok {
			return nil, fmt.Errorf("lib %q: versão %q inválida", e.Name, e.Version)
		}
		lock[e.Name] = e
		if !e.Indirect {
			direct[e.Name] = e.Version
			order = append(order, e.Name)
		}
	}
	for _, spec := range specs {
		name, want, err := s.parseSpec(spec)
		if err != nil {
			return nil, err
		}
		p, err := s.npm.Packument(name)
		if err != nil {
			return nil, err
		}
		v, err := pickVersion(p, want)
		if err != nil {
			return nil, err
		}
		if _, ok := direct[name]; !ok {
			order = append(order, name)
		}
		direct[name] = v
	}

	base, err := utils.ModBase()
	if err != nil {
		return nil, err
	}
	g := &graph{s: s, lock: lock, direct: direct, reqs: map[string]map[string]npm.VersionRange{}, choice: map[string]string{}}
	if err := g.solve(order); err != nil {
		return nil, err
	}

	res := &entities.LibResult{}
	names := make([]string, 0, len(g.choice))
	for n := range g.choice {
		names = append(names, n)
	}
	sort.Strings(names)
	var newLock []entities.LockEntry
	for _, n := range names {
		pkg, err := s.npm.Install(base, n, g.choice[n], lock)
		if err != nil {
			return nil, err
		}
		_, pkg.Direct = direct[n]
		res.Packages = append(res.Packages, *pkg)
		newLock = append(newLock, entities.LockEntry{Name: n, Version: pkg.Version, Integrity: pkg.Integrity, Indirect: !pkg.Direct})
	}
	res.Lib = entities.NewLib(newLock)

	if err := utils.SaveLib(root, res.Lib); err == utils.ErrSaveUnsupported {
		res.Notes = append(res.Notes, "settings em XML não é editado pelo pierrot: o lock não foi gravado; use JSON ou YAML")
	} else if err != nil {
		return nil, err
	}
	return res, nil
}
