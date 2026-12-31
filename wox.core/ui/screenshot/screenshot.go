package screenshot

import (
	"errors"
	"runtime"
	runtimedebug "runtime/debug"
	"sync/atomic"
	"wox/common"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/util/processmemory"
	"wox/util/screen"
)

var ErrScreenshotDisplayLayoutChanged = errors.New("screenshot display layout is missing or differs from the current desktop")

// ScreenshotOptions configures one interactive desktop-region capture.
type ScreenshotOptions struct {
	// OnClipboardReady runs on the capture worker before file writes and editable-scene preparation.
	OnClipboardReady func() `json:"-"`
	// Linux selection ownership outlives the capture process.
	PublishClipboardPNG   func(string) error `json:"-"`
	PublishClipboardText  func(string) error `json:"-"`
	publishPNG            func([]byte) error
	inHelper              bool
	preloadedWallpaper    *screenshotWallpaperLoad
	capturedDisplays      []screenshotDisplay
	recordingDisplays     []screen.Display
	SaveEditableScene     bool
	EditScreenshotPath    string
	ExportFilePath        string
	ExportDirectory       string
	CopyToClipboard       bool
	HideAnnotationToolbar bool
	AutoConfirm           bool
	AllowVideoRecording   bool
	ExtraActions          []common.ScreenshotExtraAction
	RecordingDefaults     RecordingDefaults
	WindowManager         *woxui.WindowManager `json:"-"`
	AnnotationTooltips    ScreenshotAnnotationTooltips
	ActionTooltips        ScreenshotActionTooltips
	RecordingTooltips     RecordingTooltips
	RecordingRuntime      RecordingRuntimeLabels
	SizeLabels            ScreenshotSizeLabels
	Theme                 woxcomponent.ControlTheme
	FontFamily            string
}

// ScreenshotSizeLabels carries localized copy for editing capture dimensions in pixels.
type ScreenshotSizeLabels struct {
	Title, Width, Height, Apply, Cancel, InvalidSize string
	LockAspectRatio, Swap, RatioPresets              string
	RatioFree, RatioCustom                           string
}

// RecordingRuntimeLabels carries the consent, transfer, and recovery copy for optional FFmpeg installation.
type RecordingRuntimeLabels struct {
	Title, Description, Install, Cancel, Retry   string
	Downloading, Installing, Failed, Unsupported string
}

// RecordingDefaults configures the options shown before the countdown begins.
type RecordingDefaults struct {
	FPS          int
	ShowPointer  bool
	ShowKeypress bool
}

// RecordingTooltips carries localized labels for recording controls and privacy guidance.
type RecordingTooltips struct {
	Preparing      string
	Processing     string
	Failed         string
	Enter          string
	Start          string
	Pause          string
	Resume         string
	Restart        string
	ShowPointer    string
	ShowKeypress   string
	Finish         string
	Save           string
	Play           string
	Cancel         string
	PrivacyWarning string
	Format         string
	FormatMP4      string
	FormatGIF      string
	FormatWebP     string
	ExportFailed   string
	Exporting      string
	ExportProgress string
}

// ScreenshotActionTooltips carries localized labels for screenshot-wide actions.
type ScreenshotActionTooltips struct {
	Undo              string
	ScrollingCapture  string
	Cursor            string
	Background        string
	BackgroundLoading string
	BackgroundFailed  string
	Pin               string
	Record            string
	Cancel            string
	// Save labels the download control. SaveTitle is the native Save As dialog title.
	Save      string
	SaveTitle string
	Confirm   string
}

// ScreenshotAnnotationTooltips carries localized labels for the annotation creation tools.
type ScreenshotAnnotationTooltips struct {
	FontSize    string
	Rectangle   string
	Ellipse     string
	Text        string
	Arrow       string
	Number      string
	Mosaic      string
	Brush       string
	Highlighter string
	Eraser      string
}

const ScreenshotWindowID WindowID = "wox.screenshot"

// ScreenshotResult reports the exported image and its logical desktop selection.
type ScreenshotResult struct {
	SaveEditableScene    func() error `json:"-"`
	EditableSceneWarning string
	Cancelled            bool
	ArtifactKind         string
	ArtifactPath         string
	CopiedColor          string
	PinToScreen          bool
	// PinOverlayShown is true when the editor already opened the pinned window
	// from in-memory pixels. The plugin then skips a second file-backed overlay.
	PinOverlayShown         bool
	ScreenshotPath          string
	LogicalSelection        woxui.Rect
	ClipboardWriteSucceeded bool
	ClipboardWarningMessage string
	// ExtraActionID is set when a caller-owned toolbar button completed the capture.
	ExtraActionID string
}

var screenshotMemoryReleasePending atomic.Bool

// scheduleScreenshotMemoryRelease returns idle Go and native heap pages after a capture's
// desktop-sized rasters are dropped instead of waiting for the launcher hide timer.
func scheduleScreenshotMemoryRelease() {
	if !screenshotMemoryReleasePending.CompareAndSwap(false, true) {
		return
	}
	go func() {
		screenshotMemoryReleasePending.Store(false)
		runtimedebug.FreeOSMemory()
		_ = processmemory.ReleaseIdleNativeHeap()
	}()
}

// CaptureScreenshot runs the native desktop capture and Go-rendered selection surface.
func CaptureScreenshot(options ScreenshotOptions) (ScreenshotResult, error) {
	return captureSession(options)
}

// captureInProcess owns the native resources until the editor has detached any deferred scene.
func captureInProcess(options ScreenshotOptions) (ScreenshotResult, error) {
	var (
		result ScreenshotResult
		err    error
	)
	if options.EditScreenshotPath != "" {
		result, err = editSavedScreenshot(options)
	} else {
		var handled bool
		if options.AllowVideoRecording {
			if recording, ok := activeScreenshotRecordings.Load(options.WindowManager); ok {
				if callErr := Call(func() { handled = recording.stopFromCaptureCommand() }); callErr != nil {
					return ScreenshotResult{}, callErr
				}
				if handled {
					// The original request still owns the preview and eventual export.
					return ScreenshotResult{Cancelled: true}, nil
				}
			}
		}
		// Overlap decoding with desktop capture and selection. The selector can
		// exit before an editor takes ownership of the wallpaper.
		if wallpaper := preloadCaptureWallpaper(options, loadScreenshotWallpaper); wallpaper != nil {
			options.preloadedWallpaper = wallpaper
			defer func() {
				wallpaper.close()
				if runtime.GOOS == "darwin" {
					// Let a cancelled HEIC converter clean up while AppKit is still running.
					<-wallpaper.done
				}
			}()
		}
		// Freeze monitor geometry for both selection fallback and editable scenes before the capture overlays appear.
		displays, listErr := screen.ListDisplays()
		if listErr == nil {
			options.capturedDisplays = screenshotDisplayLayout(displays)
			if options.AllowVideoRecording {
				options.recordingDisplays = displays
			}
		}
		result, err = captureScreenshotPlatform(options)
	}
	if !options.inHelper && result.SaveEditableScene == nil {
		scheduleScreenshotMemoryRelease()
	}
	return result, err
}
