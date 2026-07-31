package compiler

import "strings"

// rawTags são elementos cujo conteúdo é sensível a whitespace ou não é HTML:
// o minificador copia esses blocos na íntegra
var rawTags = []string{"pre", "textarea", "script", "style"}

// MinifyHTML remove o que não muda a renderização: comentários <!-- -->,
// indentação e linhas em branco. Runs de whitespace com quebra de linha viram
// um único \n (newline é whitespace para o browser, então o espaçamento
// inline não muda); runs sem quebra ficam intactos (podem estar dentro de
// valor de atributo). Conteúdo de <pre>/<textarea>/<script>/<style> passa
// na íntegra.
func MinifyHTML(src string) string {
	lower := strings.ToLower(src)
	var b strings.Builder
	b.Grow(len(src))
	pending := false // run de whitespace com \n aguardando flush
	flush := func() {
		if pending {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			pending = false
		}
	}
	i := 0
	for i < len(src) {
		c := src[i]
		if c == '\n' || c == '\r' {
			pending = true
			i++
			continue
		}
		if c == ' ' || c == '\t' {
			// espaço colado num \n é indentação (some); sozinho, fica
			if pending {
				i++
				continue
			}
			j := i
			for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < len(src) && (src[j] == '\n' || src[j] == '\r') {
				pending = true
				i = j
				continue
			}
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if strings.HasPrefix(src[i:], "<!--") {
			end := strings.Index(src[i:], "-->")
			if end < 0 {
				i = len(src)
				continue
			}
			i += end + 3
			continue
		}
		if c == '<' {
			if tag := rawTagAt(lower, i); tag != "" {
				flush()
				close := strings.Index(lower[i:], "</"+tag)
				stop := len(src)
				if close >= 0 {
					if gt := strings.IndexByte(src[i+close:], '>'); gt >= 0 {
						stop = i + close + gt + 1
					}
				}
				b.WriteString(src[i:stop])
				i = stop
				continue
			}
		}
		flush()
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// rawTagAt informa se em lower[i:] começa uma tag de rawTags (nome completo,
// não prefixo: <pref> não é <pre>)
func rawTagAt(lower string, i int) string {
	for _, t := range rawTags {
		if !strings.HasPrefix(lower[i:], "<"+t) {
			continue
		}
		j := i + 1 + len(t)
		if j >= len(lower) {
			continue
		}
		switch lower[j] {
		case '>', ' ', '\t', '\n', '/':
			return t
		}
	}
	return ""
}
