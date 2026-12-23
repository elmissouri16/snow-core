package compact

import (
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestWorkStateKeepsUnfinishedPlanAcrossCompactions(t *testing.T) {
	call := func(arguments string) protocol.Message {
		return protocol.Message{Role: protocol.RoleAssistant, Content: []protocol.ContentBlock{
			{Type: protocol.BlockToolCall, Name: "update_plan", Arguments: []byte(arguments)},
		}}
	}
	open := call(`{"plan":[{"step":"fix\n## parser","status":"in_progress"}]}`)

	first := WithWorkState("# Working State Checkpoint", []protocol.Message{open}, nil, []string{"proc-1 dev server"})
	for _, want := range []string{"- [in_progress] fix ## parser", "check with process_status: proc-1 dev server"} {
		if !strings.Contains(first, want) {
			t.Fatalf("checkpoint lacks %q:\n%s", want, first)
		}
	}
	earlier := protocol.Message{Role: protocol.RoleCustom, Content: []protocol.ContentBlock{protocol.NewTextBlock(first)}}
	second := WithWorkState(first, []protocol.Message{earlier}, nil, nil)
	if !strings.Contains(second, "- [in_progress] fix ## parser") || strings.Contains(second, "proc-1") {
		t.Fatalf("second checkpoint:\n%s", second)
	}
	done := call(`{"plan":[{"step":"fix parser","status":"completed"}]}`)
	for name, got := range map[string]string{
		"finished":      WithWorkState("base", []protocol.Message{earlier, done}, nil, nil),
		"still in view": WithWorkState("base", []protocol.Message{open}, []protocol.Message{open}, nil),
	} {
		if got != "base" {
			t.Fatalf("%s plan was recorded:\n%s", name, got)
		}
	}
}
