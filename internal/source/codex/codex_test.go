package codex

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
		{"pending short", "shell", true, 2 * time.Second, agent.StateWorking},
		{"pending waiting", "shell", true, 5 * time.Second, agent.StateWaiting},
		{"idle", "", false, time.Minute, agent.StateIdle},
		{"open quiet", "", true, 20 * time.Second, agent.StateWorking},
		{"finished", "", false, time.Hour, agent.StateFinished},
		{"finished pending", "shell", true, time.Hour, agent.StateFinished},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := deriveState(tc.pending, tc.open, now.Add(-tc.age), now); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func setup(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "2026", "12", "12")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(dir, "rollout-2026-12-12T10-00-00-abc.jsonl")
}

func TestScanParsesFixture(t *testing.T) {
	root, path := setup(t)
	data, err := os.ReadFile("testdata/rollout-sample.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2026, 12, 12, 10, 0, 7, 0, time.UTC)
	os.Chtimes(path, mt, mt)
	src := New(root)
	got, err := src.Scan(context.Background(), mt.Add(-time.Hour), mt.Add(10*time.Second))
	if err != nil || len(got) != 1 {
		t.Fatalf("scan: %v %d", err, len(got))
	}
	s := got[0]
	if s.ID != "abc-123" || s.Cwd != "/work/proj" || s.Model != "gpt-test" || s.Title != "fix the bug" {
		t.Fatalf("bad meta: %+v", s)
	}
	if s.Usage.Input != 400 || s.Usage.CacheRead != 600 || s.Usage.Output != 50 {
		t.Fatalf("bad usage: %+v", s.Usage)
	}
	if s.State != agent.StateWaiting || s.PendingTool != "apply_patch" {
		t.Fatalf("bad state: %s %q", s.State, s.PendingTool)
	}
}

func TestIncrementalPartialLine(t *testing.T) {
	root, path := setup(t)
	first := `{"timestamp":"2026-12-12T10:00:00Z","type":"session_meta","payload":{"id":"x","cwd":"/a"}}` + "\n" +
		`{"timestamp":"2026-12-12T10:00:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":10,"cached_input_tokens":0,"output_tokens":1}}}}`
	if err := os.WriteFile(path, []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2026, 12, 12, 10, 0, 1, 0, time.UTC)
	os.Chtimes(path, mt, mt)
	src := New(root)
	since, now := mt.Add(-time.Hour), mt.Add(time.Minute)
	got, _ := src.Scan(context.Background(), since, now)
	if len(got) != 1 || got[0].Usage.Output != 0 {
		t.Fatalf("partial line must not be consumed: %+v", got)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("\n")
	f.Close()
	mt2 := mt.Add(time.Second)
	os.Chtimes(path, mt2, mt2)
	got, _ = src.Scan(context.Background(), since, now)
	if len(got) != 1 || got[0].Usage.Output != 1 {
		t.Fatalf("appended line not parsed: %+v", got)
	}
	// Shrink: file replaced by shorter content triggers a rebuild.
	os.WriteFile(path, []byte(`{"timestamp":"2026-12-12T10:00:00Z","type":"session_meta","payload":{"id":"y"}}`+"\n"), 0o644)
	os.Chtimes(path, mt2.Add(time.Second), mt2.Add(time.Second))
	got, _ = src.Scan(context.Background(), since, now)
	if len(got) != 1 || got[0].ID != "y" || got[0].Usage.Output != 0 {
		t.Fatalf("rebuild failed: %+v", got)
	}
}

func TestScanSkipsOldFiles(t *testing.T) {
	root, path := setup(t)
	os.WriteFile(path, []byte(`{"timestamp":"2026-12-12T10:00:00Z","type":"session_meta","payload":{"id":"x"}}`+"\n"), 0o644)
	old := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	os.Chtimes(path, old, old)
	got, _ := New(root).Scan(context.Background(), old.Add(time.Hour), old.Add(2*time.Hour))
	if len(got) != 0 {
		t.Fatalf("expected none, got %d", len(got))
	}
}
