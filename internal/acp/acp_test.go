package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// reply is one scripted model response: text, or one tool call.
type reply struct {
	text string
	tool string
	args any
}

// modelServer answers Responses API requests. script receives the last user
// message and how many tool results followed it.
func modelServer(t *testing.T, script func(user string, results int) reply) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = io.WriteString(w, `{"data":[{"id":"one","context_window":100000,"supports_thinking":true,"thinking_levels":["low","high"]},{"id":"two","context_window":50000}]}`)
			return
		}
		var body struct {
			Input []struct {
				Type    string          `json:"type"`
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		user, results := "", 0
		for _, item := range body.Input {
			switch {
			case item.Role == "user":
				user, results = string(item.Content), 0
			case item.Type == "function_call_output":
				results++
			}
		}
		answer := script(user, results)
		var event map[string]any
		if answer.tool != "" {
			args, _ := json.Marshal(answer.args)
			// The same call ID every time, as some providers do.
			event = map[string]any{"type": "response.output_item.done", "item": map[string]any{
				"type": "function_call", "id": "item", "call_id": "call", "name": answer.tool, "arguments": string(args),
			}}
		} else {
			event = map[string]any{"type": "response.output_text.delta", "delta": answer.text}
		}
		data, _ := json.Marshal(event)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":90,\"output_tokens\":10,\"total_tokens\":100}}}\n\n", data)
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1"
}

// editor is the client side of a connection.
type editor struct {
	sdk.Client // unused methods panic, so an unexpected request fails the test
	t          *testing.T
	conn       *sdk.ClientSideConnection
	input      *io.PipeWriter
	served     chan error
	decide     func(context.Context, sdk.RequestPermissionRequest) sdk.RequestPermissionOutcome

	mu      sync.Mutex
	updates map[sdk.SessionId][]sdk.SessionUpdate
	asked   []sdk.RequestPermissionRequest
	signal  chan sdk.SessionUpdate

	initialized sdk.InitializeResponse
	answer      func(*sdk.CreateElicitationForm) sdk.CreateElicitationResponse
	unsaved     map[string]string // unsaved text by path
	paths       []string          // file requests in order
	terminals   []*fakeTerminal
	opening     time.Duration // how long a new terminal's ID takes to arrive
}

func (e *editor) SessionUpdate(_ context.Context, n sdk.SessionNotification) error {
	e.mu.Lock()
	e.updates[n.SessionId] = append(e.updates[n.SessionId], n.Update)
	e.mu.Unlock()
	select {
	case e.signal <- n.Update:
	default:
	}
	return nil
}

func (e *editor) RequestPermission(ctx context.Context, request sdk.RequestPermissionRequest) (sdk.RequestPermissionResponse, error) {
	e.mu.Lock()
	e.asked = append(e.asked, request)
	e.mu.Unlock()
	return sdk.RequestPermissionResponse{Outcome: e.decide(ctx, request)}, nil
}

// take returns and clears the updates of one conversation.
func (e *editor) take(id sdk.SessionId) []sdk.SessionUpdate {
	e.mu.Lock()
	defer e.mu.Unlock()
	updates := e.updates[id]
	delete(e.updates, id)
	return updates
}

func choose(id sdk.PermissionOptionId) func(context.Context, sdk.RequestPermissionRequest) sdk.RequestPermissionOutcome {
	return func(context.Context, sdk.RequestPermissionRequest) sdk.RequestPermissionOutcome {
		return sdk.NewRequestPermissionOutcomeSelected(id)
	}
}

// isolate keeps settings and stored conversations out of the real home folder.
func isolate(t *testing.T) {
	t.Setenv("SNOW_HOME", t.TempDir())
	t.Setenv("SNOW_SESSIONS_DIR", t.TempDir())
}

func connect(t *testing.T, baseURL string) *editor {
	t.Helper()
	return connectClient(t, testOptions(baseURL), sdk.ClientCapabilities{})
}

