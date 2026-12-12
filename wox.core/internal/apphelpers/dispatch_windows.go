//go:build windows

package apphelpers

import (
	"os"
	"wox/internal/selfexec"
	"wox/util/ocr"
)

func registerPlatform(handlers map[selfexec.Task]func() int) {
	handlers[ocr.WindowsMediaHelperTask] = func() int { return ocr.RunWindowsMediaOCRHelper(os.Stdin, os.Stdout) }
}
