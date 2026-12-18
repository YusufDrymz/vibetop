// Command vibetop is htop for AI coding agents.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YusufDrymz/vibetop/internal/agent"
	"github.com/YusufDrymz/vibetop/internal/tui"
)

var version = "dev"

func main() {
	demo := flag.Bool("demo", false, "run with fake sessions (for screenshots and recordings)")
	since := flag.Duration("since", 24*time.Hour, "only show sessions active within this duration")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("vibetop", version)
		return
	}

	var srcs []agent.Source
	if *demo {
		srcs = []agent.Source{tui.NewDemo(time.Now())}
	} else {
		srcs = sources()
	}

	p := tea.NewProgram(tui.New(srcs, *since), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "vibetop:", err)
		os.Exit(1)
	}
}
