package screenshot

import "wox/common/icons"

// screenshotEditorToolbarGripSlot is the narrow leading strip reserved for the drag handle.
// It is narrower than a tool slot so the affordance stays secondary to the actions.
const screenshotEditorToolbarGripSlot = 12
const screenshotToolbarGripWidth = 16 + screenshotEditorToolbarGripSlot

const (
	screenshotToolbarGroupGap    = 12
	screenshotToolbarHeight      = 48
	screenshotEditPadding        = 8
	screenshotColorSlot          = 28
	screenshotSizeSlot           = 32
	screenshotDeleteSlot         = 40
	screenshotFontValueSlot      = 44
	screenshotFontSliderWidth    = 116
	screenshotFontSliderMinWidth = 68
	screenshotEditRowStep        = 40
)

var (
	screenshotToolbarSurface  = Color{R: 28, G: 28, B: 30, A: 255}
	screenshotToolbarHover    = Color{R: 55, G: 55, B: 57, A: 255}
	screenshotToolbarHoverInk = Color{R: 255, G: 255, B: 255, A: 255}
	screenshotToolbarSelected = Color{R: 41, G: 255, B: 114, A: 40}
)

// Keep both levels legible on dark captures without tinting the image beneath them.
func drawScreenshotToolbarSurface(list *DisplayList, rect Rect, scale float32) {
	list.FillRoundedRect(rect, 12*scale, screenshotToolbarSurface)
	list.StrokeRoundedRect(rect, 12*scale, scale, Color{R: 255, G: 255, B: 255, A: 25})
}

func drawScreenshotToolbarDivider(list *DisplayList, x, centerY, scale float32) {
	list.FillRect(Rect{X: x, Y: centerY - 10*scale, Width: scale, Height: 20 * scale}, Color{R: 255, G: 255, B: 255, A: 48})
}

// Keep the visual feedback inset from adjacent targets without changing their hit boxes.
func drawScreenshotToolbarButton(list *DisplayList, slot Rect, scale float32, selected, hovered bool) {
	if !selected && !hovered {
		return
	}
	tile := screenshotEditorToolbarIconRect(slot, min(slot.Width, slot.Height)/scale-4, scale)
	// Keep the active tool green even while the pointer is still over it.
	background := screenshotToolbarHover
	if selected {
		background = screenshotToolbarSelected
	}
	list.FillRoundedRect(tile, 8*scale, background)
}

// screenshotEditorToolbarFrame avoids monitor gaps by using the display containing most of the selection.
// Display candidates already use the same editor coordinates as the selection.
func screenshotEditorToolbarFrame(selection, fallback Rect, displays []Rect) Rect {
	frame := fallback
	var largestArea float32
	for _, display := range displays {
		width := max(float32(0), min(selection.X+selection.Width, display.X+display.Width)-max(selection.X, display.X))
		height := max(float32(0), min(selection.Y+selection.Height, display.Y+display.Height)-max(selection.Y, display.Y))
		if area := width * height; area > largestArea {
			frame, largestArea = display, area
		}
	}
	return frame
}

// screenshotEditorToolbarLayout wraps complete button slots on narrow or scaled displays without shrinking hit targets.
func screenshotEditorToolbarLayout(frameWidth, scale float32, hideTools, recording, scrolling, background bool, extraCount int) (Size, []Rect) {
	const (
		buttonSize  = 40
		buttonInset = 4
		edgePadding = 16
		rowHeight   = screenshotToolbarHeight
	)
	buttonCount := extraCount + 3 // Cancel, save, and confirm.
	if !hideTools {
		buttonCount += int(screenshotEditorToolCount-1) + 3 // Annotation tools, undo, cursor, and pin.
		if scrolling {
			buttonCount++
		}
		if background {
			buttonCount++
		}
		if recording {
			buttonCount++
		}
	}
	contentLeft := float32(edgePadding + screenshotEditorToolbarGripSlot + buttonInset)
	width := contentLeft + float32(buttonCount*buttonSize) + edgePadding + buttonInset
	// Group the annotation tools with undo, then capture options, then the final actions.
	optionsStart := int(screenshotEditorToolCount-1) + 1 // Undo follows the annotation tools.
	actionsStart := buttonCount - 3
	if !hideTools {
		width += screenshotToolbarGroupGap
	}
	if actionsStart > 0 {
		width += screenshotToolbarGroupGap
	}
	scale = max(float32(1), scale)
	width = min(width, max(float32(80)+screenshotEditorToolbarGripSlot, frameWidth/scale-48))
	left, top := contentLeft, float32(0)
	buttons := make([]Rect, 0, buttonCount)
	for index := 0; index < buttonCount; index++ {
		if (!hideTools && index == optionsStart) || (index > 0 && index == actionsStart) {
			left += screenshotToolbarGroupGap
			// Move the final actions together if they fit on a fresh row.
			if index == actionsStart && left+3*buttonSize > width-edgePadding && contentLeft+3*buttonSize <= width-edgePadding {
				left, top = contentLeft, top+rowHeight
			}
		}
		if left+buttonSize > width-edgePadding {
			left, top = contentLeft, top+rowHeight
		}
		buttons = append(buttons, Rect{X: left * scale, Y: (top + buttonInset) * scale, Width: buttonSize * scale, Height: buttonSize * scale})
		left += buttonSize
	}
	return Size{Width: width * scale, Height: (top + rowHeight) * scale}, buttons
}

