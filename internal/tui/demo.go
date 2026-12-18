package tui

import (
	"context"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// DemoSource is a deterministic fake source used by `vibetop --demo` and in
// tests. Working sessions keep burning tokens as time passes.
type DemoSource struct {
	start time.Time
	home  string
}

// NewDemo creates a demo source whose clock starts at start.
func NewDemo(start time.Time) *DemoSource {
	return &DemoSource{start: start, home: "/Users/dev/code"}
}

func (d *DemoSource) Kind() agent.Kind { return agent.KindClaude }

type demoSpec struct {
	id       string
	kind     agent.Kind
	repo     string
	title    string
	model    string
	state    agent.State
	tool     string
	startAgo time.Duration
	lastAgo  time.Duration // fixed offset before start (non-working states)
	usage    agent.Usage
	rate     int64   // output+input tokens per second while working
	costPerM float64 // USD per million total tokens
}

var demoSpecs = []demoSpec{
	{"d1", agent.KindClaude, "payments-api", "Add idempotency keys to the refund endpoint", "claude-opus-5-5", agent.StateWaiting, "Bash", 41 * time.Minute, 38 * time.Second,
		agent.Usage{Input: 82_000, Output: 41_000, CacheRead: 2_400_000, CacheWrite: 190_000}, 0, 1.3},
	{"d2", agent.KindCodex, "ledger-core", "Fix rounding drift in allocation totals", "gpt-5-codex", agent.StateWaiting, "apply_patch", 18 * time.Minute, 1*time.Minute + 5*time.Second,
		agent.Usage{Input: 310_000, Output: 28_000, CacheRead: 900_000}, 0, 1.6},
	{"d3", agent.KindClaude, "web-dashboard", "Migrate the settings page to the new form components", "claude-opus-5-5", agent.StateWorking, "", 1*time.Hour + 12*time.Minute, 0,
		agent.Usage{Input: 140_000, Output: 96_000, CacheRead: 6_800_000, CacheWrite: 420_000}, 1900, 1.1},
	{"d4", agent.KindCodex, "infra-terraform", "Split the VPC module into network and security", "gpt-5-codex", agent.StateWorking, "", 26 * time.Minute, 0,
		agent.Usage{Input: 520_000, Output: 61_000, CacheRead: 1_900_000}, 1100, 1.5},
	{"d5", agent.KindClaude, "vibetop", "Handle narrow terminals in the table layout", "claude-opus-5-5", agent.StateWorking, "", 9 * time.Minute, 0,
		agent.Usage{Input: 22_000, Output: 18_000, CacheRead: 640_000, CacheWrite: 55_000}, 800, 1.2},
	{"d6", agent.KindClaude, "auth-service", "Write integration tests for token rotation", "claude-opus-5-5", agent.StateIdle, "", 2*time.Hour + 5*time.Minute, 4*time.Minute + 20*time.Second,
		agent.Usage{Input: 190_000, Output: 120_000, CacheRead: 9_100_000, CacheWrite: 610_000}, 0, 1.2},
	{"d7", agent.KindGemini, "notes-cli", "Add a --json flag to the export command", "gemini-3-pro", agent.StateIdle, "", 55 * time.Minute, 12*time.Minute + 3*time.Second,
		agent.Usage{Input: 88_000, Output: 14_000, CacheRead: 300_000}, 0, 1.4},
	{"d8", agent.KindClaude, "blog-site", "Fix the RSS feed date format", "claude-opus-5-5", agent.StateFinished, "", 5 * time.Hour, 3*time.Hour + 40*time.Minute,
		agent.Usage{Input: 30_000, Output: 22_000, CacheRead: 780_000, CacheWrite: 70_000}, 0, 1.1},
}

func (d *DemoSource) Scan(_ context.Context, _ time.Time, now time.Time) ([]agent.Session, error) {
	elapsed := now.Sub(d.start)
	if elapsed < 0 {
		elapsed = 0
	}
	out := make([]agent.Session, 0, len(demoSpecs))
	for i, sp := range demoSpecs {
		u := sp.usage
		last := d.start.Add(-sp.lastAgo)
		if sp.state == agent.StateWorking {
			secs := int64(elapsed.Seconds())
			u.Output += sp.rate * secs * 2 / 5
			u.CacheRead += sp.rate * secs * 3 / 5
			// Jitter 0-3s so the LAST column flickers like real activity.
			last = now.Add(-time.Duration((now.Unix()+int64(i))%4) * time.Second)
		}
		out = append(out, agent.Session{
			ID:           sp.id,
			Kind:         sp.kind,
			Title:        sp.title,
			Cwd:          d.home + "/" + sp.repo,
			Model:        sp.model,
			State:        sp.state,
			PendingTool:  sp.tool,
			LastActivity: last,
			StartedAt:    d.start.Add(-sp.startAgo),
			Usage:        u,
			CostUSD:      float64(u.Total()) / 1e6 * sp.costPerM,
			Path:         demoPath(sp.kind, sp.repo, sp.id),
		})
	}
	return out, nil
}

// demoPath returns a realistic session file path for the agent kind.
func demoPath(kind agent.Kind, repo, id string) string {
	if kind == agent.KindGemini {
		return "~/.gemini/tmp/" + repo + "/chats/session-" + id + ".jsonl"
	}
	if kind == agent.KindCodex {
		return "~/.codex/sessions/2026/12/18/rollout-" + id + ".jsonl"
	}
	return "~/.claude/projects/-Users-dev-code-" + repo + "/" + id + ".jsonl"
}
