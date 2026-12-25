package session

import (
	"os"
	"syscall"
)

func inventoryStamp(info os.FileInfo) (inventoryFileStamp, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return inventoryFileStamp{}, false
	}
	return inventoryFileStamp{
		Device: uint64(stat.Dev), Inode: uint64(stat.Ino), Mode: info.Mode(),
		Size: info.Size(), ModTime: info.ModTime().UnixNano(), ChangeTime: stat.Ctimespec.Nano(),
	}, true
}
