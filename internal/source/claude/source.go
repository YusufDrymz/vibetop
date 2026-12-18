// Package claude reads Claude Code session transcripts from ~/.claude/projects.
package claude

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/pricing"
)

// Source implements agent.Source for Claude Code.
type Source struct {
	root string

	mu    sync.Mutex
	cache map[string]*entry
}

type entry struct {
	size   int64
	mtime  time.Time
	offset int64 // bytes consumed, always at a line boundary
	state  *fileState
}

// New returns a Source reading session files below root
// (normally ~/.claude/projects).
func New(root string) *Source {
	return &Source{root: root, cache: map[string]*entry{}}
}

// DefaultRoot returns ~/.claude/projects.
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "projects"), nil
}

func (s *Source) Kind() agent.Kind { return agent.KindClaude }

// Scan implements agent.Source.
func (s *Source) Scan(ctx context.Context, since, now time.Time) ([]agent.Session, error) {
	dirs, err := os.ReadDir(s.root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := map[string]bool{}
	var out []agent.Session
	for _, d := range dirs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if !d.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(s.root, d.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			// Subdirectories hold subagent files: skipped in v0.1.
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}
			path := filepath.Join(s.root, d.Name(), f.Name())
			info, err := f.Info()
			if err != nil || info.ModTime().Before(since) {
				continue
			}
			seen[path] = true
			e, err := s.refresh(path, info)
			if err != nil || e.state.last.IsZero() {
				continue
			}
			out = append(out, s.session(path, e, now))
		}
	}
	for p := range s.cache {
		if !seen[p] {
			delete(s.cache, p)
		}
	}
	return out, nil
}

// refresh brings the cached entry for path up to date, parsing only appended
// bytes when the file grew.
func (s *Source) refresh(path string, info os.FileInfo) (*entry, error) {
	e := s.cache[path]
	if e != nil && e.size == info.Size() && e.mtime.Equal(info.ModTime()) {
		return e, nil
	}
	if e == nil || info.Size() < e.offset {
		e = &entry{state: newFileState()} // new file or shrunk: rebuild
		s.cache[path] = e
	}
	f, err := os.Open(path)
	if err != nil {
		return e, err
	}
	defer f.Close()
	if _, err := f.Seek(e.offset, io.SeekStart); err != nil {
		return e, err
	}
	n, err := consume(f, e.state)
	e.offset += n
	e.size, e.mtime = info.Size(), info.ModTime()
	return e, err
}

// consume parses complete lines from r and returns the bytes consumed. A
// trailing line without a newline is left for the next call.
func consume(r io.Reader, st *fileState) (int64, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	var consumed int64
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return consumed, nil // partial line (if any) not consumed
			}
			return consumed, err
		}
		consumed += int64(len(line))
		if line = bytes.TrimSpace(line); len(line) > 0 {
			st.apply(line)
		}
	}
}

func (s *Source) session(path string, e *entry, now time.Time) agent.Session {
	st := e.state
	title := st.aiTitle
	if title == "" {
		title = st.firstPrompt
	}
	pending := st.pendingTool()
	usage := st.totalUsage()
	cost, _ := pricing.Cost(st.model, usage)
	return agent.Session{
		ID:           strings.TrimSuffix(filepath.Base(path), ".jsonl"),
		Kind:         agent.KindClaude,
		Title:        oneLine(title, 80),
		Cwd:          st.cwd,
		Model:        st.model,
		State:        deriveState(now, st.last, pending, st.lastRole, st.lastStop, st.lastTextOnly),
		PendingTool:  pending,
		LastActivity: st.last,
		StartedAt:    st.started,
		Usage:        usage,
		CostUSD:      cost,
		Path:         path,
	}
}
