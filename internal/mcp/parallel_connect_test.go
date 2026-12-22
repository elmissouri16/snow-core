package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/elmissouri16/snow-core/internal/tools"
	publicmcp "github.com/elmissouri16/snow-core/pkg/mcp"
)

// The first server answers only after the second one is contacted, so serial
// connects would fail and completion order would put the second tool first.
func TestInitializeConnectsTogetherAndRegistersInOrder(t *testing.T) {
	var calls atomic.Int32
	contacted := make(chan struct{})
	contact := sync.OnceFunc(func() { close(contacted) })
	handler := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return toolOnlyServer(&calls) }, &sdkmcp.StreamableHTTPOptions{Stateless: true})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-contacted:
			time.Sleep(50 * time.Millisecond)
			handler.ServeHTTP(w, r)
		case <-time.After(2 * time.Second):
			http.Error(w, "second server never contacted", http.StatusInternalServerError)
		}
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contact()
		handler.ServeHTTP(w, r)
	}))
	defer fast.Close()

	registry := tools.NewRegistry()
	manager := NewManager(registry, Options{})
	defer manager.Close()
	manager.Initialize(context.Background(), []Declaration{
		{Spec: publicmcp.ServerSpec{ID: "first", URL: slow.URL}},
		{Spec: publicmcp.ServerSpec{ID: "off", URL: fast.URL, Disabled: true}},
		{Spec: publicmcp.ServerSpec{ID: "second", URL: fast.URL}},
	})

	var names []string
	for _, descriptor := range registry.Descriptors() {
		names = append(names, descriptor.Schema.Name)
	}
	if want := []string{"mcp_first_echo", "mcp_second_echo"}; !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v (statuses %+v)", names, want, manager.Statuses())
	}
}
