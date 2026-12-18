// Package filehistory keeps the original content of files changed by built-in
// tools so a user can rewind them. It lives outside project roots, is private
// to one saved session, and never reads or writes project files itself.
package filehistory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/elmissouri16/snow-core/internal/artifact"
	"github.com/elmissouri16/snow-core/internal/tools"
)

const (
	// DirName is the store directory inside the Snow home.
	DirName = "file-history"
	// MaxFileBytes is the largest original that can be rewound.
	MaxFileBytes = 4 << 20
	// maxSessionBytes bounds the originals kept for one session.
	maxSessionBytes = 256 << 20
	maxLogBytes     = 64 << 20
	logName         = "changes.jsonl"
)

// Change is one recorded mutation. It is written before the file changes, so a
// crash can leave a final record that never took effect.
type Change struct {
	Turn   string      `json:"turn"`
	Label  string      `json:"label,omitempty"`
	Rewind bool        `json:"rewind,omitempty"`
	At     int64       `json:"at"`
	Path   string      `json:"path"`
	Before string      `json:"before,omitempty"`
	After  string      `json:"after,omitempty"`
	Blob   string      `json:"blob,omitempty"`
	Bytes  int         `json:"bytes,omitempty"`
	Mode   os.FileMode `json:"mode,omitempty"`
}

// Turn summarizes the recorded changes of one turn or rewind.
type Turn struct {
	ID     string
	Label  string
	At     int64
	Rewind bool
	Files  int
}

// Target is the state one file had before the selected turn.
type Target struct {
	Path   string
	Hash   string // empty when the file did not exist
	Blob   string
	Mode   os.FileMode
	Expect []string // current hashes Snow itself produced
	Reason string   // non-empty when the file cannot be rewound
}

// Plan lists every file a rewind would touch. Revision identifies the history
// it was computed from.
type Plan struct {
	Revision int
	Label    string
	Targets  []Target
}

type turnScope struct {
	session string
	id      string
	label   string
	rewind  bool
}

// Store records changes for the current turn. All methods are concurrency safe.
type Store struct {
	mu    sync.Mutex
	root  *os.Root
	blobs *artifact.LocalStore
	turn  turnScope
	saved map[string]bool // paths whose original this turn already holds
	used  map[string]int  // stored original bytes by session
}

// Open creates or opens the private store directory.
func Open(dir string) (*Store, error) {
	blobs, err := artifact.NewLocalStore(dir, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("file history: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("file history: %w", err), blobs.Close())
	}
	return &Store{root: root, blobs: blobs, used: make(map[string]int)}, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == nil {
		return nil
	}
	err := errors.Join(s.root.Close(), s.blobs.Close())
	s.root = nil
	return err
}

// DeleteSession removes everything kept for one session.
func (s *Store) DeleteSession(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.used, sessionID)
	return s.blobs.DeleteSession(ctx, sessionID)
}

// BeginTurn attributes later changes, including those of subagents, to one
// turn. An empty session disables recording.
func (s *Store) BeginTurn(sessionID, turnID, label string) {
	s.begin(turnScope{session: sessionID, id: turnID, label: label})
}

// BeginRewind attributes restores to their own entry so they can be undone.
func (s *Store) BeginRewind(sessionID, id, label string) {
	s.begin(turnScope{session: sessionID, id: id, label: label, rewind: true})
}

func (s *Store) begin(scope turnScope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn == scope {
		return
	}
	s.turn = scope
	s.saved = make(map[string]bool)
}

// Enabled reports whether changes are currently being recorded.
func (s *Store) Enabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.root != nil && s.turn.session != ""
}

// MaxFileBytes is the largest original Record keeps.
func (s *Store) MaxFileBytes() int { return MaxFileBytes }

// Record saves the original, then appends the change. Only the first original
// of a path per turn is needed: rewinding always targets a turn boundary.
func (s *Store) Record(ctx context.Context, change tools.FileChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == nil || s.turn.session == "" {
		return errors.New("file history: no recordable turn")
	}
	used, err := s.usedLocked(s.turn.session)
	if err != nil {
		return err
	}
	record := Change{Turn: s.turn.id, Label: s.turn.label, Rewind: s.turn.rewind, At: time.Now().UnixMilli(),
		Path: change.Path, Before: change.BeforeHash, After: change.AfterHash, Mode: change.Mode.Perm()}
	if change.Before != nil && !s.saved[change.Path] && len(change.Before) <= MaxFileBytes && used+len(change.Before) <= maxSessionBytes {
		ref, err := s.blobs.SaveText(ctx, s.turn.session, "original", string(change.Before))
		if err != nil {
			return fmt.Errorf("file history: save original: %w", err)
		}
		record.Blob, record.Bytes = ref.ID, ref.Bytes
	}
	if err := s.appendLocked(s.turn.session, record); err != nil {
		return err
	}
	s.used[s.turn.session] = used + record.Bytes
	s.saved[change.Path] = true
	return nil
}

