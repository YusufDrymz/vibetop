package claude

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// record is the subset of a Claude Code JSONL line that vibetop reads.
type record struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Cwd       string    `json:"cwd"`
	AITitle   string    `json:"aiTitle"`
	Message   *message  `json:"message"`
}

type message struct {
	ID         string          `json:"id"`
	Role       string          `json:"role"`
	Model      string          `json:"model"`
	StopReason string          `json:"stop_reason"`
	Content    json.RawMessage `json:"content"`
	Usage      *struct {
		Input      int64 `json:"input_tokens"`
		Output     int64 `json:"output_tokens"`
		CacheRead  int64 `json:"cache_read_input_tokens"`
		CacheWrite int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

type block struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
}

// fileState is the accumulated knowledge about one session file.
type fileState struct {
	cwd, model, aiTitle, firstPrompt string
	started, last                    time.Time
	usage                            map[string]agent.Usage // by message id
	anonUsage                        agent.Usage            // assistant records without id
	pending                          map[string]string      // tool_use id -> tool name
	pendingOrder                     []string
	lastRole, lastStop               string
	lastTextOnly                     bool
}

func newFileState() *fileState {
	return &fileState{usage: map[string]agent.Usage{}, pending: map[string]string{}}
}

func (s *fileState) totalUsage() agent.Usage {
	t := s.anonUsage
	for _, u := range s.usage {
		t = t.Add(u)
	}
	return t
}

// pendingTool returns the most recent tool_use without a result, or "".
func (s *fileState) pendingTool() string {
	for i := len(s.pendingOrder) - 1; i >= 0; i-- {
		if name, ok := s.pending[s.pendingOrder[i]]; ok {
			return name
		}
	}
	return ""
}

// apply folds one JSONL line into the state. Invalid lines are ignored.
func (s *fileState) apply(line []byte) {
	var r record
	if err := json.Unmarshal(line, &r); err != nil {
		return
	}
	switch r.Type {
	case "ai-title":
		if r.AITitle != "" {
			s.aiTitle = r.AITitle
		}
	case "user", "assistant":
		s.applyMessage(&r)
	}
}

func (s *fileState) applyMessage(r *record) {
	if r.Message == nil {
		return
	}
	if r.Cwd != "" {
		s.cwd = r.Cwd
	}
	if !r.Timestamp.IsZero() {
		if s.started.IsZero() || r.Timestamp.Before(s.started) {
			s.started = r.Timestamp
		}
		if r.Timestamp.After(s.last) {
			s.last = r.Timestamp
		}
	}
	m := r.Message
	blocks, text := decodeContent(m.Content)
	if r.Type == "assistant" {
		s.applyAssistant(m, blocks)
		return
	}
	// user record: tool results clear pending tools, text becomes the title.
	s.lastRole, s.lastStop, s.lastTextOnly = "user", "", false
	for _, b := range blocks {
		if b.Type == "tool_result" {
			delete(s.pending, b.ToolUseID)
		}
	}
	if s.firstPrompt == "" {
		if text == "" {
			for _, b := range blocks {
				if b.Type == "text" && b.Text != "" {
					text = b.Text
					break
				}
			}
		}
		s.firstPrompt = oneLine(text, 80)
	}
}

func (s *fileState) applyAssistant(m *message, blocks []block) {
	if m.Model != "" && m.Model != "<synthetic>" {
		s.model = m.Model
	}
	if m.Usage != nil {
		u := agent.Usage{Input: m.Usage.Input, Output: m.Usage.Output,
			CacheRead: m.Usage.CacheRead, CacheWrite: m.Usage.CacheWrite}
		if m.ID != "" {
			s.usage[m.ID] = u // last usage seen per message id wins
		} else {
			s.anonUsage = s.anonUsage.Add(u)
		}
	}
	s.lastRole, s.lastStop = "assistant", m.StopReason
	s.lastTextOnly = true
	for _, b := range blocks {
		if b.Type == "tool_use" {
			s.lastTextOnly = false
			if _, ok := s.pending[b.ID]; !ok {
				s.pendingOrder = append(s.pendingOrder, b.ID)
			}
			s.pending[b.ID] = b.Name
		}
	}
}

// decodeContent handles content being either a string or an array of blocks.
// A plain string is returned as text; real user prompts use that form.
func decodeContent(raw json.RawMessage) (blocks []block, text string) {
	if len(raw) == 0 {
		return nil, ""
	}
	if raw[0] == '"' {
		_ = json.Unmarshal(raw, &text)
		return nil, text
	}
	_ = json.Unmarshal(raw, &blocks)
	return blocks, ""
}

// oneLine collapses whitespace into a single line and trims to max runes.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
