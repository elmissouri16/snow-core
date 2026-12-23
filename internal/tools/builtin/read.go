package builtin

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/elmissouri16/snow-core/internal/tools"
)

// Read is the file-reading tool.
type Read struct {
	// MaxOutputBytes caps the returned file content. Defaults to 262144.
	MaxOutputBytes int
	// PageBytes, when set, keeps one result small enough to reach the model
	// whole, so a long file is read in pages instead of losing its middle.
	PageBytes int
	// Guard confines file access; if nil the tool denies all paths.
	Guard *PathGuard
	// Editor supplies unsaved text.
	Editor Editor
}

// DefaultMaxOutputBytes is the default tool result cap.
const DefaultMaxOutputBytes = 262144

// truncationMarker is appended when output exceeds the cap.
const truncationMarker = "\n... [output truncated]"

var errInvalidUTF8 = errors.New("not valid UTF-8 text")

// NewRead returns a Read tool with defaults.
func NewRead(guard *PathGuard) *Read {
	return &Read{MaxOutputBytes: DefaultMaxOutputBytes, Guard: guard}
}

// readArgs is the JSON schema payload for read.
type readArgs struct {
	Path   string `json:"path"`
	Offset *int   `json:"offset"`
	Limit  *int   `json:"limit"`
}

// Schema implements tools.Tool.
func (r *Read) Schema() tools.ToolSchema {
	return tools.ToolSchema{
		Name:        "read",
		Description: "Read bounded UTF-8 text from one exact regular file path within allowed roots. If the path is uncertain, use glob to discover filenames or grep to locate content first. A nonexistent path returns an error and is not created. Rejects invalid UTF-8 and files detected as binary by an initial NUL-byte probe; offset is a 1-based line number and limit is a maximum line count. Each line is shown as its number, a tab, then its text; the number and tab are not part of the file. A long file is returned in pages that say which offset comes next.",
		Parameters: json.RawMessage(`{
  "type": "object",
  "required": ["path"],
  "properties": {
    "path": { "type": "string", "description": "Absolute or cwd-relative path of the file to read." },
    "offset": { "type": "integer", "description": "1-based start line. Defaults to the first line." },
    "limit": { "type": "integer", "description": "Maximum number of lines to return." }
  }
}`),
	}
}

