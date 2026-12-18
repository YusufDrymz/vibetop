// Package gemini reads Google Gemini CLI chat recordings into agent sessions.
//
// On-disk format (reverse engineered from the official source, there is no
// Gemini CLI on the dev machine, so it was never checked against real data):
//
//	github.com/google-gemini/gemini-cli @ d2cc59adf56107c77deb2bf633a1d4e4886e954a
//	packages/core/src/services/chatRecordingService.ts  (writer + JSONL loader)
//	packages/core/src/services/chatRecordingTypes.ts    (record schemas)
//	packages/core/src/config/storage.ts                 (<tmp>/<project id>/chats)
//	packages/core/src/config/projectRegistry.ts         (.project_root marker)
//	packages/core/src/scheduler/types.ts                (tool call statuses)
//
// Files live at ~/.gemini/tmp/<project id>/chats/session-<ts>-<short>.jsonl.
// Current versions append one JSON record per line: a full message record
// (has "id"), {"$set": {...}} metadata updates, {"$patch": {...}} edits and
// {"$rewindTo": "<id>"}. A message re-appended with the same id replaces the
// earlier one. Older versions rewrote one whole session-*.json document
// ({sessionId, projectHash, startTime, lastUpdated, messages:[...]}); that is
// supported too. Subagent chats sit in chats/<parentSessionId>/ and are skipped.
package gemini

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// Kind is the agent kind of this source. agent.go has no KindGemini constant
// yet; replace this with agent.KindGemini once it exists.
const Kind = agent.KindGemini

const titleMaxRunes = 80

// Tool call statuses (scheduler CoreToolCallStatus).
const statusAwaitingApproval = "awaiting_approval"

type toolCall struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type tokens struct {
	Input   int64 `json:"input"`
	Output  int64 `json:"output"`
	Cached  int64 `json:"cached"`
	Thought int64 `json:"thoughts"`
	Tool    int64 `json:"tool"`
}

// message is one MessageRecord. Type is user, gemini, info, error or warning.
type message struct {
	ID        string          `json:"id"`
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Content   json.RawMessage `json:"content"`
	ToolCalls []toolCall      `json:"toolCalls"`
	Tokens    *tokens         `json:"tokens"`
	Model     string          `json:"model"`
}

type meta struct {
	SessionID   string    `json:"sessionId"`
	ProjectHash string    `json:"projectHash"`
	StartTime   string    `json:"startTime"`
	LastUpdated string    `json:"lastUpdated"`
	Kind        string    `json:"kind"`
	Messages    []message `json:"messages"` // legacy full-history checkpoint
}

type patch struct {
	RemoveIDs []string `json:"removeIds"`
	OrderIDs  []string `json:"orderIds"`
}

// record is one JSONL line: a message, or metadata, or a patch, or a rewind.
type record struct {
	message
	meta
	Set      *meta  `json:"$set"`
	Patch    *patch `json:"$patch"`
	RewindTo string `json:"$rewindTo"`
}

// fileState is everything accumulated from one chat file.
type fileState struct {
	meta
	order []string
	byID  map[string]message
}

func newFileState() *fileState { return &fileState{byID: map[string]message{}} }

func (f *fileState) put(m message) {
	if m.ID == "" {
		return
	}
	if _, ok := f.byID[m.ID]; !ok {
		f.order = append(f.order, m.ID)
	}
	f.byID[m.ID] = m
}

func (f *fileState) remove(ids map[string]bool) {
	kept := f.order[:0]
	for _, id := range f.order {
		if ids[id] {
			delete(f.byID, id)
			continue
		}
		kept = append(kept, id)
	}
	f.order = kept
}

func (f *fileState) mergeMeta(m meta) {
	if m.SessionID != "" {
		f.SessionID = m.SessionID
	}
	if m.ProjectHash != "" {
		f.ProjectHash = m.ProjectHash
	}
	if m.StartTime != "" {
		f.StartTime = m.StartTime
	}
	if m.LastUpdated != "" {
		f.LastUpdated = m.LastUpdated
	}
	if m.Kind != "" {
		f.Kind = m.Kind
	}
	if m.Messages != nil {
		f.order, f.byID = nil, map[string]message{}
		for _, msg := range m.Messages {
			f.put(msg)
		}
	}
}

