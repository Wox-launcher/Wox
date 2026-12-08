// Package apphelpers dispatches private tasks before application startup.
package apphelpers

import (
	"os"
	"wox/internal/selfexec"
	"wox/plugin/system"
	clipboardhistory "wox/plugin/system/clipboard"
	"wox/ui/screenshot"
	"wox/util/filesearch"
	"wox/util/ocr"
)

func Dispatch(args []string) (int, bool) {
	handlers := map[selfexec.Task]func() int{
		screenshot.CaptureHelperTask:            func() int { return screenshot.RunCaptureHelper(system.PrepareScreenshotHistoryThumbnails) },
		system.ScreenshotThumbnailsHelperTask:   func() int { return system.RunScreenshotThumbnailsHelper(os.Stdin, os.Stdout) },
		clipboardhistory.HistoryImageHelperTask: func() int { return clipboardhistory.RunHistoryImageHelper(os.Stdin, os.Stdout) },
		ocr.PaddleHelperTask:                    func() int { return ocr.RunPaddleHelper(os.Stdin, os.Stdout) },
		filesearch.PDFExtractHelperTask:         func() int { return filesearch.RunPDFExtractHelper(os.Stdin, os.Stdout) },
		filesearch.ColumnCompactHelperTask:      func() int { return filesearch.RunColumnCompactHelper(os.Stdin, os.Stdout) },
	}
	registerPlatform(handlers)
	return selfexec.Dispatch(args, handlers)
}
