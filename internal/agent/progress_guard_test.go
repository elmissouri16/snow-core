package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// policyProvider stands in for the model: next picks one tool call from the
// visible request, or finishes the turn by returning an empty name.
type policyProvider struct {
	scriptedProvider
	next        func(step int, req protocol.ChatRequest) (name, args string)
	steps       int
	compactions int
	tokens      int
	guardHints  int
}

func (p *policyProvider) Chat(ctx context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	input := estimateRequestTokens(req.Messages, req.System, req.Tools)
	p.tokens += input
	if strings.Contains(req.System, "working-state checkpoint") {
		p.compactions++
		return &sliceStream{ctx: ctx, evs: []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "checkpoint"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}}, nil
	}
	for _, fragment := range req.InternalContext {
		if fragment.Source == "loop-guard" {
			p.guardHints++
		}
	}
	name, args := p.next(p.steps, req)
	p.steps++
	if name == "" {
		return &sliceStream{ctx: ctx, evs: []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "done"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}}, nil
	}
	return &sliceStream{ctx: ctx, evs: []protocol.StreamEvent{
		{Type: protocol.EvStreamUsage, Usage: &protocol.Usage{Input: input}},
		{Type: protocol.EvStreamToolCallDone, ToolCallID: fmt.Sprintf("call-%d", p.steps), ToolName: name, Arguments: []byte(args)},
		{Type: protocol.EvStreamDone, StopReason: protocol.StopToolUse},
	}}, nil
}

const progressRunCap = 300

// missingFile returns the first of count files whose body is not in context.
func missingFile(req protocol.ChatRequest, count int) (string, string) {
	var visible strings.Builder
	for _, message := range req.Messages {
		if message.Role == protocol.RoleTool {
			for _, block := range message.Content {
				visible.WriteString(block.Text)
			}
		}
	}
	for i := range count {
		if !strings.Contains(visible.String(), fmt.Sprintf("body of file %d:", i)) {
			return "read", fmt.Sprintf(`{"path":"%d"}`, i)
		}
	}
	return "", ""
}

func runProgressScenario(t *testing.T, window int, next func(int, protocol.ChatRequest) (string, string)) (*policyProvider, error) {
	t.Helper()
	registry := tools.NewRegistry()
	edits, polls := 0, 0
	run := func(name string) func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
		return func(_ context.Context, raw json.RawMessage, _ tools.ToolHost) tools.ToolResult {
			var args struct{ Path string }
			_ = json.Unmarshal(raw, &args)
			switch name {
			case "read":
				return tools.TextResult("body of file " + args.Path + ":" + strings.Repeat(" data", 150))
			case "edit":
				edits++
				return tools.TextResult("Replaced 1 occurrence(s) in " + args.Path)
			case "bash":
				return tools.TextResult("FAIL: same failure as before")
			default:
				polls++
				return tools.TextResult("still running")
			}
		}
	}
	for _, name := range []string{"read", "edit", "bash", "process_status"} {
		if err := registry.Register(&testTool{name: name, schema: protocol.ToolSchema{Name: name, Parameters: []byte(`{"type":"object"}`)}, runFunc: run(name)}); err != nil {
			t.Fatal(err)
		}
	}
	p := &policyProvider{next: next}
	a, _ := setup(t, p, registry, permission.ModeAllow)
	a.opts.MaxTurns = progressRunCap
	a.model.ContextWindow = window
	if window > 0 {
		a.opts.Compaction = CompactionOptions{RetainTokens: 1, MinRetainedTurns: 2, SummaryMaxTokens: 128, Fallback: "local", AutoThresholdPercent: 80, HistoricalToolResultThreshold: 8 << 10}
	}
	err := a.Prompt(context.Background(), "do the task")
	outcome := "finished"
	if err != nil {
		outcome = err.Error()
	}
	t.Logf("RESULT %s steps=%d tokens=%d compactions=%d hints=%d outcome=%q", t.Name(), p.steps, p.tokens, p.compactions, p.guardHints, outcome)
	return p, err
}

