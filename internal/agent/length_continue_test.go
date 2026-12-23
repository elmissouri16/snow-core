package agent

import (
	"context"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestCutOffResponseIsContinuedAFewTimes(t *testing.T) {
	cut := []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "part"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopLength}}
	done := []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "end"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}
	for _, test := range []struct {
		scripts  [][]protocol.StreamEvent
		calls    int
		warnings int
	}{
		{scripts: [][]protocol.StreamEvent{cut, done}, calls: 2},
		{scripts: [][]protocol.StreamEvent{cut, cut, cut, cut, done}, calls: 1 + maxLengthContinuations, warnings: 1},
	} {
		provider := &scriptedProvider{scripts: test.scripts}
		a, _ := setup(t, provider, tools.NewRegistry(), permission.ModeDeny)
		warnings := 0
		a.Subscribe(func(event protocol.AgentEvent) {
			if event.Type == protocol.EvError && event.Message == lengthExhaustedMessage {
				warnings++
			}
		})
		if err := a.Prompt(context.Background(), "write it all"); err != nil {
			t.Fatal(err)
		}
		if err := a.DrainEvents(context.Background()); err != nil {
			t.Fatal(err)
		}
		if provider.call != test.calls || warnings != test.warnings {
			t.Fatalf("calls=%d warnings=%d, want %d and %d", provider.call, warnings, test.calls, test.warnings)
		}
		if internal := provider.requests[1].InternalContext; len(internal) == 0 || internal[len(internal)-1].Text != lengthContinueText {
			t.Fatalf("second request context=%+v", internal)
		}
	}
}
