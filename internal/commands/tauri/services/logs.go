package commands_tauri_services

import (
	"bytes"
	"io"
	"regexp"
	"strings"
)

var (
	reANSI = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

	// ruído do cargo tauri e do GTK que não ajuda quem está desenvolvendo
	reNoise = regexp.MustCompile(`^\s*(?:Info Watching .* for changes|Running (?:Before)?(?:Dev|Build)Command\b|Gtk-WARNING .*cache version is different|\(.*\): Gtk-WARNING .*cache version is different|libEGL warning|Failed to load module ".*canberra)`)
	reRun   = regexp.MustCompile(`^\s*Running [\x60']target/(?:debug|release)/`)
)

// logFilter limpa a saída do cargo tauri: tira o ruído conhecido, troca os
// caminhos do cache por nomes curtos e conta o que está acontecendo.
type logFilter struct {
	cache string // pasta do cache do projeto (…/cache/tauri/<projeto>)
	root  string // raiz do projeto
}

// line devolve o texto a mostrar; vazio e false quando a linha deve sumir.
func (f logFilter) line(s string) (string, bool) {
	plain := reANSI.ReplaceAllString(s, "")
	if reNoise.MatchString(plain) {
		return "", false
	}
	if reRun.MatchString(plain) {
		return "abrindo a janela (Ctrl+C para sair)", true
	}
	if f.cache != "" {
		s = strings.ReplaceAll(s, f.cache+"/src-tauri", "<cache do pierrot>")
		s = strings.ReplaceAll(s, f.cache, "<cache do pierrot>")
	}
	if f.root != "" {
		s = strings.ReplaceAll(s, strings.TrimRight(f.root, "/")+"/", "")
	}
	return s, true
}

// lineWriter passa a saída por f linha a linha. Uma linha em branco só sai se a
// próxima também sair (o aviso do GTK vem com uma linha em branco antes).
type lineWriter struct {
	dst     io.Writer
	f       logFilter
	buf     []byte
	pending bool // há uma linha em branco esperando
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) emit(line string) {
	if strings.TrimSpace(reANSI.ReplaceAllString(line, "")) == "" {
		w.pending = true
		return
	}
	out, keep := w.f.line(line)
	if !keep {
		w.pending = false
		return
	}
	if w.pending {
		io.WriteString(w.dst, "\n")
		w.pending = false
	}
	io.WriteString(w.dst, out+"\n")
}

// Flush escreve o que sobrou sem quebra de linha no fim.
func (w *lineWriter) Flush() {
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}
