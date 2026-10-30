package npm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/utils"
)

const MarkerFile = ".pierrot-sum"

type Installer struct {
	packuments map[string]*Packument
}

func NewInstaller() *Installer {
	return &Installer{packuments: map[string]*Packument{}}
}

func (i *Installer) Packument(name string) (*Packument, error) {
	if p, ok := i.packuments[name]; ok {
		return p, nil
	}
	p, err := FetchPackument(name)
	if err != nil {
		return nil, err
	}
	i.packuments[name] = p
	return p, nil
}

func IsInstalled(dir, integrity string) bool {
	m, err := os.ReadFile(filepath.Join(dir, MarkerFile))
	return err == nil && strings.TrimSpace(string(m)) == integrity
}

func (i *Installer) Install(base, name, ver string, lock map[string]entities.LockEntry) (*entities.LibPackage, error) {
	p, err := i.Packument(name)
	if err != nil {
		return nil, err
	}
	meta, ok := p.Versions[ver]
	if !ok {
		return nil, fmt.Errorf("%s@%s não existe no registro", name, ver)
	}
	integ := meta.Dist.Integrity
	if !strings.HasPrefix(integ, "sha512-") {
		return nil, fmt.Errorf("%s@%s: o registro não informa integridade sha512 (não instalo sem verificação)", name, ver)
	}
	if l, ok := lock[name]; ok && l.Version == ver && l.Integrity != integ {
		return nil, fmt.Errorf("%s@%s: a integridade do registro difere da registrada em lib (conteúdo trocado?). Apague a entrada do lock só se confiar na mudança", name, ver)
	}
	dest := utils.ModDir(base, name, ver)
	pkg := &entities.LibPackage{Name: name, Version: ver, Integrity: integ, Dir: dest}
	if IsInstalled(dest, integ) {
		return pkg, nil
	}

	data, err := fetchTarball(meta.Dist.Tarball)
	if err != nil {
		return nil, err
	}
	if got := Integrity(data); got != integ {
		return nil, fmt.Errorf("%s@%s: o arquivo baixado não bate com a integridade do registro (esperado %s, veio %s)", name, ver, integ, got)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".tmp-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := extractTarGz(data, tmp); err != nil {
		return nil, fmt.Errorf("%s@%s: %w", name, ver, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, MarkerFile), []byte(integ+"\n"), 0o644); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(dest); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return nil, err
	}
	pkg.Downloaded, pkg.Size = true, len(data)
	return pkg, nil
}
