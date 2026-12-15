//go:build darwin

package app

import (
	"os"
	"syscall"
)

func populatePlatformFileFingerprint(fp *appFileFingerprint, _ string, fileInfo os.FileInfo) {
	if stat, ok := fileInfo.Sys().(*syscall.Stat_t); ok && stat != nil {
		fp.Device = uint64(stat.Dev)
		fp.Inode = stat.Ino
		fp.ChangedUnix = stat.Ctimespec.Nano()
	}
}
