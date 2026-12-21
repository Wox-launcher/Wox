package component

import (
	stdimage "image"
	"testing"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestHandleTextFieldAtomicTokenKeyDeletesWholePlaceholder(t *testing.T) {
	tag := "{skill:wox-plugin-creator}"
	start := len([]rune("hi "))
	end := start + len([]rune(tag))
	tokens := []TextFieldTokenRange{{Start: start, End: end}}
	controller := woxwidget.NewTextEditingController("hi " + tag + " x")
	controller.SetCaret(end)

	handled, changed := handleTextFieldAtomicTokenKey(controller, tokens, woxui.KeyEvent{Key: woxui.KeyBackspace, Down: true})
	if !handled || !changed {
		t.Fatal("backspace after a skill tag should delete the whole token")
	}
	if got := controller.Text(); got != "hi  x" {
		t.Fatalf("backspace text = %q, want the whole tag removed", got)
	}

	controller.SetText("hi "+tag+" x", false)
	controller.SetCaret(start)
	handled, changed = handleTextFieldAtomicTokenKey(controller, tokens, woxui.KeyEvent{Key: woxui.KeyDelete, Down: true})
	if !handled || !changed {
		t.Fatal("delete before a skill tag should delete the whole token")
	}
	if got := controller.Text(); got != "hi  x" {
		t.Fatalf("delete text = %q, want the whole tag removed", got)
	}
}

func TestHandleTextFieldAtomicTokenKeyJumpsPlaceholder(t *testing.T) {
	tag := "{skill:wox-plugin-creator}"
	end := len([]rune(tag))
	tokens := []TextFieldTokenRange{{Start: 0, End: end}}
	controller := woxwidget.NewTextEditingController(tag)
	controller.SetCaret(end)

	handled, changed := handleTextFieldAtomicTokenKey(controller, tokens, woxui.KeyEvent{Key: woxui.KeyArrowLeft, Down: true})
	if !handled || changed {
		t.Fatal("left arrow should jump to the start of the token")
	}
	if got := controller.State().Selection.Focus; got != 0 {
		t.Fatalf("caret after left = %d, want 0", got)
	}
	handled, changed = handleTextFieldAtomicTokenKey(controller, tokens, woxui.KeyEvent{Key: woxui.KeyArrowRight, Down: true})
	if !handled || changed {
		t.Fatal("right arrow should jump to the end of the token")
	}
	if got := controller.State().Selection.Focus; got != end {
		t.Fatalf("caret after right = %d, want token end", got)
	}
}

func TestSnapTextFieldAtomicCaretMovesToNearerEdge(t *testing.T) {
	tokens := []TextFieldTokenRange{{Start: 1, End: 20}}
	if got, ok := snapTextFieldAtomicCaret(tokens, 3); !ok || got != 1 {
		t.Fatalf("snap near start = %d %v, want 1", got, ok)
	}
	if got, ok := snapTextFieldAtomicCaret(tokens, 18); !ok || got != 20 {
		t.Fatalf("snap near end = %d %v, want 20", got, ok)
	}
	if _, ok := snapTextFieldAtomicCaret(tokens, 1); ok {
		t.Fatal("caret on the token edge should stay put")
	}
}

func TestTokenChipLabelHeightFitsInsideChip(t *testing.T) {
	if got := tokenChipLabelHeight(nil, "Notes", tokenChipHeight); got != tokenChipFontSize {
		t.Fatalf("fallback label height = %.0f, want font size", got)
	}
	if got := tokenChipLabelHeight(nil, "Notes", 8); got != 8 {
		t.Fatalf("clamped label height = %.0f, want chip height", got)
	}
}

func TestNewTokenChipRunWithIconReservesLeadingSlot(t *testing.T) {
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}}
	plain := NewTokenChipRun(0, 14, "Notes", nil, theme)
	icon := &woxui.Image{Width: 12, Height: 12}
	withIcon := NewTokenChipRunWithIcon(0, 14, "Notes", icon, nil, theme)
	if withIcon.ChipIcon != icon || withIcon.Advance != plain.Advance+tokenChipIconSize+tokenChipIconGap {
		t.Fatalf("icon chip = advance %.0f icon %#v, want %.0f extra icon slot", withIcon.Advance, withIcon.ChipIcon, tokenChipIconSize+tokenChipIconGap)
	}
	src := stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 4))
	painted, err := woxui.NewImage(src)
	if err != nil {
		t.Fatal(err)
	}
	run := NewTokenChipRunWithIcon(0, 14, "Notes", painted, nil, theme)
	displayList := &woxui.DisplayList{}
	run.Paint(displayList, woxui.Rect{Width: run.Advance, Height: tokenChipHeight})
	if displayList.ImageDrawCount() != 1 {
		t.Fatalf("icon chip image draws = %d, want 1", displayList.ImageDrawCount())
	}
}

