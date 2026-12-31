package screenshot

import (
	"image"
	"runtime"
	"testing"
	"time"

	"wox/util/keyboard"
)

func TestRecordingKeycapPlatformText(t *testing.T) {
	if got := recordingKeyLabel(keyboard.RawKeyEvent{Key: keyboard.KeySpace, Character: " "}); got != "Space" {
		t.Fatalf("space label = %q", got)
	}
	labels := map[string]string{"+": "+", "Space": "Space", "Meta+A": "Super + A"}
	switch runtime.GOOS {
	case "darwin":
		labels["Meta+A"] = "⌘ A"
		labels["Meta+Shift+V"] = "⌘ ⇧ V"
		labels["Enter"] = "↵"
		labels["Backspace"] = "⌫"
		labels["Meta++"] = "⌘ +"
	case "windows":
		labels["Meta+A"] = "Win + A"
	}
	for raw, want := range labels {
		if got := recordingKeycapText(raw); got != want {
			t.Errorf("recordingKeycapText(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestRecordingKeycapRowTransitions(t *testing.T) {
	state := &recordingToolbarState{}
	start := time.Unix(100, 0)
	layout := func(now time.Time, width float32) []recordingKeycapPlacement {
		return layoutRecordingKeycaps(Rect{Width: width, Height: 100}, state.recordingKeycapsAt(now), now, 1, func(string) float32 { return 32 })
	}
	state.pushRecordingKeycapAt("A", start)
	next := start.Add(300 * time.Millisecond)
	initial := layout(next, 400)
	state.pushRecordingKeycapAt("B", next)
	enter := layout(next, 400)
	middle := layout(next.Add(recordingKeycapFadeIn/2), 400)
	full := layout(next.Add(recordingKeycapFadeIn), 400)
	if len(initial) != 1 || len(enter) != 2 || enter[0].opacity != 0 || enter[1].rect.X != initial[0].rect.X {
		t.Fatalf("first key jumped on insertion: %v -> %v", initial, enter)
	}
	if middle[0].opacity != .5 || full[0].opacity != 1 || middle[1].rect.X != (enter[1].rect.X+full[1].rect.X)/2 {
		t.Fatalf("unexpected transition: %v -> %v -> %v", enter, middle, full)
	}
	expiry := start.Add(recordingKeycapLifetime)
	leaving := layout(expiry.Add(-recordingKeycapFadeOut/2), 400)
	single := layout(expiry, 400)
	if len(leaving) != 2 || leaving[1].opacity != .5 || len(single) != 1 || single[0].rect.X != initial[0].rect.X || leaving[0].rect.X != (full[0].rect.X+single[0].rect.X)/2 {
		t.Fatalf("unexpected retirement: %v -> %v -> %v", full, leaving, single)
	}
}

func TestRecordingKeycapRowOverflow(t *testing.T) {
	state := &recordingToolbarState{}
	now := time.Unix(100, 0)
	for _, key := range "ABCDEFG" {
		now = now.Add(180 * time.Millisecond)
		state.pushRecordingKeycapAt(string(key), now)
	}
	keys := state.recordingKeycapsAt(now)
	if len(keys) != 7 || keys[0].label != "A" || len(state.keycaps) != 6 {
		t.Fatalf("expected retiring A alongside active B-G, got %v", keys)
	}
	for _, width := range []float32{40, 80} {
		row := layoutRecordingKeycaps(Rect{Width: width, Height: 100}, keys, now.Add(recordingKeycapFadeIn), 1, func(string) float32 { return 32 })
		if len(row) != int(width/40) || row[0].label != "G" || row[0].rect.X+32 > width || row[len(row)-1].rect.X < 0 {
			t.Fatalf("narrow selection %v should keep newest keys, got %v", width, row)
		}
	}
	if remaining := state.recordingKeycapsAt(now.Add(recordingKeycapFadeOut)); len(remaining) != 6 || remaining[0].label != "B" {
		t.Fatalf("retired key still visible: %v", remaining)
	}
}

func TestRecordingKeycapCacheLifetime(t *testing.T) {
	cache := new(recordingKeycapCache)
	frame := image.NewRGBA(image.Rect(0, 0, 44, 100))
	now := time.Unix(100, 0)
	keys := []recordingKeycap{{label: "A", expiresAt: now.Add(time.Second)}, {label: "B", expiresAt: now.Add(2 * time.Second)}}
	render := func(scale float32) {
		t.Helper()
		if err := cache.render(frame, Rect{Width: 44, Height: 100}, Size{Width: 44, Height: 100}, keys, now, scale); err != nil {
			t.Fatal(err)
		}
	}
	render(1)
	a, b := cache.tiles["A"], cache.tiles["B"]
	render(1)
	if a == nil || b == nil || cache.tiles["A"] != a || cache.tiles["B"] != b {
		t.Fatal("repeated narrow frames should reuse measured tiles")
	}
	now = now.Add(time.Second)
	render(2)
	if cache.tiles["A"] != nil || cache.tiles["B"] == nil || cache.tiles["B"].Bounds().Dy() != 2*b.Bounds().Dy() {
		t.Fatal("expired hints should be discarded and active hints re-rasterized for the new scale")
	}
	now = now.Add(time.Second)
	render(2)
	if len(cache.tiles) != 0 {
		t.Fatal("expired input retained in the tile cache")
	}
}

// Verify actual native glyphs and outlines before lossy video compression.
func TestRecordingKeycapExportMatchesPreview(t *testing.T) {
	now := time.Unix(100, 0)
	state := &recordingToolbarState{}
	for _, label := range []string{"W", "Space", "Meta+A", "Enter"} {
		state.pushRecordingKeycapAt(label, now.Add(-time.Second))
	}
	keys := state.recordingKeycapsAt(now)
	frame := Size{Width: 401, Height: 100}
	area := Rect{Width: frame.Width, Height: frame.Height}
	for _, scales := range [][2]float32{{1, 1}, {1, 2}, {1.25, 1}, {1.5, 1}, {2, 1}} {
		chrome, dpi := scales[0], scales[1]
		preview := renderScreenshotPreview(t, int(frame.Width*dpi), int(frame.Height*dpi), dpi, func(win *Window, list *DisplayList) {
			toolbar := &recordingToolbarState{overlay: win}
			toolbar.drawKeycaps(list, area, keys, now, chrome)
		})
		output := image.NewRGBA(preview.Bounds())
		if err := new(recordingKeycapCache).render(output, area, frame, keys, now, chrome); err != nil {
			t.Fatal(err)
		}
		swapRecordingFrameRedBlue(output)
		assertScreenshotLabelPixels(t, preview, output)
	}
}

// Simulate a selection within a full desktop. The capture loop already provides a cropped frame.
func (cache *recordingKeycapCache) render(target *image.RGBA, selection Rect, frame Size, keys []recordingKeycap, now time.Time, scale float32) error {
	clip, err := screenshotEditorPixelSelection(target.Bounds(), selection, frame)
	if err != nil {
		return err
	}
	cache.renderPixels(target, clip, keys, now, scale, float32(target.Bounds().Dy())/frame.Height)
	return nil
}
