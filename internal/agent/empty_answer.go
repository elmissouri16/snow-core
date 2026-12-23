package agent

import "github.com/elmissouri16/snow-core/pkg/protocol"

const (
	maxEmptyAnswerRetries = 2
	emptyAnswerText       = "Your previous response had no answer and no tool call. Continue the task: call a tool, or reply with your answer."
	emptyAnswerMessage    = "the model returned an empty response"
)

// noteAnswer records a response that reasoned and then gave neither an answer
// nor a tool call, which means the turn stopped midway. A plain blank reply is
// a normal way to end a turn, for example after finishing a goal.
func (a *Agent) noteAnswer(blocks []protocol.ContentBlock, toolCalls int, thought bool) {
	empty := thought && toolCalls == 0
	for _, block := range blocks {
		if (block.Type == protocol.BlockText || block.Type == protocol.BlockPlan) && block.Text != "" {
			empty = false
		}
	}
	a.mu.Lock()
	a.finish.empty = empty
	a.mu.Unlock()
}

// requestEmptyRetry reports whether an empty response should be asked again,
// and whether the retries for one are used up.
func (a *Agent) requestEmptyRetry() (retry, exhausted bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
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