func TestNewTokenChipRunHidesPlaceholderText(t *testing.T) {
	run := NewTokenChipRun(0, 25, "wox-plugin-creator", nil, ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}})
	if !run.HideText || run.Paint == nil || run.Advance < tokenChipMinWidth || run.Start != 0 || run.End != 25 || run.ChipLabel != "wox-plugin-creator" {
		t.Fatalf("chip run = %#v, want a painted replacement for the placeholder", run)
	}
}

func TestTokenChipHoverRevealsCloseAffordance(t *testing.T) {
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}, Error: woxui.Color{R: 200, A: 255}}
	run := NewTokenChipRun(0, 20, "query", nil, theme).WithDismissible()
	if !run.Dismissible {
		t.Fatal("query variable chips should be dismissible")
	}
	if got := withDismissibleChipHover([]TextFieldRichRun{run}, 0, nil, theme, 0); len(got) != 1 || got[0].Advance != run.Advance {
		t.Fatalf("idle hover progress should keep the chip width, got %#v", got)
	}
	mid := withDismissibleChipHover([]TextFieldRichRun{run}, 0, nil, theme, 0.5)
	if len(mid) != 1 || mid[0].Advance != run.Advance+tokenChipCloseSlot*0.5 {
		t.Fatalf("mid hover advance = %#v, want a half close slot", mid)
	}
	hovered := withDismissibleChipHover([]TextFieldRichRun{run}, 0, nil, theme, 1)
	if len(hovered) != 1 || hovered[0].Advance != run.Advance+tokenChipCloseSlot {
		t.Fatalf("hovered chip advance = %#v, want %+v extra close slot", hovered, tokenChipCloseSlot)
	}
	editable := run.WithChipEdit()
	edited := withDismissibleChipHover([]TextFieldRichRun{editable}, 0, nil, theme, 1)
	if len(edited) != 1 || edited[0].Advance != editable.Advance+tokenChipCloseSlot+tokenChipEditSlot {
		t.Fatalf("editable hovered chip advance = %#v, want edit and close slots", edited)
	}
	displayList := &woxui.DisplayList{}
	hovered[0].Paint(displayList, woxui.Rect{Width: hovered[0].Advance, Height: tokenChipHeight})
	if displayList.ImageDrawCount() == 0 {
		t.Fatal("hovered chip should paint the shared close icon")
	}
	idle := &woxui.DisplayList{}
	run.Paint(idle, woxui.Rect{Width: run.Advance, Height: tokenChipHeight})
	if idle.ImageDrawCount() != 0 {
		t.Fatal("idle chip should hide the close icon")
	}
	if got := tokenChipCloseColor(theme); got != theme.Error {
		t.Fatalf("close color = %#v, want the theme danger color", got)
	}
}

type tokenChipFontMeasurer struct{}

func (tokenChipFontMeasurer) MeasureText(string, woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: 35, Height: 15}}, nil
}

