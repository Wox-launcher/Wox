//go:build windows

package sound

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	sndAsync     = 0x00000001
	sndNoDefault = 0x00000002
	sndFilename  = 0x00020000
)

var (
	winmm          = syscall.NewLazyDLL("winmm.dll")
	procPlaySoundW = winmm.NewProc("PlaySoundW")
)

func playFile(_ context.Context, path string) error {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	ret, _, callErr := procPlaySoundW.Call(uintptr(unsafe.Pointer(ptr)), 0, uintptr(sndFilename|sndAsync|sndNoDefault))
	if ret == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("PlaySoundW failed")
	}
	return nil
}
