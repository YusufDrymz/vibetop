package tui

import (
	"testing"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestTokens(t *testing.T) {
	cases := map[int64]string{0: "0", 842: "842", 1200: "1.2k", 12300: "12k", 999999: "999k", 1_200_000: "1.2M", 45_000_000: "45M", 2_100_000_000: "2.1B"}
	for in, want := range cases {
		if got := Tokens(in); got != want {
			t.Errorf("Tokens(%d)=%q want %q", in, got, want)
		}
	}
}

func TestCost(t *testing.T) {
	cases := map[float64]string{0: "-", 0.004: "<$0.01", 3.414: "$3.41", 250.7: "$251"}
	for in, want := range cases {
		if got := Cost(in); got != want {
			t.Errorf("Cost(%v)=%q want %q", in, got, want)
		}
	}
}

func TestAge(t *testing.T) {
	cases := map[time.Duration]string{-time.Second: "0s", 12 * time.Second: "12s", 4 * time.Minute: "4m", 3 * time.Hour: "3h", 50 * time.Hour: "2d"}
	for in, want := range cases {
		if got := Age(in); got != want {
			t.Errorf("Age(%v)=%q want %q", in, got, want)
		}
	}
}

func TestTruncatePad(t *testing.T) {
	if got := Truncate("abcdef", 4); got != "abc…" {
		t.Errorf("got %q", got)
	}
	if got := Pad("ab", 4); got != "ab  " {
		t.Errorf("got %q", got)
	}
	if got := Truncate("ab", 0); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestProject(t *testing.T) {
	if Project("/home/a/code/foo") != "foo" || Project("") != "-" {
		t.Error("project basename")
	}
}

func TestSortSessions(t *testing.T) {
	now := time.Now()
	mk := func(id string, st agent.State, ago time.Duration, cost float64) agent.Session {
		return agent.Session{ID: id, State: st, LastActivity: now.Add(-ago), CostUSD: cost}
	}
	ss := []agent.Session{
		mk("fin", agent.StateFinished, time.Second, 9),
		mk("idle", agent.StateIdle, time.Minute, 1),
		mk("work-old", agent.StateWorking, 5*time.Second, 2),
		mk("work-new", agent.StateWorking, time.Second, 3),
		mk("wait", agent.StateWaiting, time.Hour, 0),
	}
	SortSessions(ss, SortState)
	want := []string{"wait", "work-new", "work-old", "idle", "fin"}
	for i, id := range want {
		if ss[i].ID != id {
			t.Fatalf("state sort pos %d = %s want %s", i, ss[i].ID, id)
		}
	}
	SortSessions(ss, SortCost)
	if ss[0].ID != "fin" {
		t.Errorf("cost sort first = %s", ss[0].ID)
	}
	SortSessions(ss, SortRecent)
	if ss[0].ID != "fin" || ss[1].ID != "work-new" {
		t.Errorf("recent sort = %s,%s", ss[0].ID, ss[1].ID)
	}
}

func TestLayout(t *testing.T) {
	has := func(cols []column, id colID) bool {
		for _, c := range cols {
			if c.id == id {
				return true
			}
		}
		return false
	}
	for _, tc := range []struct {
		width            int
		model, cost, ttl bool
	}{
		{200, true, true, true},
		{120, true, true, true},
		{70, false, true, true},
		{55, false, false, true},
	} {
		cols := Layout(tc.width)
		if has(cols, colModel) != tc.model || has(cols, colCost) != tc.cost || has(cols, colTitle) != tc.ttl {
			t.Errorf("width %d: model=%v cost=%v title=%v", tc.width, has(cols, colModel), has(cols, colCost), has(cols, colTitle))
		}
		if tc.width >= 55 && minWidth(cols) > tc.width {
			t.Errorf("width %d: layout total %d overflows", tc.width, minWidth(cols))
		}
	}
	if cols := Layout(300); minWidth(cols) > 300 {
		t.Error("wide overflow")
	}
}