func connectClient(t *testing.T, opts app.Options, client sdk.ClientCapabilities) *editor {
	t.Helper()
	toAgent, agentInput := io.Pipe()
	toEditor, agentOutput := io.Pipe()
	e := &editor{
		t: t, input: agentInput, served: make(chan error, 1), decide: choose(choiceOnce),
		updates: make(map[sdk.SessionId][]sdk.SessionUpdate), signal: make(chan sdk.SessionUpdate, 1024),
	}
	go func() {
		e.served <- Serve(context.Background(), opts, toAgent, agentOutput)
		_ = agentOutput.Close()
	}()
	e.conn = sdk.NewClientSideConnection(e, agentInput, toEditor)
	t.Cleanup(func() { e.disconnect() })
	var err error
	if e.initialized, err = e.conn.Initialize(t.Context(), sdk.InitializeRequest{ProtocolVersion: 1, ClientCapabilities: client}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *editor) disconnect() {
	_ = e.input.Close()
	select {
	case err := <-e.served:
		if err != nil {
			e.t.Errorf("serve: %v", err)
		}
		e.served <- nil
	case <-time.After(20 * time.Second):
		e.t.Error("the agent did not stop after the editor left")
	}
}

func (e *editor) open(cwd string) sdk.SessionId {
	e.t.Helper()
	response, err := e.conn.NewSession(e.t.Context(), sdk.NewSessionRequest{Cwd: cwd, McpServers: []sdk.McpServer{}})
	if err != nil {
		e.t.Fatal(err)
	}
	return response.SessionId
}

func (e *editor) prompt(id sdk.SessionId, text string) sdk.StopReason {
	e.t.Helper()
	response, err := e.conn.Prompt(e.t.Context(), sdk.PromptRequest{SessionId: id, Prompt: []sdk.ContentBlock{sdk.TextBlock(text)}})
	if err != nil {
		e.t.Fatal(err)
	}
	return response.StopReason
}

// transcript lists updates compactly: message text, and each call's statuses.
func transcript(updates []sdk.SessionUpdate) []string {
	var out []string
	for _, update := range updates {
		switch {
		case update.UserMessageChunk != nil:
			out = append(out, "user: "+update.UserMessageChunk.Content.Text.Text)
		case update.AgentMessageChunk != nil:
			out = append(out, "agent: "+update.AgentMessageChunk.Content.Text.Text)
		case update.ToolCall != nil:
			out = append(out, fmt.Sprintf("%s %s: %s", update.ToolCall.ToolCallId, update.ToolCall.Status, update.ToolCall.Title))
		case update.ToolCallUpdate != nil:
			status, _ := update.ToolCallUpdate.Status.Value()
			out = append(out, fmt.Sprintf("%s %s", update.ToolCallUpdate.ToolCallId, status))
		}
	}
	return out
}

func diffs(updates []sdk.SessionUpdate) []sdk.ToolCallContentDiff {
	var out []sdk.ToolCallContentDiff
	for _, update := range updates {
		if update.ToolCallUpdate == nil {
			continue
		}
		content, _ := update.ToolCallUpdate.Content.Value()
		for _, item := range content {
			if item.Diff != nil {
				out = append(out, *item.Diff)
			}
		}
	}
	return out
}

func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func fileScript(user string, results int) reply {
	switch {
	case strings.Contains(user, "create") && results == 0:
		return reply{tool: "write", args: map[string]any{"path": "note.txt", "content": "one\ntwo\nthree\n"}}
	case strings.Contains(user, "change") && results == 0:
		return reply{tool: "edit", args: map[string]any{"path": "note.txt", "old_str": "two", "new_str": "2"}}
	case strings.Contains(user, "command") && results == 0:
		return reply{tool: "bash", args: map[string]any{"command": "touch made-by-command"}}
	}
	return reply{text: "done"}
}

func TestConversationsInDifferentFolders(t *testing.T) {
	isolate(t)
	e := connect(t, modelServer(t, fileScript))
	first, second := t.TempDir(), t.TempDir()
	a, b := e.open(first), e.open(second)

	if reason := e.prompt(a, "create"); reason != sdk.StopReasonEndTurn {
		t.Fatalf("stop reason %q", reason)
	}
	updates := e.take(a)
	wantLines(t, transcript(updates), []string{
		"call pending: Write note.txt", "call in_progress", "call completed", "agent: done",
	})
	path := filepath.Join(first, "note.txt")
	if got := diffs(updates); len(got) != 1 || got[0].Path != path || got[0].OldText != nil || got[0].NewText != "one\ntwo\nthree\n" {
		t.Fatalf("new file diff: %+v", got)
	}
	if !slices.ContainsFunc(updates, func(u sdk.SessionUpdate) bool {
		return u.UsageUpdate != nil && u.UsageUpdate.Used == 100 && u.UsageUpdate.Size == 100000
	}) {
		t.Fatal("no usage update")
	}

	// The provider reuses its call ID; the editor must see a new one.
	e.prompt(a, "change")
	updates = e.take(a)
	wantLines(t, transcript(updates), []string{
		"call#2 pending: Edit note.txt", "call#2 in_progress", "call#2 completed", "agent: done",
	})
	if got := diffs(updates); len(got) != 1 || got[0].OldText == nil || *got[0].OldText != "one\ntwo\nthree\n" || got[0].NewText != "one\n2\nthree\n" {
		t.Fatalf("edit diff: %+v", got)
	}

	e.prompt(b, "create")
	if data, err := os.ReadFile(filepath.Join(second, "note.txt")); err != nil || string(data) != "one\ntwo\nthree\n" {
		t.Fatalf("second folder: %q, %v", data, err)
	}
	if data, _ := os.ReadFile(path); string(data) != "one\n2\nthree\n" {
		t.Fatalf("first folder changed: %q", data)
	}
	if len(e.take(a)) != 0 {
		t.Fatal("the first conversation received updates of the second")
	}
}

func TestOnlyAnOfferedChoiceApproves(t *testing.T) {
	isolate(t)
	e := connect(t, modelServer(t, fileScript))
	for name, outcome := range map[string]sdk.RequestPermissionOutcome{
		"deny":      sdk.NewRequestPermissionOutcomeSelected(choiceDeny),
		"cancelled": sdk.NewRequestPermissionOutcomeCancelled(),
		"unknown":   sdk.NewRequestPermissionOutcomeSelected("allow_everything"),
	} {
		cwd := t.TempDir()
		id := e.open(cwd)
		e.decide = func(context.Context, sdk.RequestPermissionRequest) sdk.RequestPermissionOutcome { return outcome }
		e.prompt(id, "command")
		if _, err := os.Stat(filepath.Join(cwd, "made-by-command")); !os.IsNotExist(err) {
			t.Fatalf("%s: the command ran", name)
		}
		wantLines(t, transcript(e.take(id)), []string{
			"call pending: touch made-by-command", "call in_progress", "call failed", "agent: done",
		})
	}

	review, _ := e.asked[0].ToolCall.Content.Value()
	data, _ := json.Marshal(review)
	if !strings.Contains(string(data), "touch made-by-command") || !strings.Contains(string(data), "- ") {
		t.Fatalf("the approval lacks the command or its effects: %s", data)
	}

	cwd := t.TempDir()
	id := e.open(cwd)
	e.decide = choose(choiceConversation)
	e.prompt(id, "create")
	asked := len(e.asked)
	if err := os.Remove(filepath.Join(cwd, "note.txt")); err != nil {
		t.Fatal(err)
	}
	e.prompt(id, "create")
	if len(e.asked) != asked {
		t.Fatal("asked again after allowing for this conversation")
	}
}

func TestStopDuringTool(t *testing.T) {
	isolate(t)
	e := connect(t, modelServer(t, func(user string, results int) reply {
		if strings.Contains(user, "wait") && results == 0 {
			return reply{tool: "bash", args: map[string]any{"command": "sleep 60"}}
		}
		return reply{text: "done"}
	}))
	id := e.open(t.TempDir())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for update := range e.signal {
			if update.ToolCallUpdate == nil {
				continue
			}
			if status, _ := update.ToolCallUpdate.Status.Value(); status == sdk.ToolCallStatusInProgress {
				_ = e.conn.Cancel(context.Background(), sdk.CancelNotification{SessionId: id})
				return
			}
		}
	}()
	started := time.Now()
	if reason := e.prompt(id, "wait"); reason != sdk.StopReasonCancelled {
		t.Fatalf("stop reason %q", reason)
	}
	<-stopped
	if elapsed := time.Since(started); elapsed > 15*time.Second {
		t.Fatalf("stopping took %s", elapsed)
	}
	if got := transcript(e.take(id)); got[len(got)-1] != "call failed" {
		t.Fatalf("the stopped command was left open: %q", got)
	}
	if reason := e.prompt(id, "hello"); reason != sdk.StopReasonEndTurn {
		t.Fatalf("after stopping: %q", reason)
	}
}

