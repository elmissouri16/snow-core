package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/filehistory"
	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

type rewindCall struct {
	tool string
	args map[string]any
}

// rewindProvider plays queued tool calls, then ends the turn.
type rewindProvider struct {
	provider.Provider
	calls []rewindCall
	sent  int
	last  protocol.ChatRequest
}

type rewindStream struct{ events []protocol.StreamEvent }

func (s *rewindStream) Next(context.Context) (protocol.StreamEvent, error) {
	event := s.events[0]
	s.events = s.events[1:]
	return event, nil
}
func (s *rewindStream) Close() error { return nil }

func (p *rewindProvider) Chat(_ context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	p.last = req
	if len(p.calls) == 0 {
		return &rewindStream{[]protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "done"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}}, nil
	}
	call := p.calls[0]
	p.calls = p.calls[1:]
	p.sent++
	raw, err := json.Marshal(call.args)
	if err != nil {
		return nil, err
	}
	return &rewindStream{[]protocol.StreamEvent{
		{Type: protocol.EvStreamToolCallDone, ToolCallID: fmt.Sprintf("call-%d", p.sent), ToolName: call.tool, Arguments: raw},
		{Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse},
	}}, nil
}

type rewindFixture struct {
	t        *testing.T
	app      *App
	provider *rewindProvider
	dir      string
}

func newRewindFixture(t *testing.T) *rewindFixture {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SNOW_HOME", filepath.Join(dir, "home"))
	t.Setenv("SNOW_SESSIONS_DIR", filepath.Join(dir, "sessions"))
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &rewindFixture{t: t, dir: project}
	f.open("")
	t.Cleanup(func() { _ = f.app.Close() })
	return f
}

func (f *rewindFixture) open(path string) {
	f.t.Helper()
	a, err := New(f.t.Context(), Options{Provider: "fake", Permission: "allow", CWD: f.dir, SessionPath: path})
	if err != nil {
		f.t.Fatal(err)
	}
	f.app, f.provider = a, &rewindProvider{Provider: a.Provider}
	if err := a.Agent.SetProvider(f.provider); err != nil {
		f.t.Fatal(err)
	}
}

func (f *rewindFixture) turn(prompt string, calls ...rewindCall) {
	f.t.Helper()
	f.provider.calls = calls
	if err := f.app.Agent.Prompt(f.t.Context(), prompt); err != nil {
		f.t.Fatal(err)
	}
}

