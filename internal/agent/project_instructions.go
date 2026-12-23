package agent

import (
	"encoding/json"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// NestedInstruction is a subdirectory's instruction file.
type NestedInstruction struct {
	Path    string
	Content string
}

// noteNestedInstructions queues the instructions of a directory the first time a
// file tool works in it. They ride along with the next request and stay in
// history until compaction, after which they are delivered again.
func (a *Agent) noteNestedInstructions(tool string, args json.RawMessage, isError bool) {
	load := a.opts.NestedInstructions
	if load == nil || isError || tool != "read" && tool != "write" && tool != "edit" {
		return
	}
	var input struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(args, &input) != nil {
		return
	}
	found := load(input.Path)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, file := range found {
		if a.seenInstructions[file.Path] {
			continue
		}
		if a.seenInstructions == nil {
			a.seenInstructions = make(map[string]bool)
		}
		a.seenInstructions[file.Path] = true
		a.pendingInstructions = append(a.pendingInstructions, protocol.InternalContextFragment{
			Source: "project-instructions",
			Text:   "Instructions from " + file.Path + " apply to files in its directory:\n\n" + file.Content,
		})
	}
}

// forgetNestedInstructionsLocked lets instructions that left the context be
// delivered again. a.mu must be held.
func (a *Agent) forgetNestedInstructionsLocked() {
	a.seenInstructions = nil
}
