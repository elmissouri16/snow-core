package acp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/auth"
	"github.com/elmissouri16/snow-core/internal/config"
)

func testOptions(baseURL string) app.Options {
	return app.Options{
		Provider: "openai-compatible", BaseURL: baseURL, Model: "one", APIKey: "test",
		Permission: "ask", NoPlugins: true, NoMCP: true, NoSkills: true,
	}
}

// fakeTerminal runs commands like an editor's terminal panel.
type fakeTerminal struct {
	command  *exec.Cmd
	output   lockedBuffer
	exited   chan struct{}
	released bool
}

type lockedBuffer struct {
	sync.Mutex
	bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.Buffer.Write(p)
}

func (e *editor) ReadTextFile(_ context.Context, request sdk.ReadTextFileRequest) (sdk.ReadTextFileResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.paths = append(e.paths, "read "+request.Path)
	if text, ok := e.unsaved[request.Path]; ok {
		return sdk.ReadTextFileResponse{Content: text}, nil
	}
	data, err := os.ReadFile(request.Path)
	return sdk.ReadTextFileResponse{Content: string(data)}, err
}

func (e *editor) WriteTextFile(_ context.Context, request sdk.WriteTextFileRequest) (sdk.WriteTextFileResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.paths = append(e.paths, "write "+request.Path)
	delete(e.unsaved, request.Path)
	return sdk.WriteTextFileResponse{}, os.WriteFile(request.Path, []byte(request.Content), 0o644)
}

func (e *editor) CreateTerminal(_ context.Context, request sdk.CreateTerminalRequest) (sdk.CreateTerminalResponse, error) {
	terminal := &fakeTerminal{command: exec.Command(request.Command, request.Args...), exited: make(chan struct{})}
	terminal.command.Dir = *request.Cwd
	terminal.command.Stdout, terminal.command.Stderr = &terminal.output, &terminal.output
	terminal.command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := terminal.command.Start(); err != nil {
		return sdk.CreateTerminalResponse{}, err
	}
	go func() {
		_ = terminal.command.Wait()
		close(terminal.exited)
	}()
	e.mu.Lock()
	e.terminals = append(e.terminals, terminal)
	id, opening := sdk.TerminalId(fmt.Sprintf("term-%d", len(e.terminals)-1)), e.opening
	e.mu.Unlock()
	time.Sleep(opening)
	return sdk.CreateTerminalResponse{TerminalId: id}, nil
}

func (e *editor) terminal(id sdk.TerminalId) *fakeTerminal {
	e.mu.Lock()
	defer e.mu.Unlock()
	var index int
	_, _ = fmt.Sscanf(string(id), "term-%d", &index)
	return e.terminals[index]
}

func (e *editor) WaitForTerminalExit(ctx context.Context, request sdk.WaitForTerminalExitRequest) (sdk.WaitForTerminalExitResponse, error) {
	terminal := e.terminal(request.TerminalId)
	select {
	case <-terminal.exited:
		return sdk.WaitForTerminalExitResponse{ExitCode: sdk.Ptr(int64(terminal.command.ProcessState.ExitCode()))}, nil
	case <-ctx.Done():
		return sdk.WaitForTerminalExitResponse{}, ctx.Err()
	}
}

func (e *editor) TerminalOutput(_ context.Context, request sdk.TerminalOutputRequest) (sdk.TerminalOutputResponse, error) {
	terminal := e.terminal(request.TerminalId)
	terminal.output.Lock()
	defer terminal.output.Unlock()
	return sdk.TerminalOutputResponse{Output: terminal.output.String()}, nil
}

func (e *editor) KillTerminal(_ context.Context, request sdk.KillTerminalRequest) (sdk.KillTerminalResponse, error) {
	return sdk.KillTerminalResponse{}, syscall.Kill(-e.terminal(request.TerminalId).command.Process.Pid, syscall.SIGKILL)
}

func (e *editor) ReleaseTerminal(_ context.Context, request sdk.ReleaseTerminalRequest) (sdk.ReleaseTerminalResponse, error) {
	terminal := e.terminal(request.TerminalId)
	e.mu.Lock()
	defer e.mu.Unlock()
	terminal.released = true
	return sdk.ReleaseTerminalResponse{}, nil
}

