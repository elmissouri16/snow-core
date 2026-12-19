package tempfile

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Flush writes file or directory data to storage before an atomic rename. It
// issues a write barrier: the drive must store everything flushed so far before
// anything written later. A rename after Flush therefore never reaches storage
// ahead of the file's contents, so sudden power loss leaves the whole old file
// or the whole new one. File.Sync (F_FULLFSYNC) also waits for the drive to
// empty its cache, which costs several milliseconds per call; without that
// wait, the newest replacement itself can still be undone by power loss.
func Flush(file *os.File) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var barrierErr error
	if err := conn.Control(func(fd uintptr) {
		for {
			_, barrierErr = unix.FcntlInt(fd, unix.F_BARRIERFSYNC, 0)
			if !errors.Is(barrierErr, unix.EINTR) {
				return
			}
		}
	}); err != nil {
		return err
	}
	if barrierErr != nil {
		// Some filesystems have no barrier; a full flush is the safe substitute.
		return file.Sync()
	}
	return nil
}
