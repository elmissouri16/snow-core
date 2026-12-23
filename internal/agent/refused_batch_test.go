package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A refused command must not end the turn before the model can try another.
func TestRefusedCallsLeaveRoomToTryAnotherApproach(t *testing.T) {
	round := func(id, name string) []protocol.StreamEvent {
		return []protocol.StreamEvent{
			{Type: protocol.EvStreamToolCallDone, ToolCallID: id, ToolName: name, Arguments: json.RawMessage(`{}`)},
			{Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse},
		}
	}
	runs := 0
	tool := &testTool{
		name:   "read",
		schema: protocol.ToolSchema{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)},
		runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
			runs++
			return tools.TextResult("ok")
		},
	}
	provider := &scriptedProvider{scripts: [][]protocol.StreamEvent{
		round("a", "missing"), round("b", "missing"), round("c", "missing"), round("d", "read"),
		{{Type: protocol.EvStreamDone, StopReason: protocol.StopStop}},
	}}
	registry := tools.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	a, _ := setup(t, provider, registry, permission.ModeAllow)
	if err := a.Prompt(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("tool runs=%d, want 1", runs)
	}
}
