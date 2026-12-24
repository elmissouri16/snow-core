package agent

import (
	"context"
	"errors"
	"strings"

	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// FileHistory records built-in file changes under the current root turn.
type FileHistory interface {
	BeginTurn(sessionID, turnID, label string)
	Enabled() bool
	MaxFileBytes() int
	Record(context.Context, tools.FileChange) error
}

const maxFileHistoryLabelRunes = 80

// beginFileHistoryTurn starts attribution for one root turn. Ephemeral sessions
// have no path and keep nothing on disk.
func (a *Agent) beginFileHistoryTurn(label string) {
	if a.opts.FileHistory == nil || a.opts.Identity != nil {
		return
	}
	a.mu.RLock()
	store, turnID := a.opts.Session, a.turnID
	a.mu.RUnlock()
	sessionID := ""
	if store != nil && store.Path() != "" {
		sessionID = store.ID()
	}
	label = strings.Join(strings.Fields(label), " ")
	if runes := []rune(label); len(runes) > maxFileHistoryLabelRunes {
		label = string(runes[:maxFileHistoryLabelRunes-1]) + "…"
	}
	a.opts.FileHistory.BeginTurn(sessionID, turnID, label)
}

func (h *progressHost) FileChangeLimit() int {
	if history := h.agent.opts.FileHistory; history != nil && history.Enabled() {
		return history.MaxFileBytes()
	}
	return 0
}

func (h *progressHost) RecordFileChange(ctx context.Context, change tools.FileChange) error {
	return h.agent.opts.FileHistory.Record(ctx, change)
}

// FileRewindReadyAdmitted reports whether project files may be rewound. The
// caller owns turn admission.
func (a *Agent) FileRewindReadyAdmitted() error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.closed || a.running || a.autoRunning || a.goalRun != nil {
		return errors.New("wait for the current turn to finish")
	}
	return nil
}

// NoteFilesRewound tells the model with its next request that earlier edits in
// its context no longer match the files.
func (a *Agent) NoteFilesRewound(note string) {
	a.mu.Lock()
	a.rewindNote = note
	a.mu.Unlock()
}

// oneTimeContext returns reminders that stay pending until a request carrying
// them reaches the provider, so a retried request repeats them.
func (a *Agent) oneTimeContext() []protocol.InternalContextFragment {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var fragments []protocol.InternalContextFragment
	if a.rewindNote != "" {
		fragments = append(fragments, protocol.InternalContextFragment{Source: "file-rewind", Text: a.rewindNote})
	}
	if a.finish.pending {
		fragments = append(fragments, protocol.InternalContextFragment{Source: "finish-check", Text: finishCheckText})
	}
	if a.finish.cutOff {
		fragments = append(fragments, protocol.InternalContextFragment{Source: "length-limit", Text: lengthContinueText})
	}
	if a.finish.nudge {
		fragments = append(fragments, protocol.InternalContextFragment{Source: "empty-answer", Text: emptyAnswerText})
	}
	if update, ok := a.environmentUpdateLocked(); ok {
		fragments = append(fragments, update)
	}
	return append(fragments, a.pendingInstructions...)
}

func (a *Agent) oneTimeContextDelivered() {
	a.mu.Lock()
	a.rewindNote = ""
	a.finish.pending = false
	a.finish.cutOff = false
	a.finish.nudge = false
	a.pendingInstructions = nil
	a.mu.Unlock()
}