// Run implements tools.Tool. It probes and streams the file instead of
// loading an entire large file into memory. Offset/limit reads stop as soon as
// the requested window or output budget is satisfied.
func (r *Read) Run(ctx context.Context, args json.RawMessage, host tools.ToolHost) (tools.ToolResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var a readArgs
	if err := jsonv2.Unmarshal(args, &a); err != nil {
		return tools.ErrorResult(fmt.Errorf("read: invalid arguments: %w", err)), nil
	}
	if strings.TrimSpace(a.Path) == "" {
		return tools.ErrorResult(fmt.Errorf("read: path is required")), nil
	}
	if err := ctx.Err(); err != nil {
		return tools.ErrorResult(err), nil
	}

	// Re-anchor the guard to the host at call time. The registry guard is only
	// a fallback because an embedded SDK may have a different cwd and roots.
	guard := r.Guard
	if guard == nil && host != nil {
		guard = NewPathGuard(host.Roots(), host.CWD())
		defer guard.Close()
	}
	if guard == nil {
		return tools.ErrorResult(fmt.Errorf("read: no path guard configured")), nil
	}
	rooted, err := guard.rooted(a.Path)
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("read: %w", err)), nil
	}

	file, info, err := openRootedRegular(rooted.root, rooted.name)
	if err != nil {
		if os.IsNotExist(err) {
			return tools.ErrorResult(fmt.Errorf("read: file %q does not exist", a.Path)), nil
		}
		return tools.ErrorResult(fmt.Errorf("read: %q is not a regular file: %w", a.Path, err)), nil
	}
	defer file.Close()
	emitProgress(host, "reading file", false, false)
	defer emitProgress(host, "read finished", true, false)

	binary, err := binaryProbe(file, ctx)
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("read: %w", err)), nil
	}
	if binary {
		return tools.ErrorResult(fmt.Errorf("read: %q appears to be a binary file", a.Path)), nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return tools.ErrorResult(fmt.Errorf("read: reset file: %w", err)), nil
	}
	var source io.Reader = file
	if r.Editor.ReadFile != nil && info.Size() <= maxEditorText {
		disk, err := readUpTo(ctx, file, maxEditorText+1)
		if err != nil {
			return tools.ErrorResult(fmt.Errorf("read: %w", err)), nil
		}
		path, err := guard.Resolve(a.Path)
		if err != nil {
			return tools.ErrorResult(fmt.Errorf("read: %w", err)), nil
		}
		text, _, err := r.Editor.text(ctx, path, disk)
		if err != nil {
			return tools.ErrorResult(err), nil
		}
		source = bytes.NewReader(text)
		if len(disk) > maxEditorText {
			// The file grew while it was read.
			source = io.MultiReader(source, file)
		}
	}

	maxBytes := r.MaxOutputBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxOutputBytes
	}

	if r.PageBytes > 0 {
		maxBytes = min(maxBytes, r.PageBytes)
	}

	content, err := readLineWindow(ctx, source, a.Offset, a.Limit, maxBytes)
	if errors.Is(err, errInvalidUTF8) {
		return tools.ErrorResult(fmt.Errorf("read: %q is not valid UTF-8 text", a.Path)), nil
	}
	if err != nil {
		return tools.ErrorResult(fmt.Errorf("read: %w", err)), nil
	}
	return tools.TextResult(content), nil
}

// binaryProbe checks only the first 8 KiB and leaves the file at an
// unspecified offset; callers reset it before reading content.
func binaryProbe(file *os.File, ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	probe := make([]byte, 8192)
	n, err := file.Read(probe)
	if err != nil && err != io.EOF {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return bytes.IndexByte(probe[:n], 0) >= 0, nil
}

// readUpTo reads at most max bytes while checking cancellation between
// chunks. The caller can detect truncation by requesting max+UTFMax bytes.
func readUpTo(ctx context.Context, reader io.Reader, max int) ([]byte, error) {
	if max <= 0 {
		return nil, nil
	}
	chunkSize := min(max, 32*1024)
	data := make([]byte, 0, chunkSize)
	buf := make([]byte, chunkSize)
	for len(data) < max {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		want := max - len(data)
		if want < len(buf) {
			buf = buf[:want]
		}
		n, err := reader.Read(buf)
		if n > 0 {
			data = append(data, buf[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		if n == 0 {
			break
		}
	}
	return data, nil
}

// validUTF8Prefix returns the largest complete UTF-8 prefix within maxBytes.
// It scans once, rejects malformed input, and tolerates only an incomplete rune
// that starts before the byte limit and completes in the supplied lookahead.
func validUTF8Prefix(data []byte, maxBytes int) ([]byte, bool) {
	if maxBytes <= 0 {
		return nil, true
	}
	limit := min(len(data), maxBytes)
	lastComplete := 0
	for pos := 0; pos < limit; {
		r, size := utf8.DecodeRune(data[pos:])
		if r == utf8.RuneError && size == 1 {
			if !utf8.FullRune(data[pos:]) {
				return data[:lastComplete], true
			}
			return nil, false
		}
		if pos+size > limit {
			return data[:lastComplete], true
		}
		pos += size
		lastComplete = pos
	}
	return data[:lastComplete], true
}

// truncateRunes truncates valid UTF-8 text to a byte budget without splitting
// a rune. Malformed input is replaced linearly so every caller gets valid text.
func truncateRunes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, string(utf8.RuneError))
	}
	if len(s) <= maxBytes {
		return s
	}
	prefix, _ := validUTF8Prefix([]byte(s), maxBytes)
	return string(prefix)
}
