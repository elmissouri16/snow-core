package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/artifact"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestRequestPruningLeavesSentResultsUnchanged(t *testing.T) {
	local, err := artifact.NewLocalStore(t.TempDir(), artifact.DefaultMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	store := session.NewMemoryStore(session.Options{ID: "projection"})
	t.Cleanup(func() { _, _ = store.Close(), local.Close() })
	a := &Agent{opts: Options{Session: store, Artifacts: local}}
	ctx := context.Background()

	body := func(n int) []protocol.ContentBlock {
		return []protocol.ContentBlock{protocol.NewTextBlock(strings.Repeat("a", n))}
	}
	spilled := a.spillToolResult(ctx, "read", "big", body(100_000), nil)
	fullRef := compactedArtifactReferences([]protocol.Message{{Role: protocol.RoleTool, Content: spilled}})
	call := protocol.Message{Role: protocol.RoleAssistant, StopReason: protocol.StopToolUse, Content: []protocol.ContentBlock{{Type: protocol.BlockToolCall}}}
	request := func(after ...protocol.Message) []protocol.Message {
		return append([]protocol.Message{
			call,
			protocol.NewToolResultMessage("r1", "", "small", "read", body(15_000), false),
			protocol.NewToolResultMessage("r2", "", "big", "read", spilled, false),
		}, after...)
	}

	// Results stay as they were first sent after the model has answered.
	got := a.pruneRequestToolResults(ctx, request(protocol.Message{Role: protocol.RoleAssistant, StopReason: protocol.StopStop}))
	if len(got[1].Content[0].Text) != 15_000 || got[2].Content[0].Text != spilled[0].Text {
		t.Fatalf("sent results rewritten: %d, %d", len(got[1].Content[0].Text), len(got[2].Content[0].Text))
	}

	// Summarizer input is shortened and keeps pointing at the full result.
	summarized := a.pruneHistoricalToolResults(ctx, request())
	refs := compactedArtifactReferences(summarized[2:3])
	if len(summarized[1].Content[0].Text) > 8<<10 || len(fullRef) != 1 || len(refs) != 1 || refs[0] != fullRef[0] {
		t.Fatalf("summarizer input: %d bytes, refs %v, want %v", len(summarized[1].Content[0].Text), refs, fullRef)
	}
}
