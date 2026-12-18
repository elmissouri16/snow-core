package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/internal/provider/fake"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// oneToolProvider makes a single tool call per prompt.
type oneToolProvider struct {
	provider.Provider
	tool, args string
}

func (p *oneToolProvider) Chat(ctx context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	if req.Messages[len(req.Messages)-1].Role == protocol.RoleTool {
		return fake.New([]fake.Step{{Kind: fake.StepText, Text: "done"}, {Kind: fake.StepDone, Stop: protocol.StopStop}}).Chat(ctx, req)
	}
	return fake.New([]fake.Step{{Kind: fake.StepToolCall, ToolCallID: "call", ToolName: p.tool, Arguments: []byte(p.args)}, {Kind: fake.StepDone, Stop: protocol.StopToolUse}}).Chat(ctx, req)
}

func TestRewindCommandReviewsThenRestoresFiles(t *testing.T) {
	testHome(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := app.New(t.Context(), app.Options{Provider: "fake", Permission: "allow", CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	m := newModel(t.Context(), app.Options{})
	m.app = a
	m.width, m.height = 100, 30
	// step runs one key or command and feeds back the message it produces.
	step := func(cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("expected a command")
		}
		m.Update(cmd())
	}

	_, cmd := m.startFileRewind()
	step(cmd)
	if m.rewind.open || !strings.Contains(stripANSI(strings.Join(m.lines, "\n")), "have not changed any files") {
		t.Fatalf("empty history: open=%t lines=%q", m.rewind.open, m.lines)
	}

	if err := a.Agent.SetProvider(&oneToolProvider{Provider: a.Provider, tool: "edit", args: `{"path":"a.txt","old_str":"one","new_str":"two"}`}); err != nil {
		t.Fatal(err)
	}
	if err := a.Agent.Prompt(t.Context(), "rename it"); err != nil {
		t.Fatal(err)
	}

	_, cmd = m.startFileRewind()
	step(cmd)
	if view := stripANSI(m.renderSelectionModal()); !strings.Contains(view, "1 file · rename it") {
		t.Fatalf("turn list = %q", view)
	}
	_, cmd = m.handleKey(teaKeyEnter())
	step(cmd)
	if view := stripANSI(m.renderSelectionModal()); !strings.Contains(view, "Rewind 1 file?") || !strings.Contains(view, "restore    a.txt") || !strings.Contains(view, "not Bash") {
		t.Fatalf("preview = %q", view)
	}
	if data, _ := os.ReadFile(path); string(data) != "two" {
		t.Fatalf("preview changed the file: %q", data)
	}

	// Esc goes back to the list without touching anything.
	_, _ = m.handleKey(teaKeyEsc())
	if !m.rewind.open || m.rewind.preview != nil {
		t.Fatal("Esc did not return to the turn list")
	}
	_, cmd = m.handleKey(teaKeyEnter())
	step(cmd)
	_, cmd = m.handleKey(teaKeyEnter())
	step(cmd)
	if data, _ := os.ReadFile(path); string(data) != "one" || m.rewind.open || m.lastStatus != "rewound 1 file" {
		t.Fatalf("file=%q open=%t status=%q", data, m.rewind.open, m.lastStatus)
	}
}