func TestLeavingDuringAnApprovalDenies(t *testing.T) {
	isolate(t)
	e := connect(t, modelServer(t, fileScript))
	asked := make(chan struct{})
	e.decide = func(ctx context.Context, _ sdk.RequestPermissionRequest) sdk.RequestPermissionOutcome {
		close(asked)
		<-ctx.Done()
		return sdk.NewRequestPermissionOutcomeCancelled()
	}
	cwd := t.TempDir()
	id := e.open(cwd)
	go func() {
		_, _ = e.conn.Prompt(context.Background(), sdk.PromptRequest{SessionId: id, Prompt: []sdk.ContentBlock{sdk.TextBlock("command")}})
	}()
	<-asked
	e.disconnect()
	if _, err := os.Stat(filepath.Join(cwd, "made-by-command")); !os.IsNotExist(err) {
		t.Fatal("the command ran without an answer")
	}
}

func TestReopenedConversationIsReplayed(t *testing.T) {
	isolate(t)
	url := modelServer(t, fileScript)
	e := connect(t, url)
	cwd := t.TempDir()
	id := e.open(cwd)
	if _, err := e.conn.SetSessionConfigOption(t.Context(), sdk.SetSessionConfigOptionRequest{ValueId: &sdk.SetSessionConfigOptionValueId{
		SessionId: id, ConfigId: optionModel, Value: "openai-compatible/two",
	}}); err != nil {
		t.Fatal(err)
	}
	e.prompt(id, "create")
	e.prompt(id, "change")
	e.disconnect()

	e = connect(t, url)
	listed, err := e.conn.ListSessions(t.Context(), sdk.ListSessionsRequest{})
	if err != nil || len(listed.Sessions) != 1 || listed.Sessions[0].SessionId != id || listed.Sessions[0].Cwd != cwd {
		t.Fatalf("listed %+v, %v", listed.Sessions, err)
	}
	if _, err := e.conn.LoadSession(t.Context(), sdk.LoadSessionRequest{SessionId: id, Cwd: t.TempDir(), McpServers: []sdk.McpServer{}}); err == nil {
		t.Fatal("opened a conversation from another folder")
	}
	if _, err := e.conn.LoadSession(t.Context(), sdk.LoadSessionRequest{SessionId: id, Cwd: cwd, McpServers: []sdk.McpServer{}}); err != nil {
		t.Fatal(err)
	}
	updates := e.take(id)
	wantLines(t, transcript(updates), []string{
		"user: create", "call in_progress: Write note.txt", "call completed", "agent: done",
		"user: change", "call#2 in_progress: Edit note.txt", "call#2 completed", "agent: done",
	})
	if got := diffs(updates); len(got) != 2 || got[1].NewText != "one\n2\nthree\n" {
		t.Fatalf("replayed diffs: %+v", got)
	}
	e.prompt(id, "command")
	if got := transcript(e.take(id)); got[0] != "call#3 pending: touch made-by-command" {
		t.Fatalf("a new call reused an old ID: %q", got)
	}
	// Resuming continues without showing the history again.
	if _, err := e.conn.ResumeSession(t.Context(), sdk.ResumeSessionRequest{SessionId: id, Cwd: cwd}); err != nil {
		t.Fatal(err)
	}
	if got := transcript(e.take(id)); len(got) != 0 {
		t.Fatalf("resume replayed %q", got)
	}
}

