package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestPermissionModePicker(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)

	m.editor.SetValue("/permissions")
	m.refreshPalette()
	_, _ = m.handleKey(teaKeyEnter())
	if !m.pickPermissionMode {
		t.Fatal("/permissions should open the permission-mode picker")
	}
	_, _ = m.handleKey(teaKeyEnter())
	if m.app.Perm.Mode() != permission.ModeAllow {
		t.Fatalf("permission mode = %q, want allow", m.app.Perm.Mode())
	}

	m.editor.SetValue("/permissions")
	m.refreshPalette()
	_, _ = m.handleKey(teaKeyEnter())
	if !m.pickPermissionMode {
		t.Fatal("/permissions should open the permission-mode picker")
	}
	_, _ = m.handleKey(teaKeyEsc())
	if m.app.Perm.Mode() != permission.ModeAllow {
		t.Fatalf("Esc changed permission mode to %q", m.app.Perm.Mode())
	}
}

func TestStartupResumeOpensSessionPicker(t *testing.T) {
	testHome(t)
	cwd := t.TempDir()
	idx := session.NewFileIndex(session.DefaultSessionsRoot())
	st, err := idx.Create(cwd)
	if err != nil {
		t.Fatal(err)
	}
	message := protocol.NewUserMessage("startup-picker-user", "root", "pick this session")
	if err := st.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, Message: &message}); err != nil {
		t.Fatal(err)
	}
	wantID := st.ID()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	a, err := app.New(context.Background(), app.Options{Provider: "fake", CWD: cwd, Permission: "allow", NoSession: true})
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(context.Background(), app.Options{})
	m.width = 100
	m.height = 30
	m.pickSessionOnStart = true
	m.startupResumeRequired = true
	m.layout()
	_, _ = m.Update(doneMsg{app: a})
	t.Cleanup(func() { _ = m.Close() })
	if !m.pickSession || m.sessionLoading || len(m.sessions) != 1 {
		t.Fatalf("startup picker = %v, loading = %v, sessions = %+v", m.pickSession, m.sessionLoading, m.sessions)
	}
	if m.sessions[0].ID != wantID {
		t.Fatalf("startup picker session = %q, want %q", m.sessions[0].ID, wantID)
	}
	if m.app.Session.Path() != "" {
		t.Fatalf("startup placeholder path = %q, want memory store", m.app.Session.Path())
	}
	m.asyncIO = true
	_, openCmd := m.handleSessionPick(teaKeyEnter())
	if openCmd == nil || !m.sessionOpLoading {
		t.Fatal("startup selection did not remain modal while opening")
	}
	m.editor.SetValue("must not reach placeholder")
	_, blockedCmd := m.handleKey(teaKeyEnter())
	if blockedCmd != nil || m.editor.Value() != "must not reach placeholder" {
		t.Fatal("prompt was admitted while the selected session was opening")
	}
	_, _ = m.Update(openCmd())
	if m.app.Session.ID() != wantID || m.app.Session.Path() == "" || m.startupResumeRequired {
		t.Fatalf("selected session = id %q path %q required=%v", m.app.Session.ID(), m.app.Session.Path(), m.startupResumeRequired)
	}
}

func TestStartupResumeCancelQuits(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	m.pickSession = true
	m.startupResumeRequired = true
	m.sessions = []session.SessionInfo{{ID: "saved", Path: "saved.db"}}
	_, cmd := m.handleSessionPick(teaKeyEsc())
	if cmd == nil {
		t.Fatal("canceling required startup resume did not quit")
	}
}

