// Package codex reads OpenAI Codex CLI rollout files into agent sessions.
package codex

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/pricing"
)

// Source implements agent.Source for Codex CLI.
type Source struct {
	root string

	mu    sync.Mutex
	cache map[string]*entry
}

type entry struct {
	size   int64
	mtime  time.Time
	offset int64 // bytes consumed (complete lines only)
	st     *fileState
}

// New creates a Source rooted at the Codex sessions dir (~/.codex/sessions).
func New(root string) *Source {
	return &Source{root: root, cache: map[string]*entry{}}
}

func (s *Source) Kind() agent.Kind { return agent.KindCodex }

// Scan returns sessions whose files were modified at or after since.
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
		e, err := s.refresh(f)
		if err != nil || (e.st.id == "" && e.st.last.IsZero()) {
			continue
		}
		last := e.st.last
		if last.IsZero() || f.mtime.After(last) {
			last = f.mtime
		}
		if last.Before(since) {
			continue
		}
		out = append(out, s.session(f.path, e.st, last, now))
	}
	for p := range s.cache {
		if !seen[p] {
			delete(s.cache, p)
		}
	}
	return out, nil
}

func (s *Source) session(path string, st *fileState, last, now time.Time) agent.Session {
	pt := st.pendingTool()
	id := st.id
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(path), ".jsonl")
	}
	started := st.startedAt
	if started.IsZero() {
		started = last
	}
	cost, _ := pricing.Cost(st.model, st.usage)
	state := deriveState(pt, st.turnOpen, last, now)
	if state != agent.StateWaiting {
		pt = ""
	}
	return agent.Session{
		ID: id, Kind: agent.KindCodex, Title: st.title, Cwd: st.cwd, Model: st.model,
		State: state, PendingTool: pt, LastActivity: last, StartedAt: started,
		Usage: st.usage, CostUSD: cost, Path: path,
	}
}

type fileInfo struct {
	path  string
	size  int64
	mtime time.Time
}

// candidates walks YYYY/MM/DD dirs that may hold files newer than since.
func (s *Source) candidates(since time.Time) []fileInfo {
	var out []fileInfo
	years, _ := os.ReadDir(s.root)
	for _, y := range years {
		yi, ok := num(y)
		if !ok {
			continue
		}
		months, _ := os.ReadDir(filepath.Join(s.root, y.Name()))
		for _, m := range months {
			mi, ok := num(m)
			if !ok {
				continue
			}
			days, _ := os.ReadDir(filepath.Join(s.root, y.Name(), m.Name()))
			for _, d := range days {
				di, ok := num(d)
				if !ok {
					continue
				}
				// A day dir cannot hold files modified long before the day
				// itself; the slack covers timezones and midnight-spanning runs.
				day := time.Date(yi, time.Month(mi), di, 0, 0, 0, 0, time.UTC)
				if day.Add(48 * time.Hour).Before(since) {
					continue
				}
				out = append(out, s.dayFiles(filepath.Join(s.root, y.Name(), m.Name(), d.Name()), since)...)
			}
		}
	}
	return out
}

func (s *Source) dayFiles(dir string, since time.Time) []fileInfo {
	ents, _ := os.ReadDir(dir)
	var out []fileInfo
	for _, e := range ents {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "rollout-") || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		fi, err := e.Info()
		if err != nil || fi.ModTime().Before(since) {
			continue
		}
		out = append(out, fileInfo{filepath.Join(dir, e.Name()), fi.Size(), fi.ModTime()})
	}
	return out
}

func num(e fs.DirEntry) (int, bool) {
	if !e.IsDir() {
		return 0, false
	}
	n, err := strconv.Atoi(e.Name())
	return n, err == nil
}

// refresh brings the cache entry for f up to date, parsing only new bytes.
func (s *Source) refresh(f fileInfo) (*entry, error) {
	e := s.cache[f.path]
	if e != nil && e.size == f.size && e.mtime.Equal(f.mtime) {
		return e, nil
	}
	if e == nil || f.size < e.offset {
		e = &entry{st: newFileState()}
	}
	data, err := readFrom(f.path, e.offset, f.size)
	if err != nil {
		return nil, err
	}
	// Only consume complete lines; a partial tail is re-read next time.
	if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
		e.st.feed(data[:i+1])
		e.offset += int64(i + 1)
	}
	e.size, e.mtime = f.size, f.mtime
	s.cache[f.path] = e
	return e, nil
}

func readFrom(path string, off, size int64) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	if _, err := fh.Seek(off, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(fh, size-off))
}
