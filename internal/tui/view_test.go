package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func demoModel(t *testing.T, w, h int) Model {
	t.Helper()
	now := time.Date(2026, 12, 18, 14, 30, 0, 0, time.UTC)
	m := New([]agent.Source{NewDemo(now)}, 24*time.Hour)
	m.nowFn = func() time.Time { return now }
	m.now = now
	msg := m.scanCmd()()
	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: w, Height: h})
	tm, _ = tm.Update(msg)
	return tm.(Model)
}

func TestViewRenders(t *testing.T) {
	for _, w := range []int{120, 70, 40} {
		m := demoModel(t, w, 30)
		out := m.View()
		for _, want := range []string{"vibetop", "waiting", "payments-api"} {
			if !strings.Contains(out, want) {
				t.Errorf("width %d: missing %q", w, want)
			}
		}
		if w == 120 && !strings.Contains(out, "claude-opus-5-5") {
			t.Error("wide view should show model column")
		}
		if w == 70 && strings.Contains(out, "claude-opus-5-5") {
			t.Error("narrow view should drop model column")
		}
	}
}

func TestKeys(t *testing.T) {
	m := demoModel(t, 120, 30)
	if got := len(m.rows); got != 7 {
		t.Fatalf("rows=%d want 7 (finished hidden)", got)
	}
	if m.rows[0].State != agent.StateWaiting {
		t.Errorf("first row state = %s", m.rows[0].State)
	}
	press := func(m Model, k string) Model {
		r := []rune(k)
		tm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: r})
		return tm.(Model)
	}
	m = press(m, "j")
	if m.sel != 1 {
		t.Errorf("sel=%d", m.sel)
	}
	m = press(m, "k")
	m = press(m, "k")
	if m.sel != 0 {
		t.Errorf("sel=%d after clamp", m.sel)
	}
	m = press(m, "f")
	if len(m.rows) != 8 {
		t.Errorf("rows=%d want 8 with finished", len(m.rows))
	}
	m = press(m, "s")
	if m.sortMode != SortRecent {
		t.Errorf("sortMode=%v", m.sortMode)
	}
}
