//go:build windows

package trash

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	foDelete          = 0x0003
	fofAllowUndo      = 0x0040
	fofNoConfirmation = 0x0010
	fofSilent         = 0x0004
)

type shFileOpStruct struct {
	hwnd                  windows.Handle
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

var (
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperationW = shell32.NewProc("SHFileOperationW")
)

func MoveToTrash(path string) error {
	if path == "" {
		return fmt.Errorf("trash path is empty")
	}

	path = filepath.Clean(filepath.FromSlash(path))
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("trash path resolve failed for %q: %w", path, err)
	}
	path = absolutePath
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("trash source %q is not accessible: %w", path, err)
	}

	pathUTF16, err := windows.UTF16FromString(path)
	if err != nil {
		return fmt.Errorf("trash path encode failed: %w", err)
	}
	// SHFileOperation expects double null-terminated strings.
	pathUTF16 = append(pathUTF16, 0)

	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &pathUTF16[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent,
	}

	if err := procSHFileOperationW.Find(); err != nil {
		return fmt.Errorf("resolve SHFileOperationW: %w", err)
	}
	ret, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 {
		// 0x402 (ERROR_NOT_SUPPORTED / DE_ERROR_MAX) or 0x7C (DE_INVALIDFILES) when volume lacks Recycle Bin;
		// do not treat access denied (0x5), sharing violation (0x20), or file not found (0x2) as unsupported.
		if ret == 0x32 || ret == 0x402 {
			return fmt.Errorf("%w: SHFileOperationW code 0x%X", ErrTrashUnsupported, uint32(ret))
		}
		return fmt.Errorf("trash failed for %q with SHFileOperationW code 0x%X", path, uint32(ret))
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("trash operation was aborted")
	}

	return nil
}
