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

// A text-only model gets a note for a tool image, a reasoning-only reply is
// asked again, and a subdirectory's instructions arrive after its first read.
func TestImageNoteEmptyAnswerRetryAndNestedInstructions(t *testing.T) {
	tool := &testTool{name: "read", schema: protocol.ToolSchema{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}, runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
		return tools.ToolResult{Content: []protocol.ContentBlock{{Type: protocol.BlockImage, MIMEType: "image/png", Data: []byte("png")}}}
	}}
	registry := tools.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	call := func(id string) []protocol.StreamEvent {
		return []protocol.StreamEvent{{Type: protocol.EvStreamToolCallDone, ToolCallID: id, ToolName: "read", Arguments: json.RawMessage(`{"path":"web/a.js"}`)}, {Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse}}
	}
	provider := &scriptedProvider{scripts: [][]protocol.StreamEvent{
		call("c1"), call("c2"),
		{{Type: protocol.EvStreamThinkingDelta, Text: "hmm"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}},
		{{Type: protocol.EvStreamTextDelta, Text: "done"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}},
	}}
	a, _ := setup(t, provider, registry, permission.ModeAllow)
	a.opts.NestedInstructions = func(path string) []NestedInstruction {
		return []NestedInstruction{{Path: "web/AGENTS.md", Content: "Use tabs."}}
	}
	if err := a.Prompt(context.Background(), "look"); err != nil {
		t.Fatal(err)
	}
	if provider.call != 4 {
		t.Fatalf("calls = %d", provider.call)
	}
	for _, message := range provider.requests[1].Messages {
		if message.Role == protocol.RoleTool && !strings.Contains(message.Content[0].Text, "cannot view images") {
			t.Fatalf("tool image reached a text-only model: %+v", message.Content)
		}
	}
	if got := provider.requests[1].InternalContext; len(got) != 1 || !strings.Contains(got[0].Text, "Use tabs.") {
		t.Fatalf("nested instructions = %+v", got)
	}
	if got := provider.requests[2].InternalContext; len(got) != 0 {
		t.Fatalf("instructions repeated: %+v", got)
	}
	if got := provider.requests[3].InternalContext; len(got) != 1 || got[0].Source != "empty-answer" {
		t.Fatalf("empty answer retry = %+v", got)
	}
}

// A blank reply straight after silent tool work is asked about once.
func TestBlankReplyAfterToolsIsAskedOnce(t *testing.T) {
	tool := &testTool{name: "read", schema: protocol.ToolSchema{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}, runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
		return tools.ToolResult{Content: []protocol.ContentBlock{{Type: protocol.BlockText, Text: "ok"}}}
	}}
	registry := tools.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	blank := []protocol.StreamEvent{{Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}
	provider := &scriptedProvider{scripts: [][]protocol.StreamEvent{
		{{Type: protocol.EvStreamToolCallDone, ToolCallID: "c1", ToolName: "read", Arguments: json.RawMessage(`{}`)}, {Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse}},
		blank, blank,
	}}
	a, _ := setup(t, provider, registry, permission.ModeAllow)
	if err := a.Prompt(context.Background(), "look"); err != nil {
		t.Fatal(err)
	}
	if provider.call != 3 {
		t.Fatalf("calls = %d", provider.call)
	}
}
