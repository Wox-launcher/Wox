package launcher

import (
	"slices"
	"testing"

	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

// Quick Look owns the full viewport and scrollbars. Keyboard paging stays with the selected result.
func TestOfficePreviewQuickLookControls(t *testing.T) {
	// Exercise an active native viewport directly. File inspection now routes
	// Quick Look documents to a separate window (see TestFilePreviewHandlerPolicy).
	const path = "预览 #1.docx"
	file := filePreviewContent{Kind: filePreviewNative, Path: path, NativeFilePath: path, NativeFileAutoLoad: true}
	app := bindTestApp(&App{
		lifecycleCtx: t.Context(),
		filePreview:  filePreviewController{filePreviews: map[string]filePreviewContent{path: file}},
	})
	app.nativeFile.activateNativeFilePreview(path)
	// The host has no AppKit window. Keep deferred native placement off the test goroutine.
	app.nativeFile.runOnUI = func(string, func()) error { return nil }
	defer app.nativeFile.stopNativeFilePreviewTimers()
	var pages []bool
	app.nativeFile.scrollPage = func(generation uint64, forward bool) bool {
		if generation != app.nativeFile.nativeFilePreviewGeneration {
			t.Fatalf("unexpected document generation %d", generation)
		}
		pages = append(pages, forward)
		return true
	}
	preview := queryPreview{PreviewType: "file", PreviewData: path}
	view := app.buildPreviewBody(queryResult{}, "doc", preview, uiPalette{}, 452, 409, 2, false)
	host := widget.NewHost(func(woxui.FrameInfo) widget.Widget { return view })
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 452, Height: 409}, PixelSize: woxui.PixelSize{Width: 904, Height: 818}, Scale: 2})
	if got := app.nativeFile.nativeFilePreviewBounds; got != (woxui.Rect{Width: 452, Height: 409}) {
		t.Fatalf("Quick Look should fill the preview: %+v", got)
	}
	event := woxui.KeyEvent{Down: true, Key: woxui.KeyArrowLeft}
	if app.onFilePreviewKey(event) {
		t.Fatal("unmodified arrow should stay with the query editor")
	}
	event.Modifiers = woxui.KeyModifierAlt | woxui.KeyModifierMeta
	for _, key := range []woxui.Key{woxui.KeyArrowLeft, woxui.KeyArrowRight} {
		event.Key = key
		if !app.onFilePreviewKey(event) {
			t.Fatalf("paging shortcut ignored: %v", key)
		}
	}
	app.actions.actionPanel = true
	if app.onFilePreviewKey(event) || !slices.Equal(pages, []bool{false, true}) {
		t.Fatalf("unexpected page commands: %v", pages)
	}
}