func TestSwitchSessionReadinessFailureKeepsCommittedStore(t *testing.T) {
	testHome(t)
	cwd := t.TempDir()
	path := filepath.Join(t.TempDir(), "goal.db")
	st, err := session.NewSQLiteStore(path, cwd, session.Options{})
	if err != nil {
		t.Fatal(err)
	}
	message := protocol.NewUserMessage("goal-session-user", "root", "durable goal session")
	if err := st.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, Message: &message}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if err := st.CreateGoal(protocol.ThreadGoal{GoalID: "goal-session", Objective: "continue safely", Status: protocol.GoalActive, CreatedAt: now, UpdatedAt: now}, false); err != nil {
		t.Fatal(err)
	}
	wantID := st.ID()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	a, err := app.New(context.Background(), app.Options{Provider: "fake", CWD: cwd, Permission: "allow", NoSession: true, Tools: []string{"read"}})
	if err != nil {
		t.Fatal(err)
	}
	previousTurn := promptTurnEvent(t, a.Agent, "previous session turn")
	previousTurnID := previousTurn.TurnID
	previousTurnSequence := previousTurn.TurnSequence
	previousRootEpoch := previousTurn.RootEpoch
	if previousTurnID == "" || previousTurnSequence == 0 {
		t.Fatal("previous session did not retain its latest turn identity")
	}
	m := newModel(context.Background(), app.Options{})
	m.app = a
	m.activeTurnID = previousTurnID
	t.Cleanup(func() { _ = m.Close() })
	opened, err := session.OpenSQLiteStore(path, cwd, session.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.switchSession(opened); err != nil {
		t.Fatalf("post-commit readiness error escaped switch: %v", err)
	}
	if m.app.Session.ID() != wantID {
		t.Fatalf("active session = %q, want %q", m.app.Session.ID(), wantID)
	}
	if m.activeTurnID != "" || m.busy {
		t.Fatalf("session switch retained prior lifecycle: busy=%v turn=%q", m.busy, m.activeTurnID)
	}
	m.subagentFleetOpen = true
	m.handleAgentEvent(protocol.AgentEvent{Type: protocol.EvTextDelta, TurnID: previousTurnID, TurnSequence: previousTurnSequence, RootEpoch: previousRootEpoch, Text: "late prior-session output"})
	if m.activeTurnID != "" || strings.Contains(m.assistantBuf.String(), "late prior-session output") {
		t.Fatalf("prior-session event crossed switch fence: turn=%q text=%q", m.activeTurnID, m.assistantBuf.String())
	}
	if activity := strings.Join(m.subagentFleetActivity["root"], "\n"); strings.Contains(activity, "late prior-session output") {
		t.Fatalf("prior-session event entered root fleet activity: %q", activity)
	}
	m.handleAgentEvent(protocol.AgentEvent{Type: protocol.EvThreadGoalUpdated, RootEpoch: previousRootEpoch,
		ThreadGoal: &protocol.ThreadGoalUpdate{Goal: &protocol.ThreadGoal{GoalID: "stale-prior-session", Status: protocol.GoalActive}}})
	if m.goal != nil && m.goal.GoalID == "stale-prior-session" {
		t.Fatal("sequenceless prior-session goal snapshot crossed switch epoch")
	}
	if _, err := m.app.Session.Messages(); err != nil {
		t.Fatalf("committed session was closed: %v", err)
	}
	if !strings.Contains(stripANSI(strings.Join(m.lines, "\n")), "required capability") {
		t.Fatalf("missing readiness diagnostic: %q", strings.Join(m.lines, "\n"))
	}
}