func TestSignInErrorsReachTheEditor(t *testing.T) {
	isolate(t)
	t.Setenv("OPENCODE_API_KEY", "")
	e := connectClient(t, app.Options{
		Provider: "opencode-go", BaseURL: modelServer(t, fileScript), Permission: "ask", NoPlugins: true, NoMCP: true, NoSkills: true,
	}, sdk.ClientCapabilities{})
	_, openErr := e.conn.NewSession(t.Context(), sdk.NewSessionRequest{Cwd: t.TempDir(), McpServers: []sdk.McpServer{}})
	_, authErr := e.conn.Authenticate(t.Context(), sdk.AuthenticateRequest{MethodId: authMethodID})
	for _, err := range []error{openErr, authErr} {
		var request *sdk.RequestError
		if !errors.As(err, &request) || request.Code != -32000 || !strings.Contains(request.Message, "snow login opencode-go") {
			t.Fatalf("got %v, want a sign-in error", err)
		}
	}
}

func TestParseDiff(t *testing.T) {
	content, locations, ok := parseDiff("/p/f.go", "...\n 4 a\n-5 b\n+5 c\n+6 \n 6 d\n...\n 20 x\n-21 y\n")
	if !ok || len(content) != 2 {
		t.Fatalf("content %+v, ok %v", content, ok)
	}
	if d := content[0].Diff; *d.OldText != "a\nb\nd\n" || d.NewText != "a\nc\n\nd\n" || *locations[0].Line != 5 {
		t.Fatalf("first region %+v at %d", d, *locations[0].Line)
	}
	if d := content[1].Diff; *d.OldText != "x\ny\n" || d.NewText != "x\n" || *locations[1].Line != 21 {
		t.Fatalf("second region %+v", d)
	}
	for _, shortened := range []string{"", "-1 a\n... [diff preview truncated]", "-1 a\n+1 b\n… [tool output preview truncated]"} {
		if _, _, ok := parseDiff("/p/f.go", shortened); ok {
			t.Fatalf("accepted %q", shortened)
		}
	}
}

