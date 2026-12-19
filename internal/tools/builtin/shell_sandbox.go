package builtin

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/sandbox"
)

// ShellSandbox is the operator's sandbox choice for bash and process_start.
type ShellSandbox struct {
	// Enabled reports that the operator asked for the sandbox.
	Enabled bool
	// Box is nil when the sandbox is off or could not start.
	Box *sandbox.Sandbox
}

const (
	sandboxDescription = " Commands run in a macOS sandbox: no internet access, writes only inside the project, /tmp and $TMPDIR, Git hooks and config read-only, credentials unreadable. Reaching services on this computer works. Set outside_sandbox_reason only when a command needs more, such as installing packages or git push; the user must approve it."
	sandboxSchema      = `{"outside_sandbox_reason": { "type": "string", "maxLength": 300, "description": "Run this one command outside the sandbox. State briefly why; the user sees it and decides." },`
	sandboxNote        = "\n[sandbox] This command ran in the sandbox. If that caused the failure, retry it with outside_sandbox_reason."
	maxSandboxReason   = 300
)

var sandboxFailure = regexp.MustCompile(`(?i)not permitted|permission denied|EPERM|EACCES|resolve host|ENOTFOUND|no such host|couldn.t connect|network|connection (refused|failed|error)`)

// describe extends a shell tool schema when the sandbox runs.
func (s ShellSandbox) describe(description string, parameters json.RawMessage) (string, json.RawMessage) {
	if s.Box == nil {
		return description, parameters
	}
	properties := regexp.MustCompile(`"properties"\s*:\s*\{`)
	at := properties.FindIndex(parameters)
	extended := string(parameters[:at[1]-1]) + sandboxSchema + string(parameters[at[1]:])
	return description + sandboxDescription, json.RawMessage(extended)
}

// outside reports whether the model asked to leave a running sandbox.
func (s ShellSandbox) outside(reason string) bool {
	return s.Box != nil && strings.TrimSpace(reason) != ""
}

// admit records how the command will run, for the permission decision.
func (s ShellSandbox) admit(analysis *permission.Analysis, reason string) {
	switch {
	case !s.Enabled:
	case s.Box == nil:
		analysis.NeedsApproval = true
	case s.outside(reason):
		analysis.NeedsApproval = true
		analysis.Rememberable = false
		analysis.Summary = "Outside the sandbox: " + truncateRunes(strings.TrimSpace(reason), maxSandboxReason)
	default:
		analysis.Sandboxed = true
	}
}

// confine applies the choice that admit recorded.
func (s ShellSandbox) confine(cmd *exec.Cmd, reason string) {
	if s.Box != nil && !s.outside(reason) {
		s.Box.Confine(cmd)
	}
}

// note explains a failure the sandbox may have caused.
func (s ShellSandbox) note(output, reason string) string {
	if s.Box == nil || s.outside(reason) || !sandboxFailure.MatchString(output) {
		return ""
	}
	return sandboxNote
}