// screenshotEditorToolbarGripRect is the leading drag target, ending where the first tool begins.
func screenshotEditorToolbarGripRect(toolbar Rect, scale float32) Rect {
	if toolbar.Width <= 0 || toolbar.Height <= 0 {
		return Rect{}
	}
	scale = max(float32(1), scale)
	return Rect{
		X: toolbar.X, Y: toolbar.Y,
		Width: screenshotToolbarGripWidth * scale, Height: min(screenshotToolbarHeight*scale, toolbar.Height),
	}
}

// Both floating toolbars use the same small, muted drag handle.
func drawScreenshotToolbarGrip(list *DisplayList, grip Rect, scale float32) {
	if grip.Width > 0 {
		drawScreenshotEditorToolbarIconSized(list, icons.ControlGripDots, grip, Color{R: 255, G: 255, B: 255, A: 153}, scale, 16)
	}
}

// clampScreenshotEditorToolbarOrigin keeps a user-dragged toolbar inside the frame.
func clampScreenshotEditorToolbarOrigin(origin Point, width, height float32, frame Size, uiScale float32) Point {
	inset := 8 * max(float32(1), uiScale)
	return Point{
		X: min(max(origin.X, inset), max(inset, frame.Width-width-inset)),
		Y: min(max(origin.Y, inset), max(inset, frame.Height-height-inset)),
	}
}

// screenshotEditorEditBarSize keeps the palette intact and wraps properties as one group.
// A selected mark reserves a separate delete target on the last row.
func screenshotEditorEditBarSize(frameWidth float32, tool screenshotEditorTool, selected bool, scale float32) (width, height float32, wrap bool) {
	scale = max(float32(1), scale)
	paletteWidth := float32(len(screenshotEditorPalette) * screenshotColorSlot)
	sizesWidth := float32(len(screenshotEditorMosaicRadii) * screenshotSizeSlot)
	var properties, compressible float32
	switch tool {
	case screenshotEditorToolEraser, screenshotEditorToolMosaic:
		paletteWidth = 0
		properties = sizesWidth
	case screenshotEditorToolHighlighter, screenshotEditorToolBrush:
		properties = sizesWidth
	case screenshotEditorToolNumber, screenshotEditorToolText:
		properties = screenshotFontSliderWidth + screenshotFontValueSlot
		compressible = screenshotFontSliderWidth - screenshotFontSliderMinWidth
	}
	width = 2*screenshotEditPadding + paletteWidth + properties
	if paletteWidth > 0 && properties > 0 {
		width += screenshotToolbarGroupGap
	}
	if selected {
		width += screenshotToolbarGroupGap + screenshotDeleteSlot
	}
	available := max(float32(2*screenshotEditPadding+len(screenshotEditorPalette)*screenshotColorSlot), frameWidth/scale-48)
	height = screenshotToolbarHeight
	if width > available {
		shortfall := width - available
		width = available
		// The slider can shorten before it needs its own row.
		if shortfall > compressible {
			height += screenshotEditRowStep
			lastRow := properties
			if selected {
				lastRow += screenshotDeleteSlot + screenshotToolbarGroupGap
			}
			width = min(width, 2*screenshotEditPadding+max(paletteWidth, lastRow))
			wrap = true
		}
	}
	return width * scale, height * scale, wrap
}

// placeScreenshotToolbarHint prefers the outside of the toolbar stack. If space
// runs out, protect the controls first, even when the hint must cross the crop.
func placeScreenshotToolbarHint(hint, toolbar, editBar, display, selection Rect, scale float32) Rect {
	gap := 8 * scale
	hint.Width = min(hint.Width, display.Width-2*gap)
	hint.X = max(display.X+gap, min(hint.X, display.X+display.Width-gap-hint.Width))
	above := toolbar.Y - gap - hint.Height
	below := toolbar.Y + toolbar.Height + gap
	if editBar.Width > 0 && hint.X < editBar.X+editBar.Width && hint.X+hint.Width > editBar.X {
		above = min(above, editBar.Y-gap-hint.Height)
		below = max(below, editBar.Y+editBar.Height+gap)
	}
	preferBelow := toolbar.Y >= selection.Y+selection.Height
	fitsAbove := above >= display.Y+gap
	fitsBelow := below+hint.Height <= display.Y+display.Height-gap
	if fitsBelow && (preferBelow || !fitsAbove) {
		hint.Y = below
	} else if fitsAbove {
		hint.Y = above
	} else {
		hint.Y = max(display.Y+gap, min(hint.Y, display.Y+display.Height-gap-hint.Height))
	}
	return hint
}
