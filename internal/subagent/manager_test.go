package subagent

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

type mockChild struct {
	mu          sync.Mutex
	messages    []protocol.Message
	running     atomic.Bool
	delay       time.Duration
	active, max *atomic.Int32
	cancel      context.CancelFunc
	enqueueErr  error
}

func (c *mockChild) turn(ctx context.Context, text string) error {
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	c.cancel = cancel
	c.mu.Unlock()
	c.running.Store(true)
	n := c.active.Add(1)
	for {
		old := c.max.Load()
		if n <= old || c.max.CompareAndSwap(old, n) {
			break
		}
	}
	defer func() { c.active.Add(-1); c.running.Store(false); cancel() }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.delay):
	}
	c.mu.Lock()
	c.messages = append(c.messages, protocol.NewAssistantMessage("a"+text, "", "fake", "m", []protocol.ContentBlock{protocol.NewTextBlock("done " + text)}, protocol.StopStop, nil))
	c.mu.Unlock()
	return nil
}
func (c *mockChild) Prompt(ctx context.Context, s string) error {
	c.mu.Lock()
	c.messages = append(c.messages, protocol.NewUserMessage("u"+s, "", s))
	c.mu.Unlock()
	return c.turn(ctx, s)
}
func (c *mockChild) RunMailbox(ctx context.Context) error { return c.turn(ctx, "follow") }
func (c *mockChild) EnqueueMailbox(m protocol.AgentMessage) error {
	if c.enqueueErr != nil {
		return c.enqueueErr
	}
	c.mu.Lock()
	c.messages = append(c.messages, protocol.NewAgentMessage(m.ID, "", m))
	c.mu.Unlock()
	return nil
}
func (c *mockChild) PendingMailbox() bool { return false }
func (c *mockChild) AbortContext(context.Context) error {
	c.mu.Lock()
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	deadline := time.Now().Add(time.Second)
	for c.running.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	return nil
}
func (c *mockChild) IsRunning() bool { return c.running.Load() }
func (c *mockChild) Messages() ([]protocol.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.messages), nil
}
func (c *mockChild) ContextMessages() ([]protocol.Message, error) { return c.Messages() }
func (c *mockChild) Usage() (protocol.Usage, error)               { return protocol.Usage{}, nil }
func (c *mockChild) Subscribe(func(protocol.AgentEvent)) func()   { return func() {} }
func (c *mockChild) Close()                                       {}

func rootAgent(t *testing.T, st session.Store) *agent.Agent {
	t.Helper()
	a, err := agent.New(agent.Options{Provider: fake.NewRecorded(), Registry: tools.NewRegistry(), Session: st, Permission: permission.NewService(permission.ModeDeny, nil), Model: protocol.Model{Provider: "fake", ID: "m", SupportsTools: true}})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestReadyMarksRestoredStatusesAsSnapshots(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	m := New(context.Background(), Limits{
		MaxConcurrentThreads: 1, MaxAgentsPerSession: 2, MaxDepth: 1,
		TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second,
		DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}},
	})
	var published []protocol.AgentEvent
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) { return nil, nil })
	if err := m.Bind(root, factory, func(event protocol.AgentEvent) {
		published = append(published, event)
	}, nil); err != nil {
		t.Fatal(err)
	}
	state := protocol.SubagentState{
		Agent: protocol.AgentRef{
			ThreadID: "restored", ParentThreadID: "root", Path: "/root/restored",
			ParentPath: "/root", Role: "general", Depth: 1,
		},
		Status: protocol.AgentClosed, Generation: 3,
	}
	m.mu.Lock()
	m.byID[state.Agent.ThreadID] = &runtime{state: state, tasks: make(chan childTask, 1)}
	m.byPath[state.Agent.Path] = m.byID[state.Agent.ThreadID]
	m.order = append(m.order, state.Agent.ThreadID)
	m.mu.Unlock()
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	if len(published) != 1 || published[0].Type != protocol.EvSubagentStatus || !published[0].Snapshot {
		t.Fatalf("restored events=%+v", published)
	}
}