func TestPromptContent(t *testing.T) {
	text, images, err := promptContent([]sdk.ContentBlock{
		sdk.TextBlock("compare "),
		{ResourceLink: &sdk.ContentBlockResourceLink{Name: "a b.go", Uri: "file:///p/a%20b.go#L2:5"}},
		{Resource: &sdk.ContentBlockResource{Resource: sdk.EmbeddedResourceResource{TextResourceContents: &sdk.TextResourceContents{Uri: "file:///p/c.go", Text: "package c"}}}},
		sdk.TextBlock(" please"),
		sdk.ImageBlock("aGk=", "image/png"),
	})
	want := "compare [@a b.go](/p/a b.go#L2:5)[@c.go](/p/c.go) please\n\n<attached_file path=\"/p/c.go\">\npackage c\n</attached_file>"
	if err != nil || text != want || len(images) != 1 || images[0].Type != protocol.BlockImage || string(images[0].Data) != "hi" {
		t.Fatalf("text %q, images %+v, err %v", text, images, err)
	}
	for _, blocks := range [][]sdk.ContentBlock{nil, {sdk.TextBlock("  ")}, {sdk.ImageBlock("not base64!", "image/png")}, {sdk.ImageBlock("aGk=", "text/html")}} {
		if _, _, err := promptContent(blocks); err == nil {
			t.Fatalf("accepted %+v", blocks)
		}
	}
}
