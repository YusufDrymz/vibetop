package tui

import (
	"testing"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestNotifyOnWaitingTransition(t *testing.T) {
	var sent []string
	m := New(nil, 0).WithNotify(func(title, body string) error { sent = append(sent, body); return nil })
	step := func(st agent.State) {
		mm, cmd := m.Update(scanMsg{sessions: []agent.Session{{ID: "a", Kind: agent.KindClaude, Cwd: "/p/proj", State: st, PendingTool: "Bash"}}})
		m = mm.(Model)
		if cmd != nil {
			cmd()
		}
	}
	step(agent.StateWaiting) // first scan: silent
	step(agent.StateWaiting) // still waiting: silent
	if len(sent) != 0 {
		t.Fatalf("expected no notifications, got %v", sent)
	}
	step(agent.StateWorking)
	step(agent.StateWaiting)
	if len(sent) != 1 || sent[0] != "proj · claude wants to run Bash" {
		t.Fatalf("got %v", sent)
	}
}
