package builtin

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
)

const (
	// DefaultBashTimeout is the default command timeout.
	DefaultBashTimeout = 5 * time.Minute
	// defaultProcessWaitDelay bounds pipe draining after a shell leader exits.
	defaultProcessWaitDelay = 2 * time.Second
)

// Bash is the shell command execution tool.
var _ tools.PreflightTool = (*Bash)(nil)

type Bash struct {
	// MaxOutputBytes caps combined stdout+stderr. Defaults to 262144.
	MaxOutputBytes int
	// ProtectedPaths adds operator-owned protected shell resources.
	ProtectedPaths []string
	// Sandbox confines commands when the operator enabled it.
	Sandbox ShellSandbox
	// Timeout caps execution. Defaults to 5m.
	Timeout time.Duration
	// Editor runs the root agent's commands in its terminal when connected.
	Editor Editor
}

// NewBash returns a Bash tool with defaults.
func NewBash() *Bash {
	return &Bash{MaxOutputBytes: DefaultMaxOutputBytes, Timeout: DefaultBashTimeout}
}

// bashArgs is the JSON schema payload for bash.
type bashArgs struct {
	Command   string `json:"command"`
	TimeoutMS *int   `json:"timeout_ms"`
	// OutsideReason asks to run outside the sandbox.
	OutsideReason string `json:"outside_sandbox_reason"`
}

// Schema implements tools.Tool.
func (b *Bash) Schema() tools.ToolSchema {
	description, parameters := b.Sandbox.describe(shellDescription(), json.RawMessage(`{
  "type": "object",
  "required": ["command"],
  "properties": {
    "command": { "type": "string", "description": "Shell command to execute. Must be non-interactive." },
    "timeout_ms": { "type": "integer", "default": 300000, "description": "Requested timeout in milliseconds, capped by the configured command timeout." }
  }
}`))
	return tools.ToolSchema{Name: "bash", Description: description, Parameters: parameters}
}

func decodeBashArgs(args json.RawMessage) (bashArgs, error) {
	var decoded bashArgs
	if err := jsonv2.Unmarshal(args, &decoded); err != nil {
		return bashArgs{}, fmt.Errorf("bash: invalid arguments: %w", err)
	}
	if decoded.Command == "" {
		return bashArgs{}, errors.New("bash: command is required")
	}
	return decoded, nil
}

// Preflight implements tools.PreflightTool.
func (b *Bash) Preflight(ctx context.Context, args json.RawMessage, host tools.ToolHost) (permission.Analysis, error) {
	decoded, err := decodeBashArgs(args)
	if err != nil {
		return permission.Analysis{}, err
	}
	analysis, err := analyzeHostShell(ctx, decoded.Command, host, b.ProtectedPaths)
	if err == nil {
		b.Sandbox.admit(&analysis, decoded.OutsideReason)
	}
	return analysis, err
}

