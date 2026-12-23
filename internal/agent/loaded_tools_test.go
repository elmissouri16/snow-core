package agent

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// A later message that routes to other tools must only append to the list.
func TestRoutedToolsStayLoadedInOrder(t *testing.T) {
	registry := tools.NewRegistry()
	for _, name := range []string{"beta", "alpha"} {
		tool := &testTool{name: name, schema: protocol.ToolSchema{Name: name, Description: name, Parameters: []byte(`{"type":"object"}`), Discovery: deferredDiscovery(name)},
			runFunc: func(context.Context, json.RawMessage, tools.ToolHost) tools.ToolResult { return tools.TextResult("ok") }}
		if err := registry.Register(tool); err != nil {
			t.Fatal(err)
		}
	}
	stop := []protocol.StreamEvent{{Type: protocol.EvStreamDone, StopReason: protocol.StopStop}}
	provider := &scriptedProvider{scripts: [][]protocol.StreamEvent{stop, stop}}
	router := &fakeRouter{count: 2, matches: []tools.ToolMatch{{ID: "beta"}}}
	perm := permission.NewService(permission.ModeAllow, nil)
	a, err := New(Options{Provider: provider, Registry: registry, Router: router,
		Session: session.NewMemoryStore(session.Options{CWD: t.TempDir()}), Permission: perm, ToolHost: &testHost{cwd: t.TempDir(), perm: perm},
		Model: protocol.Model{Provider: provider.ID(), ID: "m", SupportsTools: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, next := range []string{"beta", "alpha"} {
		router.matches = []tools.ToolMatch{{ID: next}}
		if err := a.Prompt(context.Background(), next); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, schema := range provider.requests[1].Tools {
		names = append(names, schema.Name)
	}
	if !slices.Equal(names, []string{"beta", "alpha"}) {
		t.Fatalf("second request tools = %v", names)
	}
}
