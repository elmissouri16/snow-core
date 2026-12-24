package agent

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A process that resumes a session must build requests with the same
// environment text, loaded tools and shortened results as the one before it.
func TestResumedSessionKeepsRequestState(t *testing.T) {
	store := session.NewMemoryStore(session.Options{CWD: "/work"})
	reply := []protocol.StreamEvent{{Type: protocol.EvStreamTextDelta, Text: "ok"}, {Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}
	open := func(branch string) (*Agent, *scriptedProvider) {
		t.Helper()
		provider := &scriptedProvider{scripts: [][]protocol.StreamEvent{reply, reply}}
		environment := "Working directory: /work\nBranch: " + branch
		a, err := New(Options{
			Provider: provider, Registry: tools.NewRegistry(), Session: store,
			Permission:   permission.NewService(permission.ModeDeny, nil),
			SystemPrompt: "base\n" + environment, Environment: environment,
			Model: protocol.Model{Provider: "scripted", ID: "m1"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return a, provider
	}
	prompt := func(a *Agent) {
		t.Helper()
		if err := a.Prompt(context.Background(), "go"); err != nil {
			t.Fatal(err)
		}
	}

	first, firstProvider := open("main")
	first.mu.Lock()
	first.loadedDeferred = []string{"webfetch"}
	first.markRequestStateLocked(loadedToolsMeta)
	first.squeezed = map[string]bool{"m7": true}
	first.markRequestStateLocked(shortenedResultsMeta)
	first.mu.Unlock()
	prompt(first)

	second, secondProvider := open("feature")
	if !slices.Equal(second.loadedDeferred, []string{"webfetch"}) || !second.squeezed["m7"] {
		t.Fatalf("restored tools = %v, shortened = %v", second.loadedDeferred, second.squeezed)
	}
	prompt(second)
	prompt(second)
	if got, want := secondProvider.requests[0].System, firstProvider.requests[0].System; got != want {
		t.Fatalf("system prompt changed on resume:\n%q\n%q", want, got)
	}
	updates := 0
	for _, request := range secondProvider.requests {
		for _, fragment := range request.InternalContext {
			if fragment.Source == environmentSource && strings.Contains(fragment.Text, "Branch: feature") {
				updates++
			}
		}
	}
	if updates != 1 {
		t.Fatalf("environment updates = %d", updates)
	}
}

func TestResumedContextTokensIgnoreUsageFromBeforeCompaction(t *testing.T) {
	store := session.NewMemoryStore(session.Options{})
	add := func(entry session.Entry) {
		t.Helper()
		if err := store.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
	message := func(m protocol.Message) {
		add(session.Entry{Type: session.EntryMessage, ID: m.ID, Message: &m})
	}
	message(protocol.NewUserMessage("u1", "", "one"))
	message(protocol.NewAssistantMessage("a1", "", "p", "m", nil, protocol.StopStop, &protocol.Usage{Input: 500}))
	message(protocol.NewUserMessage("u2", "", "two"))
	add(session.Entry{Type: session.EntryCompaction, ID: "c1", Summary: "did one", CompactedThrough: "a1"})
	context := func() int {
		t.Helper()
		messages, err := store.ContextMessages()
		if err != nil {
			t.Fatal(err)
		}
		return resumedContextTokens(store, messages)
	}
	if got := context(); got != 0 {
		t.Fatalf("before a new request = %d", got)
	}
	// A step marker sits between the compaction marker and the reply.
	add(session.Entry{Type: session.EntryMeta, ID: "s1", Key: session.MetaAgentStep, Value: "provider"})
	message(protocol.NewAssistantMessage("a2", "", "p", "m", nil, protocol.StopStop, &protocol.Usage{Input: 91}))
	if got := context(); got != 91 {
		t.Fatalf("after a new request = %d", got)
	}
}