func TestStartupSessionHydratesTranscript(t *testing.T) {
	testHome(t)
	cwd := t.TempDir()
	idx := session.NewFileIndex(session.DefaultSessionsRoot())
	st, err := idx.Create(cwd)
	if err != nil {
		t.Fatal(err)
	}
	msg := protocol.NewUserMessage("startup-user", "root", "loaded on startup")
	if err := st.Append(session.Entry{Type: session.EntryMessage, ID: msg.ID, Message: &msg}); err != nil {
		t.Fatal(err)
	}
	path := st.Path()
	_ = st.Close()

	a, err := app.New(context.Background(), app.Options{Provider: "fake", CWD: cwd, SessionPath: path, Permission: "allow"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	m := newModel(context.Background(), app.Options{})
	m.width = 100
	m.height = 30
	m.layout()
	_, _ = m.Update(doneMsg{app: a})
	if !strings.Contains(strings.Join(m.lines, "\n"), "loaded on startup") {
		t.Fatalf("startup transcript = %q", strings.Join(m.lines, "\n"))
	}
}

func TestSessionPickerResumeAndNew(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	old := m.app.Session.ID()

	idx := session.NewFileIndex(session.DefaultSessionsRoot())
	resume, err := idx.Create(m.app.CWD())
	if err != nil {
		t.Fatal(err)
	}
	resumeID := resume.ID()
	msg := protocol.NewUserMessage("user-1", "root", "resumed message")
	if err := resume.Append(session.Entry{Type: session.EntryMessage, ID: msg.ID, Message: &msg}); err != nil {
		t.Fatal(err)
	}
	if err := resume.Close(); err != nil {
		t.Fatal(err)
	}

	// A session from another directory must not be resumable here.
	other, err := idx.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	otherMsg := protocol.NewUserMessage("other-user", "root", "other directory")
	if err := other.Append(session.Entry{Type: session.EntryMessage, ID: otherMsg.ID, Message: &otherMsg}); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	_, _ = m.startSessionPick()
	if !m.pickSession || len(m.sessions) != 1 {
		t.Fatalf("session picker = %v, sessions = %d", m.pickSession, len(m.sessions))
	}
	if m.sessionIndex != 0 {
		t.Fatalf("first resume entry index = %d, want 0", m.sessionIndex)
	}
	if strings.Contains(stripANSI(m.renderSessionPicker()), "New session") {
		t.Fatal("resume picker must not contain a New session row")
	}
	_, _ = m.handleSessionPick(teaKeyEnter())
	if m.app.Session.ID() != resumeID || m.app.Session.ID() == old {
		t.Fatal("resume did not switch sessions")
	}
	if !strings.Contains(strings.Join(m.lines, "\n"), "resumed message") {
		t.Fatalf("resumed transcript = %q", strings.Join(m.lines, "\n"))
	}

	previous := m.app.Session.ID()
	_, _ = m.startNewSession()
	if m.app.Session.ID() == previous || m.app.Session.Path() == "" {
		t.Fatal("/new did not create a persisted session")
	}
}

func TestForkPickerBranchesOrSwitchesToIndependentSession(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	if err := m.app.Agent.Prompt(context.Background(), "fork base"); err != nil {
		t.Fatal(err)
	}
	_, _ = m.startForkPick()
	if !m.pickFork || !strings.Contains(stripANSI(m.renderForkPicker()), "Fork branch in current session") || !strings.Contains(stripANSI(m.renderForkPicker()), "Git worktree") {
		t.Fatalf("fork picker = %q", stripANSI(m.renderForkPicker()))
	}
	_, cmd := m.handleForkPick(teaKeyEnter())
	if cmd == nil {
		t.Fatal("missing branch fork command")
	}
	m.Update(cmd())
	branches, err := m.app.Agent.Branches()
	if err != nil || len(branches) != 2 {
		t.Fatalf("branches=%+v err=%v", branches, err)
	}

	oldID := currentSessionID(m.app)
	_, _ = m.startForkPick()
	m.forkIndex = 1
	_, cmd = m.handleForkPick(teaKeyEnter())
	if cmd == nil {
		t.Fatal("missing session fork command")
	}
	m.Update(cmd())
	if got := currentSessionID(m.app); got == oldID || currentSessionPath(m.app) == "" {
		t.Fatalf("session fork did not switch: old=%q got=%q path=%q", oldID, got, currentSessionPath(m.app))
	}
	if !strings.Contains(m.lastStatus, "forked independent session") {
		t.Fatalf("status=%q", m.lastStatus)
	}
}

func TestTreePickerSelectsAndForksBranches(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	priorTurn := promptTurnEvent(t, m.app.Agent, "branch base")
	priorTurnID := priorTurn.TurnID
	priorTurnSequence := priorTurn.TurnSequence
	priorRootEpoch := priorTurn.RootEpoch
	messages, err := m.app.Agent.Messages()
	if err != nil || len(messages) == 0 {
		t.Fatalf("messages = %+v, err=%v", messages, err)
	}
	fork, err := m.app.Agent.Fork(messages[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !fork.Active {
		t.Fatalf("fork = %+v", fork)
	}
	_, _ = m.startTreePick()
	if !m.pickTree || len(m.branches) != 2 {
		t.Fatalf("tree picker = %v, branches = %+v", m.pickTree, m.branches)
	}
	m.branchIndex = 0
	_, _ = m.handleTreePick(teaKeyEnter())
	if m.pickTree {
		t.Fatal("tree picker stayed open after select")
	}
	if m.app.Agent.IsRunning() {
		t.Fatal("branch selection marked agent running")
	}
	m.subagentFleetOpen = true
	m.handleAgentEvent(protocol.AgentEvent{Type: protocol.EvTextDelta, TurnID: priorTurnID, TurnSequence: priorTurnSequence, RootEpoch: priorRootEpoch, Text: "late prior-branch output"})
	if m.activeTurnID != "" || strings.Contains(m.assistantBuf.String(), "late prior-branch output") {
		t.Fatalf("prior-branch event crossed switch fence: turn=%q text=%q", m.activeTurnID, m.assistantBuf.String())
	}
	if activity := strings.Join(m.subagentFleetActivity["root"], "\n"); strings.Contains(activity, "late prior-branch output") {
		t.Fatalf("prior-branch event entered root fleet activity: %q", activity)
	}
	m.handleAgentEvent(protocol.AgentEvent{Type: protocol.EvThreadGoalUpdated, RootEpoch: priorRootEpoch,
		ThreadGoal: &protocol.ThreadGoalUpdate{Goal: &protocol.ThreadGoal{GoalID: "stale-prior-branch", Status: protocol.GoalActive}}})
	if m.goal != nil && m.goal.GoalID == "stale-prior-branch" {
		t.Fatal("sequenceless prior-branch goal snapshot crossed switch epoch")
	}
}

func TestTreeAsyncNamedForkAndRenameActions(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.asyncIO = true
	if err := m.app.Agent.Prompt(context.Background(), "base"); err != nil {
		t.Fatal(err)
	}
	_, cmd := m.startTreePick()
	if cmd == nil {
		t.Fatal("missing async list")
	}
	m.Update(cmd())
	_, _ = m.handleTreePick(teaKeyRunes('f'))
	for _, r := range "named" {
		_, _ = m.handleTreePick(teaKeyRunes(r))
	}
	_, cmd = m.handleTreePick(teaKeyEnter())
	if cmd == nil {
		t.Fatal("missing fork action")
	}
	m.Update(cmd())
	branches, err := m.app.Agent.Branches()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, branch := range branches {
		if branch.Name == "named" {
			found = true
		}
	}
	if !found {
		t.Fatalf("branches=%+v", branches)
	}
	_, cmd = m.startTreePick()
	m.Update(cmd())
	for i, branch := range m.branches {
		if branch.Active {
			m.branchIndex = i
		}
	}
	_, _ = m.handleTreePick(teaKeyRunes('r'))
	_, _ = m.handleTreePick(teaKeyRunes('-'))
	_, _ = m.handleTreePick(teaKeyRunes('x'))
	_, cmd = m.handleTreePick(teaKeyEnter())
	if cmd == nil {
		t.Fatal("missing rename action")
	}
	m.Update(cmd())
	branches, _ = m.app.Agent.Branches()
	found = false
	for _, branch := range branches {
		if branch.Name == "named-x" {
			found = true
		}
	}
	if !found {
		t.Fatalf("renamed branches=%+v", branches)
	}
}

func TestSessionsPickerListsCurrentDirectoryAndNavigates(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	m.width = 100
	m.height = 30
	buildAppForTest(t, m)
	activeID := m.app.Session.ID()
	idx := session.NewFileIndex(session.DefaultSessionsRoot())

	current, err := idx.Create(m.app.CWD())
	if err != nil {
		t.Fatal(err)
	}
	currentID := current.ID()
	currentMsg := protocol.NewUserMessage("current-user", "root", "current directory")
	if err := current.Append(session.Entry{Type: session.EntryMessage, ID: currentMsg.ID, Message: &currentMsg}); err != nil {
		t.Fatal(err)
	}
	currentPath := current.Path()
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}

	other, err := idx.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	otherPath := other.Path()
	otherMsg := protocol.NewUserMessage("other-user", "root", "other directory")
	if err := other.Append(session.Entry{Type: session.EntryMessage, ID: otherMsg.ID, Message: &otherMsg}); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	_, _ = m.runCommand("/sessions")
	if !m.pickSession || len(m.sessions) != 1 {
		t.Fatalf("/sessions picker = %v, sessions = %d", m.pickSession, len(m.sessions))
	}
	view := stripANSI(m.renderSessionPicker())
	if !strings.Contains(view, shortSessionID(currentID)) || strings.Contains(view, currentPath) {
		t.Fatalf("sessions picker = %q, want compact current-session row", view)
	}
	if strings.Contains(view, otherPath) || strings.Contains(view, "other directory") {
		t.Fatalf("sessions picker leaked another directory: %q", view)
	}
	// The picker consumes arrow keys instead of moving the composer cursor.
	_, _ = m.handleSessionPick(teaKeyDown())
	_, _ = m.handleSessionPick(teaKeyUp())
	if m.sessionIndex != 0 {
		t.Fatalf("session index after navigation = %d, want 0", m.sessionIndex)
	}
	if m.app.Session.ID() != activeID {
		t.Fatal("/sessions switched the active session before Enter")
	}
	_, _ = m.handleSessionPick(teaKeyEnter())
	if m.app.Session.ID() != currentID {
		t.Fatal("/sessions Enter did not switch sessions")
	}
}

func TestSessionPickerMarksCappedMessageCount(t *testing.T) {
	got := formatSessionPickerInfo(session.SessionInfo{ID: "session-123456", Messages: 10001, MessagesCapped: true}, "", time.Now())
	if !strings.Contains(got, "10001+ messages") {
		t.Fatalf("picker info=%q", got)
	}
}

func TestSessionPickerShowsWhenSessionsWereLastActive(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	for age, want := range map[time.Duration]string{
		-time.Minute:         "just now", // another machine's clock can be ahead
		59 * time.Second:     "just now",
		59 * time.Minute:     "59m ago",
		6 * time.Hour:        "6h ago",
		24 * time.Hour:       "1d ago",
		7 * 24 * time.Hour:   "Dec 12",
		400 * 24 * time.Hour: "Nov 14, 2025",
	} {
		if got := formatSessionAge(now.Add(-age).UnixMilli(), now); got != want {
			t.Errorf("%v old = %q, want %q", age, got, want)
		}
	}
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width, m.height, m.now = 100, 30, func() time.Time { return now }
	m.sessions = []session.SessionInfo{{ID: "session-1234567890", Name: "Fix login", Messages: 3, UpdatedAt: now.Add(-6 * time.Hour).UnixMilli()}}
	m.pickSession = true
	view := stripANSI(m.renderSessionPicker())
	if !strings.Contains(view, "Fix login  ·  6h ago  ·  session-1234") || !strings.Contains(view, "Last active Sat, Dec 19, 2026 at 09:00") {
		t.Fatalf("session picker = %q", view)
	}
}

func TestSessionPickerShowsTitleFirstAndRenamesSelectedSession(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width, m.height = 100, 30
	m.sessions = []session.SessionInfo{{ID: "session-1234567890", Path: "unused.db", Name: "Old title", Messages: 3}}
	m.pickSession = true
	m.sessionIndex = 0
	view := stripANSI(m.renderSessionPicker())
	if !strings.Contains(view, "Old title  ·  session-1234") || !strings.Contains(view, "r rename") {
		t.Fatalf("session picker = %q", view)
	}
	m.sessions[0].ID = currentSessionID(m.app)
	_, _ = m.handleSessionPick(tea.KeyPressMsg{Text: "r", Code: 'r'})
	if !m.sessionRenaming || m.sessionRenameInput != "Old title" {
		t.Fatalf("rename state = %v %q", m.sessionRenaming, m.sessionRenameInput)
	}
	m.sessionRenameInput = "New title"
	_, cmd := m.handleSessionPick(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("rename returned no command")
	}
	_, _ = m.Update(cmd())
	if m.sessions[0].Name != "New title" || !m.pickSession {
		t.Fatalf("renamed picker = %+v open=%v", m.sessions[0], m.pickSession)
	}
	if got, err := m.app.Agent.SessionTitle(); err != nil || got != "New title" {
		t.Fatalf("active title = %q err=%v", got, err)
	}
}

func TestSessionPickerDeletesSelectedSessionAfterConfirmation(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width, m.height = 100, 30
	idx := session.NewFileIndex(session.DefaultSessionsRoot())
	store, err := idx.Create(m.app.CWD())
	if err != nil {
		t.Fatal(err)
	}
	message := protocol.NewUserMessage("delete-me", store.BranchTip(), "delete me")
	if err := store.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, Message: &message}); err != nil {
		t.Fatal(err)
	}
	path := store.Path()
	id := store.ID()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	m.sessions = []session.SessionInfo{{ID: id, Path: path, Name: "Disposable", Messages: 1}}
	m.pickSession = true

	_, _ = m.handleSessionPick(tea.KeyPressMsg{Text: "d", Code: 'd'})
	if !m.sessionDeleting {
		t.Fatal("delete key did not open confirmation")
	}
	if view := stripANSI(m.renderSessionPicker()); !strings.Contains(view, `Permanently delete "Disposable"`) || !strings.Contains(view, "Enter confirm") {
		t.Fatalf("delete confirmation = %q", view)
	}
	_, _ = m.handleSessionPick(teaKeyEsc())
	if m.sessionDeleting {
		t.Fatal("Esc did not cancel session deletion")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cancel removed session: %v", err)
	}

	_, _ = m.handleSessionPick(tea.KeyPressMsg{Text: "d", Code: 'd'})
	_, cmd := m.handleSessionPick(teaKeyEnter())
	if cmd == nil {
		t.Fatal("confirmed delete returned no command")
	}
	_, _ = m.Update(cmd())
	if m.pickSession || len(m.sessions) != 0 || !strings.Contains(m.lastStatus, "deleted session Disposable") {
		t.Fatalf("picker after delete: open=%v sessions=%+v status=%q", m.pickSession, m.sessions, m.lastStatus)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session database still exists after delete: %v", err)
	}
}

func TestResumeWithNoSessionsShowsEmptyState(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)

	_, _ = m.runCommand("/resume")
	if m.pickSession {
		t.Fatal("empty /resume should not open a picker")
	}
	if !strings.Contains(stripANSI(strings.Join(m.lines, "\n")), "no sessions to resume") {
		t.Fatalf("empty resume output = %q", strings.Join(m.lines, "\n"))
	}
	// Defensive: a stale picker event must not panic or create a session.
	_, _ = m.handleSessionPick(teaKeyEnter())
	if m.app.Session.Path() != "" {
		t.Fatal("empty resume event created a session")
	}
}

