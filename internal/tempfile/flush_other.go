//go:build !darwin

package tempfile

import "os"

// Flush writes file or directory data to storage before an atomic rename.
func Flush(file *os.File) error { return file.Sync() }
