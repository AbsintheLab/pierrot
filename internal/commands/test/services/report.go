package commands_test_services

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type reporter struct {
	w      io.Writer
	color  bool
	passed int
	failed int
	files  int

	skipped int // arquivos de teste vazios, ignorados
}

func newReporter(w io.Writer) *reporter {
	r := &reporter{w: w}
	if f, ok := w.(*os.File); ok && os.Getenv("NO_COLOR") == "" {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			r.color = true
		}
	}
	return r
}

func (r *reporter) paint(code, s string) string {
	if !r.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func duration(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", int(ms))
	}
	return fmt.Sprintf("%.1fs", ms/1000)
}

func str(ev map[string]any, key string) string {
	s, _ := ev[key].(string)
	return s
}

func (r *reporter) suite(file string) {
	r.files++
	fmt.Fprintln(r.w, "\n"+r.paint("1", file))
}

func (r *reporter) log(ev map[string]any) {
	level := str(ev, "level")
	line := fmt.Sprintf("    console.%s: %s", level, strings.ReplaceAll(str(ev, "text"), "\n", "\n      "))
	fmt.Fprintln(r.w, r.paint("2", line))
}

func (r *reporter) test(ev map[string]any) {
	ms, _ := ev["ms"].(float64)
	name := str(ev, "name")
	if str(ev, "status") == "pass" {
		r.passed++
		fmt.Fprintf(r.w, "  %s %s %s\n", r.paint("32", "✓"), name, r.paint("2", "("+duration(ms)+")"))
		return
	}
	r.failed++
	fmt.Fprintf(r.w, "  %s %s %s\n", r.paint("31", "✗"), name, r.paint("2", "("+duration(ms)+")"))
	r.errorBody(ev["error"])
}

func (r *reporter) suiteError(ev map[string]any) {
	r.failed++
	fmt.Fprintf(r.w, "  %s %s\n", r.paint("31", "✗"), "erro ao carregar o arquivo")
	r.errorBody(ev["error"])
}

func (r *reporter) errorBody(v any) {
	e, _ := v.(map[string]any)
	if e == nil {
		return
	}
	msg := strings.ReplaceAll(strings.TrimSpace(str(e, "message")), "\n", "\n        ")
	fmt.Fprintf(r.w, "      %s\n", r.paint("31", msg))
	if step := str(e, "step"); step != "" {
		fmt.Fprintf(r.w, "      %s\n", r.paint("2", "em: "+step))
	}
	if stack := strings.TrimSpace(str(e, "stack")); stack != "" {
		fmt.Fprintf(r.w, "%s\n", r.paint("2", "        "+strings.ReplaceAll(stack, "\n", "\n        ")))
	}
}

func (r *reporter) summary(elapsed time.Duration, seed int64, aborted string) {
	fmt.Fprintln(r.w)
	var parts []string
	if r.failed > 0 {
		parts = append(parts, r.paint("31", fmt.Sprintf("%d falhou(aram)", r.failed)))
	}
	parts = append(parts, r.paint("32", fmt.Sprintf("%d passou(aram)", r.passed)))
	fmt.Fprintf(r.w, "Testes:   %s (%d no total)\n", strings.Join(parts, ", "), r.passed+r.failed)
	fmt.Fprintf(r.w, "Arquivos: %d\n", r.files)
	if r.skipped > 0 {
		fmt.Fprintln(r.w, r.paint("33", fmt.Sprintf("Ignorados: %d arquivo(s) vazio(s)", r.skipped)))
	}
	fmt.Fprintf(r.w, "Tempo:    %s\n", duration(float64(elapsed.Milliseconds())))
	if r.failed > 0 {
		fmt.Fprintf(r.w, "Seed:     %d (pierrot test --seed %d repete os valores gerados por Gen())\n", seed, seed)
	}
	if aborted != "" {
		fmt.Fprintln(r.w, r.paint("31", "\nTeste interrompido: "+aborted))
	}
}
