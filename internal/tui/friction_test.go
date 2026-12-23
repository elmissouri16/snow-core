package tui

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func permissionModel(t *testing.T, tool, args string) *Model {
	t.Helper()
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.app.ConfigPath = filepath.Join(t.TempDir(), "config.json")
	m.app.EnableProjectPermissionRules()
	m.width, m.height = 100, 36
	m.layout()
	event := permRequestEvent(tool)
	event.Permission.Request.Args = json.RawMessage(args)
	m.handleAgentEvent(event)
	return m
}

func TestApprovalCardShowsTheEditAndScrolls(t *testing.T) {
	lines := strings.Repeat(`new line\n`, 60)
	m := permissionModel(t, "edit", `{"path":"a.go","old_str":"keep\nold value\n","new_str":"keep\nfirst new\n`+lines+`last new\n"}`)
	view := stripANSI(m.renderPermissionPicker())
	for _, want := range []string{"Edit a.go", "  keep", "- old value", "+ first new", "PgUp/PgDn", "Always allow edit here", "Deny and say what to do"} {
		if !strings.Contains(view, want) {
			t.Fatalf("card missing %q:\n%s", want, view)
		}
	}
	for range 10 {
		_, _ = m.handlePermissionPick(tea.KeyPressMsg{Code: tea.KeyPgDown})
		view = stripANSI(m.renderPermissionPicker())
	}
	if !strings.Contains(view, "+ last new") {
		t.Fatalf("end of the change is unreachable:\n%s", view)
	}
}

func TestDenyWithInstructionsAndKeptApproval(t *testing.T) {
	m := permissionModel(t, "bash", `{"command":"go test ./..."}`)
	m.asker = newTUIAsker(m.events)
	choices := m.permissionPickerChoices()
	if got := choices[len(choices)-1].id; got != permChoiceRedirect {
		t.Fatalf("last choice = %d", got)
	}
	m.permChoice = permChoiceRedirect
	_, _ = m.handlePermissionPick(tea.KeyPressMsg{Code: tea.KeyEnter})
	for _, r := range "use vet" {
		_, _ = m.handlePermissionPick(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if view := stripANSI(m.renderPermissionPicker()); !m.permPending || !strings.Contains(view, "> use vet") {
		t.Fatalf("instruction not shown:\n%s", view)
	}
	if _, cmd := m.handlePermissionPick(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil || m.permPending {
		t.Fatalf("instruction not submitted: cmd=%v pending=%v", cmd != nil, m.permPending)
	}

	kept := permissionModel(t, "bash", `{"command":"go test ./..."}`)
	kept.permChoice = permChoiceProject
	kept.resolvePermission()
	decision, err := kept.app.Perm.Authorize(t.Context(), permission.Request{Tool: "bash", Args: json.RawMessage(`{"command":"go test ./..."}`), Risk: permission.RiskExec, NeedsApproval: false})
	if err != nil || decision != permission.DecisionAllow {
		t.Fatalf("kept approval: %q %v", decision, err)
	}
}

func TestBangRunsACommandAndSharesIt(t *testing.T) {
	m := newModel(context.Background(), app.Options{})
	buildAppForTest(t, m)
	m.width, m.height = 100, 30
	m.layout()
	m.editor.SetValue("!printf shell-says-hi")
	_, cmd := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || m.userShellCancel == nil || m.busy {
		t.Fatalf("command not started: cmd=%v running=%v busy=%v", cmd != nil, m.userShellCancel != nil, m.busy)
	}
	_, _ = m.Update(cmd())
	if view := stripANSI(strings.Join(m.lines, "\n")); m.userShellCancel != nil || !strings.Contains(view, "shell-says-hi") {
		t.Fatalf("output not shown: %q", view)
	}
	messages, err := m.app.Agent.ContextMessages()
	if err != nil || len(messages) != 1 || messages[0].Role != protocol.RoleCustom {
		t.Fatalf("messages=%+v err=%v", messages, err)
	}
	row, ok := m.renderRecordedUserShell(sessionMessageText(messages[0]))
	if !ok || !strings.Contains(stripANSI(row), "! printf shell-says-hi") {
		t.Fatalf("reopened row=%q ok=%v", stripANSI(row), ok)
	}
}
