package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/permission"
	managedprocess "github.com/elmissouri16/snow-core/internal/process"
	"github.com/elmissouri16/snow-core/internal/sandbox"
	"github.com/elmissouri16/snow-core/internal/tools"
)

func preflight(t *testing.T, tool tools.PreflightTool, args string) permission.Analysis {
	t.Helper()
	analysis, err := tool.Preflight(t.Context(), json.RawMessage(args), nil)
	if err != nil {
		t.Fatal(err)
	}
	return analysis
}

func TestSandboxOffKeepsSchemaAndApprovals(t *testing.T) {
	bash := NewBash()
	if strings.Contains(string(bash.Schema().Parameters), "sandbox") || strings.Contains(bash.Schema().Description, "sandbox") {
		t.Fatal("schema mentions a sandbox that is off")
	}
	analysis := preflight(t, bash, `{"command":"ls","outside_sandbox_reason":"x"}`)
	if analysis.Sandboxed || analysis.NeedsApproval {
		t.Fatalf("analysis = %+v", analysis)
	}
}

func TestUnavailableSandboxNeedsApproval(t *testing.T) {
	bash := NewBash()
	bash.Sandbox.Enabled = true
	if analysis := preflight(t, bash, `{"command":"ls"}`); analysis.Sandboxed || !analysis.NeedsApproval {
		t.Fatalf("analysis = %+v", analysis)
	}
}

func TestSandboxedShellTools(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	base := t.TempDir()
	root := filepath.Join(base, "project")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	box, err := sandbox.New(t.Context(), sandbox.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	defer box.Close()
	manager := managedprocess.NewManager(managedprocess.Options{CWD: root, MaxRunning: 2, MaxRecords: 4, RetainedOutputBytes: 4096, MaxLogReadBytes: 4096})
	if err := manager.BindSession("s"); err != nil {
		t.Fatal(err)
	}
	defer manager.Close(context.Background())
	bash := NewBash()
	bash.Sandbox = ShellSandbox{Enabled: true, Box: box}
	start := &processStartTool{manager: manager, roots: []string{root}, sandbox: bash.Sandbox}

	for name, tool := range map[string]tools.PreflightTool{"bash": bash, "process_start": start} {
		t.Run(name, func(t *testing.T) {
			var schema struct {
				Properties map[string]any `json:"properties"`
			}
			if err := json.Unmarshal(tool.Schema().Parameters, &schema); err != nil || schema.Properties["outside_sandbox_reason"] == nil || schema.Properties["command"] == nil {
				t.Fatalf("schema: %v %v", err, schema)
			}
			target := filepath.Join(base, name)
			extra := ""
			if name == "process_start" {
				extra = `,"readiness":{"type":"log","pattern":"finished"}`
			}
			command := `{"command":"echo x >'` + target + `'; echo finished; sleep 0.2; exit 1"` + extra
			if analysis := preflight(t, tool, command+`}`); !analysis.Sandboxed || analysis.NeedsApproval {
				t.Fatalf("inside: %+v", analysis)
			}
			result, err := tool.Run(t.Context(), json.RawMessage(command+`}`), nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(target); err == nil {
				t.Fatal("sandboxed command wrote outside the project")
			}
			if name == "bash" && !strings.Contains(result.Content[0].Text, "[sandbox]") {
				t.Fatalf("no hint: %+v", result)
			}
			outside := command + `,"outside_sandbox_reason":"needs it"}`
			analysis := preflight(t, tool, outside)
			if analysis.Sandboxed || !analysis.NeedsApproval || analysis.Rememberable || analysis.Summary != "Outside the sandbox: needs it" {
				t.Fatalf("outside: %+v", analysis)
			}
			if _, err := tool.Run(t.Context(), json.RawMessage(outside), nil); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(target); err != nil {
				t.Fatal("approved command stayed confined")
			}
		})
	}
}
