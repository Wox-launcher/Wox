package screenshot

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"syscall"
)

// Windows inherits an explicitly listed handle at the same numeric value in the child.
func inheritCaptureEvents(cmd *exec.Cmd, writer *os.File) (uintptr, error) {
	handle := windows.Handle(writer.Fd())
	if err := windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
		return 0, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(handle))
	return uintptr(handle), nil
}
