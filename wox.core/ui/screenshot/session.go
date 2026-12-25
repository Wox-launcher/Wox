package screenshot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"

	"wox/common"
	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	"wox/internal/selfexec"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/mainthread"
	"wox/util/overlay"
	"wox/util/overlay/imageoverlay"
	"wox/util/screenshotedit"
)

const CaptureHelperTask selfexec.Task = "screenshot"

type captureCompletion struct {
	Result               ScreenshotResult
	Error                string
	SceneSaved           bool
	DisplayLayoutChanged bool
}

type helperRequest struct {
	ScreenshotOptions
	ClipboardPath string
	HTTPProxyURL  string
	OverlayTheme  common.Theme
}

type captureHelper struct {
	process       *rpcprocess.Process
	clipboardPath string
	completed     chan captureCompletion
}

// Only the foreground editor owns the repeat shortcut. Archives can finish concurrently.
var activeHelper struct {
	sync.Mutex
	editor *captureHelper
}

// captureSession runs each screenshot session in a short-lived process.
func captureSession(options ScreenshotOptions) (ScreenshotResult, error) {
	child, err := startCaptureHelper(options)
	if err != nil {
		return ScreenshotResult{}, err
	}
	if child == nil {
		return ScreenshotResult{Cancelled: true}, nil
	}
	if child.clipboardPath != "" {
		defer os.Remove(child.clipboardPath)
	}
	defer child.releaseEditor()
	if err := child.process.Wait(); err != nil {
		return ScreenshotResult{}, err
	}
	var completion captureCompletion
	select {
	case completion = <-child.completed:
	default:
		return ScreenshotResult{}, errors.New("screenshot helper exited without a result")
	}
	result, err := completion.captureResult()
	if err != nil {
		return ScreenshotResult{}, err
	}
	if result.PinToScreen && !result.PinOverlayShown && result.ScreenshotPath != "" {
		if pinErr := pinCapturedScreenshot(result.ScreenshotPath, result.LogicalSelection); pinErr != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("failed to pin screenshot overlay: pathKind=%s err=%s", diagnostic.PathKind(result.ScreenshotPath), diagnostic.ErrorKind(pinErr)))
		} else {
			result.PinOverlayShown = true
		}
	}
	return result, nil
}

// pinCapturedScreenshot opens a pinned desktop overlay in the launcher after the helper exits.
func pinCapturedScreenshot(path string, logical Rect) error {
	var width, height float64
	if logical.Width >= 1 {
		width = float64(logical.Width)
	}
	if logical.Height >= 1 {
		height = float64(logical.Height)
	}
	return imageoverlay.ShowPin(context.Background(), imageoverlay.PinOptions{
		Path:    path,
		Width:   width,
		Height:  height,
		OffsetX: float64(logical.X),
		OffsetY: float64(logical.Y),
	})
}

// A completed editor may still be saving its scene while the next capture opens.
func (child *captureHelper) releaseEditor() {
	activeHelper.Lock()
	defer activeHelper.Unlock()
	if activeHelper.editor == child {
		activeHelper.editor = nil
	}
}

// startCaptureHelper gives each archive its own RPC lifetime, independent of later captures.
func startCaptureHelper(options ScreenshotOptions) (*captureHelper, error) {
	activeHelper.Lock()
	defer activeHelper.Unlock()
	if current := activeHelper.editor; current != nil {
		if options.AllowVideoRecording {
			_ = current.process.Peer.Notify(context.Background(), "stopRecording", true)
		}
		return nil, nil
	}
	child := &captureHelper{completed: make(chan captureCompletion, 1)}
	if runtime.GOOS == "linux" {
		// The parent owns the staging file even if the child is cancelled mid-publication.
		file, err := os.CreateTemp("", "wox-capture-*.png")
		if err != nil {
			return nil, err
		}
		child.clipboardPath = file.Name()
		file.Close()
	}
	process, err := rpcprocess.Start(context.Background(), rpcprocess.Spec{
		Task: CaptureHelperTask,
		Init: helperRequest{ScreenshotOptions: options, ClipboardPath: child.clipboardPath,
			HTTPProxyURL: util.CurrentHTTPProxyURL(), OverlayTheme: overlay.CurrentTheme()},
		Bind: func(p *rpc.Peer) { child.bindParent(p, options) },
	})
	if err != nil {
		if child.clipboardPath != "" {
			_ = os.Remove(child.clipboardPath)
		}
		return nil, err
	}
	child.process = process
	activeHelper.editor = child
	return child, nil
}

