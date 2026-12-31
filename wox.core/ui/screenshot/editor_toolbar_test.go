package screenshot

import (
	"image/color"
	"testing"
	"wox/common"
	"wox/common/icons"
	woxui "wox/ui/runtime"
)

// Hover adds a neutral tile to enabled actions only.
func TestScreenshotToolbarHoverFeedback(t *testing.T) {
	frame := FrameInfo{Size: Size{Width: 1400, Height: 500}}
	for _, scale := range []float32{1, 1.5} {
		state := newScreenshotEditorOverlayState(ScreenshotOptions{
			ExtraActions: []common.ScreenshotExtraAction{{ID: "ai", Icon: icons.ScreenshotAIChat}},
		}, testScreenshotImage(t, 1, 1), screenshotEditorPlatform{})
		state.selection = Rect{X: 50, Y: 50, Width: 1280, Height: 300}
		state.hasSelection = true
		state.colorInspectorDismissed = true
		state.chromeScale = func(Rect) float32 { return scale }
		state.draw(&DisplayList{}, frame)

		renderer, err := woxui.NewSoftwareRenderer(int(frame.Size.Width), int(frame.Size.Height))
		if err != nil {
			t.Fatal(err)
		}
		checkHover := func(name string, rect Rect, want bool) {
			t.Helper()
			list := &DisplayList{}
			state.draw(list, frame)
			if err := renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			// Sample above the glyph but inside the inset hover tile.
			pixel := renderer.RGBA().RGBAAt(int(rect.X+rect.Width/2), int(rect.Y+5*scale))
			expected := color.RGBA{R: 28, G: 28, B: 30, A: 255}
			if want {
				expected = color.RGBA{R: 55, G: 55, B: 57, A: 255}
			}
			if pixel != expected {
				t.Fatalf("scale %g: %s background = %v, want %v", scale, name, pixel, expected)
			}
		}
		for _, target := range []struct {
			name  string
			rect  Rect
			hover bool
		}{
			{"annotation tool", state.toolRects[screenshotEditorToolRect], true},
			{"disabled undo", state.undoRect, false},
			{"background", state.backgroundRect, true},
			{"confirm", state.confirmRect, true},
			{"AI", state.extraActionRects[0], true},
		} {
			state.pointer(PointerEvent{Kind: PointerMove, Position: Point{X: target.rect.X + target.rect.Width/2, Y: target.rect.Y + target.rect.Height/2}})
			checkHover(target.name, target.rect, target.hover)
		}
		state.pointer(PointerEvent{Kind: PointerLeave})
		checkHover("AI after pointer leave", state.extraActionRects[0], false)
	}
}

// Both toolbar levels must keep the same selection color before and after pointer leave.
func TestScreenshotToolbarSelectionTakesPriorityOverHover(t *testing.T) {
	for _, size := range []float32{40, 32} {
		slot := Rect{Width: size, Height: 40}
		renderer, err := woxui.NewSoftwareRenderer(40, 40)
		if err != nil {
			t.Fatal(err)
		}
		background := func(hovered bool) color.RGBA {
			t.Helper()
			list := &DisplayList{}
			list.Clear(screenshotToolbarSurface)
			drawScreenshotToolbarButton(list, slot, 1, true, hovered)
			if err := renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			return renderer.RGBA().RGBAAt(int(size/2), 20)
		}
		selected, hovered := background(false), background(true)
		if selected.G <= selected.R || selected.G <= selected.B || selected != hovered {
			t.Fatalf("slot %g: selection changed from %v to %v on hover", size, selected, hovered)
		}
	}
}

// TestScreenshotToolbarStaysOnDisplay covers full-height selections on offset, scaled displays.
func TestScreenshotToolbarStaysOnDisplay(t *testing.T) {
	displays := []Rect{
		{X: -1600, Y: 1120, Width: 2560, Height: 2760},
		{X: 960, Y: 0, Width: 1920, Height: 1200},
	}
	desktop := Rect{X: -1600, Width: 4480, Height: 3880}
	for _, scale := range []float32{1, 1.5, 2.5} {
		for _, display := range displays {
			selection := Rect{X: display.X + 100, Y: display.Y, Width: display.Width - 200, Height: display.Height}
			frame := screenshotEditorToolbarFrame(selection, desktop, displays)
			if frame != display {
				t.Fatalf("frame = %+v, want %+v", frame, display)
			}
			size, _ := screenshotEditorToolbarLayout(frame.Width, scale, false, true, true, true, 0)
			_, editHeight, _ := screenshotEditorEditBarSize(frame.Width, screenshotEditorToolText, false, scale)
			toolbar := screenshotEditorToolbarPlacement(selection, frame, size.Width, size.Height, size.Height+8*scale+editHeight, scale)
			if toolbar.Y < selection.Y || toolbar.Y+toolbar.Height > selection.Y+selection.Height {
				t.Fatalf("scale=%v: toolbar outside full-height selection: %+v", scale, toolbar)
			}
			state := &screenshotEditorOverlayState{}
			state.drawEditBar(&DisplayList{}, frame, toolbar, selection, screenshotEditorToolText, nil, screenshotEditorAnnotationColor, 18, 20, scale)
			for _, rect := range []Rect{toolbar, state.editBarRect} {
				if rect.X < frame.X || rect.Y < frame.Y || rect.X+rect.Width > frame.X+frame.Width || rect.Y+rect.Height > frame.Y+frame.Height {
					t.Fatalf("scale=%v: chrome %+v outside display %+v", scale, rect, frame)
				}
			}
		}
	}
	if got := screenshotEditorToolbarFrame(Rect{}, desktop, nil); got != desktop {
		t.Fatalf("missing display fallback = %+v, want %+v", got, desktop)
	}
}

