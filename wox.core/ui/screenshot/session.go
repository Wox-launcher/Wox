package screenshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"wox/common"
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

type helperEventKind string

const (
	clipReady    helperEventKind = "clipboard_ready"
	editorClosed helperEventKind = "editor_closed"
	publishPNG   helperEventKind = "publish_png"
	publishText  helperEventKind = "publish_text"
	captureDone  helperEventKind = "completed"
)

type helperEvent struct {
	Kind                 helperEventKind
	Result               ScreenshotResult
	Error                string
	Text                 string
	SceneSaved           bool
	DisplayLayoutChanged bool
}

type helperCommand string

const (
	stopRecording      helperCommand = "stop_recording"
	clipboardPublished helperCommand = "published"
	clipboardFailed    helperCommand = "publish_failed"
)

type helperRequest struct {
	ScreenshotOptions
	LogLevel      string
	EventHandle   uintptr
	ClipboardPath string
	HTTPProxyURL  string
	OverlayTheme  common.Theme
}

type captureHelper struct {
	cmd           *exec.Cmd
	control       io.WriteCloser
	events        io.ReadCloser
	sendMu        sync.Mutex
	clipboardPath string
}

// Keep the control pipe open for repeat shortcuts and for detecting an exiting parent.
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
	defer child.events.Close()
	defer child.control.Close()
	defer child.releaseEditor()
	completion, readErr := receiveCaptureResult(child.events, options.OnClipboardReady, child.releaseEditor, func(event helperEvent) error {
		var err error
		if event.Kind == publishPNG && options.PublishClipboardPNG != nil {
			err = options.PublishClipboardPNG(child.clipboardPath)
		} else if event.Kind == publishText && options.PublishClipboardText != nil {
			err = options.PublishClipboardText(event.Text)
		} else {
			err = errors.New("clipboard provider is unavailable")
		}
		if err != nil {
			return child.send(clipboardFailed)
		}
		return child.send(clipboardPublished)
	})
	if readErr != nil {
		_ = child.cmd.Process.Kill()
	}
	if err := errors.Join(readErr, child.cmd.Wait()); err != nil {
		return ScreenshotResult{}, err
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

// Shortcut commands and clipboard acknowledgments can arrive on different goroutines.
func (child *captureHelper) send(command helperCommand) error {
	child.sendMu.Lock()
	defer child.sendMu.Unlock()
	return json.NewEncoder(child.control).Encode(command)
}

// Serialize process creation while allowing a completed editor to finish its archive.
func startCaptureHelper(options ScreenshotOptions) (*captureHelper, error) {
	activeHelper.Lock()
	defer activeHelper.Unlock()
	if activeHelper.editor != nil {
		if options.AllowVideoRecording {
			_ = activeHelper.editor.send(stopRecording)
		}
		return nil, nil
	}
	cmd, err := selfexec.Command(context.Background(), CaptureHelperTask)
	if err != nil {
		return nil, err
	}
	control, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		control.Close()
		return nil, err
	}
	// A dedicated descriptor keeps native diagnostics off the result channel.
	eventHandle, err := inheritCaptureEvents(cmd, writer)
	if err != nil {
		reader.Close()
		writer.Close()
		control.Close()
		return nil, err
	}
	var level string
	cmd.Stderr, level = util.GetLogger().ChildLogOutput()
	var clipboardPath string
	if runtime.GOOS == "linux" {
		// The parent owns the staging file even if the child is cancelled mid-publication.
		file, e := os.CreateTemp("", "wox-capture-*.png")
		if e != nil {
			control.Close()
			reader.Close()
			writer.Close()
			return nil, e
		}
		clipboardPath = file.Name()
		file.Close()
	}
	err = cmd.Start()
	writer.Close()
	if err == nil {
		err = json.NewEncoder(control).Encode(helperRequest{
			ScreenshotOptions: options,
			LogLevel:          level,
			EventHandle:       eventHandle,
			ClipboardPath:     clipboardPath,
			HTTPProxyURL:      util.CurrentHTTPProxyURL(),
			OverlayTheme:      overlay.CurrentTheme(),
		})
	}
	if err != nil {
		control.Close()
		reader.Close()
		if clipboardPath != "" {
			os.Remove(clipboardPath)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
		return nil, err
	}
	activeHelper.editor = &captureHelper{cmd: cmd, control: control, events: reader, clipboardPath: clipboardPath}
	return activeHelper.editor, nil
}

// Clipboard publication precedes file persistence; preserve that ordering even on a later failure.
func receiveCaptureResult(reader io.Reader, ready, editorDone func(), publish func(helperEvent) error) (helperEvent, error) {
	decoder := json.NewDecoder(reader)
	for {
		var event helperEvent
		if err := decoder.Decode(&event); err != nil {
			return helperEvent{}, fmt.Errorf("read screenshot helper result: %w", err)
		}
		switch event.Kind {
		case publishPNG, publishText:
			if publish == nil {
				return helperEvent{}, errors.New("unexpected clipboard request")
			}
			if err := publish(event); err != nil {
				return helperEvent{}, err
			}
		case clipReady:
			if ready != nil {
				ready()
			}
		case editorClosed:
			if editorDone != nil {
				editorDone()
			}
		case captureDone:
			return event, nil
		default:
			return helperEvent{}, fmt.Errorf("unexpected screenshot helper event %q", event.Kind)
		}
	}
}

// Decode a completed task after reaping it. Only protocol failures require killing the worker.
func (event helperEvent) captureResult() (ScreenshotResult, error) {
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

// RunCaptureHelper runs the native event loop with separate control, event and diagnostic streams.
func RunCaptureHelper(prepareThumbnails func(string) error) int {
	input := json.NewDecoder(os.Stdin)
	var request helperRequest
	if err := input.Decode(&request); err != nil || request.EventHandle <= 2 {
		return 1
	}
	output := os.NewFile(request.EventHandle, "screenshot-result")
	if output == nil {
		return 1
	}
	defer output.Close()
	encoder := json.NewEncoder(output)
	var encodeMu sync.Mutex
	sendEvent := func(ev helperEvent) error {
		encodeMu.Lock()
		defer encodeMu.Unlock()
		return encoder.Encode(ev)
	}
	options := request.ScreenshotOptions
	util.InitChildLogger(os.Stderr, request.LogLevel)
	if request.HTTPProxyURL != "" {
		util.UpdateHTTPProxy(context.Background(), request.HTTPProxyURL)
	}
	err := util.GetLocation().Init()
	event := helperEvent{Kind: captureDone}
	if err == nil {
		options.inHelper = true
		options.WindowManager = NewWindowManager()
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
		options.OnClipboardReady = func() { published = true; _ = sendEvent(helperEvent{Kind: clipReady}) }
		err = woxui.RunTask(func() error {
			// A later archive failure still leaves the published image pasteable after exit.
			defer func() {
				if published && request.ClipboardPath == "" {
					if flushErr := clipboard.Flush(woxui.Call); flushErr != nil {
						event.Result.ClipboardWarningMessage = flushErr.Error()
					}
				}
			}()
			ack := make(chan helperCommand, 1)
			go watchCaptureParent(input, options.WindowManager, ack)
			if request.ClipboardPath != "" {
				publish := func(ev helperEvent) error {
					if err := sendEvent(ev); err != nil {
						return err
					}
					if <-ack != clipboardPublished {
						return errors.New("launcher could not publish clipboard data")
					}
					return nil
				}
				options.publishPNG = func(data []byte) error {
					if err := os.WriteFile(request.ClipboardPath, data, 0600); err != nil {
						return err
					}
					return publish(helperEvent{Kind: publishPNG})
				}
				options.PublishClipboardText = func(value string) error { return publish(helperEvent{Kind: publishText, Text: value}) }
			}
			result, captureErr := captureInProcess(options)
			_ = sendEvent(helperEvent{Kind: editorClosed})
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
	if err := sendEvent(event); err != nil {
		return 1
	}
	return 0
}

// A second capture shortcut stops the active recording. EOF means the launcher has gone away.
func watchCaptureParent(input *json.Decoder, manager *WindowManager, ack chan<- helperCommand) {
	for {
		var command helperCommand
		if err := input.Decode(&command); err != nil {
			os.Exit(1)
		}
		if command == clipboardPublished || command == clipboardFailed {
			ack <- command
			continue
		}
		if command == stopRecording {
			_ = woxui.Post(func() {
				if recording, ok := activeScreenshotRecordings.Load(manager); ok {
					recording.stopFromCaptureCommand()
				}
			})
		}
	}
}
