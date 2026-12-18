package gemini

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func TestDeriveState(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		pending string
		open    bool
		age     time.Duration
		want    agent.State
	}{
		{"fresh", "", true, 2 * time.Second, agent.StateWorking},
		{"pending immediately waiting", "run_shell_command", true, time.Second, agent.StateWaiting},
		{"pending waiting", "run_shell_command", true, time.Minute, agent.StateWaiting},
		{"idle", "", false, time.Minute, agent.StateIdle},
		{"open quiet", "", true, 20 * time.Second, agent.StateWorking},
		{"finished", "", false, time.Hour, agent.StateFinished},
		{"finished pending", "run_shell_command", true, time.Hour, agent.StateFinished},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveState(tc.pending, tc.open, now.Add(-tc.age), now); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func place(t *testing.T, root, name string, data []byte, mt time.Time) string {
	t.Helper()
	dir := filepath.Join(root, "myproj", "chats")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "myproj", ".project_root"), []byte("/work/myproj\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, mt, mt)
	return p
}

func TestScanParsesFixture(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile("testdata/session-sample.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2026, 12, 12, 10, 0, 10, 0, time.UTC)
	place(t, root, "session-2026-12-12T10-00-1111.jsonl", data, mt)
	src := New(root)
	now := mt.Add(10 * time.Second)
	got, err := src.Scan(context.Background(), now.Add(-time.Hour), now)
	if err != nil || len(got) != 1 {
		t.Fatalf("scan: %v %v", got, err)
	}
	s := got[0]
	if s.ID != "11111111-2222-3333-4444-555555555555" || s.Kind != Kind || s.Cwd != "/work/myproj" {
		t.Fatalf("identity: %+v", s)
	}
	if s.Title != "fix the failing test in parser.go" || s.Model != "gemini-2.5-pro" {
		t.Fatalf("title/model: %+v", s)
	}
	if s.State != agent.StateWaiting || s.PendingTool != "run_shell_command" {
		t.Fatalf("state: %s %q", s.State, s.PendingTool)
	}
	// m2: in 600+10, out 80, cache 400. m3: in 1000, out 100, cache 1000.
	want := agent.Usage{Input: 1610, Output: 180, CacheRead: 1400}
	if s.Usage != want {
		t.Fatalf("usage %+v want %+v", s.Usage, want)
	}
	if s.CostUSD <= 0 {
		t.Fatalf("cost %v", s.CostUSD)
	}
}

func TestIdleAndRewrite(t *testing.T) {
	root := t.TempDir()
	mt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	base := `{"sessionId":"s1","projectHash":"h","startTime":"2026-12-12T10:00:00Z"}
{"id":"a","timestamp":"2026-12-12T10:00:01Z","type":"user","content":"hi"}
`
	p := place(t, root, "session-x.jsonl", []byte(base), mt)
	src := New(root)
	now := mt.Add(time.Minute)
	got, _ := src.Scan(context.Background(), mt.Add(-time.Hour), now)
	if len(got) != 1 || got[0].State != agent.StateWorking {
		t.Fatalf("open turn: %+v", got)
	}
	reply := base + `{"id":"b","timestamp":"2026-12-12T10:00:30Z","type":"gemini","content":"hello","model":"gemini-2.5-flash"}` + "\n"
	if err := os.WriteFile(p, []byte(reply), 0o644); err != nil {
		t.Fatal(err)
	}
	mt2 := mt.Add(30 * time.Second)
	os.Chtimes(p, mt2, mt2)
	got, _ = src.Scan(context.Background(), mt.Add(-time.Hour), now)
	if len(got) != 1 || got[0].State != agent.StateIdle {
		t.Fatalf("after reply: %+v", got)
	}
}

func TestLegacyJSON(t *testing.T) {
	root := t.TempDir()
	mt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	doc := `{"sessionId":"legacy","projectHash":"h","startTime":"2026-12-12T10:00:00Z","lastUpdated":"2026-12-12T10:00:02Z","messages":[
{"id":"a","timestamp":"2026-12-12T10:00:01Z","type":"user","content":"yo"},
{"id":"b","timestamp":"2026-12-12T10:00:02Z","type":"gemini","content":"ok","tokens":{"input":10,"output":5,"cached":0,"total":15},"model":"gemini-2.5-flash"}]}`
	place(t, root, "session-old.json", []byte(doc), mt)
	got, _ := New(root).Scan(context.Background(), mt.Add(-time.Hour), mt.Add(time.Minute))
	if len(got) != 1 || got[0].ID != "legacy" || got[0].State != agent.StateIdle || got[0].Usage.Output != 5 {
		t.Fatalf("legacy: %+v", got)
	}
}

func TestRewindAndRemove(t *testing.T) {
	data := `{"sessionId":"s","projectHash":"h"}
{"id":"a","timestamp":"2026-12-12T10:00:01Z","type":"user","content":"one"}
{"id":"b","timestamp":"2026-12-12T10:00:02Z","type":"gemini","content":"x"}
{"id":"c","timestamp":"2026-12-12T10:00:03Z","type":"user","content":"two"}
{"$rewindTo":"c"}
not json
`
	sm := parseFile([]byte(data), false).summarize()
	if sm.turnOpen || sm.title != "one" {
		t.Fatalf("%+v", sm)
	}
}
