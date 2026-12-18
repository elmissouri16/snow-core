package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/provider"
	"github.com/elmissouri16/snow-core/internal/provider/fake"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

type rewindWriteProvider struct{ provider.Provider }

func (p *rewindWriteProvider) Chat(ctx context.Context, req protocol.ChatRequest) (protocol.EventStream, error) {
	if req.Messages[len(req.Messages)-1].Role == protocol.RoleTool {
		return fake.New([]fake.Step{{Kind: fake.StepDone, Stop: protocol.StopStop}}).Chat(ctx, req)
	}
	return fake.New([]fake.Step{{Kind: fake.StepToolCall, ToolCallID: "call", ToolName: "write", Arguments: []byte(`{"path":"new.txt","content":"hi"}`)}, {Kind: fake.StepDone, Stop: protocol.StopToolUse}}).Chat(ctx, req)
}

func TestFileRewindCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SNOW_HOME", t.TempDir())
	t.Setenv("SNOW_SESSIONS_DIR", t.TempDir())
	a, err := app.New(t.Context(), app.Options{Provider: "fake", Permission: "allow", CWD: dir, NoPlugins: true, NoMCP: true, NoSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Agent.SetProvider(&rewindWriteProvider{a.Provider}); err != nil {
		t.Fatal(err)
	}
	if err := a.Agent.Prompt(t.Context(), "create it"); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	srv := New(t.Context(), a, strings.NewReader(""), &output)
	schema := resolveWireSchema(t, "response.schema.json")
	call := func(command string, params, data any) error {
		t.Helper()
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		output.Reset()
		if err := srv.handle(t.Context(), Request{ID: "rewind", Type: command, Params: raw}); err != nil {
			return err
		}
		var wire any
		if err := json.Unmarshal(output.Bytes(), &wire); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(wire); err != nil {
			t.Fatalf("%s response violates its schema: %v", command, err)
		}
		return json.Unmarshal(output.Bytes(), &struct {
			Data any `json:"data"`
		}{data})
	}
	id := a.Session.ID()
	var list protocol.RPCFileRewindList
	if err := call("file_rewind_list", protocol.RPCFileRewindListParams{SessionID: id}, &list); err != nil || len(list.Turns) != 1 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	var preview, result protocol.RPCFileRewindResult
	if err := call("file_rewind_preview", protocol.RPCFileRewindPreviewParams{SessionID: id, TurnID: list.Turns[0].TurnID}, &preview); err != nil {
		t.Fatal(err)
	}
	if err := call("file_rewind_commit", protocol.RPCFileRewindCommitParams{SessionID: "other", TurnID: preview.TurnID, Revision: preview.Revision}, &result); err == nil {
		t.Fatal("commit accepted another session")
	}
	if err := call("file_rewind_commit", protocol.RPCFileRewindCommitParams{SessionID: id, TurnID: preview.TurnID, Revision: preview.Revision}, &result); err != nil || !result.Committed {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("created file remains: %v", err)
	}
}
