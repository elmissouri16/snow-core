package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

const (
	maxFleetActivityLines = 128
	maxFleetActivityBytes = 32 * 1024
	fleetWideMinWidth     = 90
)

type subagentFleetListMsg struct {
	generation      uint64
	target          string
	list            protocol.SubagentList
	historicalCount int
	err             error
}

type subagentFleetDetailMsg struct {
	generation uint64
	target     string
	state      protocol.SubagentState
	messages   []protocol.Message
	messageErr error
	err        error
}

type subagentFleetStopMsg struct {
	generation uint64
	target     string
	err        error
}

// stopSelectedSubagent interrupts the selected child's queued or running task.
// The child and its history remain, so it can be given follow-up work.
func (m *Model) stopSelectedSubagent() tea.Cmd {
	index := m.subagentFleetIndex
	if m.app == nil || index < 0 || index >= len(m.subagentFleetList.Agents) {
		return nil
	}
	state := m.subagentFleetList.Agents[index]
	switch state.Status {
	case protocol.AgentPendingInit, protocol.AgentQueued, protocol.AgentRunning:
	default:
		return nil
	}
	if state.Agent.Path == protocol.RootAgentPath {
		return nil
	}
	m.subagentFleetStopError = ""
	appRuntime, ctx := m.app, m.ctx
	generation, target := m.subagentFleetGeneration, string(state.Agent.Path)
	return func() tea.Msg {
		_, err := appRuntime.InterruptSubagent(ctx, target)
		return subagentFleetStopMsg{generation: generation, target: target, err: err}
	}
}

func (m *Model) applySubagentFleetStop(msg subagentFleetStopMsg) tea.Cmd {
	if !m.subagentFleetOpen || msg.generation != m.subagentFleetGeneration {
		return nil
	}
	if msg.err != nil {
		m.subagentFleetStopError = "stop " + msg.target + ": " + msg.err.Error()
		return nil
	}
	return m.refreshSubagentFleet()
}

// subagentUsageLabel summarizes what a child's finished tasks have used.
func subagentUsageLabel(usage *protocol.Usage) string {
	if usage == nil || usage.Total == 0 {
		return ""
	}
	label := formatTokenCount(int64(usage.Total)) + " tokens"
	if usage.Cost != nil {
		label += " · " + formatEstimatedCost(*usage.Cost)
	}
	return label
}

func fleetUsage(states []protocol.SubagentState) *protocol.Usage {
	var total protocol.Usage
	for _, state := range states {
		if state.Usage != nil && state.Agent.Path != protocol.RootAgentPath {
			total = total.Add(*state.Usage)
		}
	}
	return &total
}