func TestRemovedSingularSessionAndPermissionCommands(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)

	for _, command := range []string{"/session", "/permission"} {
		_, _ = m.runCommand(command)
	}
	view := stripANSI(strings.Join(m.lines, "\n"))
	for _, command := range []string{"/session", "/permission"} {
		if !strings.Contains(view, "unknown command: "+command) {
			t.Fatalf("output = %q, want rejection for %s", view, command)
		}
	}
}

func TestResumeDirectPath(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	idx := session.NewFileIndex(session.DefaultSessionsRoot())
	st, err := idx.Create(m.app.CWD())
	if err != nil {
		t.Fatal(err)
	}
	msg := protocol.NewUserMessage("direct-user", "root", "direct resume")
	if err := st.Append(session.Entry{Type: session.EntryMessage, ID: msg.ID, Message: &msg}); err != nil {
		t.Fatal(err)
	}
	path := st.Path()
	id := st.ID()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	_, _ = m.runCommand("/resume " + path)
	if m.app.Session.ID() != id || !strings.Contains(strings.Join(m.lines, "\n"), "direct resume") {
		t.Fatalf("direct resume did not open %q: id=%q lines=%q", path, m.app.Session.ID(), strings.Join(m.lines, "\n"))
	}
}

func TestSessionPickerScrollsAndFitsTerminal(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width = 80
	m.height = 20
	m.sessions = make([]session.SessionInfo, 20)
	for i := range m.sessions {
		m.sessions[i] = session.SessionInfo{
			ID:       fmt.Sprintf("session-%02d", i),
			Path:     fmt.Sprintf("/tmp/session-%02d.jsonl", i),
			Messages: i + 1,
		}
	}
	m.pickSession = true
	m.sessionIndex = 10
	m.inlineTranscript = true
	m.layout()

	rows := m.selectionCardLayout(m.sessionCard()).geometry.outerHeight
	if rows > m.managedFrameHeight() {
		t.Fatalf("session picker rows = %d, inline budget = %d", rows, m.managedFrameHeight())
	}
	start, end := settingsCardWindow(m.sessionIndex, len(m.sessions), m.sessionPickerVisibleItems())
	if end-start >= len(m.sessions) {
		t.Fatalf("session window should be bounded: %d:%d", start, end)
	}
	view := stripANSI(m.viewContent())
	if !strings.Contains(view, "sessions (20)") || !strings.Contains(view, "11 of 20") || !strings.Contains(view, "session-10") {
		t.Fatalf("bounded session picker missing status, marker, or selection: %q", view)
	}

	old := m.sessionIndex
	_, _ = m.handleSessionPick(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.sessionIndex <= old {
		t.Fatalf("PgDown did not advance session selection: %d -> %d", old, m.sessionIndex)
	}
	_, _ = m.handleSessionPick(tea.KeyPressMsg{Code: tea.KeyEnd})
	if m.sessionIndex != len(m.sessions)-1 {
		t.Fatalf("End index = %d, want %d", m.sessionIndex, len(m.sessions)-1)
	}
	if view := stripANSI(m.viewContent()); !strings.Contains(view, "session-19") {
		t.Fatalf("end selection is outside inline session window: %q", view)
	}
}

func TestTreePickerInlineWindowFollowsSelection(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width, m.height = 80, 30
	m.inlineTranscript = true
	m.pickTree = true
	m.branches = make([]protocol.SessionBranch, 20)
	for i := range m.branches {
		m.branches[i] = protocol.SessionBranch{ID: fmt.Sprintf("branch-%02d", i), Name: fmt.Sprintf("branch-%02d", i)}
	}
	m.branchIndex = len(m.branches) - 1
	m.layout()
	if rows := m.selectionCardLayout(m.treeCard()).geometry.outerHeight; rows > m.managedFrameHeight() {
		t.Fatalf("tree picker rows = %d, inline budget = %d", rows, m.managedFrameHeight())
	}
	if view := stripANSI(m.viewContent()); !strings.Contains(view, "branch-19") {
		t.Fatalf("selected branch is outside inline tree window: %q", view)
	}
}

// Small key helpers keep this test focused on picker behavior without
// repeating Bubble Tea imports throughout the session assertions.
func teaKeyEnter() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEnter}
}
func teaKeyDown() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyDown}
}
func teaKeyUp() tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyUp} }
func teaKeyEsc() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEscape}
}
