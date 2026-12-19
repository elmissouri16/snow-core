package permission

import (
	"context"
	"testing"
)

type countingAsker struct {
	decision Decision
	asked    int
}

func (a *countingAsker) Ask(context.Context, Request) (Decision, error) {
	a.asked++
	return a.decision, nil
}

func TestSandboxedAndOutsideRequests(t *testing.T) {
	inside := Request{Tool: "bash", Risk: RiskExec, ScopeKey: "k", Rememberable: true, Sandboxed: true}
	outside := Request{Tool: "bash", Risk: RiskExec, ScopeKey: "k", NeedsApproval: true}
	for _, test := range []struct {
		name  string
		mode  Mode
		req   Request
		want  Decision
		asked int
	}{
		{"ask runs sandboxed", ModeAsk, inside, DecisionAllow, 0},
		{"deny still denies sandboxed", ModeDeny, inside, DecisionDeny, 0},
		{"allow runs sandboxed", ModeAllow, inside, DecisionAllow, 0},
		{"ask asks outside", ModeAsk, outside, DecisionAllow, 2},
		{"allow asks outside", ModeAllow, outside, DecisionAllow, 2},
		{"deny denies outside", ModeDeny, outside, DecisionDeny, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			asker := &countingAsker{decision: DecisionAllowSession}
			service := NewService(test.mode, asker)
			for range 2 { // an approval must not carry over to the next command
				if got, err := service.Authorize(t.Context(), test.req); err != nil || got != test.want {
					t.Fatalf("got %s, %v", got, err)
				}
			}
			if asker.asked != test.asked {
				t.Fatalf("asked %d times, want %d", asker.asked, test.asked)
			}
		})
	}
	if got, _ := NewService(ModeAllow, nil).Authorize(t.Context(), outside); got != DecisionDeny {
		t.Fatalf("nobody to ask: %s", got)
	}
	service := NewService(ModeAsk, nil)
	service.Remember(inside, DecisionDeny)
	if got, _ := service.Authorize(t.Context(), inside); got != DecisionDeny {
		t.Fatalf("remembered denial: %s", got)
	}
}