// Acknowledged callbacks preserve clipboard and editor ordering even when the later archive fails.
func (child *captureHelper) bindParent(p *rpc.Peer, options ScreenshotOptions) {
	rpc.Bind(p, "clipboardReady", func(context.Context, bool) (any, error) {
		if options.OnClipboardReady != nil {
			options.OnClipboardReady()
		}
		return nil, nil
	})
	rpc.Bind(p, "editorClosed", func(context.Context, bool) (any, error) {
		child.releaseEditor()
		return nil, nil
	})
	rpc.Bind(p, "completed", func(_ context.Context, result captureCompletion) (any, error) {
		select {
		case child.completed <- result:
			return nil, nil
		default:
			return nil, errors.New("duplicate screenshot result")
		}
	})
	if child.clipboardPath != "" {
		rpc.Bind(p, "publishPNG", func(context.Context, bool) (any, error) {
			if options.PublishClipboardPNG == nil || options.PublishClipboardPNG(child.clipboardPath) != nil {
				return nil, errors.New("launcher could not publish clipboard data")
			}
			return nil, nil
		})
		rpc.Bind(p, "publishText", func(_ context.Context, text string) (any, error) {
			if options.PublishClipboardText == nil || options.PublishClipboardText(text) != nil {
				return nil, errors.New("launcher could not publish clipboard data")
			}
			return nil, nil
		})
	}
}

// Decode a completed task after reaping it. Only protocol failures require killing the worker.
func (event captureCompletion) captureResult() (ScreenshotResult, error) {
	if event.DisplayLayoutChanged {
		return ScreenshotResult{}, ErrScreenshotDisplayLayoutChanged
	}
	if event.Error != "" {
		return ScreenshotResult{}, errors.New(event.Error)
	}
	result := event.Result
	if event.SceneSaved {
		// Register the child's committed scene in the launcher's clipboard index.
		path := result.ScreenshotPath
		result.SaveEditableScene = func() error {
			metadata, err := screenshotedit.ReadMetadata(path)
			if err == nil {
				screenshotedit.Register(path, metadata)
			}
			return err
		}
	}
	return result, nil
}

// RunCaptureHelper keeps the native loop on the initial thread while RPC handles control requests.
func RunCaptureHelper(prepareThumbnails func(string) error) int {
	var request helperRequest
	peer, err := rpcprocess.Connect(&request)
	if err != nil {
		return 1
	}
	defer peer.Close()
	ctx := context.Background()
	options := request.ScreenshotOptions
	options.WindowManager = NewWindowManager()
	bindCaptureControls(peer, options.WindowManager)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		_ = peer.Serve()
		select {
		case <-finished:
		default:
			// Never leave a fullscreen selector or a recording running without its owner.
			os.Exit(1)
		}
	}()
	if request.HTTPProxyURL != "" {
		util.UpdateHTTPProxy(context.Background(), request.HTTPProxyURL)
	}
	err = util.GetLocation().Init()
	var event captureCompletion
	if err == nil {
		options.inHelper = true
		overlay.SetWindowManager(options.WindowManager)
		defer overlay.SetWindowManager(nil)
		overlay.SetThemeProvider(func() common.Theme { return request.OverlayTheme })
		defer overlay.SetThemeProvider(nil)
		mainthread.SetDispatcher(func(fn func()) {
			if callErr := woxui.Call(fn); callErr != nil {
				panic(callErr)
			}
		})
		defer mainthread.SetDispatcher(nil)
		published := false
		options.OnClipboardReady = func() { published = true; _ = peer.Call(ctx, "clipboardReady", true, nil) }
		err = woxui.RunTask(func() error {
			// A later archive failure still leaves the published image pasteable after exit.
			defer func() {
				if published && request.ClipboardPath == "" {
					if flushErr := clipboard.Flush(woxui.Call); flushErr != nil {
						event.Result.ClipboardWarningMessage = flushErr.Error()
					}
				}
			}()
			if request.ClipboardPath != "" {
				options.publishPNG = func(data []byte) error {
					if err := os.WriteFile(request.ClipboardPath, data, 0600); err != nil {
						return err
					}
					return peer.Call(ctx, "publishPNG", true, nil)
				}
				options.PublishClipboardText = func(value string) error { return peer.Call(ctx, "publishText", value, nil) }
			}
			result, captureErr := captureInProcess(options)
			if err := peer.Call(ctx, "editorClosed", true, nil); err != nil {
				return err
			}
			if captureErr != nil {
				return captureErr
			}
			if result.SaveEditableScene != nil {
				if saveErr := result.SaveEditableScene(); saveErr != nil {
					result.EditableSceneWarning = saveErr.Error()
				} else {
					event.SceneSaved = true
				}
			}
			if (options.SaveEditableScene || options.EditScreenshotPath != "") && result.ScreenshotPath != "" {
				// The launcher retries on a cache miss; the PNG and clipboard remain valid.
				if err := prepareThumbnails(result.ScreenshotPath); err != nil {
					util.GetLogger().Warn(context.Background(), "could not prepare screenshot history thumbnails in helper")
				}
			}
			event.Result = result
			return nil
		})
	}
	if err != nil {
		event.Error = err.Error()
		event.DisplayLayoutChanged = errors.Is(err, ErrScreenshotDisplayLayoutChanged)
	}
	if err := peer.Call(ctx, "completed", event, nil); err != nil {
		return 1
	}
	return 0
}

// A second shortcut stops an active recording on the UI thread.
func bindCaptureControls(peer *rpc.Peer, manager *WindowManager) {
	rpc.Bind(peer, "stopRecording", func(context.Context, bool) (any, error) {
		return nil, woxui.Post(func() {
			if recording, ok := activeScreenshotRecordings.Load(manager); ok {
				recording.stopFromCaptureCommand()
			}
		})
	})
}