// TestScreenshotToolbarDrawAvoidsMonitorGap checks the actual editor path on a staggered desktop.
func TestScreenshotToolbarDrawAvoidsMonitorGap(t *testing.T) {
	display := Rect{Y: 1120, Width: 2560, Height: 2760}
	state := &screenshotEditorOverlayState{
		image:             testScreenshotImage(t, 1, 1),
		selection:         Rect{X: 200, Y: 1120, Width: 2096, Height: 2760},
		hasSelection:      true,
		displayCandidates: []Rect{display, {X: 2560, Width: 1920, Height: 1200}},
		chromeScale:       func(Rect) float32 { return 1.5 },
		activeTool:        screenshotEditorToolText,
	}
	state.draw(&DisplayList{}, FrameInfo{Size: Size{Width: 4480, Height: 3880}})
	for _, rect := range []Rect{state.toolbarRect, state.editBarRect} {
		if rect.Width <= 0 || rect.Y < display.Y || rect.Y+rect.Height > display.Y+display.Height {
			t.Fatalf("chrome placed in monitor gap: %+v", rect)
		}
	}
}

// TestScreenshotEditBarTargets verifies the complete property row, including
// delete on a selected mark, after a move to a narrower, higher-DPI display.
func TestScreenshotEditBarTargets(t *testing.T) {
	state := &screenshotEditorOverlayState{}
	for tool := screenshotEditorToolRect; tool < screenshotEditorToolCount; tool++ {
		for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5, 1} {
			frame := Rect{X: -600, Y: -200, Width: 600, Height: 1200}
			toolbar := Rect{X: -540, Y: 200, Width: 400, Height: 48 * scale}
			for _, selected := range []bool{false, true} {
				var mark *screenshotEditorAnnotation
				if selected {
					mark = &screenshotEditorAnnotation{tool: tool}
				}
				bar := state.drawEditBar(&DisplayList{}, frame, toolbar, Rect{}, tool, mark, screenshotEditorAnnotationColor, 18, 14, scale)
				if bar.X < frame.X || bar.X+bar.Width > frame.X+frame.Width || (state.editDeleteRect.Width > 0) != selected {
					t.Fatalf("tool %v scale %v selected %t: bar %+v delete %+v", tool, scale, selected, bar, state.editDeleteRect)
				}
				targets := append([]Rect{}, state.editColorRects[:]...)
				targets = append(targets, state.editSizeRects[:]...)
				targets = append(targets, state.editFontSizeRect, state.editDeleteRect)
				for i, slot := range targets {
					if slot.Width == 0 {
						continue
					}
					if slot.Width < 28*scale || slot.Height != 40*scale || slot.X < bar.X || slot.Y < bar.Y || slot.X+slot.Width > bar.X+bar.Width || slot.Y+slot.Height > bar.Y+bar.Height {
						t.Fatalf("tool %v scale %v: invalid target %+v in bar %+v", tool, scale, slot, bar)
					}
					for _, other := range targets[:i] {
						if other.Width > 0 && screenshotEditorRectsOverlap(slot, other) {
							t.Fatalf("tool %v scale %v: targets overlap %+v and %+v", tool, scale, slot, other)
						}
					}
					state.updateHoverLocked(Point{X: slot.X + slot.Width/2, Y: slot.Y + slot.Height/2})
					if state.pointerCursor != PointerCursorHand {
						t.Fatalf("tool %v scale %v: no pointer feedback for %+v", tool, scale, slot)
					}
				}
			}
		}
	}
}

// A hint may use the gap beside a short edit bar, but never cover its controls.
func TestScreenshotToolbarHintClearsPropertyRow(t *testing.T) {
	frame := Rect{X: -1200, Y: -200, Width: 1200, Height: 800}
	selection := Rect{X: -1000, Y: 0, Width: 800, Height: 200}
	toolbar := Rect{X: -1080, Y: 224, Width: 1000, Height: 72}
	editBar := Rect{X: -1080, Y: 308, Width: 360, Height: 72}
	hint := Rect{X: -1100, Width: 120, Height: 42}
	if got := placeScreenshotToolbarHint(hint, toolbar, editBar, frame, selection, 1.5); got.Y != 392 {
		t.Fatalf("hint covers edit bar: %+v", got)
	}
	hint.X = -100
	if got := placeScreenshotToolbarHint(hint, toolbar, editBar, frame, selection, 1.5); got.Y != 308 || got.X+got.Width > -12 {
		t.Fatalf("hint beside edit bar: %+v", got)
	}
	hint.X = -1100
	frame.Height = 600
	if got := placeScreenshotToolbarHint(hint, toolbar, editBar, frame, selection, 1.5); got.Y != 170 {
		t.Fatalf("no room below edit bar: %+v", got)
	}
}

// A row break replaces the divider and keeps the three final actions together.
func TestScreenshotToolbarWrapsActionGroup(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		_, slots := screenshotEditorToolbarLayout(800*scale, scale, false, true, true, true, 1)
		actions := slots[len(slots)-3:]
		if actions[0].Y == slots[len(slots)-4].Y || actions[0].X != slots[0].X || actions[0].Y != actions[2].Y {
			t.Fatalf("scale %g: misplaced final action group %+v", scale, actions)
		}
		_, minimal := screenshotEditorToolbarLayout(800*scale, scale, true, false, false, false, 0)
		if len(minimal) != 3 || minimal[0] != slots[0] || minimal[2].X-minimal[0].X != 80*scale {
			t.Fatalf("scale %g: hidden tools left an empty group %+v", scale, minimal)
		}
	}
}