func TestSpawnForkNoneSkipsParentContext(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	message := protocol.NewUserMessage("parent-message", "", "large parent context")
	if err := st.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, Message: &message}); err != nil {
		t.Fatal(err)
	}
	root := rootAgent(t, st)
	defer root.Close()
	m := New(context.Background(), Limits{
		MaxConcurrentThreads: 1, MaxAgentsPerSession: 2, MaxDepth: 1,
		TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second,
		DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}},
	})
	var active, maxActive atomic.Int32
	var gotParentMessages int
	factory := ChildFactoryFunc(func(_ context.Context, spec ChildSpec) (ChildRuntime, error) {
		gotParentMessages = len(spec.ParentMessages)
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	if _, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "isolated", Task: "inspect", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	if gotParentMessages != 0 {
		t.Fatalf("fork_turns=none passed %d parent messages", gotParentMessages)
	}
}

func TestResolveRoleUsesClearCanonicalNames(t *testing.T) {
	roles := map[string]Role{
		"general":     {Name: "general"},
		"explorer":    {Name: "explorer"},
		"implementer": {Name: "implementer"},
	}
	for _, requested := range []string{"", "general", "GENERAL"} {
		name, role, ok := resolveRole(roles, "general", requested)
		if !ok || name != "general" || role.Name != "general" {
			t.Fatalf("resolveRole(%q) = %q %+v %v, want general", requested, name, role, ok)
		}
	}
	for _, removed := range []string{"default", "worker", "general/default"} {
		if _, _, ok := resolveRole(roles, "general", removed); ok {
			t.Fatalf("removed role alias %q was accepted", removed)
		}
	}

	err := availableRoleError(roles, "general", "missing")
	if err == nil || !strings.Contains(err.Error(), "available: explorer, general, implementer") || !strings.Contains(err.Error(), `omit role to use "general"`) {
		t.Fatalf("unknown role diagnostic = %v", err)
	}
}

func TestSpawnModelPrecedence(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	m := New(context.Background(), Limits{
		MaxConcurrentThreads: 1, MaxAgentsPerSession: 4, MaxDepth: 1,
		TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second,
		DefaultProvider: "child-provider", DefaultModel: "subagent-default", DefaultRole: "general",
		Roles: map[string]Role{
			"general": {Name: "general"},
			"special": {Name: "special", Provider: "role-provider", Model: "role-model"},
		},
	})
	var active, maxActive atomic.Int32
	factory := ChildFactoryFunc(func(_ context.Context, spec ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())

	tests := []struct {
		name, role, provider, model, wantProvider, wantModel string
	}{
		{name: "automatic", wantProvider: "child-provider", wantModel: "subagent-default"},
		{name: "role_override", role: "special", wantProvider: "role-provider", wantModel: "role-model"},
		{name: "spawn_override", role: "special", provider: "requested-provider", model: "requested-model", wantProvider: "requested-provider", wantModel: "requested-model"},
	}
	for _, tt := range tests {
		state, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: tt.name, Task: "inspect", Role: tt.role, Provider: tt.provider, Model: tt.model, ForkTurns: "none"})
		if err != nil {
			t.Fatalf("spawn %s: %v", tt.name, err)
		}
		if state.Provider != tt.wantProvider || state.Model != tt.wantModel {
			t.Fatalf("spawn %s selection = %s/%s, want %s/%s", tt.name, state.Provider, state.Model, tt.wantProvider, tt.wantModel)
		}
	}
}