// TestTokenChipHoverKeepsLabelPosition covers font line boxes taller than their nominal size.
func TestTokenChipHoverKeepsLabelPosition(t *testing.T) {
	measurer := tokenChipFontMeasurer{}
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}}
	for _, editable := range []bool{false, true} {
		run := NewTokenChipRun(0, 20, "query", measurer, theme).WithDismissible()
		if editable {
			run = run.WithChipEdit()
		}
		for _, progress := range []float32{0, 0.25, 1, 0.5, 0} {
			hovered := withDismissibleChipHover([]TextFieldRichRun{run}, 0, measurer, theme, progress)[0]
			actual := &woxui.DisplayList{}
			hovered.Paint(actual, woxui.Rect{X: 10, Y: 20, Width: hovered.Advance, Height: 20})

			want := &woxui.DisplayList{}
			chip := woxui.Rect{X: 10, Y: 21, Width: hovered.Advance, Height: 18}
			fill := theme.TextSecondary
			fill.A = uint8(float32(fill.A) * (0.16 + 0.08*progress))
			want.FillRoundedRect(chip, tokenChipRadius, fill)
			// Hover changes only the trailing action space, never the measured label bounds.
			want.DrawText("query", woxui.Rect{X: 16, Y: 22.5, Width: 35, Height: 15}, woxui.TextStyle{Size: tokenChipFontSize}, theme.Text)
			if progress > 0 {
				if editable {
					paintTokenChipEdit(want, chip, theme, progress)
				}
				paintTokenChipClose(want, chip, theme, progress)
			}
			if err := actual.Compare(want); err != nil {
				t.Fatalf("editable=%t progress=%g: chip label moved: %v", editable, progress, err)
			}
		}
	}
}

func TestTextFieldDismissibleHitFindsCloseRegion(t *testing.T) {
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}}
	value := "{wox:parameter?name=query}"
	end := len([]rune(value))
	run := NewTokenChipRun(0, end, "query", nil, theme).WithDismissible()
	hovered := withDismissibleChipHover([]TextFieldRichRun{run}, 0, nil, theme, 1)
	state := woxui.TextEditingState{Text: value}
	style := woxui.TextStyle{Size: 13}
	lines := textFieldRichLines(state.Text, nil, style, 400, false, hovered)
	start, stop, action, ok := textFieldDismissibleHit(state, nil, style, hovered, 1, textFieldLineHeight, 0, 400, lines, false, woxui.Point{X: hovered[0].Advance - 2, Y: 10}, 1, 0)
	if !ok || action != tokenChipActionClose || start != 0 || stop != end {
		t.Fatalf("close hit = start %d end %d action %d ok %v", start, stop, action, ok)
	}
	_, _, action, ok = textFieldDismissibleHit(state, nil, style, hovered, 1, textFieldLineHeight, 0, 400, lines, false, woxui.Point{X: 4, Y: 10}, 1, 0)
	if !ok || action != tokenChipActionBody {
		t.Fatalf("chip body hit = action %d ok %v", action, ok)
	}
	idleLines := textFieldRichLines(state.Text, nil, style, 400, false, []TextFieldRichRun{run})
	_, _, action, ok = textFieldDismissibleHit(state, nil, style, []TextFieldRichRun{run}, 1, textFieldLineHeight, 0, 400, idleLines, false, woxui.Point{X: run.Advance - 2, Y: 10}, 0, 0)
	if !ok || action != tokenChipActionBody {
		t.Fatalf("unhovered chip should not treat its trailing edge as close, action %d ok %v", action, ok)
	}
	mid := withDismissibleChipHover([]TextFieldRichRun{run}, 0, nil, theme, 0.4)
	midLines := textFieldRichLines(state.Text, nil, style, 400, false, mid)
	_, _, action, ok = textFieldDismissibleHit(state, nil, style, mid, 1, textFieldLineHeight, 0, 400, midLines, false, woxui.Point{X: mid[0].Advance - 2, Y: 10}, 0.4, 0)
	if !ok || action != tokenChipActionBody {
		t.Fatalf("a still-opening close control should not dismiss, action %d ok %v", action, ok)
	}
	editable := withDismissibleChipHover([]TextFieldRichRun{run.WithChipEdit()}, 0, nil, theme, 1)
	editLines := textFieldRichLines(state.Text, nil, style, 400, false, editable)
	_, _, action, ok = textFieldDismissibleHit(state, nil, style, editable, 1, textFieldLineHeight, 0, 400, editLines, false, woxui.Point{X: editable[0].Advance - tokenChipCloseSlot - 2, Y: 10}, 1, 0)
	if !ok || action != tokenChipActionEdit {
		t.Fatalf("edit hit = action %d ok %v", action, ok)
	}
}

