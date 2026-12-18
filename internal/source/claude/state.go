package claude

import (
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// pendingToolGrace is how long a pending tool call may sit before we assume
// it is blocked on an approval prompt rather than simply running.
const pendingToolGrace = 3 * time.Second

// deriveState maps the tail of a session to a live state. It is pure so it
// can be table-tested. pendingTool is the name of a tool_use without a
// result ("" if none); lastRole/lastStop/textOnly describe the last record.
func deriveState(now, last time.Time, pendingTool, lastRole, lastStop string, textOnly bool) agent.State {
	age := now.Sub(last)
	if age > agent.FinishedAfter {
		return agent.StateFinished
	}
	if pendingTool != "" {
		if age > pendingToolGrace {
			return agent.StateWaiting
		}
		return agent.StateWorking
	}
	if age < agent.WorkingWindow {
		return agent.StateWorking
	}
	if lastRole == "assistant" && (lastStop == "end_turn" || textOnly) {
		return agent.StateIdle
	}
	// Quiet for a while without a clean end of turn (interrupted, or the
	// user spoke last): the agent is not producing output, so call it idle.
	return agent.StateIdle
}
