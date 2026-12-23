package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/internal/agent"
	"github.com/elmissouri16/snow-core/internal/session"
)

type userShellDoneMsg struct {
	session session.Store
	command string
	output  string
	failed  bool
}

// startUserShell runs a "!command" line without involving the model.
func (m *Model) startUserShell(command string) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.userShellCancel = cancel
	m.rememberInputHistory("!" + command)
	m.editor.Reset()
	m.lastStatus = "running !" + truncateRunes(sanitizeTerminalLine(command), 40) + " · Esc to stop"
	app, store := m.app, m.app.Session
	return func() tea.Msg {
		output, failed := app.RunUserShell(ctx, command)
		return userShellDoneMsg{session: store, command: command, output: output, failed: failed}
	}
}

func (m *Model) applyUserShellDone(msg userShellDoneMsg) {
	if m.userShellCancel != nil {
		m.userShellCancel()
		m.userShellCancel = nil
	}
	m.lastStatus = ""
	m.pushLine(m.renderUserShell(msg.command, msg.output, msg.failed))
	// A session switched while the command ran does not get its output.
	if m.app == nil || m.app.Session != msg.session {
		return
	}
	if err := m.app.Agent.RecordUserShell(msg.command, msg.output); err != nil {
		m.pushLine(styleError.Render("shell output not shared with the agent: " + err.Error()))
	}
}

func (m *Model) renderUserShell(command, output string, failed bool) string {
	mark := styleTool.Render("!")
	if failed {
		mark = styleError.Render("!")
	}
	row := mark + " " + truncateRunes(sanitizeTerminalLine(command), max(20, m.width-8))
	if strings.TrimSpace(output) == "" {
		return row
	}
	return row + "\n" + renderToolOutputPreview(output, m.width)
}

// renderRecordedUserShell shows a recorded command when a session is reopened.
func (m *Model) renderRecordedUserShell(text string) (string, bool) {
	command, output, ok := agent.ParseUserShell(text)
	if !ok {
		return "", false
	}
	return m.renderUserShell(command, output, strings.HasPrefix(output, "exit code ") || strings.HasPrefix(output, "Error: ")), true
}
