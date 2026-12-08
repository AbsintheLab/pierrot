// Package npm installs packages from the npm registry into PIERROT_HOME/pkg/mod,
// which is how a Pierrot project uses JavaScript libraries without a
// node_modules folder. It reads the registry metadata, picks versions with npm's
// semver rules, resolves the dependency graph to one version per package,
// checks every tarball against its sha512 integrity and unpacks it with limits
// on paths and sizes. PIERROT_REGISTRY and PIERROT_GITHUB_RAW point the
// downloads to another server, which the tests use.
package npm

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
)

const MarkerFile = ".pierrot-sum"

// Installer downloads from the registry and caches each packument it fetches
// for its whole life, because resolving a dependency graph asks for the same
// package many times. Use one Installer per command run.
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

// Install puts name@ver under base (PIERROT_HOME/pkg/mod) and describes where
// it went. The version has to exist in the registry with a sha512 integrity,
// and when lock already pins this version the registry hash has to match the
// pinned one, so a tarball republished under the same version cannot slip in.
// A folder whose .pierrot-sum marker already holds that integrity is reused
// without touching the network. Otherwise the tarball is downloaded, checked
// against the hash, unpacked into a temporary folder and only then renamed into
// place, so an interrupted install never leaves a half-written package.
func (i *Installer) Install(base, name, ver string, lock map[string]entities.LockEntry) (*entities.LibPackage, error) {
	p, err := i.Packument(name)
	if err != nil {
		return nil, err
	}
	meta, ok := p.Versions[ver]
	if !ok {
		return nil, errors.VersionNotPublished(name, ver)
	}
	integ := meta.Dist.Integrity
	if !strings.HasPrefix(integ, "sha512-") {
		return nil, errors.NoIntegrity(name, ver)
	}
	if l, ok := lock[name]; ok && l.Version == ver && l.Integrity != integ {
		return nil, errors.IntegrityChanged(name, ver)
	}
	dest := home.ModDir(base, name, ver)
	pkg := &entities.LibPackage{Name: name, Version: ver, Integrity: integ, Dir: dest}
	if IsInstalled(dest, integ) {
		return pkg, nil
	}

	data, err := fetchTarball(meta.Dist.Tarball)
	if err != nil {
		return nil, err
	}
	if got := Integrity(data); got != integ {
		return nil, errors.IntegrityMismatch(name, ver, integ, got)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".tmp-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := extractTarGz(data, tmp); err != nil {
		return nil, errors.Unpack(name, ver, err)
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
