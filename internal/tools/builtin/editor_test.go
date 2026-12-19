package builtin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elmissouri16/snow-core/internal/permission"
	"github.com/elmissouri16/snow-core/internal/tools"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

type recordingHost struct {
	stubHost
	changes *[]tools.FileChange
}

func (h recordingHost) FileChangeLimit() int { return 1 << 20 }

func (h recordingHost) RecordFileChange(_ context.Context, change tools.FileChange) error {
	*h.changes = append(*h.changes, change)
	return nil
}

// Rewind compares the last recorded hash with the file, so a file that the
// editor formatted while saving needs the hash of what was really saved.
func TestEditorWriteRecordsWhatWasSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWrite(NewPathGuard([]string{dir}, dir))
	w.Editor.WriteFile = func(_ context.Context, path, content string) error {
		return os.WriteFile(path, []byte(content+"formatted\n"), 0o644)
	}
	var changes []tools.FileChange
	host := recordingHost{stubHost{cwd: dir, roots: []string{dir}}, &changes}
	res, _ := w.Run(t.Context(), argsFor(t, map[string]any{"path": "main.go", "content": "after\n"}), host)
	if res.IsError || !strings.Contains(res.Content[0].Text, "may have formatted it") {
		t.Fatalf("result %+v", res)
	}
	if len(changes) != 2 || string(changes[0].Before) != "before\n" || changes[0].AfterHash != contentHash([]byte("after\n")) ||
		changes[1].BeforeHash != changes[0].AfterHash || changes[1].AfterHash != contentHash([]byte("after\nformatted\n")) {
		t.Fatalf("recorded %+v", changes)
	}
}

func TestEditorCannotReachOutsideTheRoots(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	editor := Editor{
		ReadFile:  func(_ context.Context, path string) (string, error) { t.Errorf("read %s", path); return "", nil },
		WriteFile: func(_ context.Context, path, _ string) error { t.Errorf("wrote %s", path); return nil },
	}
	guard := NewPathGuard([]string{dir}, dir)
	read, write, edit := NewRead(guard), NewWrite(guard), NewEdit(guard)
	read.Editor, write.Editor, edit.Editor = editor, editor, editor
	host := stubHost{cwd: dir, roots: []string{dir}}
	for _, path := range []string{"link/secret", filepath.Join(outside, "secret"), "../secret"} {
		for _, tool := range []tools.Tool{read, write, edit} {
			res, err := tool.Run(t.Context(), argsFor(t, map[string]any{"path": path, "content": "x", "old_str": "secret", "new_str": "x"}), host)
			if err == nil && !res.IsError {
				t.Errorf("%s accepted %s", tool.Schema().Name, path)
			}
		}
	}
}

func TestEditorCommandTimeoutAndOrigin(t *testing.T) {
	ran := 0
	b := NewBash()
	b.Editor.RunCommand = func(ctx context.Context, _ EditorCommand) (EditorResult, error) {
		ran++
		<-ctx.Done()
		return EditorResult{}, ctx.Err()
	}
	b.Timeout = 50 * time.Millisecond
	dir := t.TempDir()
	host := stubHost{cwd: dir, roots: []string{dir}}
	res, _ := b.Run(t.Context(), argsFor(t, map[string]any{"command": "sleep 60"}), host)
	if ran != 1 || !res.IsError || !strings.Contains(res.Content[0].Text, "timed out") {
		t.Fatalf("ran %d times: %+v", ran, res)
	}
	b.Timeout = 0
	child := permission.WithOrigin(t.Context(), permission.Origin{Agent: &protocol.AgentRef{ThreadID: "child", Path: "/root/child"}})
	res, _ = b.Run(child, argsFor(t, map[string]any{"command": "echo inside Snow"}), host)
	if ran != 1 || res.IsError || !strings.Contains(res.Content[0].Text, "inside Snow") {
		t.Fatalf("ran %d times: %+v", ran, res)
	}
}