func (f *fileState) applyRecord(r record) {
	switch {
	case r.RewindTo != "":
		cut := -1
		for i, id := range f.order {
			if id == r.RewindTo {
				cut = i
				break
			}
		}
		if cut >= 0 {
			drop := map[string]bool{}
			for _, id := range f.order[cut:] {
				drop[id] = true
			}
			f.remove(drop)
		}
	case r.Set != nil:
		f.mergeMeta(*r.Set)
	case r.Patch != nil:
		drop := map[string]bool{}
		for _, id := range r.Patch.RemoveIDs {
			drop[id] = true
		}
		f.remove(drop)
		f.reorder(r.Patch.OrderIDs)
	case r.message.ID != "":
		f.put(r.message)
	default:
		f.mergeMeta(r.meta)
	}
}

// reorder moves the listed ids to the end in the given order.
func (f *fileState) reorder(ids []string) {
	if len(ids) == 0 {
		return
	}
	moved := map[string]bool{}
	var tail []string
	for _, id := range ids {
		if _, ok := f.byID[id]; ok && !moved[id] {
			moved[id] = true
			tail = append(tail, id)
		}
	}
	head := make([]string, 0, len(f.order))
	for _, id := range f.order {
		if !moved[id] {
			head = append(head, id)
		}
	}
	f.order = append(head, tail...)
}

// parseFile builds a fileState from a whole chat file. Legacy .json files are
// one document, .jsonl files one record per line; malformed lines are skipped.
func parseFile(data []byte, legacyJSON bool) *fileState {
	st := newFileState()
	if legacyJSON {
		var m meta
		if json.Unmarshal(data, &m) == nil {
			st.mergeMeta(m)
		}
		return st
	}
	for _, ln := range strings.Split(string(data), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var r record
		if json.Unmarshal([]byte(ln), &r) != nil {
			continue
		}
		st.applyRecord(r)
	}
	return st
}

// summary is the derived, render-ready view of a fileState.
type summary struct {
	id, model, title string
	started, last    time.Time
	usage            agent.Usage
	pending          string // tool awaiting approval, "" if none
	turnOpen         bool
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (f *fileState) summarize() summary {
	s := summary{id: f.SessionID, started: parseTime(f.StartTime), last: parseTime(f.LastUpdated)}
	var lastConv *message
	for _, id := range f.order {
		m := f.byID[id]
		s.last = later(s.last, parseTime(m.Timestamp))
		switch m.Type {
		case "user":
			if s.title == "" {
				s.title = title(contentText(m.Content))
			}
			lastConv = &m
		case "gemini":
			lastConv = &m
			if m.Model != "" {
				s.model = m.Model
			}
			s.usage = s.usage.Add(m.Tokens.usage())
		}
	}
	if lastConv != nil {
		s.pending = pendingTool(*lastConv)
		s.turnOpen = lastConv.Type == "user" || len(lastConv.ToolCalls) > 0
	}
	return s
}

func pendingTool(m message) string {
	if m.Type != "gemini" {
		return ""
	}
	for _, tc := range m.ToolCalls {
		if tc.Status == statusAwaitingApproval {
			return tc.Name
		}
	}
	return ""
}

// usage maps Gemini counters to agent.Usage. promptTokenCount includes cached
// tokens, thoughts bill as output and tool-use prompt tokens bill as input.
func (t *tokens) usage() agent.Usage {
	if t == nil {
		return agent.Usage{}
	}
	in := t.Input - t.Cached
	if in < 0 {
		in = 0
	}
	return agent.Usage{Input: in + t.Tool, Output: t.Output + t.Thought, CacheRead: t.Cached}
}

// contentText extracts text from a PartListUnion: a string, a part
// ({"text":...}) or an array of strings/parts.
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var part struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &part) == nil && part.Text != "" {
		return part.Text
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		var b strings.Builder
		for _, a := range arr {
			b.WriteString(contentText(a))
		}
		return b.String()
	}
	return ""
}

func title(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= titleMaxRunes {
		return s
	}
	return string([]rune(s)[:titleMaxRunes-1]) + "…"
}
