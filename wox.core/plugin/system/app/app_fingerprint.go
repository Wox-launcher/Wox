package app

import "os"

// appFileFingerprint identifies a file version across filesystems such as OSTree
// where mtime is pinned to Unix epoch 0.
type appFileFingerprint struct {
	ModifiedUnix int64  `json:"modified_unix,omitempty"`
	Size         int64  `json:"size,omitempty"`
	Device       uint64 `json:"device,omitempty"`
	Inode        uint64 `json:"inode,omitempty"`
	ChangedUnix  int64  `json:"changed_unix,omitempty"`
}

func buildAppFileFingerprint(path string, modifiedUnix int64, fileInfo os.FileInfo) *appFileFingerprint {
	if fileInfo == nil {
		return nil
	}
	fp := &appFileFingerprint{
		ModifiedUnix: modifiedUnix,
		Size:         fileInfo.Size(),
	}
	populatePlatformFileFingerprint(fp, path, fileInfo)
	return fp
}

func appFileFingerprintsEqual(a, b *appFileFingerprint) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
