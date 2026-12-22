package subagent

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elmissouri16/snow-core/internal/agent"
	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/provider/fake"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// failingAfterProvider answers its first ok requests, then fails.
type failingAfterProvider struct {
	*fake.Provider
	ok    int32
	calls atomic.Int32
}

func (p *failingAfterProvider) Chat(ctx context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	if p.calls.Add(1) > p.ok {
		return nil, errors.New("child provider down")
	}
	return p.Provider.Chat(ctx, req)
}

type storeChild struct {
	*agent.Agent
	store *session.MemoryStore
}

func (c storeChild) LatestAssistantMessage() (protocol.Message, bool, error) {
	return c.store.LatestAssistantMessage()
}

// A forked child's history holds the parent's answers and its own earlier ones.
// A task that writes nothing must not report either as its result.
func TestFailedTaskDoesNotReportEarlierAnswer(t *testing.T) {
	const parentAnswer = "parent answer"
	for _, succeeded := range []int32{0, 1} {
		st := session.NewMemoryStore(session.Options{})
		user := protocol.NewUserMessage("u1", "", "run the tests")
		answer := protocol.NewAssistantMessage("a1", "u1", "fake", "m", []protocol.ContentBlock{protocol.NewTextBlock(parentAnswer)}, protocol.StopStop, nil)
		if err := st.AppendBatch([]session.Entry{
			{Type: session.EntryMessage, ID: user.ID, ParentID: st.BranchTip(), Message: &user},
			{Type: session.EntryMessage, ID: answer.ID, ParentID: user.ID, Message: &answer},
		}); err != nil {
			t.Fatal(err)
		}
		root := rootAgent(t, st)
		m := New(context.Background(), Limits{
			MaxConcurrentThreads: 1, MaxAgentsPerSession: 2, MaxDepth: 1,
			TaskTimeout: 5 * time.Second, MinWait: time.Millisecond, DefaultWait: time.Second, MaxWait: 5 * time.Second,
			DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}},
		})
		factory := ChildFactoryFunc(func(_ context.Context, spec ChildSpec) (ChildRuntime, error) {
			store, err := ForkContext(spec.ParentMessages, spec.ForkTurns, t.TempDir(), spec.State.Agent.ThreadID)
			if err != nil {
				return nil, err
			}
			provider := &failingAfterProvider{Provider: fake.New([]fake.Step{{Kind: fake.StepText, Text: "child answer"}, {Kind: fake.StepDone, Stop: protocol.StopStop}}), ok: succeeded}
			a, err := agent.New(agent.Options{Provider: provider, Registry: tools.NewRegistry(), Session: store, Permission: permission.NewService(permission.ModeDeny, nil), Model: protocol.Model{Provider: "fake", ID: "m", SupportsTools: true}})
			if err != nil {
				return nil, err
			}
			return storeChild{a, store}, nil
		})
		if err := m.Bind(root, factory, root.Publish, st); err != nil {
			t.Fatal(err)
		}
		if err := m.Ready(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Spawn(t.Context(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "check", Task: "check", ForkTurns: "all"}); err != nil {
			t.Fatal(err)
		}
		if succeeded == 1 {
			awaitToolState(t, m, "check", protocol.AgentCompleted)
			if first, err := m.Get(t.Context(), "check"); err != nil || first.Result == "" || first.Result == parentAnswer {
				t.Fatalf("first task result=%q", first.Result)
			}
			if err := m.Followup(t.Context(), m.RootCaller(), "check", "again"); err != nil {
				t.Fatal(err)
			}
		}
		awaitToolState(t, m, "check", protocol.AgentErrored)
		if state, err := m.Get(t.Context(), "check"); err != nil || state.Result != "" {
			t.Fatalf("after %d successful tasks: failed task result=%q", succeeded, state.Result)
		}
		if err := m.WaitAll(t.Context()); err != nil {
			t.Fatal(err)
		}
		var finals []string
		if err := root.RunMailbox(t.Context()); err != nil {
			t.Fatal(err)
		}
		messages, err := root.Messages()
		if err != nil {
			t.Fatal(err)
		}
		for _, message := range messages {
			if message.Role == protocol.RoleAgent {
				finals = append(finals, message.Content[0].Text)
			}
		}
		if len(finals) == 0 || !strings.Contains(finals[len(finals)-1], "Task failed") || strings.Contains(finals[len(finals)-1], parentAnswer) {
			t.Fatalf("delivered finals=%q", finals)
		}
		_ = m.Close(context.Background())
		root.Close()
	}
}
