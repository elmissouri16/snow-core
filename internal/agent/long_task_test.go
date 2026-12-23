package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A long task must stay compactable after an earlier turn, ask for a summary
// explicitly, and keep what the user asked word for word.
func TestLongTaskAfterEarlierTurnCompactsInsideTurnAndKeepsRequest(t *testing.T) {
	tool := &testTool{name: "read", schema: protocol.ToolSchema{Name: "read", Parameters: []byte(`{"type":"object"}`)}, runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
		return tools.TextResult(strings.Repeat("x", 8000))
	}}
	registry := tools.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	usage := func(input int, id string) []protocol.StreamEvent {
		return []protocol.StreamEvent{
			{Type: protocol.EvStreamUsage, Usage: &protocol.Usage{Input: input}},
			{Type: protocol.EvStreamToolCallDone, ToolCallID: id, ToolName: "read", Arguments: []byte(`{}`)},
			{Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse},
		}
	}
	text := func(value string, stop protocol.StopReason) []protocol.StreamEvent {
		return []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: value}, {Type: protocol.EvStreamDone, StopReason: stop}}
	}
	p := &scriptedProvider{scripts: [][]protocol.StreamEvent{
		text("hello", protocol.StopStop),
		usage(2000, "r1"), usage(4000, "r2"), usage(6000, "r3"), usage(17000, "r4"),
		text("half a summ", protocol.StopLength),
		text("whole summary", protocol.StopStop),
		text("done", protocol.StopStop),
	}}
	a, _ := setup(t, p, registry, permission.ModeAllow)
	a.model.ContextWindow = 20000
	a.opts.Compaction = CompactionOptions{MinRetainedTurns: 2, SummaryMaxTokens: 500, Fallback: "local", AutoThresholdPercent: 80}
	if err := a.Prompt(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	request := "Refactor the parser.\n" + strings.Repeat("detail ", 200) + "\nNever touch vendor/."
	if err := a.Prompt(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if p.call != len(p.scripts) {
		t.Fatalf("provider calls = %d", p.call)
	}
	asked := p.requests[5].Messages
	if asked[len(asked)-1].Content[0].Text != compactionSummaryRequest {
		t.Fatalf("summary request ends with %+v", asked[len(asked)-1])
	}
	if p.requests[6].MaxTokens <= p.requests[5].MaxTokens {
		t.Fatalf("cut-off summary was not retried with more room: %d then %d", p.requests[5].MaxTokens, p.requests[6].MaxTokens)
	}
	checkpoint := p.requests[7].Messages[0].Content[0].Text
	for _, want := range []string{"whole summary", "> Refactor the parser.", "> Never touch vendor/."} {
		if !strings.Contains(checkpoint, want) {
			t.Fatalf("checkpoint lacks %q:\n%s", want, checkpoint)
		}
	}
}

// A provider that reports no window must not leave a long task uncompacted.
func TestUnknownContextWindowStillCompactsUnderPressure(t *testing.T) {
	a, _ := setup(t, &scriptedProvider{}, tools.NewRegistry(), permission.ModeAllow)
	a.model.ContextWindow = 0
	a.opts.Compaction = CompactionOptions{AutoThresholdPercent: 80}
	a.latestContextTokens = assumedContextWindow * 9 / 10
	if !a.pressureCompactionDue(nil) {
		t.Fatal("no compaction for a model without a reported window")
	}
}
