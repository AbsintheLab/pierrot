package entities

import (
	"sort"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

type LockEntry struct {
	Name, Version, Integrity string
	Indirect                 bool
}

// ParseLib reads one line of settings.lib. The format is
// "name@version[sha512-<base64>]", followed by " indirect" when the package is
// only there because another library depends on it. The version is split at
// the last "@", so scoped names such as "@kurkle/color@0.3.4[...]" work. The
// integrity has to be a sha512 SRI hash: it is what lets `pierrot download`
// install the exact same files on another machine, so lines without it are
// rejected.
func ParseLib(s string) (LockEntry, error) {
	bad := errors.LibEntry(s)
	s = strings.TrimSpace(s)
	var e LockEntry
	if rest, ok := strings.CutSuffix(s, " indirect"); ok {
		s, e.Indirect = strings.TrimSpace(rest), true
	}
	open := strings.IndexByte(s, '[')
	if open <= 0 || !strings.HasSuffix(s, "]") {
		return e, bad
	}
	e.Integrity = s[open+1 : len(s)-1]
	nv := s[:open]
	at := strings.LastIndex(nv, "@")
	if at <= 0 || at == len(nv)-1 || !strings.HasPrefix(e.Integrity, "sha512-") || strings.ContainsAny(e.Integrity, "[] \t") {
		return e, bad
	}
	e.Name, e.Version = nv[:at], nv[at+1:]
	return e, nil
}

func (e LockEntry) String() string {
	s := e.Name + "@" + e.Version + "[" + e.Integrity + "]"
	if e.Indirect {
		s += " indirect"
	}
	return s
}

func (l Lib) Entries() ([]LockEntry, error) {
	out := make([]LockEntry, 0, len(l))
	seen := map[string]bool{}
	for _, s := range l {
		e, err := ParseLib(s)
		if err != nil {
			return nil, err
		}
		if seen[e.Name] {
			return nil, errors.LibDuplicate(e.Name)
		}
		seen[e.Name] = true
		out = append(out, e)
	}
	return out, nil
}

func NewLib(entries []LockEntry) Lib {
	es := append([]LockEntry(nil), entries...)
	sort.Slice(es, func(i, j int) bool {
		if es[i].Indirect != es[j].Indirect {
			return !es[i].Indirect
		}
		return es[i].Name < es[j].Name
	})
	out := make(Lib, len(es))
	for i, e := range es {
		out[i] = e.String()
	}
	return out
}

func (l Lib) Clone() Lib { return append(Lib(nil), l...) }

// LibPackage is one library after `pierrot download`. Dir is where it lives
// under PIERROT_HOME/pkg/mod. Downloaded is true when the tarball was fetched
// in this run, and then Size is its length in bytes; a package that was
// already in the cache has both at their zero values. Direct separates the
// libraries the project asked for from the ones that came in as dependencies.
type LibPackage struct {
	Name, Version, Integrity string
	Direct                   bool
	Downloaded               bool
	Size                     int
	Dir                      string
}

type LibResult struct {
	Packages []LibPackage
	Lib      Lib
	Notes    []string
}
