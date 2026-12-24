package agent

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Request state is what shapes the bytes of a provider request beyond the
// history itself. It is stored on the session branch, because a process that
// resumes the session must send the same bytes to keep the prompt cache.
const (
	loadedToolsMeta      = "loaded_tools_v1"
	shortenedResultsMeta = "shortened_results_v1"
	environmentMeta      = "environment_v1"
)

const environmentSource = "environment"

// environmentState is the Environment text the system prompt keeps, and the one
// the model was last told about.
type environmentState struct {
	Pinned string `json:"pinned"`
	Told   string `json:"told"`
}

func branchStateEntries(st session.Store) []session.Entry {
	keys := []string{loadedToolsMeta, shortenedResultsMeta, environmentMeta}
	if state, ok := st.(session.BranchStateStore); ok {
		if entries, err := state.BranchStateEntries(keys, nil); err == nil {
			return entries
		}
	}
	if store, ok := st.(session.BranchEntryStore); ok {
		if entries, err := store.BranchEntries(); err == nil {
			return entries
		}
	}
	return nil
}

// restoreRequestStateLocked replaces the request state with what the active
// branch of st recorded. The caller holds a.mu or owns an unshared Agent.
func (a *Agent) restoreRequestStateLocked(st session.Store) {
	a.loadedDeferred, a.squeezed, a.environment, a.stateUnsaved = nil, nil, environmentState{}, nil
	for _, entry := range branchStateEntries(st) {
		if entry.Type != session.EntryMeta {
			continue
		}
		// Each record is complete, so the newest one wins. A damaged record
		// only costs a prompt-cache miss.
		switch entry.Key {
		case loadedToolsMeta:
			var names []string
			if json.Unmarshal([]byte(entry.Value), &names) == nil {
				a.loadedDeferred = names[:min(len(names), maxLoadedDeferredTools)]
			}
		case shortenedResultsMeta:
			var ids []string
			if json.Unmarshal([]byte(entry.Value), &ids) == nil {
				a.squeezed = make(map[string]bool, len(ids))
				for _, id := range ids {
					a.squeezed[id] = true
				}
			}
		case environmentMeta:
			var state environmentState
			if json.Unmarshal([]byte(entry.Value), &state) == nil {
				a.environment = state
			}
		}
	}
}

// markRequestStateLocked queues one value to be recorded. The caller holds a.mu.
func (a *Agent) markRequestStateLocked(key string) {
	if a.stateUnsaved == nil {
		a.stateUnsaved = make(map[string]bool)
	}
	a.stateUnsaved[key] = true
}

// requestStateEntries returns the queued records, chained from parent, and the
// entry the reply should follow. They are written in one batch with the reply,
// so the branch tip stays a message. A reply that carried an environment update
// also records that the model has been told.
func (a *Agent) requestStateEntries(parent string, sent []protocol.InternalContextFragment) ([]session.Entry, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if slices.ContainsFunc(sent, func(f protocol.InternalContextFragment) bool { return f.Source == environmentSource }) {
		a.environment.Told = a.opts.Environment
		a.markRequestStateLocked(environmentMeta)
	}
	var entries []session.Entry
	for _, key := range slices.Sorted(maps.Keys(a.stateUnsaved)) {
		var value any
		switch key {
		case loadedToolsMeta:
			value = a.loadedDeferred
		case shortenedResultsMeta:
			value = slices.Sorted(maps.Keys(a.squeezed))
		case environmentMeta:
			value = a.environment
		}
		data, err := json.Marshal(value)
		if err != nil {
			continue // only costs a prompt-cache miss after a resume
		}
		id := newID()
		entries = append(entries, session.Entry{Type: session.EntryMeta, ID: id, ParentID: parent, Key: key, Value: string(data)})
		parent = id
	}
	a.stateUnsaved = nil
	return entries, parent
}

func firstLineOf(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// pinEnvironment keeps this process's Environment text for the session, when
// none is kept yet or the kept one is for another directory.
func (a *Agent) pinEnvironment() {
	current := a.opts.Environment
	a.mu.Lock()
	defer a.mu.Unlock()
	keep := a.environment.Pinned != "" && firstLineOf(a.environment.Pinned) == firstLineOf(current)
	if current == "" || keep {
		return
	}
	a.environment = environmentState{Pinned: current, Told: current}
	a.markRequestStateLocked(environmentMeta)
}

// repinEnvironment adopts the current Environment text after compaction, which
// loses the cached history anyway and may summarize away an earlier update.
func (a *Agent) repinEnvironment() {
	current := a.opts.Environment
	a.mu.Lock()
	defer a.mu.Unlock()
	if current == "" || a.environment == (environmentState{Pinned: current, Told: current}) {
		return
	}
	a.environment = environmentState{Pinned: current, Told: current}
	a.markRequestStateLocked(environmentMeta)
}

const environmentUpdateText = "The facts in the Environment section of the system prompt have changed since this session started. They are now:\n"

// environmentUpdateLocked returns the reminder for facts that differ from what
// the model was told. The caller holds a.mu.
func (a *Agent) environmentUpdateLocked() (protocol.InternalContextFragment, bool) {
	current := a.opts.Environment
	if current == "" || a.environment.Told == "" || a.environment.Told == current {
		return protocol.InternalContextFragment{}, false
	}
	return protocol.InternalContextFragment{Source: environmentSource, Text: environmentUpdateText + current}, true
}

// systemBaseLocked is the configured system prompt with the session's kept
// Environment text in place of this process's. The caller holds a.mu.
func (a *Agent) systemBaseLocked() string {
	base, current, pinned := a.opts.SystemPrompt, a.opts.Environment, a.environment.Pinned
	if current == "" || pinned == "" || pinned == current || firstLineOf(pinned) != firstLineOf(current) {
		return base
	}
	return strings.Replace(base, current, pinned, 1)
}
