package compiler

import (
	"encoding/json"
	"regexp/syntax"
	"strings"

	"github.com/AbsintheLab/pierrot/pkg/errors"
)

func splitRegexLiteral(raw string) (pattern, flags string) {
	if len(raw) >= 2 && raw[0] == '/' {
		if last := strings.LastIndexByte(raw, '/'); last > 0 {
			f := raw[last+1:]
			if strings.Trim(f, "dgimsuvy") == "" {
				return raw[1:last], f
			}
		}
	}
	return raw, ""
}

type reNode = map[string]any

// regexAST turns a pattern into a small JSON tree that the test runtime walks
// to build a string that matches it, which is what Gen returns. The pattern is
// read by Go's regexp/syntax in Perl mode, with the i, s and m flags of a
// "/.../flags" literal turned into inline flags. When Go cannot parse the
// pattern, or it uses something Gen cannot build (lookarounds,
// backreferences), the reason comes back instead: Validate still works, only
// Gen fails.
func regexAST(raw string) (ast string, reason string) {
	pattern, flags := splitRegexLiteral(raw)
	prefix := ""
	for _, f := range flags {
		switch f {
		case 'i', 's':
			prefix += "(?" + string(f) + ")"
		case 'm':
			prefix += "(?m)"
		}
	}
	re, err := syntax.Parse(prefix+pattern, syntax.Perl)
	if err != nil {
		return "", err.Error()
	}
	node, err := reToNode(re)
	if err != nil {
		return "", err.Error()
	}
	b, _ := json.Marshal(node)
	return string(b), ""
}

func reToNode(re *syntax.Regexp) (reNode, error) {
	switch re.Op {
	case syntax.OpNoMatch:
		return nil, errors.RegexNeverMatches()
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText,
		syntax.OpEndText, syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return reNode{"t": "cat", "a": []reNode{}}, nil
	case syntax.OpLiteral:
		return reNode{"t": "lit", "s": string(re.Rune), "f": re.Flags&syntax.FoldCase != 0}, nil
	case syntax.OpCharClass:
		r := make([]int, len(re.Rune))
		for i, c := range re.Rune {
			r[i] = int(c)
		}
		return reNode{"t": "cls", "r": r}, nil
	case syntax.OpAnyCharNotNL, syntax.OpAnyChar:
		return reNode{"t": "cls", "r": []int{0x20, 0x7e}}, nil
	case syntax.OpCapture:
		k, err := reKids(re)
		if err != nil {
			return nil, err
		}
		return k[0], nil
	case syntax.OpStar:
		return reRep(re, 0, -1)
	case syntax.OpPlus:
		return reRep(re, 1, -1)
	case syntax.OpQuest:
		return reRep(re, 0, 1)
	case syntax.OpRepeat:
		return reRep(re, re.Min, re.Max)
	case syntax.OpConcat, syntax.OpAlternate:
		return reList(re)
	}
	return nil, errors.RegexUnsupported()
}

func reKids(re *syntax.Regexp) ([]reNode, error) {
	out := make([]reNode, 0, len(re.Sub))
	for _, s := range re.Sub {
		n, err := reToNode(s)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func reRep(re *syntax.Regexp, lo, hi int) (reNode, error) {
	k, err := reKids(re)
	if err != nil {
		return nil, err
	}
	return reNode{"t": "rep", "min": lo, "max": hi, "a": k}, nil
}

func reList(re *syntax.Regexp) (reNode, error) {
	k, err := reKids(re)
	if err != nil {
		return nil, err
	}
	t := "cat"
	if re.Op == syntax.OpAlternate {
		t = "alt"
	}
	return reNode{"t": t, "a": k}, nil
}
