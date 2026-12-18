package tools

import (
	"context"
	"os"
)

// FileChange describes one built-in file mutation about to happen. Hashes are
// hex SHA-256 of complete contents; an empty hash means the file is absent.
type FileChange struct {
	Path       string // resolved absolute path
	BeforeHash string
	AfterHash  string
	// Before holds the original content, or nil when it exceeds the limit.
	Before []byte
	Mode   os.FileMode
}

// FileChangeHost is an optional host capability that preserves originals so a
// user can rewind built-in file edits. A limit of zero disables recording.
type FileChangeHost interface {
	FileChangeLimit() int
	RecordFileChange(context.Context, FileChange) error
}
