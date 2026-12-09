package screenshot

import (
	"context"
	"fmt"
	"image"
	"math"
	"sync/atomic"
	"testing"
	"time"

	woxui "wox/ui/runtime"
)

// recordingCountdownTestSurface models a native line box taller than the digit's font size.
type recordingCountdownTestSurface struct{ *Window }

func (*recordingCountdownTestSurface) MeasureText(_ string, style TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: Size{Width: style.Size * 0.6, Height: style.Size * 1.5}, Baseline: style.Size * 1.2}, nil
}

// TestRecordingOutlineHasUniformCoverage guards against gaps and thick diagonal spokes at glyph terminals.
func TestRecordingOutlineHasUniformCoverage(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		width := 8 * scale
		offsets := recordingOutlineOffsets(width)
		for _, offset := range offsets {
			if radius := math.Hypot(float64(offset.X), float64(offset.Y)); math.Abs(radius-float64(width)) > 0.001 {
				t.Fatalf("scale %v: uneven outline radius %v, want %v", scale, radius, width)
			}
		}
		for degrees := range 360 {
			angle := float64(degrees) * math.Pi / 180
			x, y := float64(width)*math.Cos(angle), float64(width)*math.Sin(angle)
			nearest := math.Inf(1)
			for _, offset := range offsets {
				nearest = min(nearest, math.Hypot(x-float64(offset.X), y-float64(offset.Y)))
			}
			if nearest > 0.5 {
				t.Fatalf("scale %v: outline gap at %d degrees, nearest sample %v units away", scale, degrees, nearest)
			}
		}
	}
}

// TestRecordingCountdownFadesInPlace checks that only opacity changes within each second.
func TestRecordingCountdownFadesInPlace(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		for _, seconds := range []int{3, 2, 1} {
			for _, sample := range []struct {
				elapsed time.Duration
				alpha   uint8
			}{
				{0, 0},
				{90 * time.Millisecond, 127},
				{180 * time.Millisecond, 255},
				{900 * time.Millisecond, 255},
			} {
				remaining := time.Duration(seconds)*time.Second - sample.elapsed
				actual := &DisplayList{}
				drawRecordingCountdown(actual, &recordingCountdownTestSurface{}, Rect{Width: 800 * scale, Height: 600 * scale}, remaining, scale)
				expected := &DisplayList{}
				// This digit box stays centered at (400, 300) logical units throughout the fade.
				drawRecordingOutlinedText(expected, fmt.Sprint(seconds), Rect{X: 352 * scale, Y: 180 * scale, Width: 96 * scale, Height: 240 * scale},
					TextStyle{Size: 160 * scale, Weight: FontWeightSemibold},
					Color{R: 255, G: 59, B: 48, A: sample.alpha}, Color{R: 255, G: 255, B: 255, A: sample.alpha}, 8*scale)
				if err := actual.Compare(expected); err != nil {
					t.Errorf("scale %v, digit %d, elapsed %v: countdown moved or used the wrong opacity: %v", scale, seconds, sample.elapsed, err)
				}
			}
		}
	}
}

// TestRecordingCountdownUsesOverlayCoordinates keeps desktop origins out of countdown layout.
func TestRecordingCountdownUsesOverlayCoordinates(t *testing.T) {
	now := time.Unix(100, 0)
	session := &recordingSession{
		state: recordingStateCountdown, countdownEndsAt: now.Add(2800 * time.Millisecond),
		config: recordingSessionConfig{Now: func() time.Time { return now }},
	}
	for _, origin := range []Point{{}, {X: -1920, Y: -1080}, {X: 2560, Y: 240}} {
		state := &recordingToolbarState{session: session, selection: Rect{X: origin.X, Y: origin.Y, Width: 800, Height: 600}}
		actual := &DisplayList{}
		state.drawOverlay(actual, FrameInfo{Size: Size{Width: 800, Height: 600}, Scale: 2})
		expected := &DisplayList{}
		drawRecordingCountdown(expected, nil, Rect{Width: 800, Height: 600}, 2800*time.Millisecond, 1)
		if err := actual.Compare(expected); err != nil {
			t.Errorf("desktop origin %+v changed countdown layout: %v", origin, err)
		}
	}
}