func (f *rewindFixture) put(name, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// want checks file contents; "<absent>" means the file must not exist.
func (f *rewindFixture) want(files map[string]string) {
	f.t.Helper()
	for name, content := range files {
		data, err := os.ReadFile(filepath.Join(f.dir, name))
		got := string(data)
		if os.IsNotExist(err) {
			got = "<absent>"
		} else if err != nil {
			f.t.Fatal(err)
		}
		if got != content {
			f.t.Errorf("%s = %q, want %q", name, got, content)
		}
	}
}

func (f *rewindFixture) turns() []protocol.RPCFileRewindTurn {
	f.t.Helper()
	list, err := f.app.FileRewindTurns(f.t.Context(), protocol.RPCFileRewindListParams{})
	if err != nil {
		f.t.Fatal(err)
	}
	return list.Turns
}

// rewind previews then commits, and checks both report the same actions.
func (f *rewindFixture) rewind(turnID string) map[string]protocol.RPCFileRewindFile {
	f.t.Helper()
	preview, err := f.app.PreviewFileRewind(f.t.Context(), protocol.RPCFileRewindPreviewParams{TurnID: turnID})
	if err != nil {
		f.t.Fatal(err)
	}
	result, err := f.app.CommitFileRewind(f.t.Context(), protocol.RPCFileRewindCommitParams{SessionID: preview.SessionID, TurnID: turnID, Revision: preview.Revision})
	if err != nil {
		f.t.Fatal(err)
	}
	if preview.Committed || !result.Committed || fmt.Sprint(preview.Files) != fmt.Sprint(result.Files) {
		f.t.Fatalf("preview %+v differs from result %+v", preview, result)
	}
	files := make(map[string]protocol.RPCFileRewindFile)
	for _, file := range result.Files {
		files[file.Path] = file
	}
	return files
}

func writeCall(path, content string) rewindCall {
	return rewindCall{"write", map[string]any{"path": path, "content": content}}
}
func editCall(path, from, to string) rewindCall {
	return rewindCall{"edit", map[string]any{"path": path, "old_str": from, "new_str": to}}
}

func TestFileRewindRestoresEarlierTurnsAndCanBeUndone(t *testing.T) {
	f := newRewindFixture(t)
	f.put("a.txt", "one")
	f.put("empty.txt", "")
	if err := os.Chmod(filepath.Join(f.dir, "a.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.turn("first   change\nplease", editCall("a.txt", "one", "two"), writeCall("sub/new.txt", "fresh"), writeCall("empty.txt", "full"))
	f.turn("only talk")
	f.turn("second", editCall("a.txt", "two", "three"), editCall("a.txt", "three", "four"))
	after := map[string]string{"a.txt": "four", "sub/new.txt": "fresh", "empty.txt": "full"}
	f.want(after)

	turns := f.turns()
	if len(turns) != 2 || turns[0].Label != "second" || turns[0].Files != 1 || turns[1].Label != "first change please" || turns[1].Files != 3 {
		t.Fatalf("turns = %+v", turns)
	}

	f.rewind(turns[0].TurnID)
	f.want(map[string]string{"a.txt": "two", "sub/new.txt": "fresh", "empty.txt": "full"})

	// History must survive a restart, and rewinding across an earlier rewind
	// must still reach the original state.
	path := f.app.Session.Path()
	if err := f.app.Close(); err != nil {
		t.Fatal(err)
	}
	f.open(path)
	files := f.rewind(turns[1].TurnID)
	f.want(map[string]string{"a.txt": "one", "sub/new.txt": "<absent>", "empty.txt": ""})
	if files["sub/new.txt"].Action != protocol.FileRewindRemove {
		t.Fatalf("files = %+v", files)
	}
	if info, err := os.Stat(filepath.Join(f.dir, "a.txt")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v err = %v", info.Mode(), err)
	}

	// Undo both rewinds: back to the state before the first one.
	turns = f.turns()
	if len(turns) != 4 || !turns[0].Rewind || !turns[1].Rewind {
		t.Fatalf("turns after rewinds = %+v", turns)
	}
	files = f.rewind(turns[1].TurnID)
	f.want(after)
	if files["sub/new.txt"].Action != protocol.FileRewindRecreate {
		t.Fatalf("files = %+v", files)
	}

	// The model is told once that its edits are gone.
	f.turn("continue")
	seen := 0
	for _, fragment := range f.provider.last.InternalContext {
		if fragment.Source == "file-rewind" && strings.Contains(fragment.Text, "- a.txt") {
			seen++
		}
	}
	f.turn("again")
	for _, fragment := range f.provider.last.InternalContext {
		if fragment.Source == "file-rewind" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("rewind note delivered %d times", seen)
	}
}

func TestFileRewindNeverOverwritesOtherChanges(t *testing.T) {
	f := newRewindFixture(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"edited-after", "between", "link", "inner-link", "deleted", "ok"} {
		f.put(name, "old")
	}
	f.put("big", strings.Repeat("x", filehistory.MaxFileBytes+1))
	f.turn("work",
		writeCall("edited-after", "new"), writeCall("created-then-edited", "new"), writeCall("between", "mid"),
		writeCall("link", "new"), writeCall("inner-link", "new"), writeCall("deleted", "new"), writeCall("ok", "new"), writeCall("big", "small"))
	f.put("between", "mine")
	f.turn("more", editCall("between", "mine", "mine and Snow"))

	f.put("edited-after", "my edit")
	f.put("created-then-edited", "my edit")
	f.put("mine.txt", "new")
	for name, replace := range map[string]func(string) error{
		"link": func(path string) error { return os.Symlink(outside, path) },
		// Same content as Snow's edit, but the name now leads to another file.
		"inner-link": func(path string) error { return os.Symlink("mine.txt", path) },
		"deleted":    func(string) error { return nil },
	} {
		path := filepath.Join(f.dir, name)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := replace(path); err != nil {
			t.Fatal(err)
		}
	}

	turns := f.turns()
	files := f.rewind(turns[len(turns)-1].TurnID)
	f.want(map[string]string{"edited-after": "my edit", "created-then-edited": "my edit", "between": "mine and Snow", "link": "new", "inner-link": "new", "mine.txt": "new", "deleted": "<absent>", "ok": "old", "big": "small"})
	if data, _ := os.ReadFile(outside); string(data) != "new" {
		t.Fatalf("rewind followed a symlink out of the project: %q", data)
	}
	for name, file := range files {
		if want := name != "ok"; (file.Action == protocol.FileRewindSkip && file.Reason != "") != want {
			t.Errorf("%s: %+v", name, file)
		}
	}
	if len(files) != 8 {
		t.Fatalf("files = %+v", files)
	}
}

func TestFileRewindIgnoresARecordedChangeThatNeverHappened(t *testing.T) {
	f := newRewindFixture(t)
	f.put("a.txt", "one")
	f.turn("work", editCall("a.txt", "one", "two"))
	// A crash after recording but before the rename, plus a torn final line.
	logs, err := filepath.Glob(filepath.Join(config.GlobalDir(), filehistory.DirName, "session-*", "changes.jsonl"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("logs = %v err = %v", logs, err)
	}
	log, err := os.ReadFile(logs[0])
	if err != nil {
		t.Fatal(err)
	}
	f.put("a.txt", "one")
	if err := os.WriteFile(logs[0], append(log, `{"turn":"torn","path":"/x`...), 0o600); err != nil {
		t.Fatal(err)
	}
	f.turn("retry", editCall("a.txt", "one", "three"))
	turns := f.turns()
	if len(turns) != 2 {
		t.Fatalf("turns = %+v", turns)
	}
	f.rewind(turns[1].TurnID)
	f.want(map[string]string{"a.txt": "one"})
}

func TestFileRewindRejectsStalePreviewAndEphemeralSessions(t *testing.T) {
	f := newRewindFixture(t)
	f.put("a.txt", "one")
	f.turn("work", editCall("a.txt", "one", "two"))
	turn := f.turns()[0]
	preview, err := f.app.PreviewFileRewind(t.Context(), protocol.RPCFileRewindPreviewParams{TurnID: turn.TurnID})
	if err != nil {
		t.Fatal(err)
	}
	f.turn("more", editCall("a.txt", "two", "three"))
	if _, err := f.app.CommitFileRewind(t.Context(), protocol.RPCFileRewindCommitParams{TurnID: turn.TurnID, Revision: preview.Revision}); err == nil {
		t.Fatal("stale preview was committed")
	}
	f.want(map[string]string{"a.txt": "three"})

	store := session.NewMemoryStore(session.Options{CWD: f.dir})
	if err := f.app.Agent.SetSession(store); err != nil {
		t.Fatal(err)
	}
	f.turn("ephemeral", editCall("a.txt", "three", "four"))
	if _, err := f.app.FileRewindTurns(t.Context(), protocol.RPCFileRewindListParams{}); err == nil || !strings.Contains(err.Error(), "saved session") {
		t.Fatalf("err = %v", err)
	}
	dirs, err := filepath.Glob(filepath.Join(config.GlobalDir(), filehistory.DirName, "session-*"))
	if err != nil || len(dirs) != 1 {
		t.Fatalf("ephemeral session kept originals: %v %v", dirs, err)
	}
}

func TestDeletingASessionRemovesItsFileHistory(t *testing.T) {
	f := newRewindFixture(t)
	f.put("a.txt", "one")
	f.turn("work", editCall("a.txt", "one", "two"))
	id, path := f.app.Session.ID(), f.app.Session.Path()
	if err := f.app.Close(); err != nil {
		t.Fatal(err)
	}
	f.open("")
	if err := f.app.DeleteSession(path, id); err != nil {
		t.Fatal(err)
	}
	if dirs, err := filepath.Glob(filepath.Join(config.GlobalDir(), filehistory.DirName, "session-*")); err != nil || len(dirs) != 0 {
		t.Fatalf("originals remain after deletion: %v %v", dirs, err)
	}
}
