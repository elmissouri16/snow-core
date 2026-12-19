package builtin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
)

// Editor lets a connected code editor take part in the built-in tools, so they
// see unsaved text and the user can follow changes and commands there. A nil
// function means the editor does not offer that.
//
// Paths are checked against the pinned roots before and after each call, but
// the editor opens files itself. Hosts must leave WriteFile and RunCommand nil
// when commands are sandboxed.
type Editor struct {
	// ReadFile returns a file as the editor holds it, with unsaved changes.
	ReadFile func(ctx context.Context, path string) (string, error)
	// WriteFile replaces a file's text and saves it.
	WriteFile func(ctx context.Context, path, content string) error
	// RunCommand runs one shell command until it exits or ctx ends, and stops
	// it in both cases.
	RunCommand func(ctx context.Context, command EditorCommand) (EditorResult, error)
}

// EditorCommand is one non-interactive POSIX shell command.
type EditorCommand struct {
	Command     string
	CWD         string
	OutputLimit int
}

// EditorResult is a finished command. Signal is set when a signal ended it.
type EditorResult struct {
	Output    string
	Truncated bool
	ExitCode  int
	Signal    string
}

// maxEditorText bounds a file whose unsaved text is requested. Editors send it
// as one message, and the connection limits those to 10 MiB.
const maxEditorText = 4 << 20

// text returns the content to work on: disk, or the editor's text when it has
// unsaved changes. Editors that cannot provide a file leave disk in charge.
func (e Editor) text(ctx context.Context, path string, disk []byte) ([]byte, bool, error) {
	if e.ReadFile == nil || len(disk) > maxEditorText {
		return disk, false, nil
	}
	held, err := e.ReadFile(ctx, path)
	if err != nil {
		return disk, false, ctx.Err()
	}
	// Editors often drop a byte order mark and hold CRLF files with plain line
	// feeds, which is no change by the user.
	if plainText(held) == plainText(string(disk)) {
		return disk, false, nil
	}
	if bytes.Contains(disk, []byte("\r\n")) && !strings.Contains(held, "\r\n") {
		held = strings.ReplaceAll(held, "\n", "\r\n")
	}
	return []byte(held), true, nil
}

func plainText(text string) string {
	return strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
}

// errUnsaved stops Snow from replacing a file under the user's unsaved text.
func errUnsaved(tool, path string) error {
	return fmt.Errorf("%s: %q has unsaved changes in the editor. Ask the user to save or discard them, then read the file again", tool, path)
}

// replace writes through the editor and reports what the file holds
// afterwards, because editors can format a file while saving it.
func (e Editor) replace(ctx context.Context, host tools.ToolHost, target rootedPath, change tools.FileChange, content string) (note string, err error) {
	recordFileChange(ctx, host, change)
	if err := e.WriteFile(ctx, change.Path, content); err != nil {
		return "", fmt.Errorf("the editor did not write the file: %w", err)
	}
	file, _, err := openRootedRegular(target.root, target.name)
	if err != nil {
		return "", fmt.Errorf("the editor reported success, but the file cannot be read: %w", err)
	}
	defer file.Close()
	saved, err := readUpTo(ctx, file, 2*maxEditorText)
	if err != nil {
		return "", err
	}
	if hash := contentHash(saved); hash != change.AfterHash {
		change.Before, change.BeforeHash, change.AfterHash = nil, change.AfterHash, hash
		recordFileChange(ctx, host, change)
	}
	if plainText(string(saved)) != plainText(content) {
		note = "\nThe file differs from this text: the editor may have formatted it or not saved it yet. Read it before changing it again."
	}
	return note, nil
}

// runInEditor runs a command in the editor's terminal. It reports results the
// way a command that Snow starts itself does.
func (b *Bash) runInEditor(ctx context.Context, command string, timeout time.Duration, host tools.ToolHost) tools.ToolResult {
	limit := b.MaxOutputBytes
	if limit <= 0 {
		limit = DefaultMaxOutputBytes
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request := EditorCommand{Command: command, OutputLimit: limit}
	if host != nil {
		request.CWD = host.CWD()
	}
	result, err := b.Editor.RunCommand(runCtx, request)
	switch {
	case ctx.Err() != nil:
		return tools.ErrorResult(fmt.Errorf("bash: command cancelled: %w", ctx.Err()))
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return tools.ErrorResult(fmt.Errorf("bash: command timed out after %s", timeout))
	case err != nil:
		return tools.ErrorResult(fmt.Errorf("bash: the editor could not run the command: %w", err))
	}
	output := sanitizeBoundedUTF8([]byte(result.Output), limit)
	if result.Truncated {
		// Editors keep the end of long output.
		output = "[earlier output truncated] ...\n" + output
	}
	switch {
	case result.Signal != "":
		output = fmt.Sprintf("ended by signal %s\n%s", result.Signal, output)
	case result.ExitCode != 0:
		output = fmt.Sprintf("exit code %d\n%s", result.ExitCode, output)
	}
	return tools.TextResult(output)
}

// inEditor reports whether the root agent's command belongs in the editor.
// Child agents keep their commands in Snow, where their results are shown.
func (b *Bash) inEditor(ctx context.Context) bool {
	return b.Editor.RunCommand != nil && permission.RequestOrigin(ctx).Agent == nil
}
