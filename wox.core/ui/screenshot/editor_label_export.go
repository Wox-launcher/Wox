package screenshot

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"math"

	woxui "wox/ui/runtime"
	"wox/util"
)

// paintScreenshotEditorLabel replays the preview on transparent source-pixel tiles.
// Render each tile once so the highlighter's clean underlay gets the same glyphs.
func paintScreenshotEditorLabel(output, clean *image.RGBA, mark screenshotEditorAnnotation, origin image.Point, uiScale, scaleX, scaleY float32) {
	// Map the anchor independently on each axis, keeping glyphs and badges undistorted.
	scale := scaleY
	if mark.tool == screenshotEditorToolNumber {
		scale = min(scaleX, scaleY)
	}
	x := float32(origin.X) + mark.start.X*scaleX
	y := float32(origin.Y) + mark.start.Y*scaleY
	// Fallback glyphs can extend past the logical text box. Circles only
	// need a small antialiasing margin.
	bounds := screenshotEditorAnnotationBounds(mark, uiScale)
	left := x + (bounds.X-mark.start.X)*scale
	top := y + (bounds.Y-mark.start.Y)*scale
	right := left + bounds.Width*scale
	bottom := top + bounds.Height*scale
	padding := float32(2)
	if mark.tool == screenshotEditorToolText {
		fontSize := screenshotEditorAnnotationRenderedFontSize(mark, uiScale)
		padding = fontSize * scale
		if !mark.hasLabelMetrics(fontSize) {
			// A just-committed run can be wider than its estimated advances.
			right = float32(output.Bounds().Max.X)
		}
	}
	area := image.Rect(
		int(math.Floor(float64(left-padding))), int(math.Floor(float64(top-padding))),
		int(math.Ceil(float64(right+padding))), int(math.Ceil(float64(bottom+padding))),
	).Intersect(output.Bounds())

	// Bound temporary memory on large desktops. RenderOffscreen accepts at most
	// 4x, so apply any remaining magnification to the logical label size.
	const tileSize = 2048
	rasterScale := min(scale, float32(4))
	labelScale := uiScale * (scale / rasterScale)
	for ty := area.Min.Y; ty < area.Max.Y; ty += tileSize {
		for tx := area.Min.X; tx < area.Max.X; tx += tileSize {
			tile := image.Rect(tx, ty, min(tx+tileSize, area.Max.X), min(ty+tileSize, area.Max.Y))
			local := mark
			local.start = Point{X: (x - float32(tx)) / rasterScale, Y: (y - float32(ty)) / rasterScale}
			layer := renderScreenshotEditorLabelTile(local, tile.Size(), labelScale, rasterScale)
			draw.Draw(output, tile, layer, image.Point{}, draw.Over)
			if clean != nil {
				draw.Draw(clean, tile, layer, image.Point{}, draw.Over)
			}
		}
	}
}

// renderScreenshotEditorLabelTile uses the same platform font and baseline as
// the window. The existing OpenType path remains available without a display.
func renderScreenshotEditorLabelTile(mark screenshotEditorAnnotation, size image.Point, uiScale, rasterScale float32) *image.RGBA {
	layer, err := woxui.RenderOffscreen(size.X, size.Y, rasterScale, func(window *Window, list *DisplayList) {
		mark.measureLabel(window, uiScale)
		drawScreenshotEditorAnnotations(list, window, []screenshotEditorAnnotation{mark}, nil, Size{}, uiScale)
	})
	if err == nil {
		return layer
	}
	util.GetLogger().Warn(context.Background(), "screenshot label rendering fell back to OpenType: "+err.Error())
	layer = image.NewRGBA(image.Rectangle{Max: size})
	ink := screenshotEditorAnnotationDrawColor(mark)
	fill := color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: ink.A}
	if mark.tool == screenshotEditorToolNumber {
		drawScreenshotEditorPixelNumber(layer, layer.Bounds(), mark, uiScale, rasterScale, rasterScale, fill)
	} else {
		position := screenshotEditorScalePoint(mark.start, rasterScale, rasterScale)
		fontSize := screenshotEditorAnnotationRenderedFontSize(mark, uiScale) * rasterScale
		drawScreenshotEditorPixelText(layer, layer.Bounds(), mark.text, position, fontSize, fill)
	}
	return layer
}
