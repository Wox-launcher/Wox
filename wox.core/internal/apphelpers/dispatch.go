// Package apphelpers dispatches private tasks before application startup.
package apphelpers

import (
	"os"
	"wox/internal/selfexec"
	clipboardhistory "wox/plugin/system/clipboard"
	screenshotplugin "wox/plugin/system/screenshot"
	"wox/ui/launcher"
	"wox/ui/screenshot"
	"wox/ui/woxview/grain"
	"wox/util/filesearch"
	"wox/util/ocr"
)

func Dispatch(args []string) (int, bool) {
	handlers := map[selfexec.Task]func() int{
		grain.Task:                                      func() int { return grain.Run(os.Stdin, os.Stdout) },
		launcher.OnboardingHelperTask:                   launcher.RunOnboardingHelper,
		launcher.FilePreviewHelperTask:                  launcher.RunFilePreviewHelper,
		launcher.SettingsHelperTask:                     launcher.RunSettingsHelper,
		screenshot.CaptureHelperTask:                    func() int { return screenshot.RunCaptureHelper(screenshotplugin.PrepareScreenshotHistoryThumbnails) },
		screenshotplugin.ScreenshotThumbnailsHelperTask: func() int { return screenshotplugin.RunScreenshotThumbnailsHelper(os.Stdin, os.Stdout) },
		clipboardhistory.HistoryImageHelperTask:         func() int { return clipboardhistory.RunHistoryImageHelper(os.Stdin, os.Stdout) },
		ocr.PaddleHelperTask:                            ocr.RunPaddleHelper,
		filesearch.PDFExtractHelperTask:                 func() int { return filesearch.RunPDFExtractHelper(os.Stdin, os.Stdout) },
		filesearch.ColumnCompactHelperTask:              func() int { return filesearch.RunColumnCompactHelper(os.Stdin, os.Stdout) },
	}
	registerPlatform(handlers)
	return selfexec.Dispatch(args, handlers)
}
