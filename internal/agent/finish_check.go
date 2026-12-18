package agent

import (
	"strings"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const finishCheckText = "You are about to finish, but no command has succeeded since your last file change. Compare the work with every requirement in the user's request. Run the most relevant check available (tests, a build, or the changed code itself) and fix anything that fails. If no check applies, say why in one sentence. Then give your complete final answer without mentioning this reminder."

// finishCheck tracks whether a turn's file changes were followed by a
// successful command. It asks at most once per user instruction.
type finishCheck struct {
	unverified bool
	asked      bool
	pending    bool
}

func (a *Agent) observeFinishCheck(name string, out []protocol.ContentBlock, isError bool) {
	if isError {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch name {
	case "write", "edit":
		a.finish.unverified = true
	case "bash":
		// Bash reports a failed command as ordinary output with this prefix.
		if len(out) == 0 || !strings.HasPrefix(out[0].Text, "exit code ") {
			a.finish.unverified = false
		}
	}
}

// requestFinishCheck reports whether a natural stop should instead continue
// with one verification reminder.
func (a *Agent) requestFinishCheck() bool {
	if !a.opts.FinishCheck || a.opts.Identity != nil {
		return false
	}
	if _, ok := a.opts.Registry.Get("bash"); !ok {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.turnMode == protocol.ModePlan || !a.finish.unverified || a.finish.asked {
		return false
	}
	a.finish.asked, a.finish.pending = true, true
	return true
}

func (a *Agent) takeFinishCheck() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	pending := a.finish.pending
	a.finish.pending = false
	return pending
}
