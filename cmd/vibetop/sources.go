package main

import (
	"os"
	"path/filepath"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/source/claude"
	"github.com/YusufDrymz/vibetop/internal/source/codex"
	"github.com/YusufDrymz/vibetop/internal/source/gemini"
)

// sources builds the real session sources rooted in the user's home directory.
func sources() []agent.Source {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []agent.Source{
		claude.New(filepath.Join(home, ".claude", "projects")),
		codex.New(filepath.Join(home, ".codex", "sessions")),
		gemini.New(filepath.Join(home, ".gemini", "tmp")),
	}
}
