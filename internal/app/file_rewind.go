package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elmissouri16/snow-core/internal/filehistory"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/internal/tools/builtin"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const maxRewindNotePaths = 50

// rewindItem is one planned file plus the state found on disk.
type rewindItem struct {
	target  filehistory.Target
	current string
	file    protocol.RPCFileRewindFile
}

// rewindSessionAdmitted returns the saved session whose files may be rewound.
func (a *App) rewindSessionAdmitted(sessionID string) (string, error) {
	if err := a.Agent.FileRewindReadyAdmitted(); err != nil {
		return "", err
	}
	if a.Subagents != nil && a.Subagents.HasActive() {
		return "", errors.New("wait for active subagents to finish")
	}
	id, path, _, err := a.Agent.SessionIdentityAdmitted()
	if err != nil {
		return "", err
	}
	if sessionID != "" && sessionID != id {
		return "", errors.New("the active session changed")
	}
	if path == "" {
		return "", errors.New("file rewind needs a saved session")
	}
	return id, nil
}

// FileRewindTurns lists turns whose file changes can be reviewed, newest first.
// An empty session ID selects the active session.
func (a *App) FileRewindTurns(ctx context.Context, p protocol.RPCFileRewindListParams) (result protocol.RPCFileRewindList, err error) {
	unlock, err := a.Agent.LockAdmissionContext(ctx)
	if err != nil {
		return result, err
	}
	defer unlock()
	id, err := a.rewindSessionAdmitted(p.SessionID)
	if err != nil {
		return result, err
	}
	turns, err := a.fileHistory.Turns(id)
	if err != nil {
		return result, err
	}
	result = protocol.RPCFileRewindList{SessionID: id, Turns: []protocol.RPCFileRewindTurn{}, Truncated: len(turns) > protocol.RPCFileRewindMaxTurns}
	for _, turn := range turns[:min(len(turns), protocol.RPCFileRewindMaxTurns)] {
		result.Turns = append(result.Turns, protocol.RPCFileRewindTurn{TurnID: turn.ID, Label: turn.Label, ChangedAt: turn.At, Rewind: turn.Rewind, Files: turn.Files})
	}
	return result, nil
}

// PreviewFileRewind reports what restoring the files to their state before a
// turn would do, without changing anything.
func (a *App) PreviewFileRewind(ctx context.Context, p protocol.RPCFileRewindPreviewParams) (result protocol.RPCFileRewindResult, err error) {
	unlock, err := a.Agent.LockAdmissionContext(ctx)
	if err != nil {
		return result, err
	}
	defer unlock()
	id, err := a.rewindSessionAdmitted(p.SessionID)
	if err != nil {
		return result, err
	}
	plan, err := a.fileHistory.Plan(id, p.TurnID)
	if err != nil {
		return result, err
	}
	guard := builtin.NewPathGuard([]string{a.cwd}, a.cwd)
	defer guard.Close()
	items, err := a.inspectRewind(ctx, guard, plan)
	if err != nil {
		return result, err
	}
	return rewindResult(id, p.TurnID, plan, items), nil
}

// CommitFileRewind restores every file that still has the content Snow left in
// it. Other files are reported and kept. The rewind is recorded as its own
// entry, so it can be rewound too.
func (a *App) CommitFileRewind(ctx context.Context, p protocol.RPCFileRewindCommitParams) (result protocol.RPCFileRewindResult, err error) {
	unlock, err := a.Agent.LockAdmissionContext(ctx)
	if err != nil {
		return result, err
	}
	defer unlock()
	id, err := a.rewindSessionAdmitted(p.SessionID)
	if err != nil {
		return result, err
	}
	plan, err := a.fileHistory.Plan(id, p.TurnID)
	if err != nil {
		return result, err
	}
	if plan.Revision != p.Revision {
		return result, errors.New("file history changed since the preview; review it again")
	}
	guard := builtin.NewPathGuard([]string{a.cwd}, a.cwd)
	defer guard.Close()
	items, err := a.inspectRewind(ctx, guard, plan)
	if err != nil {
		return result, err
	}
	a.fileHistory.BeginRewind(id, "rewind-"+rand.Text(), plan.Label)
	// Nothing outside this rewind may be attributed to it.
	defer a.fileHistory.BeginTurn("", "", "")
	record := func(change tools.FileChange) error { return a.fileHistory.Record(ctx, change) }
	var restored []string
	for i := range items {
		item := &items[i]
		if !item.file.Action.Changes() {
			continue
		}
		request := builtin.RestoreRequest{Path: item.target.Path, Expect: item.current, Mode: item.target.Mode, Remove: item.target.Hash == ""}
		var restoreErr error
		if !request.Remove {
			request.Content, restoreErr = a.fileHistory.Original(ctx, id, item.target.Blob)
		}
		if restoreErr == nil {
			restoreErr = builtin.RestoreFile(ctx, guard, request, filehistory.MaxFileBytes, record)
		}
		if restoreErr != nil {
			item.file.Action, item.file.Reason = protocol.FileRewindSkip, restoreErr.Error()
			continue
		}
		restored = append(restored, item.file.Path)
	}
	if len(restored) > 0 {
		a.Agent.NoteFilesRewound(rewindNote(restored))
	}
	result = rewindResult(id, p.TurnID, plan, items)
	result.Committed = true
	return result, nil
}

func (a *App) inspectRewind(ctx context.Context, guard *builtin.PathGuard, plan filehistory.Plan) ([]rewindItem, error) {
	items := make([]rewindItem, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item := rewindItem{target: target, file: protocol.RPCFileRewindFile{Path: target.Path, Reason: target.Reason}}
		if rel, err := filepath.Rel(guard.CWD(), target.Path); err == nil && filepath.IsLocal(rel) {
			item.file.Path = filepath.ToSlash(rel)
		}
		current, err := builtin.FileHash(ctx, guard, target.Path)
		item.current = current
		switch {
		case err != nil:
			item.file.Action, item.file.Reason = protocol.FileRewindSkip, err.Error()
		case current == target.Hash:
			item.file.Action, item.file.Reason = protocol.FileRewindUnchanged, ""
		case target.Reason != "":
			item.file.Action = protocol.FileRewindSkip
		case !slices.Contains(target.Expect, current):
			item.file.Action, item.file.Reason = protocol.FileRewindSkip, builtin.ErrFileChanged.Error()
		case target.Hash == "":
			item.file.Action = protocol.FileRewindRemove
		case current == "":
			item.file.Action = protocol.FileRewindRecreate
		default:
			item.file.Action = protocol.FileRewindRestore
		}
		items = append(items, item)
	}
	return items, nil
}

func rewindResult(sessionID, turnID string, plan filehistory.Plan, items []rewindItem) protocol.RPCFileRewindResult {
	result := protocol.RPCFileRewindResult{SessionID: sessionID, TurnID: turnID, Label: plan.Label, Revision: plan.Revision, Files: make([]protocol.RPCFileRewindFile, 0, len(items))}
	for _, item := range items {
		result.Files = append(result.Files, item.file)
	}
	return result
}

func rewindNote(paths []string) string {
	listed := paths[:min(len(paths), maxRewindNotePaths)]
	note := "The user rewound files to their state before an earlier turn. Edits you made to them since then are gone. Read a file again before relying on its content. Rewound files:\n- " + strings.Join(listed, "\n- ")
	if extra := len(paths) - len(listed); extra > 0 {
		note += fmt.Sprintf("\n- and %d more", extra)
	}
	return note
}
