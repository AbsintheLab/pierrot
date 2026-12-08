package npm

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

type Version struct {
	major, minor, patch int
	pre                 string
}

func ParseVersion(s string) (Version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var v Version
	if i := strings.IndexByte(s, '-'); i >= 0 {
		v.pre, s = s[i+1:], s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	nums := [3]int{}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		nums[i] = n
	}
	v.major, v.minor, v.patch = nums[0], nums[1], nums[2]
	return v, true
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if v.pre != "" {
		s += "-" + v.pre
	}
	return s
}

func (v Version) cmp(o Version) int {
	for _, d := range []int{v.major - o.major, v.minor - o.minor, v.patch - o.patch} {
		if d != 0 {
			if d < 0 {
				return -1
			}
			return 1
		}
	}
	switch {
	case v.pre == o.pre:
		return 0
	case v.pre == "":
		return 1
	case o.pre == "":
		return -1
	}
	return cmpPre(v.pre, o.pre)
}

func cmpPre(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		switch {
		case ea == nil && eb == nil && na != nb:
			if na < nb {
				return -1
			}
			return 1
		case ea == nil && eb != nil:
			return -1
		case ea != nil && eb == nil:
			return 1
		case ea != nil && eb != nil && pa[i] != pb[i]:
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(pa) < len(pb):
		return -1
	case len(pa) > len(pb):
		return 1
	}
	return 0
}

type comparator struct {
	op string
	v  Version
}

// VersionRange is a parsed npm range: alternatives separated by "||", any of
// which may match, each a list of comparators that must all hold. ParseRange
// expands npm's shorthands into plain comparators, so ^1.2.3 is >=1.2.3 <2.0.0,
// ~1.2 is >=1.2.0 <1.3.0, 1.x is >=1.0.0 <2.0.0, "1.2.3 - 2" is >=1.2.3 <3.0.0
// and *, x or latest accept any release.
type VersionRange [][]comparator

func ParseRange(s string) (VersionRange, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = "*"
	}
	var out VersionRange
	for _, alt := range strings.Split(s, "||") {
		set, err := parseSet(strings.TrimSpace(alt))
		if err != nil {
			return nil, errors.VersionRange(s, err)
		}
		out = append(out, set)
	}
	return out, nil
}

func parseSet(s string) ([]comparator, error) {
	if s == "" || s == "*" || s == "x" || s == "X" || s == "latest" {
		return []comparator{{">=", Version{}}}, nil
	}
	if i := strings.Index(s, " - "); i >= 0 {
		return hyphenRange(s[:i], s[i+3:])
	}
	toks := strings.Fields(s)
	var set []comparator
	for i := 0; i < len(toks); i++ {
		op, t := splitOp(toks[i])
		if t == "" && i+1 < len(toks) {
			i++
			t = toks[i]
		}
		cs, err := comparators(op, t)
		if err != nil {
			return nil, err
		}
		set = append(set, cs...)
	}
	if len(set) == 0 {
		return nil, errors.EmptyRange()
	}
	return set, nil
}

func hyphenRange(a, b string) ([]comparator, error) {
	lo, err := partial(strings.TrimSpace(a))
	if err != nil {
		return nil, err
	}
	hi, err := partial(strings.TrimSpace(b))
	if err != nil {
		return nil, err
	}
	return append([]comparator{{">=", lo.floor()}}, hi.upper()...), nil
}

var rangeOps = []string{">=", "<=", ">", "<", "=", "^", "~"}

func splitOp(t string) (op, rest string) {
	for _, o := range rangeOps {
		if strings.HasPrefix(t, o) {
			return o, strings.TrimPrefix(t, o)
		}
	}
	return "", t
}

func comparators(op, t string) ([]comparator, error) {
	p, err := partial(t)
	if err != nil {
		return nil, err
	}
	return p.expand(op)
}

type partialVer struct {
	n   [3]int
	pre string
}

