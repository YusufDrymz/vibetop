package codex

import (
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// pendingGrace is how long a tool call may stay unanswered before we assume
// it is blocked on an approval prompt rather than just running.
const pendingGrace = 3 * time.Second

// deriveState maps the parsed activity of a session to a live State.
// pendingTool is the name of an unanswered tool call ("" if none).
func deriveState(pendingTool string, turnOpen bool, last, now time.Time) agent.State {
	age := now.Sub(last)
	switch {
	case age > agent.FinishedAfter:
		return agent.StateFinished
	case pendingTool != "" && age > pendingGrace:
		return agent.StateWaiting
	case age < agent.WorkingWindow:
		return agent.StateWorking
	case !turnOpen:
		return agent.StateIdle
	default:
		// Turn still open but quiet: the model is thinking.
		return agent.StateWorking
	}
}
