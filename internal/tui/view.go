package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

var (
	amber  = lipgloss.Color("214")
	green  = lipgloss.Color("78")
	blue   = lipgloss.Color("75")
	grey   = lipgloss.Color("245")
	dim    = lipgloss.Color("240")
	selBg  = lipgloss.Color("236")
	accent = lipgloss.Color("141")

	dimStyle  = lipgloss.NewStyle().Foreground(dim)
	boldStyle = lipgloss.NewStyle().Bold(true)
	headStyle = lipgloss.NewStyle().Bold(true).Foreground(grey)
)

func stateStyle(s agent.State) lipgloss.Style {
	switch s {
	case agent.StateWaiting:
		return lipgloss.NewStyle().Bold(true).Foreground(amber)
	case agent.StateWorking:
		return lipgloss.NewStyle().Foreground(green)
	case agent.StateIdle:
		return lipgloss.NewStyle().Foreground(blue)
	default:
		return lipgloss.NewStyle().Foreground(dim)
	}
}

func (m Model) View() string {
	var b strings.Builder
	b.WriteString(m.headerView())
	b.WriteString("\n\n")
	b.WriteString(m.tableView())
	b.WriteString(m.detailView())
	b.WriteString("\n")
	b.WriteString(m.helpView())
	return b.String()
}

func (m Model) counts() (waiting, working, idle, finished int) {
	for _, s := range m.all {
		switch s.State {
		case agent.StateWaiting:
			waiting++
		case agent.StateWorking:
			working++
		case agent.StateIdle:
			idle++
		default:
			finished++
		}
	}
	return
}

func (m Model) headerView() string {
	w, wk, id, fin := m.counts()
	var parts []string
	if w > 0 {
		parts = append(parts, stateStyle(agent.StateWaiting).Render(fmt.Sprintf("%d waiting", w)))
	}
	parts = append(parts,
		stateStyle(agent.StateWorking).Render(fmt.Sprintf("%d working", wk)),
		stateStyle(agent.StateIdle).Render(fmt.Sprintf("%d idle", id)))
	if fin > 0 {
		parts = append(parts, stateStyle(agent.StateFinished).Render(fmt.Sprintf("%d finished", fin)))
	}
	left := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("vibetop") + "  " +
		strings.Join(parts, dimStyle.Render(" · "))

	var tokens int64
	var cost float64
	y, mo, d := m.now.Date()
	for _, s := range m.all {
		sy, sm, sd := s.LastActivity.In(m.now.Location()).Date()
		if sy == y && sm == mo && sd == d {
			tokens += s.Usage.Total()
			cost += s.CostUSD
		}
	}
	right := fmt.Sprintf("today %s tok · %s", Tokens(tokens), Cost(cost)) + "  " + dimStyle.Render(m.now.Format("15:04:05"))
	pad := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if pad < 1 {
		return left
	}
	return left + strings.Repeat(" ", pad) + right
}

func cellText(c column, s agent.Session, now time.Time) string {
	switch c.id {
	case colState:
		return "● " + string(s.State)
	case colAgent:
		return string(s.Kind)
	case colProject:
		return Project(s.Cwd)
	case colTitle:
		return s.Title
	case colModel:
		return s.Model
	case colTokens:
		return Tokens(s.Usage.Total())
	case colCost:
		return Cost(s.CostUSD)
	default:
		return Age(now.Sub(s.LastActivity))
	}
}

func alignCell(c column, text string) string {
	text = Truncate(text, c.width)
	if c.right {
		return strings.Repeat(" ", c.width-lipgloss.Width(text)) + text
	}
	return Pad(text, c.width)
}

func cellStyle(c column, s agent.Session) lipgloss.Style {
	st := stateStyle(s.State)
	switch c.id {
	case colState:
		return st
	case colAgent:
		switch s.Kind {
		case agent.KindCodex:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("111"))
		case agent.KindGemini:
			return lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color("216"))
	case colProject:
		if s.State == agent.StateFinished {
			return dimStyle
		}
		return boldStyle
	case colTitle, colModel:
		return lipgloss.NewStyle().Foreground(grey)
	default:
		if s.State == agent.StateFinished {
			return dimStyle
		}
		return lipgloss.NewStyle()
	}
}

