package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/notify"
)

type tickMsg time.Time

type scanMsg struct {
	sessions []agent.Session
	err      error
}

// Model is the bubbletea model for the session table.
type Model struct {
	sources      []agent.Source
	since        time.Duration
	nowFn        func() time.Time
	all          []agent.Session // raw scan result
	rows         []agent.Session // filtered and sorted
	selID        string
	sel          int
	offset       int
	showFinished bool
	sortMode     SortMode
	scanning     bool
	err          error
	now          time.Time
	width        int
	height       int

	sender    func(title, body string) error // nil disables notifications
	prevState map[string]agent.State
	scanned   bool
}

// New creates a model that scans the given sources, looking back `since`.
func New(sources []agent.Source, since time.Duration) Model {
	return Model{
		sources: sources,
		since:   since,
		nowFn:   time.Now,
		now:     time.Now(),
		width:   120,
		height:  32,
	}
}

// WithNotify enables desktop notifications using the given sender.
func (m Model) WithNotify(send func(title, body string) error) Model {
	m.sender = send
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.scanCmd(), tickCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// scanCmd runs every source off the Update loop.
func (m Model) scanCmd() tea.Cmd {
	sources, since, nowFn := m.sources, m.since, m.nowFn
	return func() tea.Msg {
		now := nowFn()
		var out []agent.Session
		var firstErr error
		for _, s := range sources {
			ss, err := s.Scan(context.Background(), now.Add(-since), now)
			if err != nil && firstErr == nil {
				firstErr = err
			}
			out = append(out, ss...)
		}
		return scanMsg{sessions: out, err: firstErr}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
	case tickMsg:
		m.now = m.nowFn()
		if m.scanning {
			return m, tickCmd()
		}
		m.scanning = true
		return m, tea.Batch(m.scanCmd(), tickCmd())
	case scanMsg:
		m.scanning = false
		m.err = msg.err
		m.all = msg.sessions
		m.rebuild()
		return m, m.notifyCmd(msg.sessions)
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// notifyCmd tracks state changes and returns a cmd that sends notifications
// for sessions that just entered waiting.
func (m *Model) notifyCmd(curr []agent.Session) tea.Cmd {
	hits := notify.Transitions(m.prevState, curr, !m.scanned)
	m.scanned = true
	m.prevState = make(map[string]agent.State, len(curr))
	for _, s := range curr {
		m.prevState[s.ID] = s.State
	}
	if m.sender == nil || len(hits) == 0 {
		return nil
	}
	send := m.sender
	return func() tea.Msg {
		for _, s := range hits {
			_ = send("vibetop", notify.Body(s))
		}
		return nil
	}
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c", "esc":
		return m, tea.Quit
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "home", "g":
		m.sel = 0
		m.remember()
	case "end", "G":
		m.sel = len(m.rows) - 1
		m.remember()
	case "f":
		m.showFinished = !m.showFinished
		m.rebuild()
	case "s":
		m.sortMode = (m.sortMode + 1) % sortModes
		m.rebuild()
	}
	return m, nil
}

func (m *Model) move(d int) {
	m.sel += d
	m.remember()
}

func (m *Model) remember() {
	m.clamp()
	if m.sel >= 0 && m.sel < len(m.rows) {
		m.selID = m.rows[m.sel].ID
	}
}

// rebuild recomputes the visible rows and keeps the selection on the same session.
func (m *Model) rebuild() {
	rows := make([]agent.Session, 0, len(m.all))
	for _, s := range m.all {
		if s.State == agent.StateFinished && !m.showFinished {
			continue
		}
		rows = append(rows, s)
	}
	SortSessions(rows, m.sortMode)
	m.rows = rows
	for idx, s := range rows {
		if s.ID == m.selID {
			m.sel = idx
			break
		}
	}
	m.clamp()
	if m.sel < len(m.rows) {
		m.selID = m.rows[m.sel].ID
	}
}

func (m *Model) clamp() {
	if m.sel >= len(m.rows) {
		m.sel = len(m.rows) - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}
	vis := m.visibleRows()
	if m.sel < m.offset {
		m.offset = m.sel
	}
	if m.sel >= m.offset+vis {
		m.offset = m.sel - vis + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// Fixed lines around the table: 2 header + 1 column header + 8 detail + 1 help.
const chromeLines = 12

func (m Model) visibleRows() int {
	return max(3, m.height-chromeLines)
}
