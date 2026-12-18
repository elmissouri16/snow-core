package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/internal/filehistory"
	"github.com/elmissouri16/snow-core/internal/tools"
)

type historyHost struct {
	tools.ToolHost
	store *filehistory.Store
}

func (h historyHost) FileChangeLimit() int {
	if h.store == nil {
		return 0
	}
	return h.store.MaxFileBytes()
}
func (h historyHost) RecordFileChange(ctx context.Context, change tools.FileChange) error {
	return h.store.Record(ctx, change)
}

type plainHost struct{ tools.ToolHost }

func (plainHost) EmitProgress(tools.ToolProgressEvent) {}

// BenchmarkEditRewindHistory compares an edit with and without keeping its
// original. Each iteration is a new turn, the most expensive case.
func BenchmarkEditRewindHistory(b *testing.B) {
	for _, size := range []int{8 << 10, 1 << 20} {
		for _, recorded := range []bool{false, true} {
			b.Run(fmt.Sprintf("%dKiB/recorded=%t", size>>10, recorded), func(b *testing.B) {
				dir := b.TempDir()
				path := filepath.Join(dir, "file.txt")
				if err := os.WriteFile(path, []byte("value 0\n"+strings.Repeat("line of text\n", size/13)), 0o644); err != nil {
					b.Fatal(err)
				}
				guard := NewPathGuard([]string{dir}, dir)
				defer guard.Close()
				host := historyHost{ToolHost: plainHost{}}
				if recorded {
					store, err := filehistory.Open(filepath.Join(b.TempDir(), "history"))
					if err != nil {
						b.Fatal(err)
					}
					defer store.Close()
					host.store = store
				}
				edit := NewEdit(guard)
				b.ResetTimer()
				for i := 0; b.Loop(); i++ {
					if recorded {
						host.store.BeginTurn("session", fmt.Sprint("turn-", i), "")
					}
					args, _ := json.Marshal(editArgs{Path: path, OldStr: fmt.Sprintf("value %d\n", i), NewStr: fmt.Sprintf("value %d\n", i+1)})
					if result, err := edit.Run(b.Context(), args, host); err != nil || result.IsError {
						b.Fatal(err, result)
					}
				}
			})
		}
	}
}