func (m Model) tableView() string {
	longest := 0
	for _, r := range m.rows {
		longest = max(longest, utf8.RuneCountInString(r.Title))
	}
	cols := LayoutFit(m.width, longest)
	var b strings.Builder
	var hs []string
	for _, c := range cols {
		hs = append(hs, headStyle.Render(alignCell(c, c.name)))
	}
	b.WriteString(strings.Join(hs, " "))
	b.WriteString("\n")

	vis := m.visibleRows()
	for i := 0; i < vis; i++ {
		idx := m.offset + i
		if idx < len(m.rows) {
			b.WriteString(m.rowView(cols, m.rows[idx], idx == m.sel))
		} else if idx == 0 {
			b.WriteString(dimStyle.Render("No agent sessions found in the selected time window."))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m Model) rowView(cols []column, s agent.Session, selected bool) string {
	cells := make([]string, 0, len(cols))
	for _, c := range cols {
		st := cellStyle(c, s)
		if selected {
			st = st.Background(selBg)
		}
		cells = append(cells, st.Render(alignCell(c, cellText(c, s, m.now))))
	}
	sep := " "
	if selected {
		sep = lipgloss.NewStyle().Background(selBg).Render(" ")
	}
	return strings.Join(cells, sep)
}

func (m Model) detailView() string {
	line := dimStyle.Render(strings.Repeat("─", max(0, m.width)))
	lines := make([]string, 6)
	extra := ""
	if m.sel < len(m.rows) {
		s := m.rows[m.sel]
		tool := "-"
		if s.PendingTool != "" {
			tool = stateStyle(agent.StateWaiting).Render(s.PendingTool + " (waiting for approval)")
		}
		lines[0] = boldStyle.Render(Truncate(s.Title, m.width))
		lines[1] = kv("cwd", MiddleTruncate(s.Cwd, m.width-8))
		lines[2] = kv("path", MiddleTruncate(s.Path, m.width-8))
		lines[3] = kv("tool", tool)
		lines[4] = kv("started", fmt.Sprintf("%s (%s ago)   last activity %s ago",
			s.StartedAt.Format("2006-01-02 15:04"), Age(m.now.Sub(s.StartedAt)), Age(m.now.Sub(s.LastActivity))))
		u := s.Usage
		a := fmt.Sprintf("in %s · out %s · cache read %s · cache write %s", Tokens(u.Input), Tokens(u.Output), Tokens(u.CacheRead), Tokens(u.CacheWrite))
		z := fmt.Sprintf("total %s · %s", Tokens(u.Total()), Cost(s.CostUSD))
		if 8+utf8.RuneCountInString(a)+3+utf8.RuneCountInString(z) <= m.width {
			lines[5] = kv("usage", a+" · "+z)
		} else {
			lines[5] = kv("usage", a)
			extra = kv("", z)
		}
	}
	for i, l := range lines {
		lines[i] = clip(l, m.width)
	}
	lines = append(lines, clip(extra, m.width))
	return line + "\n" + strings.Join(lines, "\n")
}

func kv(k, v string) string {
	return dimStyle.Render(Pad(k, 8)) + v
}

// clip limits a possibly styled line to w cells.
func clip(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

func (m Model) helpView() string {
	fin := "show finished"
	if m.showFinished {
		fin = "hide finished"
	}
	h := fmt.Sprintf("↑/↓ j/k move · f %s · s sort: %s · q quit", fin, m.sortMode)
	if utf8.RuneCountInString(h) > m.width {
		h = "↑↓ move · f finished · s sort · q quit"
	}
	if m.err != nil {
		h += "  " + stateStyle(agent.StateWaiting).Render("scan error: "+m.err.Error())
	}
	return dimStyle.Render(clip(h, m.width))
}
