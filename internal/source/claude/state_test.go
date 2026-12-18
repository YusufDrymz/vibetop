package claude

import (
	"testing"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestDeriveState(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	tests := []struct {
		name    string
		last    time.Time
		pending string
		role    string
		stop    string
		text    bool
		want    agent.State
	}{
		{"pending fresh is working", ago(time.Second), "Bash", "assistant", "tool_use", false, agent.StateWorking},
		{"pending old is waiting", ago(10 * time.Second), "Bash", "assistant", "tool_use", false, agent.StateWaiting},
		{"pending very old is finished", ago(time.Hour), "Bash", "assistant", "tool_use", false, agent.StateFinished},
		{"recent activity is working", ago(2 * time.Second), "", "assistant", "end_turn", true, agent.StateWorking},
		{"end_turn is idle", ago(20 * time.Second), "", "assistant", "end_turn", true, agent.StateIdle},
		{"text only is idle", ago(20 * time.Second), "", "assistant", "", true, agent.StateIdle},
		{"user last and quiet is idle", ago(20 * time.Second), "", "user", "", false, agent.StateIdle},
		{"old is finished", ago(40 * time.Minute), "", "assistant", "end_turn", true, agent.StateFinished},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := deriveState(now, tt.last, tt.pending, tt.role, tt.stop, tt.text)
			if got != tt.want {
				t.Errorf("got %s want %s", got, tt.want)
			}
		})
	}
}
