package bubbletea

import (
	"io"
	"io/fs"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AbsintheLab/pierrot/pkg/errors"
)

func TestLoaderShowsTheReportedProgress(t *testing.T) {
	var m tea.Model = loader{}
	if !strings.Contains(m.View().Content, "]   0%") {
		t.Fatalf("before any step the bar is at 0%%:\n%s", m.View().Content)
	}
	m, cmd := m.Update(progressMsg{done: 1, total: 2})
	if !strings.Contains(m.View().Content, "]  50%") || cmd == nil {
		t.Fatalf("one of two steps done, and still waiting for the job:\n%s", m.View().Content)
	}
	m, cmd = m.Update(doneMsg{})
	if _, quit := cmd().(tea.QuitMsg); !quit || m.View().Content != "" || m.(loader).err != nil {
		t.Fatalf("at the end the bar goes away and the program exits: %q", m.View().Content)
	}
	if m, _ := (loader{}).Update(progressMsg{done: 3, total: 2}); !strings.Contains(m.View().Content, "] 100%") {
		t.Errorf("the bar never goes past 100%%:\n%s", m.View().Content)
	}
}

func TestLoaderStopsOnErrorOrInterrupt(t *testing.T) {
	boom := fs.ErrPermission
	if m, _ := (loader{}).Update(doneMsg{boom}); !errors.Is(m.(loader).err, boom) {
		t.Errorf("the job's error has to come back: %v", m.(loader).err)
	}
	for _, key := range []tea.KeyPressMsg{{Code: 'c', Mod: tea.ModCtrl}, {Code: 'q', Text: "q"}} {
		if m, _ := (loader{}).Update(key); !errors.Is(m.(loader).err, errors.ErrInterrupted) {
			t.Errorf("%s in the middle has to say it stopped before finishing", key)
		}
	}
}

func TestLoadingWithoutTerminalRunsTheJob(t *testing.T) {
	boom := io.ErrUnexpectedEOF
	if err := Loading(func(p Progress) error { p.Report(1, 1); return boom }); !errors.Is(err, boom) {
		t.Errorf("without a terminal the job runs and the error comes back: %v", err)
	}
}