// Run implements tools.Tool.
func (b *Bash) Run(ctx context.Context, args json.RawMessage, host tools.ToolHost) (tools.ToolResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a, err := decodeBashArgs(args)
	if err != nil {
		return tools.ErrorResult(err), nil
	}
	emitProgress(host, "running command", false, false)
	defer emitProgress(host, "command finished", true, false)

	timeout := b.Timeout
	if timeout <= 0 {
		timeout = DefaultBashTimeout
	}
	// The model-supplied timeout_ms is bounded by the operator-configured cap
	// (b.Timeout) so a model cannot run commands for arbitrarily long.
	if a.TimeoutMS != nil && *a.TimeoutMS > 0 {
		// Compare before converting: int milliseconds may overflow Duration.
		// Values above the configured cap need no conversion at all.
		capMS := int64(timeout / time.Millisecond)
		requestedMS := int64(*a.TimeoutMS)
		if requestedMS < capMS {
			timeout = time.Duration(requestedMS) * time.Millisecond
		}
	}

	if b.inEditor(ctx) {
		return b.runInEditor(ctx, a.Command, timeout, host), nil
	}

	runCtx := ctx
	cancel := func() {}
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()

	var hostEnv []string
	var hostCWD string
	if host != nil {
		hostEnv = host.Environ()
		hostCWD = host.CWD()
	}
	cmd, err := shellCommand(runCtx, a.Command, hostEnv, hostCWD)
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("bash: %w", err)), nil
	}
	cmd.WaitDelay = boundedProcessWaitDelay(timeout)

	if host != nil {
		cmd.Dir = host.CWD()
		if env := host.Environ(); env != nil {
			cmd.Env = env
		}
	}

	b.Sandbox.confine(cmd, a.OutsideReason)

	cap := b.MaxOutputBytes
	if cap <= 0 {
		cap = DefaultMaxOutputBytes
	}
	limited := &limitedBuffer{cap: cap}
	cmd.Stdout = limited
	cmd.Stderr = limited

	err = startManagedProcess(cmd)
	if err == nil {
		err = cmd.Wait()
	}

	output := limited.text()

	if err != nil {
		// A timeout or cancellation takes precedence over exit-code reporting.
		if runCtx.Err() != nil {
			if ctx.Err() != nil {
				return tools.ErrorResult(fmt.Errorf("bash: command cancelled: %w%s", ctx.Err(), partialOutput(output))), nil
			}
			return tools.ErrorResult(fmt.Errorf("bash: command timed out after %s%s", timeout, partialOutput(output))), nil
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			return tools.ErrorResult(fmt.Errorf("bash: command exited but descendant output remained open for %s%s", cmd.WaitDelay, partialOutput(output))), nil
		}
		// A non-zero exit code is normal tool feedback, not a tool error.
		if exitErr, ok := err.(*exec.ExitError); ok {
			code := exitErr.ExitCode()
			return tools.TextResult(fmt.Sprintf("exit code %d\n%s%s", code, output, b.Sandbox.note(output, a.OutsideReason))), nil
		}
		return tools.ErrorResult(fmt.Errorf("bash: %w", err)), nil
	}

	return tools.TextResult(output), nil
}

// sanitizeBoundedUTF8 converts arbitrary process bytes into valid UTF-8 while
// keeping the returned text within the original byte budget.
func boundedProcessWaitDelay(timeout time.Duration) time.Duration {
	if timeout > 0 && timeout < defaultProcessWaitDelay {
		return timeout
	}
	return defaultProcessWaitDelay
}

func sanitizeBoundedUTF8(data []byte, maxBytes int) string {
	if maxBytes <= 0 || len(data) == 0 {
		return ""
	}
	value := string(data)
	if !utf8.Valid(data) {
		value = strings.ToValidUTF8(value, string(utf8.RuneError))
	}
	return truncateRunes(value, maxBytes)
}

// partialOutput appends what a command printed before it was stopped.
func partialOutput(output string) string {
	if output == "" {
		return ""
	}
	return "\nOutput before it stopped:\n" + output
}

// limitedBuffer keeps at most cap bytes: the first quarter and the latest rest.
// Failures and summaries usually come last, so the tail gets the larger share.
type limitedBuffer struct {
	cap       int
	head      []byte
	tail      []byte
	truncated bool
}

// Write implements io.Writer. It reports a full write so the command is not
// stopped by output that is no longer kept.
func (l *limitedBuffer) Write(p []byte) (int, error) {
	written := len(p)
	if room := l.cap/4 - len(l.head); room > 0 {
		n := min(room, len(p))
		l.head = append(l.head, p[:n]...)
		p = p[n:]
	}
	tailCap := l.cap - l.cap/4
	if extra := len(p) - tailCap; extra > 0 {
		l.truncated = true
		p = p[extra:]
	}
	l.tail = append(l.tail, p...)
	// Trim only once the tail has doubled, so copying stays linear.
	if len(l.tail) > 2*tailCap {
		l.truncated = true
		l.tail = l.tail[:copy(l.tail, l.tail[len(l.tail)-tailCap:])]
	}
	return written, nil
}

// text renders the kept output as valid UTF-8 within cap, plus a marker where
// bytes were left out.
func (l *limitedBuffer) text() string {
	head, tail, truncated := l.head, l.tail, l.truncated
	if extra := len(tail) - (l.cap - l.cap/4); extra > 0 {
		tail, truncated = tail[extra:], true
	}
	if !truncated {
		return sanitizeBoundedUTF8(append(slices.Clone(head), tail...), l.cap)
	}
	// Drop a rune split by either cut.
	for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
		tail = tail[1:]
	}
	return sanitizeBoundedUTF8(head, l.cap/4) +
		"\n... [output truncated] ...\n" +
		sanitizeBoundedUTF8(tail, l.cap-l.cap/4)
}
