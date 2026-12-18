package builtin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/elmissouri16/snow-core/internal/tools"
)

// ErrFileChanged reports that a file no longer has the content a rewind expects.
var ErrFileChanged = errors.New("changed since Snow last edited it")

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileChangeHost(host tools.ToolHost) (tools.FileChangeHost, int) {
	recorder, ok := host.(tools.FileChangeHost)
	if !ok {
		return nil, 0
	}
	limit := recorder.FileChangeLimit()
	return recorder, limit
}

// recordFileChange preserves the original before a mutation. A failure must not
// block the requested edit, so it is reported as progress instead.
func recordFileChange(ctx context.Context, host tools.ToolHost, change tools.FileChange) {
	recorder, limit := fileChangeHost(host)
	if limit <= 0 {
		return
	}
	if err := recorder.RecordFileChange(ctx, change); err != nil {
		emitProgress(host, "this change cannot be rewound: "+err.Error(), false, false)
	}
}

// fileSnapshot is one regular file read through its pinned root.
type fileSnapshot struct {
	exists bool
	hash   string
	data   []byte // nil when larger than the requested limit
	info   os.FileInfo
}

func readSnapshot(ctx context.Context, target rootedPath, limit int) (fileSnapshot, error) {
	file, info, err := openRootedRegular(target.root, target.name)
	if errors.Is(err, os.ErrNotExist) {
		return fileSnapshot{}, nil
	}
	if err != nil {
		return fileSnapshot{}, err
	}
	defer file.Close()
	data, err := readUpTo(ctx, file, limit+1)
	if err != nil {
		return fileSnapshot{}, err
	}
	if len(data) <= limit {
		if data == nil {
			data = []byte{}
		}
		return fileSnapshot{exists: true, hash: contentHash(data), data: data, info: info}, nil
	}
	digest := sha256.New()
	_, _ = digest.Write(data)
	if _, err := io.Copy(digest, contextReader{ctx, file}); err != nil {
		return fileSnapshot{}, err
	}
	return fileSnapshot{exists: true, hash: hex.EncodeToString(digest.Sum(nil)), info: info}, nil
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// rewindTarget resolves a recorded path and refuses one that now leads
// elsewhere, for example through a newly introduced symlink.
func (g *PathGuard) rewindTarget(path string) (rootedPath, error) {
	resolved, err := g.Resolve(path)
	if err != nil {
		return rootedPath{}, err
	}
	if resolved != filepath.Clean(path) {
		return rootedPath{}, ErrFileChanged
	}
	return g.rooted(path)
}

// FileHash returns the current content hash, or "" when the file is absent.
func FileHash(ctx context.Context, guard *PathGuard, path string) (string, error) {
	target, err := guard.rewindTarget(path)
	if err != nil {
		return "", err
	}
	snapshot, err := readSnapshot(ctx, target, 0)
	return snapshot.hash, err
}

// RestoreRequest describes the content a rewind puts back.
type RestoreRequest struct {
	Path    string
	Expect  string // current content hash; "" when absent
	Remove  bool
	Content []byte
	Mode    os.FileMode // used only when recreating an absent file
}

// RestoreFile replaces, recreates or removes one file if it still has the
// expected content. record runs under the mutation lock before any change.
func RestoreFile(ctx context.Context, guard *PathGuard, request RestoreRequest, limit int, record func(tools.FileChange) error) error {
	target, err := guard.rewindTarget(request.Path)
	if err != nil {
		return err
	}
	unlock, err := lockRootedMutation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := readSnapshot(ctx, target, limit)
	if err != nil {
		return err
	}
	if current.hash != request.Expect {
		return ErrFileChanged
	}
	if current.exists && current.data == nil {
		return fmt.Errorf("the current version is larger than %d bytes", limit)
	}
	change := tools.FileChange{Path: request.Path, BeforeHash: current.hash, Before: current.data, Mode: request.Mode}
	if !request.Remove {
		change.AfterHash = contentHash(request.Content)
	}
	var expected *rootedEditSnapshot
	if current.exists {
		change.Mode = current.info.Mode().Perm()
		expected = &rootedEditSnapshot{info: current.info, content: string(current.data)}
	}
	if err := record(change); err != nil {
		return err
	}
	if request.Remove {
		if expected == nil {
			return nil
		}
		if err := expected.validate(ctx, target); err != nil {
			return ErrFileChanged
		}
		if err := target.root.Remove(target.name); err != nil {
			return fmt.Errorf("remove: %w", err)
		}
		return syncRootedDirectory(target.root, filepath.Dir(target.name))
	}
	if expected == nil {
		if _, err := target.root.Lstat(target.name); !errors.Is(err, os.ErrNotExist) {
			return ErrFileChanged
		}
	}
	return atomicReplaceRooted(ctx, target, request.Content, change.Mode, true, expected)
}
