//go:build windows

package app

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// populatePlatformFileFingerprint records NTFS creation time and file index
// only when mtime is zero so normal timestamped Windows files avoid extra syscalls.
func populatePlatformFileFingerprint(fp *appFileFingerprint, path string, fileInfo os.FileInfo) {
	if fp == nil || fp.ModifiedUnix != 0 || path == "" {
		return
	}
	if data, ok := fileInfo.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
		fp.ChangedUnix = data.CreationTime.Nanoseconds()
	}
	path16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	// Desired access 0 queries file metadata without reading or hydrating offline files.
	handle, err := windows.CreateFile(
		path16,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return
	}
	defer windows.CloseHandle(handle)

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return
	}
	fp.Device = uint64(info.VolumeSerialNumber)
	fp.Inode = uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
}
