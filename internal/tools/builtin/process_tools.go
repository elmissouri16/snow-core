package builtin

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"

	"github.com/elmissouri16/snow-core/internal/permission"
	managedprocess "github.com/elmissouri16/snow-core/internal/process"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

var managedProcessToolNames = [...]string{"process_start", "process_status", "process_logs", "process_stop", "process_list"}

// ManagedProcessToolNames returns the lifecycle bundle in stable exposure order.
func ManagedProcessToolNames() []string {
	return slices.Clone(managedProcessToolNames[:])
}

// RegisterProcessTools adds the app-owned managed-process control surface.
func RegisterProcessTools(reg tools.Registry, manager *managedprocess.Manager, options ...Options) error {
	if manager == nil {
		return errors.New("managed process manager is nil")
	}
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	descriptors := []tools.ToolDescriptor{
		processDescriptor(&processStartTool{manager: manager, roots: slices.Clone(opts.Roots), protectedPaths: slices.Clone(opts.ShellProtectedPaths), sandbox: opts.Sandbox}, permission.RiskExec),
		processDescriptor(&processStatusTool{manager: manager}, permission.RiskRead),
		processDescriptor(&processLogsTool{manager: manager}, permission.RiskRead),
		processDescriptor(&processStopTool{manager: manager}, permission.RiskExec),
		processDescriptor(&processListTool{manager: manager}, permission.RiskRead),
	}
	for _, descriptor := range descriptors {
		if err := reg.RegisterDescriptor(descriptor); err != nil {
			return err
		}
	}
	return nil
}

func processDescriptor(tool tools.Tool, risk permission.Risk) tools.ToolDescriptor {
	schema := tool.Schema()
	keywords := map[string][]string{
		"process_start":  {"server", "preview", "watcher", "worker", "long-running", "background", "readiness", "start"},
		"process_status": {"server", "process", "status", "readiness", "running"},
		"process_logs":   {"server", "process", "logs", "output", "readiness"},
		"process_stop":   {"server", "process", "stop", "terminate", "shutdown"},
		"process_list":   {"server", "process", "list", "inventory", "duplicate"},
	}
	schema.Discovery = &protocol.ToolDiscovery{Mode: protocol.ToolDiscoveryDeferred, Namespace: "managed_process", Keywords: keywords[schema.Name]}
	return tools.ToolDescriptor{Schema: schema, Tool: tool, Source: tools.SourceBuiltin, Owner: "builtin", Risk: risk}
}

type processStartTool struct {
	manager               *managedprocess.Manager
	roots, protectedPaths []string
	sandbox               ShellSandbox
}

type processStartArgs struct {
	Command   string                           `json:"command"`
	Name      string                           `json:"name,omitempty"`
	Readiness *managedprocess.ReadinessRequest `json:"readiness,omitempty"`
	// OutsideReason asks to run outside the sandbox.
	OutsideReason string `json:"outside_sandbox_reason,omitempty"`
}

func (t *processStartTool) Schema() tools.ToolSchema {
	description, parameters := t.sandbox.describe("Prefer this for development servers, preview servers, watchers, background workers, and other long-running commands. Starts one managed non-interactive POSIX-shell command in the active session. It persists across turns; Snow stops the managed process group on session switch or shutdown. Use a stable name. Do not background or detach the command: this convention is not validated, and detached descendants may escape management. A stable startup log marker is sufficient readiness evidence; prefer log readiness and do not reconfirm it with TCP or HTTP.",
		json.RawMessage(`{
  "type":"object",
  "additionalProperties":false,
  "required":["command"],
  "properties":{
    "command":{"type":"string","description":"Non-interactive POSIX shell command to run in the project directory without shell backgrounding or detachment such as &, nohup, disown, or setsid. Snow does not validate this convention, and detached descendants may escape management."},
    "name":{"type":"string","pattern":"^[a-z][a-z0-9_-]{0,63}$","description":"Optional stable safe display name, unique among running processes."},
    "readiness":{
      "description":"Optional reliable startup evidence. A stable log marker is sufficient and preferred. Use TCP or HTTP only when the user explicitly requests service/network health or no reliable log marker exists; do not guess ports, URLs, or patterns.",
      "oneOf":[
        {"type":"object","additionalProperties":false,"required":["type","pattern"],"properties":{"type":{"const":"log"},"pattern":{"type":"string","description":"Preferred when the process emits a stable startup marker. RE2 pattern matched against combined process output."},"timeout_ms":{"type":"integer","minimum":1,"maximum":120000,"default":30000}}},
        {"type":"object","additionalProperties":false,"required":["type","port"],"properties":{"type":{"const":"tcp"},"host":{"type":"string","description":"Loopback host; defaults to 127.0.0.1. Do not use merely to reconfirm a stable log marker."},"port":{"type":"integer","minimum":1,"maximum":65535},"timeout_ms":{"type":"integer","minimum":1,"maximum":120000,"default":30000}}},
        {"type":"object","additionalProperties":false,"required":["type","url"],"properties":{"type":{"const":"http"},"url":{"type":"string","description":"Absolute loopback HTTP(S) readiness URL. Do not use merely to reconfirm a stable log marker."},"timeout_ms":{"type":"integer","minimum":1,"maximum":120000,"default":30000}}}
      ]
    }
  }
}`))
	return tools.ToolSchema{Name: "process_start", Description: description, Parameters: parameters}
}

