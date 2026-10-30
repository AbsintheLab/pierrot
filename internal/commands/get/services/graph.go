package commands_get_services

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ViitoJooj/pierrot/internal/entities"
	"github.com/ViitoJooj/pierrot/internal/services/npm"
)

type graph struct {
	s      *GetService
	lock   map[string]entities.LockEntry
	direct map[string]string
	reqs   map[string]map[string]npm.VersionRange
	choice map[string]string
	work   []string
}

const userReq = "(projeto)"

func (g *graph) solve(order []string) error {
	for _, n := range order {
		v := g.direct[n]
		if _, err := g.s.npm.Packument(n); err != nil {
			return err
		}
		r, _ := npm.ParseRange("=" + v)
		g.reqs[n] = map[string]npm.VersionRange{userReq: r}
		g.choice[n] = v
		g.work = append(g.work, n)
	}
	for steps := 0; len(g.work) > 0; steps++ {
		if steps > 20000 {
			return fmt.Errorf("a resolução de dependências não termina")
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
	p, err := g.s.npm.Packument(name)
	if err != nil {
		return err
	}
	meta, ok := p.Versions[g.choice[name]]
	if !ok {
		return fmt.Errorf("%s@%s não existe no registro", name, g.choice[name])
	}
	for _, m := range g.reqs {
		delete(m, name)
	}
	deps := make([]string, 0, len(meta.Dependencies))
	for d := range meta.Dependencies {
		deps = append(deps, d)
	}
	sort.Strings(deps)
	for _, d := range deps {
		spec := meta.Dependencies[d]
		if strings.ContainsAny(spec, ":/") || strings.HasPrefix(spec, "file") {
			return fmt.Errorf("%s@%s depende de %s@%s, um tipo de dependência que o pierrot não suporta (só versões do registro npm)", name, g.choice[name], d, spec)
		}
		if !npm.ValidName(d) {
			return fmt.Errorf("%s depende de um pacote de nome inválido: %q", name, d)
		}
		r, err := npm.ParseRange(spec)
		if err != nil {
			return fmt.Errorf("%s@%s depende de %s: %w", name, g.choice[name], d, err)
		}
		if g.reqs[d] == nil {
			g.reqs[d] = map[string]npm.VersionRange{}
		}
		g.reqs[d][name] = r
		if err := g.recompute(d, spec, name); err != nil {
			return err
		}
	}
	return nil
}

func (g *graph) recompute(d, lastSpec, lastBy string) error {
	p, err := g.s.npm.Packument(d)
	if err != nil {
		return err
	}
	var ranges []npm.VersionRange
	for _, r := range g.reqs[d] {
		ranges = append(ranges, r)
	}
	cands := p.VersionList()
	best := ""
	if l, ok := g.lock[d]; ok {
		if got, ok := npm.Highest([]string{l.Version}, ranges...); ok {
			if _, exists := p.Versions[got]; exists {
				best = got
			}
		}
	}
	if best == "" {
		var ok bool
		if best, ok = npm.Highest(cands, ranges...); !ok {
			return g.conflict(d, lastSpec, lastBy)
		}
	}
	if g.choice[d] != best {
		g.choice[d] = best
		g.work = append(g.work, d)
	}
	return nil
}

func (g *graph) conflict(d, lastSpec, lastBy string) error {
	var who []string
	for by := range g.reqs[d] {
		who = append(who, by)
	}
	sort.Strings(who)
	var parts []string
	for _, by := range who {
		if by == userReq {
			parts = append(parts, fmt.Sprintf("o projeto fixa %s@%s", d, g.direct[d]))
		} else {
			parts = append(parts, by+"@"+g.choice[by]+" pede "+d+" "+strings.TrimSpace(g.depSpec(by, d)))
		}
	}
	return fmt.Errorf("conflito de versões em %s: %s. O pierrot usa uma versão por pacote", d, strings.Join(parts, "; "))
}

func (g *graph) depSpec(by, d string) string {
	p, err := g.s.npm.Packument(by)
	if err != nil {
		return "?"
	}
	return p.Versions[g.choice[by]].Dependencies[d]
}
