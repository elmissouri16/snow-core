package compact

import (
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func assistant(id, parent string, content []protocol.ContentBlock) protocol.Message {
	return protocol.NewAssistantMessage(id, parent, "p", "m", content, protocol.StopStop, nil)
}

func TestPlannerWithOptionsKeepsCompleteTurnsAndRealBoundary(t *testing.T) {
	msgs := []protocol.Message{
		{ID: "compaction-old", Role: protocol.RoleCustom, Content: []protocol.ContentBlock{protocol.NewTextBlock("old summary")}},
		protocol.NewUserMessage("u1", "", "first"),
		assistant("a1", "u1", []protocol.ContentBlock{{Type: protocol.BlockToolCall, ToolCallID: "c1", Name: "read"}}),
		protocol.NewToolResultMessage("t1", "a1", "c1", "read", []protocol.ContentBlock{protocol.NewTextBlock("result")}, false),
		assistant("a2", "t1", []protocol.ContentBlock{protocol.NewTextBlock("done")}),
		protocol.NewUserMessage("u2", "a2", "second"), assistant("a3", "u2", []protocol.ContentBlock{protocol.NewTextBlock("done2")}),
		protocol.NewUserMessage("u3", "a3", "third"), assistant("a4", "u3", []protocol.ContentBlock{protocol.NewTextBlock("done3")}),
	}
	plan := PlannerWithOptions(msgs, PlannerOptions{RetainTokens: 1, MinRetainedTurns: 2})
	if plan.KeepFrom != 5 || plan.BoundaryID != "a2" {
		t.Fatalf("plan=%+v", plan)
	}
	for _, msg := range msgs[plan.KeepFrom:] {
		if msg.ToolCallID == "c1" {
			t.Fatal("tool result split into retained tail")
		}
	}
}

// A large earlier turn is cut between its tool cycles when the newest turn is
// too young to hold the cut.
func TestPlannerCutsInsideAnEarlierTurnWhenTheTailStaysLarge(t *testing.T) {
	big := strings.Repeat("x", 4000)
	cycle := func(id string) []protocol.Message {
		return []protocol.Message{
			{ID: "a" + id, Role: protocol.RoleAssistant, StopReason: protocol.StopToolUse, Content: []protocol.ContentBlock{{Type: protocol.BlockToolCall, ToolCallID: id, Name: "read"}}},
			{ID: "r" + id, Role: protocol.RoleTool, ToolCallID: id, Content: []protocol.ContentBlock{protocol.NewTextBlock(big)}},
		}
	}
	msgs := []protocol.Message{
		protocol.NewUserMessage("u1", "", "hi"),
		{ID: "d1", Role: protocol.RoleAssistant, StopReason: protocol.StopStop},
		protocol.NewUserMessage("u2", "", "long task"),
	}
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		msgs = append(msgs, cycle(id)...)
	}
	msgs = append(msgs, protocol.Message{ID: "d2", Role: protocol.RoleAssistant, StopReason: protocol.StopStop}, protocol.NewUserMessage("u3", "", "next"))
	msgs = append(msgs, cycle("6")...)
	plan := PlannerWithOptions(msgs, PlannerOptions{RetainTokens: 2500, MinRetainedTurns: 3, MaxTailTokens: 3000})
	if tail := estimateTokens(msgs[plan.KeepFrom:]); plan.KeepFrom <= 2 || tail > 3000 {
		t.Fatalf("keep from %d leaves %d tokens", plan.KeepFrom, tail)
	}
}

// Nothing can be dropped as a whole turn, and the newest turn has one cycle, so
// the cut falls inside the large earlier turn.
func TestPlannerCutsInsideAnEarlierTurnWithoutAnyOtherPlan(t *testing.T) {
	cycle := func(id string) []protocol.Message {
		return []protocol.Message{
			{ID: "a" + id, Role: protocol.RoleAssistant, StopReason: protocol.StopToolUse, Content: []protocol.ContentBlock{{Type: protocol.BlockToolCall, ToolCallID: id, Name: "read"}}},
			{ID: "r" + id, Role: protocol.RoleTool, ToolCallID: id, Content: []protocol.ContentBlock{protocol.NewTextBlock(strings.Repeat("x", 4000))}},
		}
	}
	msgs := []protocol.Message{
		{ID: "compaction-c", Role: protocol.RoleCustom, Content: []protocol.ContentBlock{protocol.NewTextBlock("summary")}},
		protocol.NewUserMessage("u1", "", "long task"),
	}
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		msgs = append(msgs, cycle(id)...)
	}
	msgs = append(msgs, protocol.Message{ID: "d", Role: protocol.RoleAssistant, StopReason: protocol.StopStop}, protocol.NewUserMessage("u2", "", "next"))
	msgs = append(msgs, cycle("6")...)
	plan := PlannerWithOptions(msgs, PlannerOptions{RetainTokens: 2500, MinRetainedTurns: 3, MaxTailTokens: 3000})
	if len(plan.CompactionCandidates) == 0 || estimateTokens(msgs[plan.KeepFrom:]) > 3000 {
		t.Fatalf("keep from %d", plan.KeepFrom)
	}
}

func TestCheckpointRecordsOnlyFailedResultsAsFailures(t *testing.T) {
	result := func(tool, text string) []protocol.Message {
		return []protocol.Message{{Role: protocol.RoleTool, ToolName: tool, ToolCallID: "c", Content: []protocol.ContentBlock{protocol.NewTextBlock(text)}}}
	}
	for _, test := range []struct {
		tool, text string
		failed     bool
	}{
		{"read", "if err != nil { return errors.New(\"failed\") }", false},
		{"bash", "exit code 1\nFAIL", true},
	} {
		summary, err := DefaultSummarizer(t.Context(), result(test.tool, test.text))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(summary, "for the recorded failure"); got != test.failed {
			t.Fatalf("%s result recorded as failure = %v:\n%s", test.tool, got, summary)
		}
	}
}
