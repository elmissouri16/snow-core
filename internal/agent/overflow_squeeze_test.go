package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Large recent results used to end the turn with "no complete older turns are
// available to compact".
func TestContextOverflowShortensRecentToolResults(t *testing.T) {
	p := &scriptedProvider{scripts: [][]protocol.StreamEvent{
		{{Type: protocol.EvStreamError, Err: errors.New("maximum context length exceeded")}},
		{{Type: protocol.EvStreamTextDelta, Text: "recovered"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}},
	}}
	a, store := setup(t, p, nil, permission.ModeDeny)
	a.opts.Compaction = CompactionOptions{Fallback: "local", AutoThresholdPercent: 80}
	full := strings.Repeat("output line\n", 1000)
	call := protocol.ContentBlock{Type: protocol.BlockToolCall, ToolCallID: "call-1", Name: "bash", Arguments: []byte(`{}`)}
	for _, message := range []protocol.Message{
		protocol.NewUserMessage("", "", "run it"),
		{Role: protocol.RoleAssistant, StopReason: protocol.StopToolUse, Content: []protocol.ContentBlock{call}},
		{Role: protocol.RoleTool, ToolCallID: "call-1", ToolName: "bash", Content: []protocol.ContentBlock{protocol.NewTextBlock(full)}},
	} {
		message.ID = fmt.Sprintf("m-%d", len(message.Content[0].Text)+len(message.Role))
		entry := session.Entry{Type: session.EntryMessage, ID: message.ID, ParentID: store.BranchTip(), Message: &message}
		if err := store.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Prompt(context.Background(), "continue"); err != nil {
		t.Fatal(err)
	}
	if p.call != 2 {
		t.Fatalf("calls=%d", p.call)
	}
	for _, message := range p.requests[1].Messages {
		if message.Role == protocol.RoleTool && len(message.Content[0].Text) >= squeezedToolResultBytes {
			t.Fatalf("retry result bytes=%d", len(message.Content[0].Text))
		}
	}
}
