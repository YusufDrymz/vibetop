// Package tui renders the live session table.
package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// Tokens formats a token count in a compact human form (842, 12.3k, 1.2M).
func Tokens(n int64) string {
	switch {
	case n < 1_000:
		return fmt.Sprintf("%d", n)
	case n < 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	case n < 1_000_000:
		return fmt.Sprintf("%dk", n/1_000)
	case n < 10_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n < 1_000_000_000:
		return fmt.Sprintf("%dM", n/1_000_000)
	default:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	}
}

// Cost formats a USD amount; zero means unknown and renders as "-".
func Cost(usd float64) string {
	switch {
	case usd <= 0:
		return "-"
	case usd < 0.01:
		return "<$0.01"
	case usd < 100:
		return fmt.Sprintf("$%.2f", usd)
	default:
		return fmt.Sprintf("$%.0f", usd)
	}
}

// Age formats an elapsed duration as 12s, 4m, 3h or 2d.
func Age(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// Project returns the basename of a working directory.
func Project(cwd string) string {
	if cwd == "" {
		return "-"
	}
	b := filepath.Base(cwd)
	if b == "." || b == "/" {
		return cwd
	}
	return b
}

// Truncate shortens s to at most w runes, ending with an ellipsis when cut.
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	r := []rune(s)
	return string(r[:w-1]) + "…"
}

// Pad truncates or right-pads s to exactly w runes.
func Pad(s string, w int) string {
	s = Truncate(s, w)
	if n := utf8.RuneCountInString(s); n < w {
		s += strings.Repeat(" ", w-n)
	}
	return s
}

// SortMode selects the table ordering.
type SortMode int

const (
	SortState SortMode = iota
	SortRecent
	SortCost
	SortTokens
	sortModes
)

func (m SortMode) String() string {
	switch m {
	case SortRecent:
		return "recent"
	case SortCost:
		return "cost"
	case SortTokens:
		return "tokens"
	default:
		return "state"
	}
}

func stateRank(s agent.State) int {
	switch s {
	case agent.StateWaiting:
		return 0
	case agent.StateWorking:
		return 1
	case agent.StateIdle:
		return 2
	default:
		return 3
	}
}

// SortSessions orders sessions in place. Ties always fall back to the most
// recent activity, then ID, so the order is stable between refreshes.
func SortSessions(ss []agent.Session, mode SortMode) {
	sort.SliceStable(ss, func(i, j int) bool {
		a, b := ss[i], ss[j]
		switch mode {
		case SortCost:
			if a.CostUSD != b.CostUSD {
				return a.CostUSD > b.CostUSD
			}
		case SortTokens:
			if ta, tb := a.Usage.Total(), b.Usage.Total(); ta != tb {
				return ta > tb
			}
		case SortState:
			if ra, rb := stateRank(a.State), stateRank(b.State); ra != rb {
				return ra < rb
			}
		}
		if !a.LastActivity.Equal(b.LastActivity) {
			return a.LastActivity.After(b.LastActivity)
		}
		return a.ID < b.ID
	})
}

// Columns.

type colID int

const (
	colState colID = iota
	colAgent
	colProject
	colTitle
	colModel
	colTokens
	colCost
	colLast
)

type column struct {
	id    colID
	name  string
	width int
	right bool
}

const (
	titleMin = 12
	titleMax = 120
	gap      = 1
)

func fullColumns() []column {
	return []column{
		{colState, "STATE", 9, false},
		{colAgent, "AGENT", 6, false},
		{colProject, "PROJECT", 16, false},
		{colTitle, "TITLE", titleMin, false},
		{colModel, "MODEL", 16, false},
		{colTokens, "TOKENS", 7, true},
		{colCost, "COST", 7, true},
		{colLast, "LAST", 4, true},
	}
}

// dropOrder lists columns removed, in order, when the terminal is too narrow.
var dropOrder = []colID{colModel, colCost, colAgent, colTokens, colProject}

// Layout returns the columns that fit in width, with the title column
// absorbing all spare space (up to titleMax).
func Layout(width int) []column { return LayoutFit(width, titleMax) }

// LayoutFit is Layout with the title column capped at titleWant (the longest
// title in the data), so spare space becomes trailing slack on the right
// instead of a gap between TITLE and the next column.
func LayoutFit(width, titleWant int) []column {
	titleCap := min(titleMax, max(titleMin, titleWant))
	cols := fullColumns()
	for _, drop := range dropOrder {
		if minWidth(cols) <= width {
			break
		}
		cols = without(cols, drop)
	}
	spare := width - minWidth(cols)
	for i := range cols {
		if cols[i].id == colTitle {
			extra := spare
			if cols[i].width+extra > titleCap {
				extra = titleCap - cols[i].width
			}
			if extra > 0 {
				cols[i].width += extra
			}
			// On very narrow terminals the title may have to shrink below its minimum.
			if spare < 0 {
				cols[i].width = max(3, cols[i].width+spare)
			}
		}
	}
	return cols
}

func minWidth(cols []column) int {
	w := 0
	for _, c := range cols {
		w += c.width
	}
	return w + gap*(len(cols)-1)
}

func without(cols []column, id colID) []column {
	out := make([]column, 0, len(cols))
	for _, c := range cols {
		if c.id != id {
			out = append(out, c)
		}
	}
	return out
}

// MiddleTruncate shortens s to at most w runes, replacing the middle with "…".
func MiddleTruncate(s string, w int) string {
	r := []rune(s)
	if w <= 0 {
		return ""
	}
	if len(r) <= w {
		return s
	}
	if w <= 2 {
		return Truncate(s, w)
	}
	head := (w - 1 + 1) / 2
	tail := w - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}