func TestTextFieldSoftWrapReservesDismissibleChipHoverSpace(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}}
	style := woxui.TextStyle{Size: 13}

	// Prefix "abcde" (50px) + chip (Advance 47px = 97px) + hover extra (32px = 129px).
	prefix := "abcde"
	token := "{wox:parameter?name=query}"
	value := prefix + token
	chipStart := len([]rune(prefix))
	chipEnd := len([]rune(value))
	run := NewTokenChipRun(chipStart, chipEnd, "query", measurer, theme).WithDismissible().WithChipEdit()
	criticalWidth := float32(len([]rune(prefix)))*10 + run.Advance + 10 // fits idle, clips hover

	idleLines := textFieldRichLines(value, measurer, style, criticalWidth, true, []TextFieldRichRun{run})
	if len(idleLines) != 2 || idleLines[0].text != prefix || idleLines[1].text != token {
		t.Fatalf("idle lines = %#v, want chip wrapped onto line 2 before hover", idleLines)
	}
	for _, progress := range []float32{0.5, 1.0} {
		hovered := withDismissibleChipHover([]TextFieldRichRun{run}, chipStart, measurer, theme, progress)
		hoveredLines := textFieldRichLines(value, measurer, style, criticalWidth, true, hovered)
		if len(hoveredLines) != len(idleLines) || hoveredLines[0] != idleLines[0] || hoveredLines[1] != idleLines[1] {
			t.Fatalf("progress=%g lines = %#v, want identical wrap to idle %#v", progress, hoveredLines, idleLines)
		}
	}

	// Mid-line chip with room to expand must not force trailing text to wrap 32px early.
	withTail := value + "xy"
	midWidth := float32(len([]rune(prefix)))*10 + run.Advance + tokenChipHoverExtra(run) // 50 + 47 + 32 = 129
	midLines := textFieldRichLines(withTail, measurer, style, midWidth, true, []TextFieldRichRun{run})
	// Trailing "x" fits at 50 + 47 + 10 = 107 <= 129, while "y" (117 <= 129) also fits on line 1.
	if len(midLines) != 1 || midLines[0].text != withTail {
		t.Fatalf("mid-line chip forced early wrap: %#v", midLines)
	}

	// A parameter name containing a space must never split across two lines, and a narrow line keeps a whole chip intact.
	spacedToken := "{wox:parameter?name=first name}"
	spacedValue := prefix + spacedToken
	spacedRun := NewTokenChipRun(chipStart, len([]rune(spacedValue)), "first name", measurer, theme).WithDismissible().WithChipEdit()
	spacedLines := textFieldRichLines(spacedValue, measurer, style, criticalWidth, true, []TextFieldRichRun{spacedRun})
	if len(spacedLines) != 2 || spacedLines[0].text != prefix || spacedLines[1].text != spacedToken {
		t.Fatalf("spaced token split across lines: %#v", spacedLines)
	}
	narrowLines := textFieldRichLines(spacedToken, measurer, style, 20, true, []TextFieldRichRun{NewTokenChipRun(0, len([]rune(spacedToken)), "first name", measurer, theme).WithDismissible()})
	if len(narrowLines) != 1 || narrowLines[0].text != spacedToken {
		t.Fatalf("narrow line split single atomic chip: %#v", narrowLines)
	}
}