func TestSpawnAdaptsInheritedThinkingButRejectsExplicitUnsupported(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root, err := agent.New(agent.Options{Provider: fake.NewRecorded(), Registry: tools.NewRegistry(), Session: st, Permission: permission.NewService(permission.ModeDeny, nil), Model: protocol.Model{Provider: "fake", ID: "root", SupportsTools: true, SupportsThinking: true, ThinkingLevels: []protocol.ThinkingLevel{protocol.ThinkingMinimal}}, Thinking: protocol.ThinkingMinimal})
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 3, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	var active, maxActive atomic.Int32
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.SetModelSelection(func(_ context.Context, provider, model string) (protocol.Model, error) {
		return protocol.Model{Provider: provider, ID: model, SupportsTools: true}, nil
	})
	// Role thinking is explicit operator policy and must remain strict.
	minimal := protocol.ThinkingMinimal
	m.limits.Roles["strict"] = Role{Name: "strict", Thinking: &minimal}
	if _, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "strict", Task: "inspect", Role: "strict", Provider: "other", Model: "flash", ForkTurns: "none"}); err == nil || !strings.Contains(err.Error(), "explicitly requested") {
		t.Fatalf("explicit effort error = %v", err)
	}
	// An omitted effort for a different model/provider safely resolves to off.
	state, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "adaptive", Task: "inspect", Provider: "other", Model: "flash", ForkTurns: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if state.Thinking != protocol.ThinkingOff {
		t.Fatalf("adaptive thinking = %q", state.Thinking)
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSpawnRejectsUnavailableSelectionBeforeFactory(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 2, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factoryCalls := 0
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		factoryCalls++
		return nil, errors.New("must not run")
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.SetModelSelection(func(_ context.Context, provider, model string) (protocol.Model, error) {
		return protocol.Model{}, fmt.Errorf("unknown selection %s/%s", provider, model)
	})
	_, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "bad", Task: "inspect", Provider: "other", Model: "missing", ForkTurns: "none"})
	if err == nil || !strings.Contains(err.Error(), "unknown selection other/missing") {
		t.Fatalf("selection error = %v", err)
	}
	if factoryCalls != 0 || m.HasActive() {
		t.Fatalf("invalid selection committed work: factory=%d active=%t", factoryCalls, m.HasActive())
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestWaitUntilAllJoinsDescendantsAndExcludesCaller(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 2, MaxAgentsPerSession: 8, MaxDepth: 2, Recursive: true, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: 100 * time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: 10 * time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	parent, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "parent", Task: "parent", ForkTurns: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := m.WaitUntilAll(context.Background(), m.RootCaller(), time.Second); err != nil || !result.AllTerminal || result.Terminal != 1 {
		t.Fatalf("root wait=%+v err=%v", result, err)
	}
	childCaller := Caller{ThreadID: parent.Agent.ThreadID, Path: parent.Agent.Path}
	if _, err := m.Spawn(context.Background(), childCaller, protocol.SpawnSubagentRequest{Name: "grandchild", Task: "grandchild", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	result, err := m.WaitUntilAll(context.Background(), childCaller, time.Second)
	if err != nil || !result.AllTerminal || result.Running != 0 || result.Queued != 0 || result.Terminal != 1 {
		t.Fatalf("child wait=%+v err=%v", result, err)
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestManagerExecutionSlotsAndStableList(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 2, MaxAgentsPerSession: 8, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: 20 * time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	caller := m.RootCaller()
	for _, name := range []string{"one", "two", "three"} {
		if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: name, Task: name, ForkTurns: "none"}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for m.HasActive() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if m.HasActive() {
		t.Fatal("children did not finish")
	}
	if got := maxActive.Load(); got != 2 {
		t.Fatalf("max child concurrency=%d, want 2", got)
	}
	list, err := m.List(context.Background(), caller, "")
	if err != nil {
		t.Fatal(err)
	}
	if list.ConcurrentLimit != 2 || list.Running != 0 || list.Queued != 0 || list.Terminal != 3 || list.Open != 3 || list.Closed != 0 || list.AgentLimit != 8 {
		t.Fatalf("list summary=%+v", list)
	}
	want := []protocol.AgentPath{"/root", "/root/one", "/root/two", "/root/three"}
	for i, p := range want {
		if list.Agents[i].Agent.Path != p {
			t.Fatalf("order=%+v", list.Agents)
		}
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCloseReleasesOpenAgentCapacityAndFollowupResumes(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{
		MaxConcurrentThreads: 1, MaxAgentsPerSession: 1, MaxDepth: 1,
		TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second,
		DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}},
	})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	caller := m.RootCaller()

	first, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "first", Task: "one", ForkTurns: "none"})
	if err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, string(first.Agent.Path), protocol.AgentCompleted)
	if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "blocked", Task: "two", ForkTurns: "none"}); err == nil || !strings.Contains(err.Error(), "open-agent limit") {
		t.Fatalf("spawn at open-agent capacity error=%v", err)
	}
	previous, err := m.CloseAgent(context.Background(), caller, "first")
	if err != nil || previous != protocol.AgentCompleted {
		t.Fatalf("close previous=%s err=%v", previous, err)
	}
	awaitToolState(t, m, "first", protocol.AgentClosed)
	list, err := m.List(context.Background(), caller, "")
	if err != nil {
		t.Fatal(err)
	}
	if list.Open != 0 || list.Closed != 1 || list.Terminal != 1 || list.AgentLimit != 1 {
		t.Fatalf("closed list summary=%+v", list)
	}
	if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "first", Task: "replacement", ForkTurns: "none"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("closed path was not reserved: %v", err)
	}

	second, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "second", Task: "two", ForkTurns: "none"})
	if err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, string(second.Agent.Path), protocol.AgentCompleted)
	if err := m.Followup(context.Background(), caller, "first", "again"); err == nil || !strings.Contains(err.Error(), "open-agent limit") {
		t.Fatalf("closed followup at capacity error=%v", err)
	}
	if state, _ := m.Get(context.Background(), "first"); state.Status != protocol.AgentClosed {
		t.Fatalf("failed followup reopened first: %s", state.Status)
	}
	if _, err := m.CloseAgent(context.Background(), caller, "second"); err != nil {
		t.Fatal(err)
	}
	if err := m.Followup(context.Background(), caller, "first", "again"); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, "first", protocol.AgentCompleted)
	if _, err := m.CloseAgent(context.Background(), caller, "first"); err != nil {
		t.Fatal(err)
	}
	resumed, err := m.ResumeAgent(context.Background(), caller, "first")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != protocol.AgentNotLoaded {
		t.Fatalf("resumed status=%s", resumed.Status)
	}
	list, err = m.List(context.Background(), caller, "")
	if err != nil || list.Open != 1 || list.Closed != 1 {
		t.Fatalf("resumed list=%+v err=%v", list, err)
	}
}