func (s *Store) usedLocked(sessionID string) (int, error) {
	if used, ok := s.used[sessionID]; ok {
		return used, nil
	}
	changes, err := s.readLocked(sessionID)
	if err != nil {
		return 0, err
	}
	used := 0
	for _, change := range changes {
		used += change.Bytes
	}
	return used, nil
}

func (s *Store) appendLocked(sessionID string, record Change) error {
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	dir, err := artifact.OpenNamespace(s.root, sessionID, true)
	if err != nil {
		return fmt.Errorf("file history: %w", err)
	}
	defer dir.Close()
	file, err := openLog(dir, os.O_RDWR|os.O_CREATE|os.O_APPEND)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size()+int64(len(line)) > maxLogBytes {
		return errors.New("file history: change log is full")
	}
	if size := info.Size(); size > 0 {
		// Isolate a record torn by a crash instead of appending to it.
		var last [1]byte
		if _, err := file.ReadAt(last[:], size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("file history: append: %w", err)
	}
	return file.Close()
}

func openLog(dir *os.Root, flag int) (*os.File, error) {
	if info, err := dir.Lstat(logName); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("file history: change log is not a regular file")
	}
	return dir.OpenFile(logName, flag, 0o600)
}

func (s *Store) readLocked(sessionID string) ([]Change, error) {
	if s.root == nil {
		return nil, errors.New("file history: store is closed")
	}
	dir, err := artifact.OpenNamespace(s.root, sessionID, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("file history: %w", err)
	}
	defer dir.Close()
	if info, err := dir.Lstat(logName); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() || info.Size() > maxLogBytes {
		return nil, errors.New("file history: change log is invalid")
	}
	data, err := dir.ReadFile(logName)
	if err != nil {
		return nil, err
	}
	var changes []Change
	for line := range bytes.Lines(data) {
		var change Change
		// A torn line is a change that never reached the file.
		if json.Unmarshal(line, &change) == nil && change.Turn != "" && filepath.IsAbs(change.Path) {
			changes = append(changes, change)
		}
	}
	return changes, nil
}

// Turns lists turns with recorded changes, newest first.
func (s *Store) Turns(sessionID string) ([]Turn, error) {
	s.mu.Lock()
	changes, err := s.readLocked(sessionID)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var turns []Turn
	index := make(map[string]int)
	paths := make(map[[2]string]bool)
	for _, change := range changes {
		i, ok := index[change.Turn]
		if !ok {
			i = len(turns)
			index[change.Turn] = i
			turns = append(turns, Turn{ID: change.Turn, Label: change.Label, At: change.At, Rewind: change.Rewind})
		}
		if key := [2]string{change.Turn, change.Path}; !paths[key] {
			paths[key] = true
			turns[i].Files++
		}
	}
	slices.Reverse(turns)
	return turns, nil
}

// Plan computes the state every file had before turnID began.
func (s *Store) Plan(sessionID, turnID string) (Plan, error) {
	s.mu.Lock()
	changes, err := s.readLocked(sessionID)
	s.mu.Unlock()
	if err != nil {
		return Plan{}, err
	}
	start := slices.IndexFunc(changes, func(change Change) bool { return change.Turn == turnID })
	if start < 0 {
		return Plan{}, errors.New("no recorded file changes for that turn")
	}
	plan := Plan{Revision: len(changes), Label: changes[start].Label}
	index := make(map[string]int)
	known := make(map[string][]string)
	for _, change := range changes[start:] {
		i, ok := index[change.Path]
		if !ok {
			i = len(plan.Targets)
			index[change.Path] = i
			target := Target{Path: change.Path, Hash: change.Before, Blob: change.Blob, Mode: change.Mode}
			if change.Before != "" && change.Blob == "" {
				target.Reason = "the original was too large to keep"
			}
			plan.Targets = append(plan.Targets, target)
			known[change.Path] = []string{change.Before}
		}
		target := &plan.Targets[i]
		if !slices.Contains(known[change.Path], change.Before) && target.Reason == "" {
			target.Reason = "something other than Snow's file tools changed it between edits"
		}
		// The last record may describe a change that was never applied.
		target.Expect = []string{change.After, change.Before}
		known[change.Path] = append(known[change.Path], change.After)
	}
	return plan, nil
}

// Original returns a saved original.
func (s *Store) Original(ctx context.Context, sessionID, blob string) ([]byte, error) {
	text, err := s.blobs.ReadText(ctx, sessionID, blob)
	return []byte(text), err
}
