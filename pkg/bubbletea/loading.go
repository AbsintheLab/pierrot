// Package bubbletea holds the generic terminal view components of Pierrot,
// built on Bubble Tea (charm.land/bubbletea/v2). The CLI commands use them for
// their output; the operator never does, since it reports progress through a
// plain callback and has no terminal of its own. Each component falls back to
// plain behavior when stdout is not a terminal, so commands behave the same in
// CI, in pipes and in tests.
package bubbletea

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/AbsintheLab/pierrot/pkg/errors"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

const barWidth = 60

type Progress func(done, total int)

func (p Progress) Report(done, total int) {
	if p != nil {
		p(done, total)
	}
}

// Loading runs job while a progress bar shows what it reports through
// Progress, and clears the terminal once the job succeeds, so the command's
// own output starts on a clean screen. The bar only moves when the job reports
// real progress: done steps out of total, where total may grow when the job
// finds more work. q or ctrl+c stops waiting and returns an error; what was
// already done stays done. Without a terminal (CI, a pipe, tests) there is no
// bar at all and the job runs with a nil Progress, whose Report does nothing.
func Loading(job func(Progress) error) error {
	if !term.IsTerminal(os.Stdout.Fd()) {
		return job(nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	updates := make(chan tea.Msg)
	send := func(msg tea.Msg) {
		select {
		case updates <- msg:
		// the bar was already closed with q or ctrl+c
		case <-ctx.Done():
		}
	}
	go func() {
		err := job(func(done, total int) { send(progressMsg{done, total}) })
		send(doneMsg{err})
	}()

	m, err := tea.NewProgram(loader{updates: updates}).Run()
	if err != nil {
		return err
	}
	if err := m.(loader).err; err != nil {
		return err
	}

	// bubbletea v2 only erases the area it drew itself; this clears the whole
	// terminal, like `clear`
	fmt.Print(ansi.CursorHomePosition + ansi.EraseEntireScreen)
	return nil
}

type progressMsg struct{ done, total int }

type doneMsg struct{ err error }

type loader struct {
	updates  <-chan tea.Msg
	done     int
	total    int
	finished bool
	err      error
}

func (m loader) wait() tea.Cmd {
	return func() tea.Msg { return <-m.updates }
}

func (m loader) Init() tea.Cmd {
	return m.wait()
}

func (m loader) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			m.err, m.finished = errors.ErrInterrupted, true
			return m, tea.Quit
		}
	case progressMsg:
		m.done, m.total = msg.done, msg.total
		return m, m.wait()
	case doneMsg:
		m.err, m.finished = msg.err, true
		return m, tea.Quit
	}
	return m, nil
}

func (m loader) View() tea.View {
	if m.finished {
		return tea.NewView("")
	}
	percent := 0
	if m.total > 0 {
		percent = min(m.done*100/m.total, 100)
	}
	filled := percent * barWidth / 100
	bar := strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled)
	return tea.NewView("[" + bar + fmt.Sprintf("] %3d%%\n", percent))
}
