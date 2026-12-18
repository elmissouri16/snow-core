package rpc

import (
	"bytes"
	json "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/app"
	"github.com/elmissouri16/snow-core/internal/session"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestSessionReasoningParamsStrictBoundedCAS(t *testing.T) {
	state := protocol.RPCSessionReasoningState{SessionID: "session", BranchID: "branch", TipID: "", Provider: "p", Model: "m", Mode: protocol.ModePlan, PermissionMode: "deny", Thinking: protocol.ThinkingMedium, ReasoningSummary: protocol.ReasoningSummaryAuto, TextVerbosity: protocol.TextVerbosityLow}
	valid, _ := json.Marshal(protocol.RPCSessionReasoningSetParams{Expected: state, Field: "thinking", Value: "off"})
	if err := validateSessionReasoningParams(Request{Type: "session_reasoning_set", Params: valid}); err != nil {
		t.Fatal(err)
	}
	if err := validateSessionReasoningParams(Request{Type: "session_reasoning_get", Params: []byte(`{"session_id":"session"}`)}); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{}`, `null`, `{"session_id":"session","debug_enabled":true}`, `{"session_id":null}`, `{"session_id":"session","session_id":"other"}`,
	} {
		if err := validateSessionReasoningParams(Request{Type: "session_reasoning_get", Params: []byte(raw)}); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	var fields map[string]any
	if err := json.Unmarshal(valid, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"session_id", "branch_id", "tip_id", "provider", "model", "mode", "permission_mode", "thinking", "reasoning_summary", "text_verbosity"} {
		t.Run(key, func(t *testing.T) {
			var copy map[string]any
			if err := json.Unmarshal(valid, &copy); err != nil {
				t.Fatal(err)
			}
			delete(copy["expected"].(map[string]any), key)
			raw, _ := json.Marshal(copy)
			if err := validateSessionReasoningParams(Request{Type: "session_reasoning_set", Params: raw}); err == nil {
				t.Fatal("missing CAS field accepted")
			}
		})
	}
	for _, key := range []string{"scope", "debug_enabled", "plugins", "mcp", "settings", "config_path", "model"} {
		t.Run(key, func(t *testing.T) {
			fields[key] = "unsafe"
			defer delete(fields, key)
			raw, _ := json.Marshal(fields)
			if err := validateSessionReasoningParams(Request{Type: "session_reasoning_set", Params: raw}); err == nil {
				t.Fatal("extra field accepted")
			}
		})
	}
}

func TestSessionReasoningThinkingRestoresAfterAppRestart(t *testing.T) {
	t.Setenv("SNOW_HOME", t.TempDir())
	t.Setenv("SNOW_SESSIONS_DIR", filepath.Join(t.TempDir(), "sessions"))
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"active-model","supports_thinking":true,"thinking_levels":["high"]}]}`)
	}))
	defer remote.Close()
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(fmt.Sprintf(`{"providers":{"openai-compatible":{"base_url":%q}}}`, remote.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	open := func(sessionPath, thinking string) *app.App {
		a, err := app.New(t.Context(), app.Options{SessionPath: sessionPath, Thinking: thinking, Provider: "openai-compatible", ConfigPath: configPath, Permission: "deny", NoPlugins: true, NoMCP: true, NoSkills: true, CWD: cwd})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := open("", "")
	var output bytes.Buffer
	server := New(t.Context(), first, strings.NewReader(""), &output)
	before, err := first.SessionReasoning(t.Context(), protocol.RPCSessionReasoningGetParams{SessionID: first.Session.ID()})
	if err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(protocol.RPCSessionReasoningSetParams{Expected: before.RPCSessionReasoningState, Field: "thinking", Value: "high"})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.handle(t.Context(), Request{Type: "session_reasoning_set", Params: params}); err != nil {
		t.Fatal(err)
	}
	if first.Agent.Thinking() != protocol.ThinkingHigh {
		t.Fatalf("live thinking = %q", first.Agent.Thinking())
	}
	beforeConfig, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeConfig, []byte(fmt.Sprintf(`{"providers":{"openai-compatible":{"base_url":%q}}}`, remote.URL))) {
		t.Fatalf("thinking change wrote host configuration: %s", beforeConfig)
	}
	// Only conversations with history are listed for reopening.
	message := protocol.Message{ID: "user-1", Role: protocol.RoleUser, Content: []protocol.ContentBlock{{Type: protocol.BlockText, Text: "hello"}}}
	if err := first.Session.Append(session.Entry{Type: session.EntryMessage, ID: message.ID, Message: &message}); err != nil {
		t.Fatal(err)
	}
	sessionID, sessionPath := first.Session.ID(), first.Session.Path()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := open("", "")
	t.Cleanup(func() { _ = second.Close() })
	if second.Agent.Thinking() != protocol.ThinkingOff {
		t.Fatalf("restart did not begin from host default thinking: %q", second.Agent.Thinking())
	}
	server = New(t.Context(), second, strings.NewReader(""), &output)
	openParams, err := json.Marshal(struct {
		SessionID string `json:"session_id"`
	}{sessionID})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.handle(t.Context(), Request{Type: "session_open", Params: openParams}); err != nil {
		t.Fatal(err)
	}
	if second.Session.ID() != sessionID || second.Agent.Thinking() != protocol.ThinkingHigh {
		t.Fatalf("reopened session=%q thinking=%q", second.Session.ID(), second.Agent.Thinking())
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	// An explicit startup level wins for its run without replacing the saved one.
	flagged := open(sessionPath, "off")
	if got := flagged.Agent.Thinking(); got != protocol.ThinkingOff {
		t.Fatalf("explicit thinking lost to the saved level: %q", got)
	}
	if err := flagged.Close(); err != nil {
		t.Fatal(err)
	}
	plain := open(sessionPath, "")
	if got := plain.Agent.Thinking(); got != protocol.ThinkingHigh {
		t.Fatalf("saved thinking after an explicit run = %q", got)
	}

	// A level chosen together with a model is saved like any other choice.
	if err := plain.SetProviderModelThinkingContext(t.Context(), "openai-compatible", plain.Agent.Model(), protocol.ThinkingOff); err != nil {
		t.Fatal(err)
	}
	if err := plain.Close(); err != nil {
		t.Fatal(err)
	}
	picked := open(sessionPath, "")
	defer picked.Close()
	if got := picked.Agent.Thinking(); got != protocol.ThinkingOff {
		t.Fatalf("thinking after a model choice = %q", got)
	}
}