func TestNonDurableClosedHistoryHasSeparateStoredIdentityBound(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 1, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	for _, name := range []string{"one", "two"} {
		if _, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: name, Task: name, ForkTurns: "none"}); err != nil {
			t.Fatal(err)
		}
		awaitToolState(t, m, name, protocol.AgentCompleted)
		if _, err := m.CloseAgent(context.Background(), m.RootCaller(), name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "three", Task: "three", ForkTurns: "none"}); err == nil || !strings.Contains(err.Error(), "non-durable stored identity limit") {
		t.Fatalf("non-durable history bound error=%v", err)
	}
	if state, err := m.ResumeAgent(context.Background(), m.RootCaller(), "one"); err != nil || state.Status != protocol.AgentNotLoaded {
		t.Fatalf("stored identity could not be reused: state=%+v err=%v", state, err)
	}
}

func TestEvictingReloadedClosedDurableAgentPreservesClosedStatus(t *testing.T) {
	dir := t.TempDir()
	st, err := session.NewSQLiteStore(filepath.Join(dir, "root.db"), dir, session.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxLoadedChildren: 1, MaxAgentsPerSession: 1, MaxDepth: 1, Durable: true, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}, nil
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	caller := m.RootCaller()
	if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "archived", Task: "one", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, "archived", protocol.AgentCompleted)
	if _, err := m.CloseAgent(context.Background(), caller, "archived"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Messages(context.Background(), "archived"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "open", Task: "two", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, "open", protocol.AgentCompleted)
	m.evictIdle()
	archived, err := m.Get(context.Background(), "archived")
	if err != nil || archived.Status != protocol.AgentClosed {
		t.Fatalf("evicted archived state=%+v err=%v", archived, err)
	}
	list, err := m.List(context.Background(), caller, "")
	if err != nil || list.Open != 1 || list.Closed != 1 {
		t.Fatalf("closed eviction changed capacity: list=%+v err=%v", list, err)
	}
}

func TestFailedFollowupRestoresClosedCapacity(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	child := &mockChild{delay: time.Millisecond, active: &active, max: &maxActive}
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 1, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return child, nil
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	caller := m.RootCaller()
	if _, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "closed", Task: "work", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, "closed", protocol.AgentCompleted)
	if _, err := m.CloseAgent(context.Background(), caller, "closed"); err != nil {
		t.Fatal(err)
	}
	child.enqueueErr = errors.New("mailbox unavailable")
	if err := m.Followup(context.Background(), caller, "closed", "retry"); err == nil || !strings.Contains(err.Error(), "mailbox unavailable") {
		t.Fatalf("followup error=%v", err)
	}
	state, err := m.Get(context.Background(), "closed")
	if err != nil || state.Status != protocol.AgentClosed {
		t.Fatalf("failed followup state=%+v err=%v", state, err)
	}
	list, err := m.List(context.Background(), caller, "")
	if err != nil || list.Open != 0 || list.Closed != 1 {
		t.Fatalf("failed followup leaked capacity: list=%+v err=%v", list, err)
	}
}

func TestCloseRejectsActiveAgent(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 1, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	if err := m.Bind(root, ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Second, active: &active, max: &maxActive}, nil
	}), root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	if _, err := m.Spawn(context.Background(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "busy", Task: "work", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, "busy", protocol.AgentRunning)
	previous, err := m.CloseAgent(context.Background(), m.RootCaller(), "busy")
	if err == nil || previous != protocol.AgentRunning || !strings.Contains(err.Error(), "not terminal") {
		t.Fatalf("close active previous=%s err=%v", previous, err)
	}
}