func TestNoProgressLoopsStop(t *testing.T) {
	cycle := func(calls ...[2]string) func(int, protocol.ChatRequest) (string, string) {
		return func(step int, _ protocol.ChatRequest) (string, string) {
			call := calls[step%len(calls)]
			return call[0], call[1]
		}
	}
	for name, scenario := range map[string]struct {
		window int
		next   func(int, protocol.ChatRequest) (string, string)
	}{
		"compaction re-read": {1200, func(_ int, req protocol.ChatRequest) (string, string) { return missingFile(req, 12) }},
		"identical":          {0, cycle([2]string{"read", `{"path":"1"}`})},
		"alternating":        {0, cycle([2]string{"read", `{"path":"1"}`}, [2]string{"read", `{"path":"2"}`})},
		"three way":          {0, cycle([2]string{"read", `{"path":"1"}`}, [2]string{"bash", `{"command":"go test"}`}, [2]string{"read", `{"path":"2"}`})},
		"edit flip-flop":     {0, cycle([2]string{"edit", `{"path":"1","new":"a"}`}, [2]string{"edit", `{"path":"1","new":"b"}`})},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := runProgressScenario(t, scenario.window, scenario.next)
			if err == nil || !strings.Contains(err.Error(), "no progress") {
				t.Fatalf("loop was not stopped: steps=%d err=%v", p.steps, err)
			}
			if scenario.window > 0 && p.compactions < 2 {
				t.Fatalf("scenario did not exercise repeated compaction: %d", p.compactions)
			}
			if p.guardHints == 0 {
				t.Fatal("loop stopped without first reminding the model")
			}
		})
	}
}

func TestProductiveLongTurnsAreNotStopped(t *testing.T) {
	const steps = 200
	finishAfter := func(next func(int) (string, string)) func(int, protocol.ChatRequest) (string, string) {
		return func(step int, _ protocol.ChatRequest) (string, string) {
			if step >= steps {
				return "", ""
			}
			return next(step)
		}
	}
	for name, next := range map[string]func(int, protocol.ChatRequest) (string, string){
		"reading new files": finishAfter(func(step int) (string, string) { return "read", fmt.Sprintf(`{"path":"%d"}`, step) }),
		// The same failing test is expected while each step tries a new fix.
		"edit then same test": finishAfter(func(step int) (string, string) {
			if step%2 == 0 {
				return "edit", fmt.Sprintf(`{"path":"1","new":"%d"}`, step)
			}
			return "bash", `{"command":"go test"}`
		}),
		// Context loss legitimately costs one full second look.
		"re-reading everything once": finishAfter(func(step int) (string, string) {
			return "read", fmt.Sprintf(`{"path":"%d"}`, step%(steps/2))
		}),
		"polling a process": finishAfter(func(int) (string, string) { return "process_status", `{"id":"1"}` }),
	} {
		t.Run(name, func(t *testing.T) {
			p, err := runProgressScenario(t, 0, next)
			if err != nil || p.steps != steps+1 {
				t.Fatalf("productive turn was interrupted: steps=%d err=%v", p.steps, err)
			}
		})
	}
}

func TestProgressGuardAllowsWaitingAndRepeatsAfterAChange(t *testing.T) {
	a := &Agent{}
	out := []protocol.ContentBlock{protocol.NewTextBlock("same")}
	args := json.RawMessage(`{"command":"wait-for-ci"}`)
	for range staleStepLimit * 3 {
		a.observeToolProgress("bash", args, out, false, waitingCallDuration)
		if err := a.finishProgressStep(); err != nil {
			t.Fatalf("waiting call counted as a loop: %v", err)
		}
	}
	a.observeToolProgress("edit", json.RawMessage(`{"path":"a"}`), out, false, 0)
	_ = a.finishProgressStep()
	a.observeToolProgress("bash", args, out, false, 0)
	_ = a.finishProgressStep()
	if a.progress.staleSteps != 0 {
		t.Fatalf("check after a change counted as stale: %d", a.progress.staleSteps)
	}
}
