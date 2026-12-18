package gemini

import (
	"time"

	"github.com/YusufDrymz/vibetop/internal/agent"
)

// deriveState maps a parsed session to a live State. pendingTool is the name
// of a tool call awaiting approval ("" if none); turnOpen is true when the
// last message is the user's or a gemini message with tool calls, i.e. the
// model still owes a reply.
func deriveState(pendingTool string, turnOpen bool, last, now time.Time) agent.State {
	age := now.Sub(last)
	switch {
	case age > agent.FinishedAfter:
		return agent.StateFinished
	case pendingTool != "":
		return agent.StateWaiting
	case age < agent.WorkingWindow:
		return agent.StateWorking
	case !turnOpen:
		return agent.StateIdle
	default:
		return agent.StateWorking
	}
}
