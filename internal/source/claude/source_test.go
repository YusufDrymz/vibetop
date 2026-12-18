package claude

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

func setup(t *testing.T) (root, file string) {
	t.Helper()
	root = t.TempDir()
	dir := filepath.Join(root, "proj-a")
	if err := os.MkdirAll(filepath.Join(dir, "sess1", "subagents"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/proj-a-sess1.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(dir, "sess1.jsonl")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, file
}

func scan(t *testing.T, s *Source, now time.Time) []agent.Session {
	t.Helper()
	got, err := s.Scan(context.Background(), time.Time{}, now)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestScanBasic(t *testing.T) {
	root, _ := setup(t)
	now := time.Date(2026, 1, 1, 12, 0, 30, 0, time.UTC)
	got := scan(t, New(root), now)
	if len(got) != 1 {
		t.Fatalf("want 1 session, got %d", len(got))
	}
	s := got[0]
	if s.ID != "sess1" || s.Cwd != "/work/demo" || s.Model != "claude-sonnet-5-5" {
		t.Errorf("bad fields: %+v", s)
	}
	if s.Title != "Fix the bug in parser" {
		t.Errorf("title = %q", s.Title)
	}
	// message m1 is deduped: last usage wins.
	if want := (agent.Usage{Input: 10, Output: 20, CacheRead: 100, CacheWrite: 5}); s.Usage != want {
		t.Errorf("usage = %+v want %+v", s.Usage, want)
	}
	if s.State != agent.StateWaiting || s.PendingTool != "Bash" {
		t.Errorf("state = %s pending=%q", s.State, s.PendingTool)
	}
	if s.CostUSD <= 0 {
		t.Errorf("cost = %v", s.CostUSD)
	}
}

func TestIncrementalAndShrink(t *testing.T) {
	root, file := setup(t)
	s := New(root)
	now := time.Date(2026, 1, 1, 12, 0, 30, 0, time.UTC)
	scan(t, s, now)

	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	// tool result, then a partial line without newline.
	f.WriteString(`{"type":"user","timestamp":"2026-01-01T12:00:10Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1"}]}}` + "\n")
	f.WriteString(`{"type":"ai-title","aiTitle":"Par`)
	f.Close()
	got := scan(t, s, now)[0]
	if got.PendingTool != "" || got.Title != "Fix the bug in parser" {
		t.Errorf("after append: %+v", got)
	}

	// Complete the partial line.
	f, _ = os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(`ser title"}` + "\n")
	f.Close()
	if got := scan(t, s, now)[0]; got.Title != "Parser title" {
		t.Errorf("title = %q", got.Title)
	}

	// Shrink: rebuild from scratch.
	if err := os.WriteFile(file, []byte(`{"type":"user","timestamp":"2026-01-01T12:00:00Z","message":{"role":"user","content":"short"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scan(t, s, now)[0]; got.Title != "short" || got.Usage.Total() != 0 {
		t.Errorf("after shrink: %+v", got)
	}
}

func TestSinceFilter(t *testing.T) {
	root, _ := setup(t)
	got, err := New(root).Scan(context.Background(), time.Now().Add(time.Hour), time.Now())
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}
