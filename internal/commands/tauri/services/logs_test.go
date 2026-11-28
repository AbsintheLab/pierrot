package commands_tauri_services

import (
	"bytes"
	"strings"
	"testing"
)

const sampleLog = "     \x1b[1m\x1b[32mRunning\x1b[0m DevCommand (`cargo  run --no-default-features --color always --`)\n" +
	"        \x1b[1m\x1b[32mInfo\x1b[0m Watching /home/u/pierrot/cache/tauri/desktop-c9cafbf3/src-tauri for changes...\n" +
	"   Compiling desktop v0.1.0 (/home/u/pierrot/cache/tauri/desktop-c9cafbf3/src-tauri)\n" +
	"    Finished `dev` profile [unoptimized + debuginfo] target(s) in 7.70s\n" +
	"     Running `target/debug/desktop`\n" +
	"\n" +
	"(desktop:878715): Gtk-WARNING **: 14:06:14.530: cache version is different 1 != 2\n" +
	"error: proc macro panicked\n" +
	"  --> /home/u/proj/src-tauri/src/main.rs:12:14\n" +
	"\n" +
	"error: could not compile `desktop`\n"

func TestLogFilter(t *testing.T) {
	var out bytes.Buffer
	w := &lineWriter{dst: &out, f: logFilter{cache: "/home/u/pierrot/cache/tauri/desktop-c9cafbf3", root: "/home/u/proj"}}
	// chega em pedaços, como de um pipe
	for _, part := range []string{sampleLog[:40], sampleLog[40:200], sampleLog[200:]} {
		w.Write([]byte(part))
	}
	w.Flush()
	got := out.String()
	want := "   Compiling desktop v0.1.0 (<cache do pierrot>)\n" +
		"    Finished `dev` profile [unoptimized + debuginfo] target(s) in 7.70s\n" +
		"abrindo a janela (Ctrl+C para sair)\n" +
		"error: proc macro panicked\n" +
		"  --> src-tauri/src/main.rs:12:14\n" +
		"\n" +
		"error: could not compile `desktop`\n"
	if got != want {
		t.Errorf("saída:\n%s\nquero:\n%s", got, want)
	}
	for _, gone := range []string{"Running DevCommand", "Watching", "Gtk-WARNING", "/home/u/"} {
		if strings.Contains(got, gone) {
			t.Errorf("deveria ter sumido: %s", gone)
		}
	}
}

// Erros do Rust e o que não é ruído conhecido passam inteiros.
func TestLogFilterKeepsUnknownLines(t *testing.T) {
	f := logFilter{cache: "/c", root: "/r"}
	for _, l := range []string{"error[E0425]: cannot find value `x`", "warning: unused variable: `y`", "Gtk-WARNING **: outro aviso que não conheço"} {
		if out, keep := f.line(l); !keep || out != l {
			t.Errorf("%q não deveria mudar: %q %v", l, out, keep)
		}
	}
}
