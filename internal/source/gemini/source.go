package gemini

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/pricing"
)

// maxFileSize caps the files we are willing to read whole.
const maxFileSize = 64 << 20

// Source implements agent.Source for Gemini CLI.
type Source struct {
	root string

	mu    sync.Mutex
	cache map[string]*entry
}

type entry struct {
	size  int64
	mtime time.Time
	sum   summary
}

// DefaultRoot returns ~/.gemini/tmp, or "" when the home dir is unknown.
func DefaultRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "tmp")
}

// New creates a Source rooted at the Gemini tmp dir; "" means DefaultRoot().
func New(root string) *Source {
	if root == "" {
		root = DefaultRoot()
	}
	return &Source{root: root, cache: map[string]*entry{}}
}

func (s *Source) Kind() agent.Kind { return Kind }

type fileInfo struct {
	path  string
	size  int64
	mtime time.Time
}

// Scan returns sessions whose chat files were modified at or after since.
// Files are rewritten or appended per message, so a changed file (size or
// mtime) is re-parsed whole; unchanged files come from the cache.
func (s *Source) Scan(ctx context.Context, since, now time.Time) ([]agent.Session, error) {
	files := s.candidates(since)
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := make(map[string]bool, len(files))
	var out []agent.Session
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		seen[f.path] = true
		e := s.refresh(f)
		if e == nil || e.sum.id == "" {
			continue
		}
		last := later(e.sum.last, f.mtime)
		if last.Before(since) {
			continue
		}
		out = append(out, s.session(f.path, e.sum, last, now))
	}
	for p := range s.cache {
		if !seen[p] {
			delete(s.cache, p)
		}
	}
	return out, nil
}

func (s *Source) session(path string, sm summary, last, now time.Time) agent.Session {
	started := sm.started
	if started.IsZero() {
		started = last
	}
	cost, _ := pricing.Cost(sm.model, sm.usage)
	state := deriveState(sm.pending, sm.turnOpen, last, now)
	pt := sm.pending
	if state != agent.StateWaiting {
		pt = ""
	}
	return agent.Session{
		ID: sm.id, Kind: Kind, Title: sm.title, Cwd: projectRoot(path), Model: sm.model,
		State: state, PendingTool: pt, LastActivity: last, StartedAt: started,
		Usage: sm.usage, CostUSD: cost, Path: path,
	}
}

// projectRoot reads the .project_root marker that Gemini CLI writes into
// <tmp>/<project id>/. Legacy hash-named dirs have none; Cwd stays empty.
func projectRoot(chatFile string) string {
	marker := filepath.Join(filepath.Dir(filepath.Dir(chatFile)), ".project_root")
	b, err := os.ReadFile(marker)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// candidates lists <root>/<project>/chats/session-*.json[l] modified since.
// Subdirectories of chats/ hold subagent chats and are ignored.
func (s *Source) candidates(since time.Time) []fileInfo {
	var out []fileInfo
	projects, _ := os.ReadDir(s.root)
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		dir := filepath.Join(s.root, p.Name(), "chats")
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || !strings.HasPrefix(n, "session-") ||
				(!strings.HasSuffix(n, ".jsonl") && !strings.HasSuffix(n, ".json")) {
				continue
			}
			fi, err := e.Info()
			if err != nil || fi.ModTime().Before(since) || fi.Size() > maxFileSize {
				continue
			}
			out = append(out, fileInfo{filepath.Join(dir, n), fi.Size(), fi.ModTime()})
		}
	}
	return out
}

// refresh re-parses f when its size or mtime changed.
func (s *Source) refresh(f fileInfo) *entry {
	if e := s.cache[f.path]; e != nil && e.size == f.size && e.mtime.Equal(f.mtime) {
		return e
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		return nil
	}
	e := &entry{size: f.size, mtime: f.mtime, sum: parseFile(data, strings.HasSuffix(f.path, ".json")).summarize()}
	s.cache[f.path] = e
	return e
}
