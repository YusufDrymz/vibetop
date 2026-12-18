// Package agent defines the shared session model that every source fills in
// and the TUI renders.
package agent

import (
	"context"
	"time"
)

// Kind identifies which agent CLI produced a session.
type Kind string

const (
	KindClaude Kind = "claude"
	KindCodex  Kind = "codex"
	KindGemini Kind = "gemini"
)

// State is the derived live state of a session.
type State string

const (
	StateWorking  State = "working"  // agent produced output very recently
	StateWaiting  State = "waiting"  // a tool call is pending, most likely an approval prompt
	StateIdle     State = "idle"     // turn finished, waiting for the user's next prompt
	StateFinished State = "finished" // no activity for a long time
)

// Usage holds token counts. Cached reads are counted separately because they
// are priced very differently.
type Usage struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Total returns every token the session processed.
func (u Usage) Total() int64 { return u.Input + u.Output + u.CacheRead + u.CacheWrite }

// Add returns the sum of two usages.
func (u Usage) Add(o Usage) Usage {
	return Usage{u.Input + o.Input, u.Output + o.Output, u.CacheRead + o.CacheRead, u.CacheWrite + o.CacheWrite}
}

// Session is one agent conversation as seen on disk.
type Session struct {
	ID           string
	Kind         Kind
	Title        string // first user prompt or generated title, single line
	Cwd          string
	Model        string
	State        State
	PendingTool  string // tool name when State == StateWaiting
	LastActivity time.Time
	StartedAt    time.Time
	Usage        Usage
	CostUSD      float64 // estimated, 0 when the model is unknown
	Path         string  // source file
}

// Source discovers sessions of one agent kind.
type Source interface {
	Kind() Kind
	// Scan returns sessions active since the given time. It must be cheap to
	// call every second: implementations cache per-file results keyed by size
	// and mtime and only re-read files that changed.
	Scan(ctx context.Context, since time.Time, now time.Time) ([]Session, error)
}

// Timing thresholds shared by all sources when deriving State.
const (
	WorkingWindow = 8 * time.Second  // activity newer than this means working
	FinishedAfter = 30 * time.Minute // no activity for this long means finished
)