func partial(s string) (partialVer, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	var p partialVer
	if i := strings.IndexByte(s, '-'); i >= 0 {
		p.pre, s = s[i+1:], s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 || s == "" {
		return p, errors.InvalidVersion(s)
	}
	for i := range p.n {
		p.n[i] = -1
	}
	for i, x := range parts {
		if x == "x" || x == "X" || x == "*" {
			break
		}
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 {
			return p, errors.InvalidVersion(s)
		}
		p.n[i] = n
	}
	return p, nil
}

func (p partialVer) floor() Version {
	v := Version{pre: p.pre}
	if p.n[0] > 0 {
		v.major = p.n[0]
	}
	if p.n[1] > 0 {
		v.minor = p.n[1]
	}
	if p.n[2] > 0 {
		v.patch = p.n[2]
	}
	return v
}

func (p partialVer) full() bool { return p.n[0] >= 0 && p.n[1] >= 0 && p.n[2] >= 0 }

func (p partialVer) upper() []comparator {
	switch {
	case p.n[0] < 0:
		return nil
	case p.n[1] < 0:
		return []comparator{{"<", Version{major: p.n[0] + 1}}}
	case p.n[2] < 0:
		return []comparator{{"<", Version{major: p.n[0], minor: p.n[1] + 1}}}
	}
	return []comparator{{"<=", p.floor()}}
}

// expand turns one comparator written with a possibly partial version into
// plain comparators. Missing parts widen the range: "1" means any 1.x.x and ">1"
// means >=2.0.0. The caret keeps the leftmost non-zero part fixed, which is
// npm's rule for 0.x versions: ^1.2.3 allows <2.0.0, ^0.2.3 only <0.3.0 and
// ^0.0.3 only <0.0.4. The tilde fixes the minor version when it is given
// (~1.2.3 allows <1.3.0) and the major one when it is not (~1 allows <2.0.0).
func (p partialVer) expand(op string) ([]comparator, error) {
	if p.n[0] < 0 {
		return []comparator{{">=", Version{}}}, nil
	}
	lo := p.floor()
	switch op {
	case "", "=":
		if p.full() {
			return []comparator{{"=", lo}}, nil
		}
		return append([]comparator{{">=", lo}}, p.upper()...), nil
	case ">=":
		return []comparator{{">=", lo}}, nil
	case "<":
		return []comparator{{"<", lo}}, nil
	case "<=":
		return p.upper(), nil
	case ">":
		if p.full() {
			return []comparator{{">", lo}}, nil
		}
		next := Version{major: p.n[0] + 1}
		if p.n[1] >= 0 {
			next = Version{major: p.n[0], minor: p.n[1] + 1}
		}
		return []comparator{{">=", next}}, nil
	case "~":
		hi := Version{major: p.n[0], minor: p.n[1] + 1}
		if p.n[1] < 0 {
			hi = Version{major: p.n[0] + 1}
		}
		return []comparator{{">=", lo}, {"<", hi}}, nil
	case "^":
		var hi Version
		switch {
		case p.n[0] > 0 || p.n[1] < 0:
			hi = Version{major: p.n[0] + 1}
		case p.n[1] > 0 || p.n[2] < 0:
			hi = Version{minor: p.n[1] + 1}
		default:
			hi = Version{patch: p.n[2] + 1}
		}
		return []comparator{{">=", lo}, {"<", hi}}, nil
	}
	return nil, errors.RangeOperator(op)
}

func (c comparator) ok(v Version) bool {
	d := v.cmp(c.v)
	switch c.op {
	case "=":
		return d == 0
	case ">":
		return d > 0
	case ">=":
		return d >= 0
	case "<":
		return d < 0
	case "<=":
		return d <= 0
	}
	return false
}

// allows reports whether v satisfies any alternative of the range, where every
// comparator of the alternative has to hold. Prereleases follow npm's rule: a
// version such as 1.3.0-beta.1 only matches an alternative that names a
// prerelease of that same 1.3.0. That way ^1.2.0 never installs a beta by
// accident, while >=1.3.0-beta.0 still can. A release version needs no such
// mention.
func (r VersionRange) allows(v Version) bool {
	for _, set := range r {
		ok := true
		preOK := v.pre == ""
		for _, c := range set {
			if !c.ok(v) {
				ok = false
				break
			}
			if c.v.pre != "" && c.v.major == v.major && c.v.minor == v.minor && c.v.patch == v.patch {
				preOK = true
			}
		}
		if ok && preOK {
			return true
		}
	}
	return false
}

func Highest(candidates []string, ranges ...VersionRange) (string, bool) {
	var best Version
	bestS, found := "", false
	for _, c := range candidates {
		v, ok := ParseVersion(c)
		if !ok {
			continue
		}
		all := true
		for _, r := range ranges {
			if !r.allows(v) {
				all = false
				break
			}
		}
		if all && (!found || v.cmp(best) > 0) {
			best, bestS, found = v, c, true
		}
	}
	return bestS, found
}
