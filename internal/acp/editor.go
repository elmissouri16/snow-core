package acp

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools/builtin"
)

// terminalTimeout bounds the requests that stop and release a terminal, which
// must still be sent after the user pressed Stop.
const terminalTimeout = 10 * time.Second

// editor offers Snow's tools what this editor advertised.
func (c *conversation) editor() builtin.Editor {
	var editor builtin.Editor
	if c.server.client.Fs.ReadTextFile {
		editor.ReadFile = func(ctx context.Context, path string) (string, error) {
			response, err := c.server.conn.ReadTextFile(ctx, sdk.ReadTextFileRequest{SessionId: c.origin(ctx), Path: c.editorPath(path)})
			return response.Content, err
		}
	}
	if c.server.client.Fs.WriteTextFile {
		editor.WriteFile = func(ctx context.Context, path, content string) error {
			_, err := c.server.conn.WriteTextFile(ctx, sdk.WriteTextFileRequest{SessionId: c.origin(ctx), Path: c.editorPath(path), Content: content})
			return err
		}
	}
	if c.server.client.Terminal {
		editor.RunCommand = c.runCommand
	}
	return editor
}

// origin names the session a tool call belongs to: this conversation, or one
// of its subagents when the editor shows those.
func (c *conversation) origin(ctx context.Context) sdk.SessionId {
	if child := c.child(permission.RequestOrigin(ctx).Agent); child != nil {
		return child.id
	}
	return c.id
}

// editorPath spells a resolved path the way the editor named its folder. An
// editor may not recognize a file of its project behind a resolved symlink.
func (c *conversation) editorPath(path string) string {
	for _, root := range append([]string{c.cwd}, c.setup.extra...) {
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil || resolved == filepath.Clean(root) {
			continue
		}
		if path == resolved {
			return root
		}
		if rest, ok := strings.CutPrefix(path, resolved+string(filepath.Separator)); ok {
			return filepath.Join(root, rest)
		}
	}
	return path
}

// runCommand runs a command in a terminal of the editor and shows it in the
// tool call that asked for it.
func (c *conversation) runCommand(ctx context.Context, command builtin.EditorCommand) (builtin.EditorResult, error) {
	limit := int64(command.OutputLimit)
	// Stop must not lose the ID of a terminal the editor is still opening:
	// without it the command could not be stopped.
	opening, giveUp := context.WithCancel(context.WithoutCancel(ctx))
	defer giveUp()
	defer context.AfterFunc(ctx, func() { time.AfterFunc(terminalTimeout, giveUp) })()
	terminal, err := c.server.conn.CreateTerminal(opening, sdk.CreateTerminalRequest{
		SessionId: c.id, Command: "/bin/sh",
		// The command must not wait for keys in the user's terminal.
		Args: []string{"-c", "exec </dev/null; " + command.Command},
		Cwd:  sdk.Ptr(c.editorPath(command.CWD)), OutputByteLimit: &limit,
		Env: []sdk.EnvVariable{{Name: "PAGER", Value: "cat"}, {Name: "GIT_PAGER", Value: "cat"}},
	})
	if err != nil {
		return builtin.EditorResult{}, err
	}
	id := terminal.TerminalId
	afterStop := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.WithoutCancel(ctx), terminalTimeout)
	}
	defer func() {
		ctx, cancel := afterStop()
		defer cancel()
		_, _ = c.server.conn.ReleaseTerminal(ctx, sdk.ReleaseTerminalRequest{SessionId: c.id, TerminalId: id})
	}()
	if update, ok := c.toolCalls.terminal(permission.RequestOrigin(ctx).ToolCallID, id); ok {
		_ = c.send(update)
	}
	exit, err := c.server.conn.WaitForTerminalExit(ctx, sdk.WaitForTerminalExitRequest{SessionId: c.id, TerminalId: id})
	if err != nil {
		ctx, cancel := afterStop()
		defer cancel()
		_, killErr := c.server.conn.KillTerminal(ctx, sdk.KillTerminalRequest{SessionId: c.id, TerminalId: id})
		return builtin.EditorResult{}, errors.Join(err, killErr)
	}
	output, err := c.server.conn.TerminalOutput(ctx, sdk.TerminalOutputRequest{SessionId: c.id, TerminalId: id})
	if err != nil {
		return builtin.EditorResult{}, err
	}
	result := builtin.EditorResult{Output: output.Output, Truncated: output.Truncated}
	if exit.ExitCode != nil {
		result.ExitCode = int(*exit.ExitCode)
	}
	if exit.Signal != nil {
		result.Signal = *exit.Signal
	}
	return result, nil
}
