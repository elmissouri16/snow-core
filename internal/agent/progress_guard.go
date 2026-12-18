package agent

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	// A second look at the same result is free: compaction or a long turn can
	// legitimately cost the model one full re-read. From the third on, the step
	// is stale unless something new happened in it.
	staleCallOccurrence  = 3
	staleStepReminder    = 3
	staleStepFinalNotice = 7
	staleStepLimit       = 10
	// A call that blocks this long is waiting on something, not spinning.
	waitingCallDuration = 5 * time.Second
)

// progressGuard detects turns that cycle through tool calls whose results were
// already seen. Unlike the provider-facing context it is not reduced by
// compaction, so a compact/re-read cycle stays visible. It resets per turn.
type progressGuard struct {
	results    map[[sha256.Size]byte]int
	changes    map[[sha256.Size]byte]int
	stepNew    bool
	stepStale  bool
	staleSteps int
	reminder   string
}

func waitingTool(name string) bool {
	switch name {
	case "process_status", "process_logs", "process_list", "list_agents":
		return true
	default:
		return repeatedToolCallExcluded(name)
	}
}

// observeToolProgress records one dispatched call. out must be the result
// before artifact spilling, whose references differ for identical output.
func (a *Agent) observeToolProgress(name string, args json.RawMessage, out []protocol.ContentBlock, isError bool, elapsed time.Duration) {
	if waitingTool(name) {
		return
	}
	digest := sha256.New()
	for _, part := range []string{name, canonicalToolArguments(args)} {
		_, _ = fmt.Fprintf(digest, "%d:%s", len(part), part)
	}
	for _, block := range out {
		_, _ = fmt.Fprintf(digest, "%s:%d:%s:%d:", block.Type, len(block.Text), block.Text, len(block.Data))
		_, _ = digest.Write([]byte(block.Data))
	}
	key := [sha256.Size]byte(digest.Sum(nil))

	a.mu.Lock()
	defer a.mu.Unlock()
	guard := &a.progress
	if guard.results == nil {
		guard.results = make(map[[sha256.Size]byte]int)
		guard.changes = make(map[[sha256.Size]byte]int)
	}
	seen := guard.results
	fileChange := !isError && (name == "write" || name == "edit")
	if fileChange {
		seen = guard.changes
	}
	seen[key]++
	switch count := seen[key]; {
	case count == 1:
		guard.stepNew = true
		if fileChange {
			// Earlier reads and checks are worth repeating after a new change.
			clear(guard.results)
		}
	case count >= staleCallOccurrence && elapsed < waitingCallDuration:
		guard.stepStale = true
	}
}

// finishProgressStep closes one model step and returns an error once reminders
// have not broken the cycle.
func (a *Agent) finishProgressStep() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	guard := &a.progress
	switch {
	case guard.stepNew:
		guard.staleSteps = 0
		guard.reminder = ""
	case guard.stepStale:
		guard.staleSteps++
		switch guard.staleSteps {
		case staleStepReminder, staleStepFinalNotice:
			guard.reminder = fmt.Sprintf("No progress detected: your last %d steps only repeated earlier tool calls and got the same results. Do not repeat them again. State what you already know, then take a different action, make the change, or finish and say what is blocking you.", guard.staleSteps)
			if guard.staleSteps == staleStepFinalNotice {
				guard.reminder += " This turn will be stopped if the repetition continues."
			}
		}
	}
	guard.stepNew, guard.stepStale = false, false
	if guard.staleSteps >= staleStepLimit {
		return fmt.Errorf("agent: stopped after %d steps with no progress: the same tool calls kept returning the same results; send a message to continue", guard.staleSteps)
	}
	return nil
}
