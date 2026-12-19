//go:build unix

package builtin

import (
	"os"

	"github.com/elmissouri16/snow-core/internal/tempfile"
)

func syncRootedDirectory(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return err
	}
	defer dir.Close()
	return tempfile.Flush(dir)
}
