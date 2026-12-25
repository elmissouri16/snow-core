//go:build !darwin && !linux

package session

import "os"

// Without reliable change-time metadata, inspecting SQLite is safer than reuse.
func inventoryStamp(os.FileInfo) (inventoryFileStamp, bool) { return inventoryFileStamp{}, false }
