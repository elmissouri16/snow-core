package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestFinishCheckAsksOnceForUnverifiedChanges(t *testing.T) {
	type call struct{ name, args string }
	edit := call{"edit", `{"path":"a"}`}
	passing, failing := call{"bash", `{"command":"pass"}`}, call{"bash", `{"command":"fail"}`}
	for name, tc := range map[string]struct {
		calls    []call
		disabled bool
		mode     protocol.CollaborationMode
		want     int
	}{
		"edited and never checked":   {calls: []call{edit}, want: 1},
		"checked after editing":      {calls: []call{edit, passing}},
		"edited again after a check": {calls: []call{edit, passing, edit}, want: 1},
		"check failed":               {calls: []call{edit, failing}, want: 1},
		"nothing edited":             {calls: []call{passing}},
		"disabled":                   {calls: []call{edit}, disabled: true},
		"plan mode":                  {mode: protocol.ModePlan},
	} {
		t.Run(name, func(t *testing.T) {
			registry := tools.NewRegistry()
			for _, tool := range []string{"edit", "bash"} {
				if err := registry.Register(&testTool{name: tool, schema: protocol.ToolSchema{Name: tool, Parameters: []byte(`{"type":"object"}`)}, runFunc: func(_ context.Context, raw json.RawMessage, _ tools.ToolHost) tools.ToolResult {
					if string(raw) == failing.args {
						return tools.TextResult("exit code 1\nFAIL")
					}
					return tools.TextResult("ok")
				}}); err != nil {
					t.Fatal(err)
				}
			}
			asked := 0
			p := &policyProvider{next: func(step int, req protocol.ChatRequest) (string, string) {
				for _, fragment := range req.InternalContext {
					if fragment.Source == "finish-check" {
						asked++
					}
				}
				if step < len(tc.calls) {
					return tc.calls[step].name, tc.calls[step].args
				}
				return "", ""
			}}
			a, _ := setup(t, p, registry, permission.ModeAllow)
			a.opts.FinishCheck = !tc.disabled
			if tc.mode != "" {
				if err := a.SetMode(tc.mode); err != nil {
					t.Fatal(err)
				}
				a.finish.unverified = true
			}
			if err := a.Prompt(t.Context(), "change it"); err != nil {
				t.Fatal(err)
			}
			if want := len(tc.calls) + 1 + tc.want; asked != tc.want || p.steps != want {
				t.Fatalf("asked=%d steps=%d, want %d and %d", asked, p.steps, tc.want, want)
			}
		})
	}
}

func TestFinishCheckKeepsFollowUpsQueuedUntilAnswered(t *testing.T) {
	registry := tools.NewRegistry()
	for _, tool := range []string{"edit", "bash"} {
		if err := registry.Register(&testTool{name: tool, schema: protocol.ToolSchema{Name: tool, Parameters: []byte(`{"type":"object"}`)}, runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
			return tools.TextResult("ok")
		}}); err != nil {
			t.Fatal(err)
		}
	}
	var a *Agent
	var checkStep, followStep int
	p := &policyProvider{}
	p.next = func(step int, req protocol.ChatRequest) (string, string) {
		if step == 0 {
			if err := a.FollowUp("then this"); err != nil {
				t.Error(err)
			}
			return "edit", `{"path":"a"}`
		}
		for _, fragment := range req.InternalContext {
			if fragment.Source == "finish-check" {
				checkStep = step
			}
		}
		if last := req.Messages[len(req.Messages)-1]; last.Role == protocol.RoleUser && last.Content[0].Text == "then this" {
			followStep = step
		}
		return "", ""
	}
	a, _ = setup(t, p, registry, permission.ModeAllow)
	a.opts.FinishCheck = true
	if err := a.Prompt(t.Context(), "change it"); err != nil {
		t.Fatal(err)
	}
	if checkStep != 2 || followStep != 3 {
		t.Fatalf("check at step %d, follow-up at step %d", checkStep, followStep)
	}
}

// dropOnceProvider fails the first request that carries the reminder.
type dropOnceProvider struct {
	policyProvider
	dropped bool
}

func (p *dropOnceProvider) Chat(ctx context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	for _, fragment := range req.InternalContext {
		if fragment.Source == "finish-check" && !p.dropped {
			p.dropped = true
			return nil, &provider.AdvisedError{Err: errors.New("connection reset"), Advice: provider.RetryAdvice{Kind: provider.RetryTransient}}
		}
	}
	return p.policyProvider.Chat(ctx, req)
}

func TestFinishCheckSurvivesAProviderRetry(t *testing.T) {
	registry := tools.NewRegistry()
	for _, tool := range []string{"edit", "bash"} {
		if err := registry.Register(&testTool{name: tool, schema: protocol.ToolSchema{Name: tool, Parameters: []byte(`{"type":"object"}`)}, runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult {
			return tools.TextResult("ok")
		}}); err != nil {
			t.Fatal(err)
		}
	}
	asked := 0
	p := &dropOnceProvider{policyProvider: policyProvider{next: func(step int, req protocol.ChatRequest) (string, string) {
		for _, fragment := range req.InternalContext {
			if fragment.Source == "finish-check" {
				asked++
			}
		}
		if step == 0 {
			return "edit", `{"path":"a"}`
		}
		return "", ""
	}}}
	a, _ := setup(t, p, registry, permission.ModeAllow)
	a.opts.FinishCheck = true
	a.opts.Retry.Normal = fastRetryProfile(3)
	if err := a.Prompt(t.Context(), "change it"); err != nil {
		t.Fatal(err)
	}
	if !p.dropped || asked != 1 {
		t.Fatalf("dropped=%t asked=%d", p.dropped, asked)
	}
}