func TestTextFieldDismissibleChipHoverDoesNotOscillateAtLineEdge(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	theme := ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 200}}
	style := woxui.TextStyle{Size: 13}
	prefix := "abcde"
	token := "{wox:parameter?name=query}"
	value := prefix + token
	chipStart := len([]rune(prefix))
	chipEnd := len([]rune(value))
	run := NewTokenChipRun(chipStart, chipEnd, "query", measurer, theme).WithDismissible().WithChipEdit()
	hovered := withDismissibleChipHover([]TextFieldRichRun{run}, chipStart, measurer, theme, 1)

	// Even if cached lines keep the chip on line 1 within a tight width, hit-testing must reuse cached lines.
	tightWidth := float32(len([]rune(prefix)))*10 + run.Advance
	cachedLines := []textFieldLine{{start: 0, end: chipEnd, text: value}}
	state := woxui.TextEditingState{Text: value}
	editPoint := woxui.Point{X: tightWidth + tokenChipEditSlot - 2, Y: 10}
	closePoint := woxui.Point{X: tightWidth + tokenChipHoverExtra(run) - 2, Y: 10}
	if _, _, action, ok := textFieldDismissibleHit(state, measurer, style, hovered, 4, textFieldLineHeight, 0, tightWidth, cachedLines, false, editPoint, 1, chipStart); !ok || action != tokenChipActionEdit {
		t.Fatalf("edit hit on cached line = action %d ok %v", action, ok)
	}
	if _, _, action, ok := textFieldDismissibleHit(state, measurer, style, hovered, 4, textFieldLineHeight, 0, tightWidth, cachedLines, false, closePoint, 1, chipStart); !ok || action != tokenChipActionClose {
		t.Fatalf("close hit on cached line = action %d ok %v", action, ok)
	}

	// End-to-end Host test: hover a dismissible chip near the right edge and step the 180ms animation.
	now := time.Unix(10, 0)
	controller := woxwidget.NewTextEditingController(value)
	padding := woxwidget.Insets{Left: 10, Top: 6, Right: 10, Bottom: 6}
	fieldWidth := float32(len([]rune(prefix)))*10 + run.Advance + 10 + padding.Left + padding.Right
	dismissed := false
	services := &chipHoverHostServices{}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID:           "edge-chip",
			Width:        fieldWidth,
			Height:       80,
			Padding:      padding,
			MaxLines:     4,
			Style:        style,
			Measurer:     measurer,
			Theme:        theme,
			Controller:   controller,
			RichRuns:     []TextFieldRichRun{run},
			AtomicTokens: []TextFieldTokenRange{{Start: chipStart, End: chipEnd}},
			OnDismissRun: func(start, end int) bool {
				dismissed = start == chipStart && end == chipEnd
				return true
			},
			OnEditRun: func(int, int) bool { return true },
		})
	})
	host.AttachServices(services)
	defer host.Dispose()
	host.SetAnimationClock(func() time.Time { return now })

	frameInfo := woxui.FrameInfo{Size: woxui.Size{Width: fieldWidth, Height: 80}, PixelSize: woxui.PixelSize{Width: int(fieldWidth), Height: 80}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frameInfo)

	// Chip wrapped to line 2: X inside the chip body, Y on line 2 (padding.Top + lineHeight + 10).
	hoverPos := woxui.Point{X: padding.Left + 12, Y: padding.Top + textFieldLineHeight + 10}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: hoverPos})
	for step := 0; step < 6; step++ {
		now = now.Add(40 * time.Millisecond)
		host.Frame(&woxui.DisplayList{}, frameInfo)
	}

	// After animation completes, moving to the revealed close region must show hand cursor without dropping hover.
	closePos := woxui.Point{X: padding.Left + hovered[0].Advance - 4, Y: padding.Top + textFieldLineHeight + 10}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: closePos})
	host.Frame(&woxui.DisplayList{}, frameInfo)
	if services.lastCursor != woxui.PointerCursorHand {
		t.Fatalf("close region cursor = %v, want hand cursor without hover oscillation", services.lastCursor)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: closePos})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: closePos})
	host.Frame(&woxui.DisplayList{}, frameInfo)
	if !dismissed {
		t.Fatal("expected clicking the revealed close region to dismiss the chip")
	}
}

type chipHoverHostServices struct {
	hotkeyRecorderHostServices
	lastCursor woxui.PointerCursor
}

func (s *chipHoverHostServices) SetPointerCursor(cursor woxui.PointerCursor) error {
	s.lastCursor = cursor
	return nil
}
