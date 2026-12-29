package screenshot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"wox/common"
	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	"wox/util/overlay"
)

// Run actual framed callbacks without opening a native display or touching the clipboard.
func testCaptureRPC(t *testing.T, options ScreenshotOptions, path string) (*captureHelper, *rpc.Peer) {
	t.Helper()
	left, right := net.Pipe()
	parent, worker := rpc.New(left), rpc.New(right)
	t.Cleanup(parent.Close)
	t.Cleanup(worker.Close)
	child := &captureHelper{process: &rpcprocess.Process{Peer: parent}, completed: make(chan captureCompletion, 1), clipboardPath: path}
	child.bindParent(parent, options)
	go parent.Serve()
	go worker.Serve()
	return child, worker
}

// A successful publication remains observable even when the archive subsequently fails.
func TestCaptureHelperPreservesPublishedClipboardOnFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	published := make(chan struct{}, 1)
	child, peer := testCaptureRPC(t, ScreenshotOptions{OnClipboardReady: func() { published <- struct{}{} }}, "")
	activeHelper.Lock()
	activeHelper.editor = child
	activeHelper.Unlock()
	defer child.releaseEditor()
	if err := peer.Call(ctx, "clipboardReady", true, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-published:
	default:
		t.Fatal("clipboard callback not completed")
	}
	if err := peer.Call(ctx, "editorClosed", true, nil); err != nil {
		t.Fatal(err)
	}
	activeHelper.Lock()
	owner := activeHelper.editor
	activeHelper.Unlock()
	if owner != nil {
		t.Fatal("archive blocked the next editor")
	}
	if err := peer.Call(ctx, "completed", captureCompletion{Error: "history write failed"}, nil); err != nil {
		t.Fatal(err)
	}
	_, err := (<-child.completed).captureResult()
	if err == nil || err.Error() != "history write failed" {
		t.Fatalf("archive error = %v", err)
	}
}

// Linux gives the publisher a parent-owned path. Text and errors must also round-trip.
func TestCaptureHelperClipboardAcknowledgements(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "clipboard.png")
	published := make(chan string, 2)
	_, peer := testCaptureRPC(t, ScreenshotOptions{
		PublishClipboardPNG:  func(s string) error { published <- s; return nil },
		PublishClipboardText: func(s string) error { published <- s; return errors.New("clipboard is unavailable") },
	}, path)
	if err := peer.Call(ctx, "publishPNG", true, nil); err != nil {
		t.Fatal(err)
	}
	if err := peer.Call(ctx, "publishText", "copy", nil); err == nil {
		t.Fatal("missing publication failure")
	}
	if len(published) != 2 || <-published != path || <-published != "copy" {
		t.Fatal("incorrect clipboard arguments")
	}
}

// The repeat shortcut only targets a recording-capable request and starts no extra process.
func TestCaptureHelperRepeatShortcut(t *testing.T) {
	child, peer := testCaptureRPC(t, ScreenshotOptions{}, "")
	stop := make(chan bool, 2)
	rpc.Bind(peer, "stopRecording", func(_ context.Context, v bool) (any, error) { stop <- v; return nil, nil })
	activeHelper.Lock()
	activeHelper.editor = child
	activeHelper.Unlock()
	defer child.releaseEditor()
	for _, record := range []bool{false, true} {
		result, err := captureSession(ScreenshotOptions{AllowVideoRecording: record})
		if err != nil || !result.Cancelled {
			t.Fatalf("repeat result %+v: %v", result, err)
		}
	}
	select {
	case <-stop:
	case <-time.After(3 * time.Second):
		t.Fatal("no stop request")
	}
}

// A child-owned callback cannot cross the wire. The parent only registers the committed metadata.
func TestCaptureHelperTransportsOnlySceneMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	child, peer := testCaptureRPC(t, ScreenshotOptions{}, "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := peer.Call(ctx, "completed", captureCompletion{
		SceneSaved: true,
		Result: ScreenshotResult{ScreenshotPath: path, SaveEditableScene: func() error {
			t.Fatal("a child-owned scene writer must never execute in the reader")
			return nil
		}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	completion := <-child.completed
	result, err := completion.captureResult()
	if err != nil || result.ScreenshotPath != path || result.SaveEditableScene == nil {
		t.Fatalf("expected a parent-side index update for %q, got %+v (%v)", path, result, err)
	}
	if err := result.SaveEditableScene(); err == nil {
		t.Fatal("a missing committed scene must be reported")
	}
}

// A previous worker finishing its archive must leave a newer selector in control of the shortcut.
func TestCaptureHelperReleasesOnlyItsOwnEditor(t *testing.T) {
	previous, current := &captureHelper{}, &captureHelper{}
	activeHelper.Lock()
	activeHelper.editor = current
	activeHelper.Unlock()
	defer current.releaseEditor()

	previous.releaseEditor()
	activeHelper.Lock()
	owner := activeHelper.editor
	activeHelper.Unlock()
	if owner != current {
		t.Fatal("previous worker cleared the current capture")
	}
}

func TestCaptureHelperRequestRoundTrip(t *testing.T) {
	// A v3 theme without its authored document cannot be marshaled as common.Theme.
	// The helper should only need the resolved colors, including fallback text.
	theme := common.Theme{
		SchemaVersion: 3, ThemeId: "test-theme", AppBackgroundColor: "#112233",
		OverlayBackgroundColor: "#223344aa", OverlayFontColor: "#334455",
		ActionItemFontColor: "#445566", ToolbarFontColor: "#556677",
	}
	req := helperRequest{
		ScreenshotOptions: ScreenshotOptions{ExportDirectory: "/tmp/wox", AllowVideoRecording: true, FontFamily: "Test Sans"},
		ClipboardPath:     "/tmp/clip.png",
		HTTPProxyURL:      "http://127.0.0.1:7890",
		OverlayTheme:      overlay.ChromeColorsFromTheme(theme),
	}
	req.Theme.DensityScale = 1.25
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(req); err != nil {
		t.Fatalf("encode helperRequest: %v", err)
	}
	var got helperRequest
	if err := json.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatalf("decode helperRequest: %v", err)
	}
	restored := got.OverlayTheme.Theme()
	if restored.ThemeId != "" || restored.AppBackgroundColor != theme.AppBackgroundColor || restored.OverlayBackgroundColor != theme.OverlayBackgroundColor ||
		restored.OverlayFontColor != theme.OverlayFontColor || restored.ActionItemFontColor != theme.ActionItemFontColor || restored.ToolbarFontColor != theme.ToolbarFontColor {
		t.Fatalf("overlay colors changed: %+v", got.OverlayTheme)
	}
	if got.HTTPProxyURL != req.HTTPProxyURL || got.FontFamily != req.FontFamily || got.Theme.DensityScale != req.Theme.DensityScale {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, req)
	}
}
