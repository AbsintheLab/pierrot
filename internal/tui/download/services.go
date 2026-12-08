package download

import (
	"maps"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
	"github.com/AbsintheLab/pierrot/pkg/operator/npm"
)

func download(lib entities.Lib, progress bubbletea.Progress) ([]entities.LibPackage, error) {
	entries, lock, err := lockOf(lib)
	if err != nil {
		return nil, err
	}
	base, err := home.ModBase()
	if err != nil {
		return nil, err
	}
	installer := npm.NewInstaller()
	pkgs := make([]entities.LibPackage, 0, len(entries))
	for i, e := range entries {
		pkg := &entities.LibPackage{Name: e.Name, Version: e.Version, Integrity: e.Integrity, Dir: home.ModDir(base, e.Name, e.Version)}
		if !npm.IsInstalled(pkg.Dir, e.Integrity) {
			if pkg, err = installer.Install(base, e.Name, e.Version, lock); err != nil {
				return nil, err
			}
		}
		pkg.Direct = !e.Indirect
		pkgs = append(pkgs, *pkg)
		progress.Report(i+1, len(entries))
	}
	return pkgs, nil
}

// add installs the libraries of links with their dependencies and returns the
// new lock. The libraries the project already has join the resolution with the
// versions from the lock, so adding one library does not move the others.
// Progress counts each link (one registry request each), the resolution of the
// whole graph and each package installed. The installs only join the count
// after the resolution, when their number is known, so the bar can step back
// a little at that point.
func add(lib entities.Lib, links []string, progress bubbletea.Progress) ([]entities.LibPackage, entities.Lib, error) {
	entries, lock, err := lockOf(lib)
	if err != nil {
		return nil, nil, err
	}
	installer := npm.NewInstaller()
	direct := map[string]string{}
	for _, e := range entries {
		if !e.Indirect {
			direct[e.Name] = e.Version
		}
	}
	steps := len(links) + 1
	for i, link := range links {
		name, version, err := resolveLink(installer, link)
		if err != nil {
			return nil, nil, err
		}
		direct[name] = version
		progress.Report(i+1, steps)
	}
	choice, err := installer.Resolve(direct, lock)
	if err != nil {
		return nil, nil, err
	}
	resolved := steps
	steps += len(choice)
	progress.Report(resolved, steps)
	return installAll(installer, choice, direct, lock, func(n int) { progress.Report(resolved+n, steps) })
}

func installAll(installer *npm.Installer, choice, direct map[string]string, lock map[string]entities.LockEntry, installed func(n int)) ([]entities.LibPackage, entities.Lib, error) {
	base, err := home.ModBase()
	if err != nil {
		return nil, nil, err
	}
	var pkgs []entities.LibPackage
	var entries []entities.LockEntry
	for _, n := range slices.Sorted(maps.Keys(choice)) {
		pkg, err := installer.Install(base, n, choice[n], lock)
		if err != nil {
			return nil, nil, err
		}
		_, pkg.Direct = direct[n]
		pkgs = append(pkgs, *pkg)
		installed(len(pkgs))
		entries = append(entries, entities.LockEntry{Name: n, Version: pkg.Version, Integrity: pkg.Integrity, Indirect: !pkg.Direct})
	}
	return pkgs, entities.NewLib(entries), nil
}

func lockOf(lib entities.Lib) ([]entities.LockEntry, map[string]entities.LockEntry, error) {
	entries, err := lib.Entries()
	if err != nil {
		return nil, nil, err
	}
	lock := map[string]entities.LockEntry{}
	for _, e := range entries {
		if !npm.ValidName(e.Name) {
			return nil, nil, errors.LibEntryName(e.Name)
		}
		if _, ok := npm.ParseVersion(e.Version); !ok {
			return nil, nil, errors.LibEntryVersion(e.Name, e.Version)
		}
		lock[e.Name] = e
	}
	return entries, lock, nil
}

func resolveLink(installer *npm.Installer, link string) (name, version string, err error) {
	name, want, err := parseLink(link)
	if err != nil {
		return "", "", err
	}
	p, err := installer.Packument(name)
	if err != nil {
		return "", "", err
	}
	version, err = npm.PickVersion(p, want)
	return name, version, err
}

// parseLink splits a link into the package name and the version the user
// asked for, which may be a tag, a version or a range and is resolved later by
// npm.PickVersion. A link is either an npm package (chart.js, chart.js@4,
// @scope/name@^1, where the version starts at the last @) or a GitHub
// repository written as github.com/owner/repo[@v1.2.3], with or without
// https://. For GitHub the npm name comes from the package.json of the
// repository, and only version tags are accepted: a branch has no fixed
// version in the registry.
func parseLink(link string) (name, version string, err error) {
	link = strings.TrimPrefix(strings.TrimSpace(link), "https://")
	if rest, ok := strings.CutPrefix(link, "github.com/"); ok {
		return githubPackage(rest)
	}
	name = link
	if i := strings.LastIndex(link, "@"); i > 0 {
		name, version = link[:i], link[i+1:]
	}
	if !npm.ValidName(name) {
		return "", "", errors.InvalidPackageName(name)
	}
	return name, version, nil
}

func githubPackage(rest string) (name, version string, err error) {
	path, v, _ := strings.Cut(rest, "@")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", errors.GithubLink("github.com/" + rest)
	}
	ref := "HEAD"
	if v != "" && v != "latest" {
		if _, ok := npm.ParseVersion(v); !ok {
			return "", "", errors.GithubVersion(v)
		}
		ref = v
	}
	if name, err = npm.GithubPackageName(parts[0], parts[1], ref); err != nil {
		return "", "", err
	}
	return name, strings.TrimPrefix(v, "v"), nil
}