func (e *editor) CreateElicitation(_ context.Context, request sdk.CreateElicitationRequest) (sdk.CreateElicitationResponse, error) {
	return e.answer(request.Form), nil
}

// waitFor returns the first update of a conversation that matches.
func (e *editor) waitFor(id sdk.SessionId, match func(sdk.SessionUpdate) bool) sdk.SessionUpdate {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		at := slices.IndexFunc(e.updates[id], match)
		if at >= 0 {
			defer e.mu.Unlock()
			return e.updates[id][at]
		}
		e.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	e.t.Fatal("the expected update did not arrive")
	return sdk.SessionUpdate{}
}

func errorCode(err error) int {
	var request *sdk.RequestError
	if errors.As(err, &request) {
		return request.Code
	}
	return 0
}

func TestEditorHoldsUnsavedText(t *testing.T) {
	isolate(t)
	script := func(user string, results int) reply {
		switch {
		case strings.Contains(user, "read") && results == 0:
			return reply{tool: "read", args: map[string]any{"path": "note.txt"}}
		case strings.Contains(user, "change") && results == 0:
			return reply{tool: "edit", args: map[string]any{"path": "note.txt", "old_str": "unsaved", "new_str": "edited"}}
		case strings.Contains(user, "create") && results == 0:
			return reply{tool: "write", args: map[string]any{"path": "new/file.txt", "content": "fresh\n"}}
		}
		return reply{text: "done"}
	}
	// The editor names its folder through a symlink, as macOS does with /tmp.
	link := filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(link, "note.txt")
	prepare := func() {
		if err := os.WriteFile(path, []byte("one\r\nsaved\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	prepare()
	e := connectClient(t, testOptions(modelServer(t, script)), sdk.ClientCapabilities{Fs: sdk.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true}})
	e.unsaved = map[string]string{path: "one\nunsaved\n"}
	id := e.open(link)
	e.prompt(id, "read")
	if got := fmt.Sprint(toolText(e.take(id))); !strings.Contains(got, "unsaved") {
		t.Fatalf("read returned %s", got)
	}
	e.prompt(id, "change")
	if data, _ := os.ReadFile(path); string(data) != "one\r\nedited\r\n" {
		t.Fatalf("saved %q", data)
	}
	e.prompt(id, "create")
	if data, _ := os.ReadFile(filepath.Join(link, "new/file.txt")); string(data) != "fresh\n" {
		t.Fatalf("new file %q", data)
	}
	want := []string{"read " + path, "read " + path, "write " + path, "write " + filepath.Join(link, "new/file.txt")}
	if !slices.Equal(e.paths, want) {
		t.Fatalf("the editor was asked for %q, want %q", e.paths, want)
	}

	// Without a way to write through the editor, unsaved text must survive.
	prepare()
	e = connectClient(t, testOptions(modelServer(t, script)), sdk.ClientCapabilities{Fs: sdk.FileSystemCapabilities{ReadTextFile: true}})
	e.unsaved = map[string]string{path: "one\nunsaved\n"}
	id = e.open(link)
	e.prompt(id, "change")
	if data, _ := os.ReadFile(path); string(data) != "one\r\nsaved\r\n" {
		t.Fatalf("the file changed under the user's unsaved text: %q", data)
	}
}

// The editor runs outside the sandbox, so sandboxed work must not go there.
func TestSandboxKeepsWorkInSnow(t *testing.T) {
	isolate(t)
	if err := os.WriteFile(filepath.Join(os.Getenv("SNOW_HOME"), "config.json"), []byte(`{"sandbox":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e := connectClient(t, testOptions(modelServer(t, fileScript)), sdk.ClientCapabilities{Terminal: true, Fs: sdk.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true}})
	cwd := t.TempDir()
	id := e.open(cwd)
	e.prompt(id, "create")
	e.prompt(id, "command")
	if data, _ := os.ReadFile(filepath.Join(cwd, "note.txt")); string(data) != "one\ntwo\nthree\n" {
		t.Fatalf("wrote %q", data)
	}
	if e.terminalCount() != 0 || slices.ContainsFunc(e.paths, func(p string) bool { return strings.HasPrefix(p, "write ") }) {
		t.Fatalf("the editor did sandboxed work: %d terminals, %q", e.terminalCount(), e.paths)
	}
}

// toolText collects the text output of finished calls.
func toolText(updates []sdk.SessionUpdate) []string {
	var out []string
	for _, update := range updates {
		if update.ToolCallUpdate == nil {
			continue
		}
		content, _ := update.ToolCallUpdate.Content.Value()
		for _, item := range content {
			if item.Content != nil && item.Content.Content.Text != nil {
				out = append(out, item.Content.Content.Text.Text)
			}
		}
	}
	return out
}

func TestCommandsRunInTheEditorTerminal(t *testing.T) {
	isolate(t)
	seen := make(chan int, 8)
	e := connectClient(t, testOptions(modelServer(t, func(user string, results int) reply {
		switch {
		case strings.Contains(user, "quick") && results == 0:
			return reply{tool: "bash", args: map[string]any{"command": "echo \"it's $((40+2))\"; cat; exit 3"}}
		case strings.Contains(user, "slow") && results == 0:
			return reply{tool: "bash", args: map[string]any{"command": "echo started; sleep 60"}}
		}
		seen <- results
		return reply{text: "done"}
	})), sdk.ClientCapabilities{Terminal: true})
	cwd := t.TempDir()
	id := e.open(cwd)
	e.prompt(id, "quick")
	updates := e.take(id)
	if !slices.ContainsFunc(updates, func(u sdk.SessionUpdate) bool {
		if u.ToolCallUpdate == nil {
			return false
		}
		content, _ := u.ToolCallUpdate.Content.Value()
		return len(content) == 1 && content[0].Terminal != nil && content[0].Terminal.TerminalId == "term-0"
	}) {
		t.Fatal("the tool call does not show the terminal")
	}
	if got := toolText(updates); len(got) != 0 {
		t.Fatalf("text replaced the terminal: %q", got)
	}
	terminal := e.terminal("term-0")
	if terminal.output.String() != "it's 42\n" || !terminal.released {
		t.Fatalf("output %q, released %v", terminal.output.String(), terminal.released)
	}
	stored := storedToolResult(t, cwd, id)
	if stored != "exit code 3\nit's 42\n" {
		t.Fatalf("the model received %q", stored)
	}

	// Stop both while the editor is still opening the terminal and once the
	// command runs.
	for i, opening := range []time.Duration{200 * time.Millisecond, 0} {
		e.mu.Lock()
		e.opening = opening
		e.mu.Unlock()
		go func() {
			for e.terminalCount() < i+2 {
				time.Sleep(5 * time.Millisecond)
			}
			if opening == 0 {
				time.Sleep(200 * time.Millisecond)
			}
			_ = e.conn.Cancel(context.Background(), sdk.CancelNotification{SessionId: id})
		}()
		if reason := e.prompt(id, "slow"); reason != sdk.StopReasonCancelled {
			t.Fatalf("stop reason %q", reason)
		}
		select {
		case <-e.terminal(sdk.TerminalId(fmt.Sprintf("term-%d", i+1))).exited:
		case <-time.After(10 * time.Second):
			t.Fatalf("Stop left command %d running", i+1)
		}
	}
}

func (e *editor) terminalCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.terminals)
}

func storedToolResult(t *testing.T, cwd string, id sdk.SessionId) string {
	t.Helper()
	info, err := storedIn(cwd, id)
	if err != nil {
		t.Fatal(err)
	}
	messages, _, err := storedState(info.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range slices.Backward(messages) {
		if message.ToolCallID != "" && len(message.Content) > 0 {
			return message.Content[0].Text
		}
	}
	return ""
}

func TestQuestionsBecomeAForm(t *testing.T) {
	isolate(t)
	ask := func(user string, results int) reply {
		if strings.Contains(user, "ask") && results == 0 {
			return reply{tool: "ask_user", args: map[string]any{"questions": []any{
				map[string]any{"id": "color", "header": "Color", "question": "Which color?", "options": []any{
					map[string]any{"label": "Red", "description": "warm"}, map[string]any{"label": "Blue", "description": "cold"},
				}},
				map[string]any{"id": "name", "header": "Name", "question": "Which name?"},
			}}}
		}
		return reply{text: "done"}
	}
	e := connectClient(t, testOptions(modelServer(t, ask)), sdk.ClientCapabilities{Elicitation: &sdk.ElicitationCapabilities{Form: &sdk.ElicitationFormCapabilities{}}})
	cwd := t.TempDir()
	id := e.open(cwd)
	e.answer = func(form *sdk.CreateElicitationForm) sdk.CreateElicitationResponse {
		color := form.RequestedSchema.Properties["color"].String
		if form.Session.SessionId != id || form.Session.ToolCallId == nil || len(color.OneOf) != 2 || !slices.Equal(form.RequestedSchema.Required, []string{"name"}) {
			t.Errorf("form %+v", form)
		}
		return sdk.CreateElicitationResponse{Accept: &sdk.CreateElicitationAccept{Action: "accept", Content: map[string]sdk.ElicitationContentValue{
			"color": sdk.NewElicitationContentValueString("Red"), "color_other": sdk.NewElicitationContentValueString("Green"),
			"name": sdk.NewElicitationContentValueString("Ada"),
		}}}
	}
	e.prompt(id, "ask")
	if got := storedToolResult(t, cwd, id); !strings.Contains(got, "Green") || !strings.Contains(got, "Ada") || strings.Contains(got, "Red") {
		t.Fatalf("the model received %q", got)
	}
	e.answer = func(*sdk.CreateElicitationForm) sdk.CreateElicitationResponse {
		return sdk.CreateElicitationResponse{Decline: &sdk.CreateElicitationDecline{Action: "decline"}}
	}
	e.prompt(id, "ask")
	if got := storedToolResult(t, cwd, id); !strings.Contains(got, "declined") {
		t.Fatalf("the model received %q", got)
	}
}

func TestSlashCommands(t *testing.T) {
	isolate(t)
	e := connectClient(t, testOptions(modelServer(t, func(user string, _ int) reply {
		if strings.Contains(user, "AGENTS.md") {
			return reply{text: "initialized"}
		}
		return reply{text: "heard " + user}
	})), sdk.ClientCapabilities{Session: &sdk.ClientSessionCapabilities{Compaction: &sdk.CompactionCapabilities{}}})
	id := e.open(t.TempDir())
	update := e.waitFor(id, func(u sdk.SessionUpdate) bool { return u.AvailableCommandsUpdate != nil })
	var names []string
	for _, command := range update.AvailableCommandsUpdate.AvailableCommands {
		names = append(names, command.Name)
	}
	if !slices.Equal(names, []string{"compact", "init"}) {
		t.Fatalf("commands %q", names)
	}
	e.take(id)
	e.prompt(id, "/compact")
	updates := e.take(id)
	if got := transcript(updates); !slices.Equal(got, []string{"agent: There is nothing to summarize yet."}) {
		t.Fatalf("compact: %q", got)
	}
	if updates[0].CompactionUpdate == nil || updates[0].CompactionUpdate.Status != sdk.CompactionStatusInProgress ||
		updates[1].CompactionUpdate == nil || updates[1].CompactionUpdate.Status != sdk.CompactionStatusCancelled {
		t.Fatalf("compaction updates: %+v", updates)
	}
	e.prompt(id, "/init")
	if got := transcript(e.take(id)); !slices.Equal(got, []string{"agent: initialized"}) {
		t.Fatalf("init: %q", got)
	}
	e.prompt(id, "/usr/bin is a folder")
	if got := transcript(e.take(id)); len(got) != 1 || !strings.Contains(got[0], "/usr/bin is a folder") {
		t.Fatalf("a path was taken for a command: %q", got)
	}
}

func TestStoredConversations(t *testing.T) {
	isolate(t)
	url := modelServer(t, fileScript)
	e := connect(t, url)
	cwd := t.TempDir()
	id := e.open(cwd)
	e.prompt(id, "create")
	status := func(id sdk.SessionId) (sdk.UnstableSessionStatus, int) {
		response, err := e.conn.UnstableSessionStatus(t.Context(), sdk.UnstableSessionStatusRequest{SessionId: id})
		return response.Status, errorCode(err)
	}
	if got, _ := status(id); got != sdk.UnstableSessionStatusOpen {
		t.Fatalf("status %q", got)
	}

	copied, err := e.conn.UnstableForkSession(t.Context(), sdk.UnstableForkSessionRequest{SessionId: id, Cwd: cwd})
	if err != nil || copied.SessionId == id {
		t.Fatalf("fork %+v, %v", copied, err)
	}
	e.prompt(copied.SessionId, "change")
	e.disconnect()

	e = connect(t, url)
	if got, _ := status(id); got != sdk.UnstableSessionStatusSaved {
		t.Fatalf("status %q", got)
	}
	// Copying and renaming also work for a conversation that is not open.
	second, err := e.conn.UnstableForkSession(t.Context(), sdk.UnstableForkSessionRequest{SessionId: copied.SessionId, Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.LoadSession(t.Context(), sdk.LoadSessionRequest{SessionId: second.SessionId, Cwd: cwd, McpServers: []sdk.McpServer{}}); err != nil {
		t.Fatal(err)
	}
	if got := transcript(e.take(second.SessionId)); !slices.Contains(got, "user: create") || !slices.Contains(got, "user: change") {
		t.Fatalf("the copy holds %q", got)
	}
	title, err := e.conn.UnstableSetSessionTitle(t.Context(), sdk.UnstableSetSessionTitleRequest{SessionId: id, Title: "  My\n title "})
	if err != nil || title.Title != "My title" {
		t.Fatalf("title %+v, %v", title, err)
	}
	listed, err := e.conn.ListSessions(t.Context(), sdk.ListSessionsRequest{Cwd: &cwd})
	if err != nil || len(listed.Sessions) != 3 || !slices.ContainsFunc(listed.Sessions, func(s sdk.SessionInfo) bool {
		return s.SessionId == id && s.Title != nil && *s.Title == "My title"
	}) {
		t.Fatalf("listed %+v, %v", listed.Sessions, err)
	}

	for _, target := range []sdk.SessionId{id, second.SessionId, id, "never-existed"} {
		if _, err := e.conn.DeleteSession(t.Context(), sdk.DeleteSessionRequest{SessionId: target}); err != nil {
			t.Fatalf("delete %s: %v", target, err)
		}
	}
	if _, code := status(id); code != codeResourceNotFound {
		t.Fatalf("a deleted conversation answers %d", code)
	}
	if listed, err = e.conn.ListSessions(t.Context(), sdk.ListSessionsRequest{Cwd: &cwd}); err != nil || len(listed.Sessions) != 1 || listed.Sessions[0].SessionId != copied.SessionId {
		t.Fatalf("left %+v, %v", listed.Sessions, err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "note.txt")); err != nil {
		t.Fatal("deleting a conversation touched the project")
	}
}

func TestConversationSetup(t *testing.T) {
	isolate(t)
	cwd, extra := t.TempDir(), t.TempDir()
	shared := filepath.Join(extra, "file.txt")
	inner := modelServer(t, func(user string, results int) reply {
		if strings.Contains(user, "shared") && results == 0 {
			return reply{tool: "read", args: map[string]any{"path": shared}}
		}
		return reply{text: "done"}
	})
	var mu sync.Mutex
	var last string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method == http.MethodPost {
			mu.Lock()
			last = string(body)
			mu.Unlock()
		}
		request, _ := http.NewRequestWithContext(r.Context(), r.Method, strings.TrimSuffix(inner, "/v1")+r.URL.Path, bytes.NewReader(body))
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		_, _ = io.Copy(w, response.Body)
	}))
	defer proxy.Close()
	e := connect(t, proxy.URL+"/v1")
	if err := os.WriteFile(shared, []byte("from the other folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	request := sdk.NewSessionRequest{
		Cwd: cwd, McpServers: []sdk.McpServer{}, AdditionalDirectories: []string{extra},
		SystemPrompt: &sdk.SystemPrompt{Mode: sdk.SystemPromptModeAppend, Content: []sdk.ContentBlock{sdk.TextBlock("Always answer in rhyme.")}},
		ConfigOptions: []sdk.InitialSessionConfigOption{
			{ValueId: &sdk.InitialSessionConfigOptionValueId{ConfigId: optionModel, Value: "openai-compatible/two"}},
			{ValueId: &sdk.InitialSessionConfigOptionValueId{ConfigId: "unknown", Value: "ignored"}},
		},
	}
	created, err := e.conn.NewSession(t.Context(), request)
	if err != nil || created.ConfigOptions[1].Select.CurrentValue != "openai-compatible/two" {
		t.Fatalf("options %+v, %v", created.ConfigOptions, err)
	}
	e.prompt(created.SessionId, "shared")
	if got := fmt.Sprint(toolText(e.take(created.SessionId))); !strings.Contains(got, "from the other folder") {
		t.Fatalf("the additional folder is not readable: %s", got)
	}
	mu.Lock()
	body := last
	mu.Unlock()
	if !strings.Contains(body, "Always answer in rhyme.") || !strings.Contains(body, "Snow") {
		t.Fatal("the system prompt was not added to Snow's own")
	}

	for name, change := range map[string]func(*sdk.NewSessionRequest){
		"relative folder": func(r *sdk.NewSessionRequest) { r.AdditionalDirectories = []string{"shared"} },
		"missing folder":  func(r *sdk.NewSessionRequest) { r.AdditionalDirectories = []string{filepath.Join(extra, "missing")} },
		"image prompt": func(r *sdk.NewSessionRequest) {
			r.SystemPrompt = &sdk.SystemPrompt{Mode: sdk.SystemPromptModeAppend, Content: []sdk.ContentBlock{sdk.ImageBlock("aGk=", "image/png")}}
		},
		"repeated option": func(r *sdk.NewSessionRequest) { r.ConfigOptions = append(r.ConfigOptions, r.ConfigOptions[0]) },
	} {
		bad := request
		bad.ConfigOptions = slices.Clone(request.ConfigOptions)
		change(&bad)
		if _, err := e.conn.NewSession(t.Context(), bad); errorCode(err) != -32602 {
			t.Errorf("%s: %v", name, err)
		}
	}
	preview, err := e.conn.UnstableSessionOptions(t.Context(), sdk.UnstableSessionOptionsRequest{Cwd: t.TempDir()})
	if err != nil || preview.ConfigOptions[1].Select.CurrentValue != "openai-compatible/one" {
		t.Fatalf("preview %+v, %v", preview.ConfigOptions, err)
	}
	if listed, err := e.conn.ListSessions(t.Context(), sdk.ListSessionsRequest{}); err != nil || len(listed.Sessions) != 1 {
		t.Fatalf("listed %+v, %v", listed.Sessions, err)
	}
}

func TestSignOut(t *testing.T) {
	isolate(t)
	t.Setenv("OPENCODE_API_KEY", "")
	_, authPath, _ := config.DefaultPaths()
	store, err := auth.NewFileStore(authPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put("opencode-go", auth.Credential{Type: auth.CredentialAPIKey, Key: "secret-key"}); err != nil {
		t.Fatal(err)
	}
	e := connectClient(t, app.Options{Provider: "opencode-go", BaseURL: modelServer(t, fileScript), Permission: "ask", NoPlugins: true, NoMCP: true, NoSkills: true},
		sdk.ClientCapabilities{Auth: sdk.AuthCapabilities{Terminal: true}})
	if method := e.initialized.AuthMethods[0].Terminal; method == nil || !slices.Equal(method.Args, []string{"--login"}) {
		t.Fatalf("methods %+v", e.initialized.AuthMethods)
	}
	for _, want := range []sdk.UnstableAuthState{sdk.UnstableAuthStateAuthenticated, sdk.UnstableAuthStateUnauthenticated} {
		status, err := e.conn.UnstableAuthStatus(t.Context(), sdk.UnstableAuthStatusRequest{})
		if err != nil || status.State != want {
			t.Fatalf("status %+v, %v; want %s", status, err, want)
		}
		if _, err := e.conn.Logout(t.Context(), sdk.LogoutRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.conn.NewSession(t.Context(), sdk.NewSessionRequest{Cwd: t.TempDir(), McpServers: []sdk.McpServer{}}); errorCode(err) != -32000 {
		t.Fatalf("opened after signing out: %v", err)
	}
}

func TestSubagentsAreChildSessions(t *testing.T) {
	isolate(t)
	opts := testOptions(modelServer(t, func(user string, results int) reply {
		switch {
		case strings.Contains(user, "look around"):
			if results == 0 {
				return reply{tool: "bash", args: map[string]any{"command": "echo from the child"}}
			}
			return reply{text: "child done"}
		case strings.Contains(user, "delegate") && results == 0:
			return reply{tool: "spawn_agent", args: map[string]any{"name": "scout", "task": "look around"}}
		case strings.Contains(user, "delegate") && results == 1:
			return reply{tool: "wait_agent", args: map[string]any{}}
		}
		return reply{text: "done"}
	}))
	opts.Subagents = new(true)
	e := connectClient(t, opts, sdk.ClientCapabilities{Subagents: &sdk.SubagentCapabilities{}, Terminal: true})
	id := e.open(t.TempDir())
	e.prompt(id, "delegate")
	isState := func(u sdk.SessionUpdate, match func(sdk.StateUpdate) bool) bool {
		if u.SubagentUpdate == nil {
			return false
		}
		state, ok := u.SubagentUpdate.State.Value()
		return ok && match(state)
	}
	e.waitFor(id, func(u sdk.SessionUpdate) bool {
		return isState(u, func(s sdk.StateUpdate) bool { return s.Idle != nil && s.Idle.EndTurn != nil })
	})
	updates := e.take(id)
	first := updates[slices.IndexFunc(updates, func(u sdk.SessionUpdate) bool { return u.SubagentUpdate != nil })].SubagentUpdate
	if title, _ := first.Title.Value(); title != "scout" {
		t.Fatalf("announcement %+v", first)
	}
	if !slices.ContainsFunc(updates, func(u sdk.SessionUpdate) bool {
		return isState(u, func(s sdk.StateUpdate) bool { return s.RequiresAction != nil })
	}) {
		t.Fatal("the editor did not learn that the subagent waits for an answer")
	}
	child := first.SessionId
	asked := slices.IndexFunc(e.asked, func(r sdk.RequestPermissionRequest) bool { return r.SessionId == child })
	if asked < 0 {
		t.Fatalf("no approval in the child session: %+v", e.asked)
	}
	work := e.take(child)
	if got := transcript(work); !slices.Contains(got, "agent: child done") || !slices.Contains(got, "call completed") {
		t.Fatalf("child work %q", got)
	}
	if !slices.ContainsFunc(work, func(u sdk.SessionUpdate) bool {
		if u.SessionMessage == nil {
			return false
		}
		sender, _ := u.SessionMessage.SenderSessionId.Value()
		return sender == id
	}) {
		t.Fatal("the task is missing from the child session")
	}
	if !slices.ContainsFunc(updates, func(u sdk.SessionUpdate) bool {
		if u.ToolCallUpdate == nil {
			return false
		}
		content, _ := u.ToolCallUpdate.Content.Value()
		return slices.ContainsFunc(content, func(item sdk.ToolCallContent) bool { return item.Session != nil && item.Session.SessionId == child })
	}) {
		t.Fatal("the tool call does not link to the subagent")
	}
	if !slices.ContainsFunc(work, func(u sdk.SessionUpdate) bool {
		return u.ConfigOptionUpdate != nil && u.ConfigOptionUpdate.ConfigOptions[0].Select.CurrentValue == "openai-compatible/one"
	}) {
		t.Fatal("the subagent's model is not shown")
	}
	if e.terminalCount() != 0 {
		t.Fatal("a subagent's command opened a terminal in the conversation")
	}
	_, promptErr := e.conn.Prompt(t.Context(), sdk.PromptRequest{SessionId: child, Prompt: []sdk.ContentBlock{sdk.TextBlock("hi")}})
	_, deleteErr := e.conn.DeleteSession(t.Context(), sdk.DeleteSessionRequest{SessionId: child})
	if errorCode(promptErr) != -32602 || errorCode(deleteErr) != -32602 {
		t.Fatalf("child accepted requests: %v, %v", promptErr, deleteErr)
	}
}

func TestForkPointsAreNotDropped(t *testing.T) {
	input := `{"jsonrpc":"2.0","id":7,"method":"session/fork","params":{"sessionId":"s","cwd":"/p","cursorId":"c1"}}` + "\n" +
		`{"method":"session/prompt","params":{"text":"fork at cursorId"}}` + "\n" + `{"method":"session/fork","params":{"cursorId":null}}`
	out, err := io.ReadAll(newForkPointReader(strings.NewReader(input)))
	lines := strings.SplitN(string(out), "\n", 2)
	if err != nil || !strings.Contains(lines[0], `"_meta":{"snow/cursorId":"c1"}`) || !strings.Contains(lines[0], `"id":7`) {
		t.Fatalf("%v: %s", err, lines[0])
	}
	if want := strings.SplitN(input, "\n", 2)[1]; lines[1] != want {
		t.Fatalf("other messages changed: %s", lines[1])
	}
}
