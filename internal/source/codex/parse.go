package codex

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

const titleMaxRunes = 80

// line is the envelope of one rollout JSONL line.
type line struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type payload struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Timestamp string `json:"timestamp"`
	Model     string `json:"model"`
	Name      string `json:"name"`
	CallID    string `json:"call_id"`
	Role      string `json:"role"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Info *struct {
		Total *struct {
			Input     int64 `json:"input_tokens"`
			Cached    int64 `json:"cached_input_tokens"`
			Output    int64 `json:"output_tokens"`
			Reasoning int64 `json:"reasoning_output_tokens"`
		} `json:"total_token_usage"`
	} `json:"info"`
}

// fileState is everything accumulated from one rollout file so far.
type fileState struct {
	id        string
	cwd       string
	model     string
	title     string
	startedAt time.Time
	last      time.Time
	usage     agent.Usage
	turnOpen  bool
	pending   map[string]string // call_id -> tool name
	pendOrder []string          // call ids in arrival order
}

func newFileState() *fileState {
	return &fileState{pending: map[string]string{}}
}

// feed parses a block of complete lines and folds them into the state.
func (s *fileState) feed(data []byte) {
	for len(data) > 0 {
		var raw []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			raw, data = data[:i], data[i+1:]
		} else {
			raw, data = data, nil
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			continue
		}
		var l line
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		s.apply(&l)
	}
}

func (s *fileState) apply(l *line) {
	if ts, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil && ts.After(s.last) {
		s.last = ts
	}
	var p payload
	if len(l.Payload) == 0 || json.Unmarshal(l.Payload, &p) != nil {
		return
	}
	switch l.Type {
	case "session_meta":
		s.id = firstNonEmpty(p.ID, p.SessionID, s.id)
		s.cwd = firstNonEmpty(p.Cwd, s.cwd)
		if ts, err := time.Parse(time.RFC3339Nano, p.Timestamp); err == nil {
			s.startedAt = ts
		}
	case "turn_context":
		s.model = firstNonEmpty(p.Model, s.model)
		s.cwd = firstNonEmpty(p.Cwd, s.cwd)
	case "event_msg", "response_item":
		s.applyEvent(&p)
	}
}

func (s *fileState) applyEvent(p *payload) {
	switch p.Type {
	case "task_started":
		s.turnOpen = true
	case "task_complete":
		s.turnOpen = false
	case "turn_aborted":
		s.turnOpen = false
		s.pending = map[string]string{}
		s.pendOrder = nil
	case "thread_settings_applied":
		s.model = firstNonEmpty(p.Model, s.model)
	case "token_count":
		if p.Info != nil && p.Info.Total != nil {
			t := p.Info.Total
			s.usage = agent.Usage{Input: max(t.Input-t.Cached, 0), CacheRead: t.Cached, Output: t.Output}
		}
	case "function_call", "custom_tool_call":
		if p.CallID != "" {
			s.pending[p.CallID] = p.Name
			s.pendOrder = append(s.pendOrder, p.CallID)
		}
	case "function_call_output", "custom_tool_call_output":
		delete(s.pending, p.CallID)
	case "message":
		if s.title == "" && p.Role == "user" {
			s.title = userTitle(p)
		}
	}
}

// pendingTool returns the name of the oldest unanswered tool call.
func (s *fileState) pendingTool() string {
	kept := s.pendOrder[:0]
	name := ""
	for _, id := range s.pendOrder {
		n, ok := s.pending[id]
		if !ok {
			continue
		}
		kept = append(kept, id)
		if name == "" {
			name = n
		}
	}
	s.pendOrder = kept
	if name == "" && len(kept) > 0 {
		name = "tool"
	}
	return name
}

func userTitle(p *payload) string {
	for _, c := range p.Content {
		t := strings.TrimSpace(c.Text)
		if t == "" || strings.HasPrefix(t, "<") {
			continue
		}
		return truncateRunes(strings.Join(strings.Fields(t), " "), titleMaxRunes)
	}
	return ""
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
