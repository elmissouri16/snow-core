package agent

import "github.com/elmissouri16/snow-core/pkg/protocol"

const (
	maxEmptyAnswerRetries = 2
	emptyAnswerText       = "Your previous response had no answer and no tool call. Continue the task: call a tool, or reply with your answer."
	emptyAnswerMessage    = "the model returned an empty response"
)

// noteAnswer records a response that gave neither an answer nor a tool call
// although the turn looks unfinished: it reasoned first, or it directly follows
// tool calls made without a word of text. Other blank replies are a normal way
// to end a turn, for example after finishing a goal.
func (a *Agent) noteAnswer(blocks []protocol.ContentBlock, calls map[string]protocol.ContentBlock, thought bool) {
	visible := false
	for _, block := range blocks {
		if (block.Type == protocol.BlockText || block.Type == protocol.BlockPlan) && block.Text != "" {
			visible = true
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	empty := !visible && len(calls) == 0
	a.finish.empty = empty && thought
	a.finish.silent = empty && !thought && a.finish.silentTools
	if len(calls) == 0 {
		a.finish.silentTools = false
		return
	}
	a.finish.silentTools = !visible
	for _, call := range calls {
		// A goal turn may legitimately end on its bookkeeping.
		if call.Name == "get_goal" || call.Name == "create_goal" || call.Name == "update_goal" {
			a.finish.silentTools = false
		}
	}
}

// requestEmptyRetry reports whether an empty response should be asked again,
// and whether the retries for one are used up.
func (a *Agent) requestEmptyRetry() (retry, exhausted bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A blank reply without reasoning may be deliberate, so it is asked about
	// once and never reported as an error.
	if a.finish.silent && !a.finish.silentAsked {
		a.finish.silentAsked, a.finish.nudge = true, true
		return true, false
	}
	if !a.finish.empty {
		return false, false
	}
	if a.finish.emptyRetries >= maxEmptyAnswerRetries {
		return false, true
	}
	a.finish.emptyRetries++
	a.finish.nudge = true
	return true, false
}
