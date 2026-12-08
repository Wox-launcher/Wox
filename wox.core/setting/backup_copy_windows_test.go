//go:build windows

package setting

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestCopyUserDataForBackupSkipsUnreadablePluginFile(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(t.TempDir(), "backup")
	writeBackupFile(t, filepath.Join(src, "data.txt"), "user data")
	writeBackupFile(t, filepath.Join(src, "plugins", "good", "main.txt"), "good")
	locked := filepath.Join(src, "plugins", "bad", "locked.txt")
	writeBackupFile(t, locked, "locked")
	lockBackupFileContents(t, locked)

	if err := copyUserDataForBackup(context.Background(), src, dest); err != nil {
		t.Fatal(err)
	}
	assertBackupFile(t, filepath.Join(dest, "data.txt"), "user data")
	assertBackupFile(t, filepath.Join(dest, "plugins", "good", "main.txt"), "good")
	copied := filepath.Join(dest, "plugins", "bad", "locked.txt")
	if info, err := os.Lstat(copied); err == nil {
		t.Fatalf("backup left %s (%d bytes) after the source read failed", copied, info.Size())
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("checking backup destination: %v", err)
	}
}

func TestCopyUserDataForBackupFailsForUnreadableUserData(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(t.TempDir(), "backup")
	writeBackupFile(t, filepath.Join(src, "data.txt"), "user data")
	locked := filepath.Join(src, "notes", "locked.txt")
	writeBackupFile(t, locked, "locked")
	lockBackupFileContents(t, locked)

	if err := copyUserDataForBackup(context.Background(), src, dest); !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		t.Fatalf("backup of %s returned %v, want ERROR_LOCK_VIOLATION", locked, err)
	}
}

// Lock the first byte so backup can open the file but cannot copy its contents.
func lockBackupFileContents(t *testing.T, path string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{}); err != nil {
		t.Fatalf("locking the first byte of %s: %v", path, err)
	}
	data, err := os.ReadFile(path)
	if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		t.Fatalf("reading %s through a second handle after locking its first byte: read %d bytes, error %v, want ERROR_LOCK_VIOLATION", path, len(data), err)
	}
	t.Logf("confirmed source read failed before backup: %v", err)
}