func (t *processStartTool) Run(ctx context.Context, args json.RawMessage, host tools.ToolHost) (tools.ToolResult, error) {
	var input processStartArgs
	if err := jsonv2.Unmarshal(args, &input); err != nil {
		return tools.ErrorResult(fmt.Errorf("process_start: invalid arguments: %w", err)), nil
	}
	state, err := t.manager.Start(ctx, managedprocess.StartRequest{Command: input.Command, Name: input.Name, Readiness: input.Readiness, Prepare: func(cmd *exec.Cmd) {
		t.sandbox.confine(cmd, input.OutsideReason)
	}}, func(message string) {
		emitProgress(host, message, false, false)
	})
	if err != nil {
		if state.ProcessID != "" {
			return processStartErrorResult(state, err), nil
		}
		return tools.ErrorResult(err), nil
	}
	return processJSONResult(state)
}

type processStatusTool struct{ manager *managedprocess.Manager }

type processIDArgs struct {
	ProcessID string `json:"process_id"`
}

func (t *processStatusTool) Schema() tools.ToolSchema {
	return tools.ToolSchema{Name: "process_status", Description: "Get one managed process's lifecycle state, readiness, timestamps, and exit details by opaque process ID.", Parameters: processIDSchema()}
}

func (t *processStatusTool) Run(_ context.Context, args json.RawMessage, _ tools.ToolHost) (tools.ToolResult, error) {
	var input processIDArgs
	if err := jsonv2.Unmarshal(args, &input); err != nil {
		return tools.ErrorResult(fmt.Errorf("process_status: invalid arguments: %w", err)), nil
	}
	state, err := t.manager.Status(input.ProcessID)
	if err != nil {
		return tools.ErrorResult(err), nil
	}
	return processJSONResult(state)
}

type processLogsTool struct{ manager *managedprocess.Manager }

type processLogsArgs struct {
	ProcessID string `json:"process_id"`
	Cursor    *int64 `json:"cursor,omitzero"`
	MaxBytes  int    `json:"max_bytes,omitzero"`
	WaitMS    int    `json:"wait_ms,omitzero"`
	WaitFor   string `json:"wait_for,omitempty"`
	Pattern   string `json:"pattern,omitempty"`
}

func (t *processLogsTool) Schema() tools.ToolSchema {
	return tools.ToolSchema{
		Name:        "process_logs",
		Description: "Read bounded combined stdout/stderr from a managed process. Pass the returned next_cursor to continue without replaying output; optionally wait for output, for matching text, or for the process to finish. Waits return as soon as that happens, so use wait_for instead of sleeping or polling. wait_ended says why a wait stopped, and exit_code is set once the process has exited.",
		Parameters: json.RawMessage(`{
  "type":"object",
  "additionalProperties":false,
  "required":["process_id"],
  "properties":{
    "process_id":{"type":"string","description":"Opaque managed process ID returned by process_start or process_list."},
    "cursor":{"type":"integer","minimum":0,"description":"Byte cursor returned as next_cursor. If older output was evicted, reading resumes at the earliest retained byte and omitted_bytes reports the gap; omit to start at the earliest retained output."},
    "max_bytes":{"type":"integer","minimum":4,"description":"Maximum output bytes to return, capped by the process manager."},
    "wait_ms":{"type":"integer","minimum":0,"maximum":600000,"description":"Maximum time to wait. Defaults to 600000 with wait_for and to no wait otherwise; alone, it waits for any new output or process exit."},
    "wait_for":{"type":"string","enum":["exit","pattern"],"description":"exit waits until the process finishes; pattern waits until output matches pattern or the process finishes. Without cursor, the newest output is returned and omitted_bytes counts what came before it."},
    "pattern":{"type":"string","maxLength":4096,"description":"RE2 pattern for wait_for=pattern, matched against output from cursor onward."}
  }
}`),
	}
}

