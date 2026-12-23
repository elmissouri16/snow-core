package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// maxAgentWakes bounds how many turns finished subagents can start in a row
// without the user sending anything.
const maxAgentWakes = 3

type agentWake struct {
	due bool // a child finished and its answer may be unread
	off bool // the user stopped a turn; wait for their next one
	run int  // turns started this way since the user's last one
}

// wakeForAgents starts a turn so an idle main agent reads the answers of
// children that finished after its own turn ended. It waits for the last child,
// so several children cost one turn.
func (m *Model) wakeForAgents() tea.Cmd {
	if !m.wake.due || m.app == nil || m.app.Agent == nil || m.app.Subagents == nil {
		return nil
	}
	if m.busy || m.app.Agent.IsRunning() || m.composerCoveredByModal() || m.app.Subagents.HasActive() {
		return nil // still due; checked again after the next message
	}
	m.wake.due = false
	// An active goal schedules its own turns, which read the mailbox.
	if m.wake.off || m.wake.run >= maxAgentWakes || !m.app.Agent.PendingMailbox() ||
		(m.goal != nil && m.goal.Status == protocol.GoalActive) {
		return nil
	}
	runs := m.wake.run + 1
	generation := m.beginOptimisticRun()
	m.wake.run = runs
	m.pushLine(agentNotice("finished · continuing with the results"))
	m.refreshTranscript()
	if m.cancelRun != nil {
		m.cancelRun()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelRun = cancel
	agent := m.app.Agent
	return func() tea.Msg {
		_, beforeID, _ := agent.ActiveTurn()
		err := agent.RunMailbox(ctx)
		_, turnID, running := agent.ActiveTurn()
		return promptDoneMsg{generation: generation, turnID: turnID, admitted: running || (turnID != "" && turnID != beforeID), err: err}
	}
}