func TestManagerSessionSwitchRejectsActiveAndRebindsIdle(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(context.Background(), Limits{MaxConcurrentThreads: 2, MaxAgentsPerSession: 4, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: time.Second, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	if err := m.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	caller := m.RootCaller()
	state, err := m.Spawn(context.Background(), caller, protocol.SpawnSubagentRequest{Name: "active", Task: "work", ForkTurns: "none"})
	if err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, string(state.Agent.Path), protocol.AgentRunning)
	next := session.NewMemoryStore(session.Options{})
	setStore := func() error {
		unlockRoot := m.lockRootAdmission()
		defer unlockRoot()
		return m.SetStoreAdmitted(next)
	}
	if err := setStore(); err == nil {
		t.Fatal("active child did not block session switch")
	}
	if _, err := m.Interrupt(context.Background(), caller, string(state.Agent.Path)); err != nil {
		t.Fatal(err)
	}
	awaitToolState(t, m, string(state.Agent.Path), protocol.AgentInterrupted)
	if err := setStore(); err != nil {
		t.Fatalf("idle child prevented session switch: %v", err)
	}
	list, err := m.List(context.Background(), m.RootCaller(), "")
	if err != nil {
		t.Fatal(err)
	}
	if list.Open != 0 {
		t.Fatalf("old child tree remained attached: open=%d", list.Open)
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestManagerReservationRollbackAndInterruptReuse(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	fails := atomic.Bool{}
	fails.Store(true)
	m := New(context.Background(), Limits{MaxConcurrentThreads: 2, MaxAgentsPerSession: 4, MaxDepth: 1, TaskTimeout: time.Second, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Second, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		if fails.Swap(false) {
			return nil, errors.New("boom")
		}
		return &mockChild{delay: time.Second, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	_ = m.Ready(context.Background())
	caller := m.RootCaller()
	req := protocol.SpawnSubagentRequest{Name: "retry", Task: "work", ForkTurns: "none"}
	if _, err := m.Spawn(context.Background(), caller, req); err == nil {
		t.Fatal("factory failure hidden")
	}
	if _, err := m.Spawn(context.Background(), caller, req); err != nil {
		t.Fatalf("reservation leaked: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		state, _ := m.Get(context.Background(), "retry")
		if state.Status == protocol.AgentRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not running")
		}
		time.Sleep(time.Millisecond)
	}
	previous, err := m.Interrupt(context.Background(), caller, "retry")
	if err != nil || previous != protocol.AgentRunning {
		t.Fatalf("interrupt=%s %v", previous, err)
	}
	if err := m.Followup(context.Background(), caller, "retry", "again"); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestWaitAgentRaisesShortJoinsAndYieldsToUserInput(t *testing.T) {
	st := session.NewMemoryStore(session.Options{})
	root := rootAgent(t, st)
	defer root.Close()
	var active, maxActive atomic.Int32
	m := New(t.Context(), Limits{MaxConcurrentThreads: 1, MaxAgentsPerSession: 2, MaxDepth: 1, TaskTimeout: time.Minute, MinWait: time.Millisecond, DefaultWait: time.Millisecond, MaxWait: time.Hour, DefaultRole: "general", Roles: map[string]Role{"general": {Name: "general"}}})
	factory := ChildFactoryFunc(func(context.Context, ChildSpec) (ChildRuntime, error) {
		return &mockChild{delay: 100 * time.Millisecond, active: &active, max: &maxActive}, nil
	})
	if err := m.Bind(root, factory, root.Publish, st); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	if err := m.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	for timeout, want := range map[time.Duration]time.Duration{0: minWaitAll, time.Second: minWaitAll, 5 * time.Minute: 5 * time.Minute} {
		if got := m.waitAllTimeout(timeout); got != want {
			t.Fatalf("waitAllTimeout(%s) = %s, want %s", timeout, got, want)
		}
	}
	if got := New(t.Context(), Limits{MaxWait: time.Minute}).waitAllTimeout(time.Second); got != time.Minute {
		t.Fatalf("wait ignored the configured maximum: %s", got)
	}
	if _, err := m.Spawn(t.Context(), m.RootCaller(), protocol.SpawnSubagentRequest{Name: "child", Task: "work", ForkTurns: "none"}); err != nil {
		t.Fatal(err)
	}
	pending := make(chan struct{})
	close(pending)
	result, err := m.WaitUntilAll(tools.WithPendingInput(t.Context(), pending), m.RootCaller(), time.Minute)
	if err != nil || result.AllTerminal || result.TimedOut || result.Message != waitInterrupted {
		t.Fatalf("interrupted join = %+v, err = %v", result, err)
	}
	// A one-millisecond request now lasts until the child finishes.
	for _, tool := range Tools(m, m.RootCaller()) {
		if tool.Schema().Name != "wait_agent" {
			continue
		}
		out, err := tool.Run(t.Context(), []byte(`{"until":"all","timeout_ms":1}`), nil)
		if err != nil || out.IsError || !strings.Contains(out.Content[0].Text, `"all_terminal":true`) {
			t.Fatalf("raised join = %+v, err = %v", out, err)
		}
	}
}
