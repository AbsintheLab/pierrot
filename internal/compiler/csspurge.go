package compiler

import "strings"

// PurgeCSS descarta regras cujos seletores usam classes que não aparecem em
// haystack (o HTML da página + o JS final). Match por substring: classe
// citada em qualquer lugar mantém a regra — falso positivo mantém CSS, nunca
// remove errado. Seletores sem classe, @keyframes, @font-face, @import e
// afins passam sempre. @media/@supports/@layer são purgados por dentro e
// somem quando esvaziam. Feito para CSS já minificado (sem comentários).
func PurgeCSS(css, haystack string) string {
	var b strings.Builder
	purgeRules(css, haystack, &b)
	return b.String()
}

func purgeRules(css, hay string, b *strings.Builder) {
	i := 0
	for i < len(css) {
		for i < len(css) && isSpaceByte(css[i]) {
			i++
		}
		if i >= len(css) {
			return
		}
		j := i
		for j < len(css) && css[j] != '{' && css[j] != ';' {
			j++
		}
		if j >= len(css) {
			b.WriteString(css[i:])
			return
		}
		if css[j] == ';' {
			// declaração sem bloco: @import, @charset...
			b.WriteString(css[i : j+1])
			i = j + 1
			continue
		}
		header := strings.TrimSpace(css[i:j])
		end := matchBrace(css, j)
		body := css[j+1 : end]
		switch {
		case strings.HasPrefix(header, "@media"), strings.HasPrefix(header, "@supports"), strings.HasPrefix(header, "@layer"):
			var inner strings.Builder
			purgeRules(body, hay, &inner)
			if inner.Len() > 0 {
				b.WriteString(header)
				b.WriteByte('{')
				b.WriteString(inner.String())
				b.WriteByte('}')
			}
		case strings.HasPrefix(header, "@"):
			// @keyframes, @font-face, @page...: mantém inteiro
			b.WriteString(header)
			b.WriteByte('{')
			b.WriteString(body)
			b.WriteByte('}')
		default:
			if kept := keepSelectors(header, hay); kept != "" {
				b.WriteString(kept)
				b.WriteByte('{')
				b.WriteString(body)
				b.WriteByte('}')
			}
		}
		i = end + 1
	}
}

// matchBrace devolve o índice do '}' que fecha o '{' em open, pulando
// strings entre aspas
func matchBrace(css string, open int) int {
	depth := 0
	for i := open; i < len(css); i++ {
		switch css[i] {
		case '"', '\'':
			q := css[i]
			for i++; i < len(css) && css[i] != q; i++ {
				if css[i] == '\\' {
					i++
				}
			}
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(css) - 1
}

// keepSelectors filtra a lista de seletores separada por vírgula, mantendo
// só os usados
func keepSelectors(sel, hay string) string {
	parts := strings.Split(sel, ",")
	kept := parts[:0]
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && selectorUsed(p, hay) {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ",")
}

// selectorUsed exige que toda classe .ident do seletor apareça no haystack
func selectorUsed(sel, hay string) bool {
	for i := 0; i < len(sel); i++ {
		if sel[i] != '.' {
			continue
		}
		j := i + 1
		for j < len(sel) && (isWordChar(sel[j]) || sel[j] == '-') {
			j++
		}
		if cls := sel[i+1 : j]; cls != "" && !strings.Contains(hay, cls) {
			return false
		}
		i = j - 1
	}
	return true
}