// TestRecordingSessionHidesCountdownAndFlushesBeforeCapture ensures the countdown overlay
// is hidden and flushed from the compositor before captureLoop samples frame 0.
func TestRecordingSessionHidesCountdownAndFlushesBeforeCapture(t *testing.T) {
	now := time.Unix(200, 0)
	beforeStarted := make(chan struct{})
	releaseBefore := make(chan struct{})
	firstCapture := make(chan struct{}, 1)
	var captures atomic.Int32

	var session *recordingSession
	var err error
	session, err = newRecordingSession(recordingSessionConfig{
		FPS:         60,
		PixelBounds: image.Rect(0, 0, 8, 6),
		Encoder:     &recordingTestEncoder{},
		TempRoot:    t.TempDir(),
		Now:         func() time.Time { return now },
		Sleep:       func(context.Context, time.Duration) error { return nil },
		BeforeCapture: func(ctx context.Context) error {
			if session.showingCountdown() {
				t.Errorf("countdown overlay still marked visible during BeforeCapture")
			}
			if got := session.CountdownRemaining(); got != 0 {
				t.Errorf("countdown remaining during BeforeCapture = %s, want 0", got)
			}
			if got := session.currentState(); got != recordingStateCountdown {
				t.Errorf("state during BeforeCapture = %s, want countdown", got)
			}
			close(beforeStarted)
			<-releaseBefore
			// Advance clock across compositor flush so startedAt reflects post-flush time.
			now = now.Add(33 * time.Millisecond)
			return nil
		},
		Capture: func() (image.Image, error) {
			if captures.Add(1) == 1 {
				firstCapture <- struct{}{}
			}
			return image.NewRGBA(image.Rect(0, 0, 8, 6)), nil
		},
	})
	if err != nil {
		t.Fatalf("create recording session: %v", err)
	}
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("start recording: %v", err)
	}
	defer session.Cancel()

	select {
	case <-beforeStarted:
	case <-time.After(time.Second):
		t.Fatal("BeforeCapture did not run after countdown")
	}

	// Overlay redraw during the flush window must not draw a countdown digit.
	overlayState := &recordingToolbarState{session: session, selection: Rect{Width: 400, Height: 300}}
	actual := &DisplayList{}
	overlayState.drawOverlay(actual, FrameInfo{Size: Size{Width: 400, Height: 300}, Scale: 1})
	expected := &DisplayList{}
	expected.Clear(Color{})
	if err := actual.Compare(expected); err != nil {
		t.Fatalf("overlay still drew countdown during flush: %v", err)
	}

	// Verify captureLoop has not sampled any frames while BeforeCapture is waiting.
	time.Sleep(30 * time.Millisecond)
	if got := captures.Load(); got != 0 {
		t.Fatalf("captured %d frame(s) before BeforeCapture completed", got)
	}

	close(releaseBefore)
	waitForRecordingState(t, session, recordingStateRecording)
	if got := session.EffectiveDuration(); got != 0 {
		t.Fatalf("effective duration immediately after flush = %s, want 0", got)
	}
	select {
	case <-firstCapture:
	case <-time.After(time.Second):
		t.Fatal("captureLoop did not sample frames after BeforeCapture completed")
	}
}

// TestRecordingSessionCancelDuringBeforeCaptureNeverCaptures verifies cancelling while
// waiting for the compositor flush aborts cleanly without starting captureLoop.
func TestRecordingSessionCancelDuringBeforeCaptureNeverCaptures(t *testing.T) {
	beforeStarted := make(chan struct{})
	beforeStopped := make(chan struct{})
	var captures atomic.Int32
	session, err := newRecordingSession(recordingSessionConfig{
		FPS:         60,
		PixelBounds: image.Rect(0, 0, 8, 6),
		Encoder:     &recordingTestEncoder{},
		TempRoot:    t.TempDir(),
		Sleep:       func(context.Context, time.Duration) error { return nil },
		BeforeCapture: func(ctx context.Context) error {
			close(beforeStarted)
			<-ctx.Done()
			close(beforeStopped)
			return ctx.Err()
		},
		Capture: func() (image.Image, error) {
			captures.Add(1)
			return image.NewRGBA(image.Rect(0, 0, 8, 6)), nil
		},
	})
	if err != nil {
		t.Fatalf("create recording session: %v", err)
	}
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("start recording: %v", err)
	}
	<-beforeStarted
	if err := session.Cancel(); err != nil {
		t.Fatalf("cancel during BeforeCapture: %v", err)
	}
	select {
	case <-beforeStopped:
	case <-time.After(time.Second):
		t.Fatal("BeforeCapture did not stop on cancel")
	}
	if got := captures.Load(); got != 0 {
		t.Fatalf("captured %d frame(s) after cancel during BeforeCapture", got)
	}
	if got := session.currentState(); got != recordingStateClosed {
		t.Fatalf("state after cancel = %s, want closed", got)
	}
}
