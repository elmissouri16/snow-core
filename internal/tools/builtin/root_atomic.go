package builtin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/elmissouri16/snow-core/internal/tempfile"
)

func atomicReplaceRooted(ctx context.Context, target rootedPath, data []byte, mode os.FileMode, preserveMode bool, expected *rootedEditSnapshot) error {
	parent := filepath.Dir(target.name)
	if err := target.root.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create parent dirs: %w", err)
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Errorf("temporary name: %w", err)
	}
	tempName := filepath.Join(parent, ".snow-write-"+hex.EncodeToString(random[:]))
	temp, err := target.root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_RDWR, mode.Perm())
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	cleanup := true
	defer func() {
		_ = temp.Close()
		if cleanup {
			_ = target.root.Remove(tempName)
		}
	}()
	// Creation already applies the process umask. Restore an exact mode only
	// when replacing an existing file whose permissions must be preserved.
	if preserveMode {
		if err := temp.Chmod(mode.Perm()); err != nil {
			return fmt.Errorf("set permissions: %w", err)
		}
	}
	if err := writeAll(ctx, temp, data); err != nil {
		return err
	}
	if err := tempfile.Flush(temp); err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	if err := preserveRootedReplacementSecurity(target.root, target.name, temp); err != nil {
		return fmt.Errorf("preserve security metadata: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	if expected != nil {
		if err := expected.validate(ctx, target); err != nil {
			return err
		}
	}
	if err := target.root.Rename(tempName, target.name); err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	cleanup = false
	if err := syncRootedDirectory(target.root, parent); err != nil {
		return fmt.Errorf("sync parent directory: %w", err)
	}
	return nil
}
