package screenshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"wox/common"
)

func TestCaptureHelperPreservesPublishedClipboardOnFailure(t *testing.T) {
	var stream bytes.Buffer
	encoder := json.NewEncoder(&stream)
	if err := encoder.Encode(helperEvent{Kind: clipReady}); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Encode(helperEvent{Kind: editorClosed}); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Encode(helperEvent{Kind: captureDone, Error: "history write failed"}); err != nil {
		t.Fatal(err)
	}
	published, closed := false, false
	completion, err := receiveCaptureResult(&stream, func() { published = true }, func() { closed = published }, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = completion.captureResult()
	if !closed || err == nil || err.Error() != "history write failed" {
		t.Fatalf("clipboard publication %v, error %v", published, err)
	}
}

func TestCaptureHelperRejectsTruncatedResult(t *testing.T) {
	_, err := receiveCaptureResult(bytes.NewBufferString(`{"Kind":"completed"`), nil, nil, nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated result error = %v", err)
	}
}

func TestCaptureHelperTransportsOnlySceneMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	var stream bytes.Buffer
	if err := json.NewEncoder(&stream).Encode(helperEvent{
		Kind: captureDone, SceneSaved: true,
		Result: ScreenshotResult{ScreenshotPath: path, SaveEditableScene: func() error {
			t.Fatal("a child-owned scene writer must never execute in the reader")
			return nil
		}},
	}); err != nil {
		t.Fatal(err)
	}
	completion, err := receiveCaptureResult(&stream, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	req := helperRequest{
		ScreenshotOptions: ScreenshotOptions{ExportDirectory: "/tmp/wox", AllowVideoRecording: true},
		LogLevel:          "debug",
		EventHandle:       3,
		ClipboardPath:     "/tmp/clip.png",
		HTTPProxyURL:      "http://127.0.0.1:7890",
		OverlayTheme:      common.Theme{ThemeId: "test-theme", AppBackgroundColor: "#112233"},
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(req); err != nil {
		t.Fatalf("encode helperRequest: %v", err)
	}
	var got helperRequest
	if err := json.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatalf("decode helperRequest: %v", err)
	}
	if got.HTTPProxyURL != req.HTTPProxyURL || got.OverlayTheme.ThemeId != req.OverlayTheme.ThemeId || got.OverlayTheme.AppBackgroundColor != req.OverlayTheme.AppBackgroundColor {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, req)
	}
}
