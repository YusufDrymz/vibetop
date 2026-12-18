package notify

import (
	"testing"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestTransitions(t *testing.T) {
	w := agent.StateWaiting
	sess := func(id string, st agent.State) agent.Session { return agent.Session{ID: id, State: st} }
	tests := []struct {
		name  string
		prev  map[string]agent.State
		curr  []agent.Session
		first bool
		want  []string
	}{
		{"first scan silent", nil, []agent.Session{sess("a", w)}, true, nil},
		{"new waiting", map[string]agent.State{}, []agent.Session{sess("a", w)}, false, []string{"a"}},
		{"working to waiting", map[string]agent.State{"a": agent.StateWorking}, []agent.Session{sess("a", w)}, false, []string{"a"}},
		{"still waiting", map[string]agent.State{"a": w}, []agent.Session{sess("a", w)}, false, nil},
		{"left waiting", map[string]agent.State{"a": w}, []agent.Session{sess("a", agent.StateIdle)}, false, nil},
		{"mixed", map[string]agent.State{"a": w, "b": agent.StateIdle}, []agent.Session{sess("a", w), sess("b", w), sess("c", agent.StateIdle)}, false, []string{"b"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Transitions(tc.prev, tc.curr, tc.first)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d want %d", len(got), len(tc.want))
			}
			for i := range got {
				if got[i].ID != tc.want[i] {
					t.Errorf("got %s want %s", got[i].ID, tc.want[i])
				}
			}
		})
	}
}

func TestEscapeAppleScript(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", "plain"},
		{`a"b`, `a\"b`},
		{`a\b`, `a\\b`},
		{`\"`, `\\\"`},
		{"a\nb", "a b"},
	}
	for _, tc := range tests {
		if got := escapeAppleScript(tc.in); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestBody(t *testing.T) {
	s := agent.Session{Kind: agent.KindClaude, Cwd: "/x/proj", PendingTool: "Bash"}
	if got := Body(s); got != "proj · claude wants to run Bash" {
		t.Error(got)
	}
	s.PendingTool = ""
	if got := Body(s); got != "proj · claude is waiting for you" {
		t.Error(got)
	}
}
