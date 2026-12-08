package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/AbsintheLab/pierrot/pkg/bubbletea"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/AbsintheLab/pierrot/pkg/operator/home"
	"github.com/AbsintheLab/pierrot/pkg/operator/npm"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "pierrot",
	Short: "A high-performance and lightweight web framework CLI",
	Long: `Pierrot is a modern, lightweight web framework designed for maximum performance,
perfect SEO, and lightning-fast builds with minimal resource consumption.

This CLI allows you to initialize, develop, and build your Pierrot applications efficiently.`,
	RunE:          info,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func AddCommand(cmd *cobra.Command) {
	rootCmd.AddCommand(cmd)
}

func Execute(version string) {
	rootCmd.Version = version

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// InterruptGrace is how long the program has to exit on its own after the
// first Ctrl+C before it is stopped by force.
var InterruptGrace = 3 * time.Second

// exit is a variable so the tests can run InterruptContext without dying.
var exit = os.Exit

// InterruptContext returns a context that is cancelled on the first Ctrl+C or
// SIGTERM, so a command can stop cleanly: the dev server shuts down, the test
// runner closes the browser. Unlike signal.NotifyContext it never leaves the
// program stuck when that cleanup hangs on a slow build or a network call: a
// second Ctrl+C kills the process at once, because the default behavior is
// restored, and if the program is still running InterruptGrace after the
// first signal it exits with code 130. Callers must call the returned function
// when they are done.
func InterruptContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-ch:
			signal.Reset(os.Interrupt, syscall.SIGTERM)
			cancel()
			time.AfterFunc(InterruptGrace, func() { exit(130) })
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		signal.Stop(ch)
		cancel()
	}
}

const logo = `⠀⠀⢸⣦⡀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⣼⡻⢷⡄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⣿⣿⣿⣿⣄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⣿⣦⣉⠉⠙⣦⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⢸⡿⢿⣿⣿⣿⣿⣷⡀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⢸⣿⣦⣌⣉⣉⣉⣠⣿⡄⠀⠀⠀⠀⠀⠀⠀
⠀⣼⣙⠻⠿⣿⣿⣿⣿⢿⡿⣦⣤⠀⠀⠀⠀⠀
⢀⣿⣿⡿⣿⡋⣿⣸⢸⣼⡇⣿⣻⠀⠀⠀⠀⠀
⢹⣿⣿⣿⣿⣽⠷⠛⠚⢷⠿⠿⣟⠀⠀⠀⠀⠀
⠈⢻⡞⠩⠴⢫⠀⠀⠀⢨⡓⠂⠘⡆⠀⠀⠀⠀
⣀⡼⠀⠀⠰⢾⠒⠀⠀⠻⡟⠀⠀⢻⠀⠀⠀⠀
⢿⡗⠀⠀⢠⡘⠀⢀⣴⣶⣧⢰⣧⢸⠀⠀⠀⠀
⠸⣧⣤⠀⣿⣧⠀⠘⠻⠛⠋⠸⠿⣼⠀⠀⠀⠀
⠀⠀⢸⠀⠙⠱⠚⠉⠛⠉⠉⠀⡼⠁⠀⠀⠀⠀
⠀⠀⠈⢧⡀⠀⢀⣀⣀⣀⣠⣼⣧⣀⡀⠀⠀⠀
⠀⣠⣴⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣀⠀
⣶⣿⣿⣿⣿⣿⡿⢻⣝⣟⣿⢹⠻⣽⠿⠿⠾⠃
⠉⠉⠻⠏⣿⡼⠛⠛⠈⠛⠉⠋⠀⠀⠀⠀⠀⠀`

// latestURL is the latest version of Pierrot on the Go module proxy, which
// writes every uppercase letter of a module path as "!" plus the lowercase one.
var latestURL = "https://proxy.golang.org/github.com/!absinthe!lab/pierrot/@latest"

// info is what `pierrot` prints when it runs without a command: the Pierrot
// image with the version, whether the Go proxy knows a newer one, and what
// Pierrot keeps in PIERROT_HOME (the installed libraries and each cache folder
// with its size), followed by the usual list of commands. Gathering that runs
// under the loading bar, because the update check can take up to three seconds
// without network and measuring the caches walks every file in them.
func info(cmd *cobra.Command, _ []string) error {
	var lines []string
	err := bubbletea.Loading(func(progress bubbletea.Progress) (err error) {
		lines, err = facts(cmd.Root().Version, progress)
		return err
	})
	if err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	printBeside(w, logo, lines)
	fmt.Fprint(w, "\n"+cmd.UsageString())
	return nil
}

func facts(version string, progress bubbletea.Progress) ([]string, error) {
	dir, err := home.Dir()
	if err != nil {
		return nil, err
	}
	// no cache folder yet means nothing to list
	caches, _ := os.ReadDir(filepath.Join(dir, "cache"))
	total := len(caches) + 2
	lines := []string{"Pierrot " + version, updateLine(version), "", dir + ":"}
	progress.Report(1, total)
	n, size := libs(filepath.Join(dir, "pkg", "mod"))
	lines = append(lines, fmt.Sprintf("  libs: %d (%s)", n, HumanSize(size)))
	progress.Report(2, total)
	for i, c := range caches {
		if c.IsDir() {
			lines = append(lines, fmt.Sprintf("  cache/%s: %s", c.Name(), HumanSize(DirSize(filepath.Join(dir, "cache", c.Name())))))
		}
		progress.Report(3+i, total)
	}
	return lines, nil
}

func updateLine(version string) string {
	latest, err := latestVersion()
	switch {
	case err != nil:
		return "could not check for a newer version"
	case newer(version, latest):
		return "new version: " + latest
	}
	return "up to date"
}

func latestVersion() (string, error) {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(latestURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", errors.HTTPStatus(latestURL, resp.StatusCode)
	}
	var v struct{ Version string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&v); err != nil {
		return "", err
	}
	return v.Version, nil
}

func newer(cur, latest string) bool {
	best, ok := npm.Highest([]string{cur, latest})
	return ok && best == latest && strings.TrimPrefix(latest, "v") != strings.TrimPrefix(cur, "v")
}

func libs(base string) (n int, size int64) {
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.Name(), "@"):
			scoped, _ := libs(filepath.Join(base, e.Name()))
			n += scoped
		case strings.Contains(e.Name(), "@"):
			n++
		}
	}
	return n, DirSize(base)
}

func DirSize(dir string) int64 {
	var size int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size
}

func HumanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(1024), 0
	for m := n / 1024; m >= 1024 && exp < 3; m /= 1024 {
		div *= 1024
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func printBeside(w io.Writer, art string, lines []string) {
	rows := strings.Split(art, "\n")
	width := 0
	for _, r := range rows {
		width = max(width, utf8.RuneCountInString(r))
	}
	for i := range max(len(rows), len(lines)) {
		left, right := "", ""
		if i < len(rows) {
			left = rows[i]
		}
		if i < len(lines) {
			right = lines[i]
		}
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(left))
		fmt.Fprintln(w, strings.TrimRight(left+pad+"   "+right, " "))
	}
}