func (t *processLogsTool) Run(ctx context.Context, args json.RawMessage, _ tools.ToolHost) (tools.ToolResult, error) {
	var input processLogsArgs
	if err := jsonv2.Unmarshal(args, &input); err != nil {
		return tools.ErrorResult(fmt.Errorf("process_logs: invalid arguments: %w", err)), nil
	}
	switch {
	case input.WaitFor != "" && input.WaitFor != "exit" && input.WaitFor != "pattern":
		return tools.ErrorResult(fmt.Errorf("process_logs: invalid wait_for %q (use exit or pattern)", input.WaitFor)), nil
	case (input.WaitFor == "pattern") != (input.Pattern != ""):
		return tools.ErrorResult(errors.New("process_logs: wait_for=pattern and pattern must be used together")), nil
	}
	result, err := t.manager.Logs(ctx, managedprocess.LogsRequest{ProcessID: input.ProcessID, Cursor: input.Cursor, MaxBytes: input.MaxBytes,
		Wait: time.Duration(input.WaitMS) * time.Millisecond, UntilExit: input.WaitFor == "exit", Pattern: input.Pattern, Interrupt: tools.PendingInput(ctx)})
	if err != nil {
		return tools.ErrorResult(err), nil
	}
	return processJSONResult(result)
}

type processStopTool struct{ manager *managedprocess.Manager }

type processStopArgs struct {
	ProcessID string `json:"process_id"`
	GraceMS   int    `json:"grace_ms,omitzero"`
}

func (t *processStopTool) Schema() tools.ToolSchema {
	return tools.ToolSchema{
		Name:        "process_stop",
		Description: "Stop and reap a managed process group, escalating from graceful termination to kill after a bounded grace period.",
		Parameters: json.RawMessage(`{
  "type":"object",
  "additionalProperties":false,
  "required":["process_id"],
  "properties":{
    "process_id":{"type":"string","description":"Opaque managed process ID to stop."},
    "grace_ms":{"type":"integer","minimum":1,"maximum":30000,"default":2000,"description":"Grace period after graceful termination before force-killing the process group."}
  }
}`),
	}
}

func (t *processStopTool) Run(ctx context.Context, args json.RawMessage, host tools.ToolHost) (tools.ToolResult, error) {
	var input processStopArgs
	if err := jsonv2.Unmarshal(args, &input); err != nil {
		return tools.ErrorResult(fmt.Errorf("process_stop: invalid arguments: %w", err)), nil
	}
	emitProgress(host, "stopping process", false, false)
	state, err := t.manager.Stop(ctx, input.ProcessID, time.Duration(input.GraceMS)*time.Millisecond)
	if err != nil {
		return tools.ErrorResult(err), nil
	}
	emitProgress(host, "process stopped", true, false)
	return processJSONResult(state)
}

type processListTool struct{ manager *managedprocess.Manager }

func (t *processListTool) Schema() tools.ToolSchema {
	return tools.ToolSchema{Name: "process_list", Description: "List bounded secret-safe metadata for managed processes in the active session. Check stable names before starting a development server or watcher to avoid duplicates.", Parameters: json.RawMessage(`{"type":"object","additionalProperties":false}`)}
}

func (t *processListTool) Run(context.Context, json.RawMessage, tools.ToolHost) (tools.ToolResult, error) {
	return processJSONResult(struct {
		Processes []managedprocess.State `json:"processes"`
	}{Processes: t.manager.List()})
}

func processIDSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","additionalProperties":false,"required":["process_id"],"properties":{"process_id":{"type":"string","description":"Opaque managed process ID returned by process_start or process_list."}}}`)
}

func processStartErrorResult(state managedprocess.State, runErr error) tools.ToolResult {
	encoded, err := json.Marshal(struct {
		State managedprocess.State `json:"state"`
		Error string               `json:"error"`
	}{State: state, Error: runErr.Error()})
	if err != nil {
		return tools.ErrorResult(errors.Join(runErr, err))
	}
	result := tools.TextResult(string(encoded))
	result.IsError = true
	return result
}

func processJSONResult(value any) (tools.ToolResult, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("managed process result: %w", err)), nil
	}
	return tools.TextResult(string(encoded)), nil
}
