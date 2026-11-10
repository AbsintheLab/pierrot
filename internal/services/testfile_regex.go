package services

import (
	"encoding/json"
	"fmt"
	"regexp/syntax"
	"strings"
)

// splitRegexLiteral separa "/padrão/flags" em padrão e flags. Uma string sem
// as barras é o próprio padrão.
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

// regexAST converte um regex num JSON simples que o runtime de teste percorre
// para gerar um valor que casa com ele (Gen). Devolve o motivo quando o padrão
// não é suportado (lookahead, backreference...): Validate continua funcionando,
// só Gen falha.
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
	kids := func() ([]reNode, error) {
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
	rep := func(min, max int) (reNode, error) {
		k, err := kids()
		if err != nil {
			return nil, err
		}
		return reNode{"t": "rep", "min": min, "max": max, "a": k}, nil
	}
	switch re.Op {
	case syntax.OpNoMatch:
		return nil, fmt.Errorf("o padrão nunca casa com nada")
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
		k, err := kids()
		if err != nil {
			return nil, err
		}
		return k[0], nil
	case syntax.OpStar:
		return rep(0, -1)
	case syntax.OpPlus:
		return rep(1, -1)
	case syntax.OpQuest:
		return rep(0, 1)
	case syntax.OpRepeat:
		return rep(re.Min, re.Max)
	case syntax.OpConcat, syntax.OpAlternate:
		k, err := kids()
		if err != nil {
			return nil, err
		}
		t := "cat"
		if re.Op == syntax.OpAlternate {
			t = "alt"
		}
		return reNode{"t": t, "a": k}, nil
	}
	return nil, fmt.Errorf("construção de regex não suportada")
}
