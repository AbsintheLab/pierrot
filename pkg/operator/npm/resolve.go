package npm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/entities"
)

// PickVersion picks the version of p that spec asks for, trying spec as a
// dist-tag (latest, next), then as an exact version and last as an npm range;
// an empty spec means latest. A range resolves to its highest match, leaving
// prereleases out unless the range names one. Errors name the package and the
// spec as the user typed them, because they show up in the output of
// `pierrot download`.
func PickVersion(p *Packument, spec string) (string, error) {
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
	rng, err := ParseRange(spec)
	if err != nil {
		return "", errors.VersionSpec(p.Name, spec)
	}
	v, ok := Highest(p.VersionList(), rng)
	if !ok {
		return "", errors.NoMatchingVersion(p.Name, spec)
	}
	return v, nil
}

// Resolve picks one version for every package in the dependency graph. The
// direct libraries keep the versions given in direct (name to version). Each
// dependency gets the highest version that satisfies every range asked for it,
// but the version already in lock wins when it still satisfies them all, so
// adding a library does not upgrade the rest of the project. Pierrot loads one
// copy of each package, so ranges that cannot be reconciled are an error that
// says which package asks for what.
func (i *Installer) Resolve(direct map[string]string, lock map[string]entities.LockEntry) (map[string]string, error) {
	g := &graph{i: i, lock: lock, direct: direct, reqs: map[string]map[string]VersionRange{}, choice: map[string]string{}}
	if err := g.solve(slices.Sorted(maps.Keys(direct))); err != nil {
		return nil, err
	}
	return g.choice, nil
}

type graph struct {
	i      *Installer
	lock   map[string]entities.LockEntry
	direct map[string]string
	reqs   map[string]map[string]VersionRange
	choice map[string]string
	work   []string
}

const userReq = "(projeto)"

// solve runs the resolution as a worklist. Every direct library starts as an
// exact range owned by the project (userReq) and goes into the queue. Taking a
// package from the queue drops the ranges its previous choice asked for,
// records the ranges of the dependencies of its current choice and recomputes
// each of those dependencies; a dependency whose choice changes goes back into
// the queue. The loop ends when no choice changes, and the step limit turns a
// graph that keeps flipping between versions into an error instead of a hang.
func (g *graph) solve(order []string) error {
	for _, n := range order {
		v := g.direct[n]
		if _, err := g.i.Packument(n); err != nil {
			return err
		}
		r, _ := ParseRange("=" + v)
		g.reqs[n] = map[string]VersionRange{userReq: r}
		g.choice[n] = v
		g.work = append(g.work, n)
	}
	for steps := 0; len(g.work) > 0; steps++ {
		if steps > 20000 {
			return errors.ResolveLoop(steps)
		}
		n := g.work[0]
		g.work = g.work[1:]
		if err := g.expand(n); err != nil {
			return err
		}
	}
	return nil
}

func (g *graph) expand(name string) error {
	p, err := g.i.Packument(name)
	if err != nil {
		return err
	}
	meta, ok := p.Versions[g.choice[name]]
	if !ok {
		return errors.VersionNotPublished(name, g.choice[name])
	}
	for _, m := range g.reqs {
		delete(m, name)
	}
	for _, d := range slices.Sorted(maps.Keys(meta.Dependencies)) {
		spec := meta.Dependencies[d]
		r, err := g.depRange(name, d, spec)
		if err != nil {
			return err
		}
		if g.reqs[d] == nil {
			g.reqs[d] = map[string]VersionRange{}
		}
		g.reqs[d][name] = r
		if err := g.recompute(d); err != nil {
			return err
		}
	}
	return nil
}

func (g *graph) depRange(name, d, spec string) (VersionRange, error) {
	if strings.ContainsAny(spec, ":/") || strings.HasPrefix(spec, "file") {
		return nil, errors.UnsupportedDependency(name, g.choice[name], d, spec)
	}
	if !ValidName(d) {
		return nil, errors.DependencyName(name, d)
	}
	r, err := ParseRange(spec)
	if err != nil {
		return nil, errors.DependencyRange(name, g.choice[name], d, err)
	}
	return r, nil
}

func (g *graph) recompute(d string) error {
	p, err := g.i.Packument(d)
	if err != nil {
		return err
	}
	ranges := slices.Collect(maps.Values(g.reqs[d]))
	best := ""
	if l, ok := g.lock[d]; ok {
		if got, ok := Highest([]string{l.Version}, ranges...); ok {
			if _, exists := p.Versions[got]; exists {
				best = got
			}
		}
	}
	if best == "" {
		var ok bool
		if best, ok = Highest(p.VersionList(), ranges...); !ok {
			return g.conflict(d)
		}
	}
	if g.choice[d] != best {
		g.choice[d] = best
		g.work = append(g.work, d)
	}
	return nil
}

func (g *graph) conflict(d string) error {
	var parts []string
	for _, by := range slices.Sorted(maps.Keys(g.reqs[d])) {
		if by == userReq {
			parts = append(parts, fmt.Sprintf("the project pins %s@%s", d, g.direct[d]))
		} else {
			parts = append(parts, by+"@"+g.choice[by]+" requires "+d+" "+strings.TrimSpace(g.depSpec(by, d)))
		}
	}
	return errors.VersionConflict(d, parts)
}

func (g *graph) depSpec(by, d string) string {
	p, err := g.i.Packument(by)
	if err != nil {
		return "?"
	}
	return p.Versions[g.choice[by]].Dependencies[d]
}
