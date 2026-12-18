// Package notify sends desktop notifications when agent sessions need attention.
package notify

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

const timeout = 3 * time.Second

// Transitions returns the sessions that just entered StateWaiting. When first
// is true (initial scan) nothing is returned so startup does not burst.
func Transitions(prev map[string]agent.State, curr []agent.Session, first bool) []agent.Session {
	if first {
		return nil
	}
	var out []agent.Session
	for _, s := range curr {
		if s.State == agent.StateWaiting && prev[s.ID] != agent.StateWaiting {
			out = append(out, s)
		}
	}
	return out
}

// Body builds the notification text for a waiting session.
func Body(s agent.Session) string {
	project := filepath.Base(s.Cwd)
	if s.Cwd == "" || project == "." || project == "/" {
		project = "session"
	}
	if s.PendingTool == "" {
		return fmt.Sprintf("%s · %s is waiting for you", project, s.Kind)
	}
	return fmt.Sprintf("%s · %s wants to run %s", project, s.Kind, s.PendingTool)
}

// escapeAppleScript escapes a string for use inside an AppleScript string literal.
func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

func appleScript(title, body string) string {
	return fmt.Sprintf(`display notification "%s" with title "%s"`, escapeAppleScript(body), escapeAppleScript(title))
}

// Send shows a desktop notification. It is a no-op on unsupported platforms or
// when the notification tool is missing. Blocks up to 3s; call from a tea.Cmd.
func Send(title, body string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		path, err := exec.LookPath("osascript")
		if err != nil {
			return nil
		}
		return exec.CommandContext(ctx, path, "-e", appleScript(title, body)).Run()
	case "linux":
		path, err := exec.LookPath("notify-send")
		if err != nil {
			return nil
		}
		return exec.CommandContext(ctx, path, "--", title, body).Run()
	}
	return nil
}
