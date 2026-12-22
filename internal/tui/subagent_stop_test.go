package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestFleetShowsChildCostAndTotals(t *testing.T) {
	states := []protocol.SubagentState{
		{Agent: protocol.AgentRef{Path: protocol.RootAgentPath}},
		{Agent: protocol.AgentRef{Path: "/root/a"}, Usage: &protocol.Usage{Total: 1500, Cost: &protocol.Cost{Currency: "USD", Total: 0.5}}},
		{Agent: protocol.AgentRef{Path: "/root/b"}, Usage: &protocol.Usage{Total: 500, Cost: &protocol.Cost{Currency: "USD", Total: 0.25}}},
	}
	if got := subagentUsageLabel(fleetUsage(states)); got != "2k tokens · $0.75" {
		t.Fatalf("fleet total = %q", got)
	}
	if got := subagentUsageLabel(states[1].Usage); !strings.Contains(got, "$0.5") {
		t.Fatalf("child usage = %q", got)
	}
}

func TestFleetStopKeyInterruptsOnlyActiveChildren(t *testing.T) {
	enabled := true
	testHome(t)
	a, err := app.New(context.Background(), app.Options{Provider: "fake", NoSession: true, Permission: "allow", CWD: t.TempDir(), Subagents: &enabled})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	m := newModel(context.Background(), app.Options{})
	m.app = a
	m.width, m.height = 120, 30
	m.subagentFleetOpen = true
	m.subagentFleetList.Agents = []protocol.SubagentState{{Agent: protocol.AgentRef{ThreadID: "g", Path: "/root/ghost"}, Status: protocol.AgentCompleted}}

	stop := tea.KeyPressMsg{Code: 'x', Text: "x"}
	if _, cmd := m.handleSubagentFleetKey(stop); cmd != nil {
		t.Fatal("finished child must not be interrupted")
	}
	m.subagentFleetList.Agents[0].Status = protocol.AgentRunning
	_, cmd := m.handleSubagentFleetKey(stop)
	if cmd == nil {
		t.Fatal("x did not stop a running child")
	}
	_, _ = m.Update(cmd())
	// The manager does not know this child, so the failure must be visible.
	if got := stripANSI(strings.Join(m.subagentFleetDetailLines(80), "\n")); !strings.Contains(got, "stop /root/ghost:") {
		t.Fatalf("stop failure not shown:\n%s", got)
	}
}
