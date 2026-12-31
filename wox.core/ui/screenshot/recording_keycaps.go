package screenshot

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"golang.org/x/image/vector"
)

const (
	recordingKeycapLimit    = 6
	recordingKeycapFadeIn   = 150 * time.Millisecond
	recordingKeycapFadeOut  = 180 * time.Millisecond
	recordingKeycapLifetime = 1650 * time.Millisecond
	recordingKeycapHeight   = 32
	recordingKeycapRadius   = 7
	recordingKeycapGap      = 5
)

type recordingKeycap struct {
	label                 string
	appearedAt, expiresAt time.Time
}

func (state *recordingToolbarState) pushRecordingKeycap(label string) {
	state.pushRecordingKeycapAt(label, time.Now())
}

// Retiring keys no longer participate in chord matching but keep animating as the row advances.
func (state *recordingToolbarState) pushRecordingKeycapAt(label string, now time.Time) {
	if label == "" {
		return
	}
	state.pruneRecordingKeycaps(now)
	if len(state.keycaps) == recordingKeycapLimit {
		oldest := state.keycaps[0]
		if end := now.Add(recordingKeycapFadeOut); end.Before(oldest.expiresAt) {
			oldest.expiresAt = end
		}
		state.departingKeycaps = append(state.departingKeycaps, oldest)
		if len(state.departingKeycaps) > recordingKeycapLimit {
			state.departingKeycaps = slices.Delete(state.departingKeycaps, 0, 1)
		}
		state.keycaps = slices.Delete(state.keycaps, 0, 1)
	}
	state.keycaps = append(state.keycaps, recordingKeycap{label: label, appearedAt: now, expiresAt: now.Add(recordingKeycapLifetime)})
}

// A completed chord can extend the lifetime of an earlier hint.
func (state *recordingToolbarState) pruneRecordingKeycaps(now time.Time) {
	expired := func(key recordingKeycap) bool { return !now.Before(key.expiresAt) }
	state.keycaps = slices.DeleteFunc(state.keycaps, expired)
	state.departingKeycaps = slices.DeleteFunc(state.departingKeycaps, expired)
}

// Called under the toolbar lock. Native drawing happens after releasing it.
func (state *recordingToolbarState) recordingKeycapsAt(now time.Time) []recordingKeycap {
	state.pruneRecordingKeycaps(now)
	snapshot := make([]recordingKeycap, 0, len(state.departingKeycaps)+len(state.keycaps))
	snapshot = append(snapshot, state.departingKeycaps...)
	return append(snapshot, state.keycaps...)
}

// Keep raw chord names for event merging and apply platform symbols only at paint time.
func recordingKeycapText(raw string) string {
	labels := woxcomponent.FormatHotkeyLabels(raw)
	if strings.HasSuffix(raw, "+") {
		labels = append(labels, "+")
	}
	return woxcomponent.HotkeyDisplayText(labels)
}

func recordingKeycapEase(elapsed, duration time.Duration) float32 {
	t := max(float32(0), min(float32(1), float32(elapsed)/float32(duration)))
	return t * t * (3 - 2*t)
}

type recordingKeycapPlacement struct {
	label   string
	rect    Rect
	opacity float32
}

// Animate the row center, not the distance between adjacent keys. The left edge
// recedes as older keys fade and the right edge expands as new keys appear.
func layoutRecordingKeycaps(selection Rect, keys []recordingKeycap, now time.Time, scale float32, width func(string) float32) []recordingKeycapPlacement {
	gap := recordingKeycapGap * scale
	var row []recordingKeycapPlacement
	var total, shift, nextShift float32
	top := max(float32(0), selection.Height-(recordingKeycapHeight+16)*scale)
	for i := len(keys) - 1; i >= 0; i-- {
		key := keys[i]
		if !now.Before(key.expiresAt) || now.Before(key.appearedAt) {
			continue
		}
		label := key.label
		w := width(label)
		if len(row) > 0 && total+w > selection.Width {
			break
		}
		enter := recordingKeycapEase(now.Sub(key.appearedAt), recordingKeycapFadeIn)
		leave := recordingKeycapEase(key.expiresAt.Sub(now), recordingKeycapFadeOut)
		opacity := enter * leave
		if len(row) > 0 {
			shift += nextShift - (1-leave)*(w+gap)/2
		}
		nextShift = (1 - enter) * (w + gap) / 2
		row = append(row, recordingKeycapPlacement{label: label, rect: Rect{Y: selection.Y + top + 3*scale*(1-opacity), Width: w, Height: recordingKeycapHeight * scale}, opacity: opacity})
		total += w + gap
	}
	right := selection.X + (selection.Width+total-gap)/2 + shift
	for i := range row {
		row[i].rect.X = right - row[i].rect.Width
		right = row[i].rect.X - gap
	}
	return row
}

func recordingKeycapWidth(win *Window, label string, scale float32) float32 {
	style := TextStyle{Size: 14 * scale, Weight: woxui.FontWeightMedium}
	return max(recordingKeycapHeight*scale, screenshotEditorMeasuredTextWidth(win, label, style)+20*scale)
}

// Countdown and encoded tiles use the same native text metrics and keycap chrome.
func paintRecordingKeycap(win *Window, list *DisplayList, r Rect, label string, scale float32) {
	shadow := r
	shadow.Y += 1.5 * scale
	list.FillRoundedRect(shadow, recordingKeycapRadius*scale, Color{A: 40})
	list.FillRoundedRect(r, recordingKeycapRadius*scale, Color{R: 44, G: 44, B: 46, A: 238})
	list.StrokeRoundedRect(r, recordingKeycapRadius*scale, scale, Color{R: 255, G: 255, B: 255, A: 51})
	woxwidget.PaintStateless(win, woxwidget.TextBlock{
		Value: label, Width: r.Width, Height: r.Height, LineHeight: r.Height, MaxLines: 1, Centered: true, AlignmentY: 0.5,
		Style: TextStyle{Size: 14 * scale, Weight: woxui.FontWeightMedium}, Color: Color{R: 255, G: 255, B: 255, A: 255},
	}, list, r)
}

// Apply opacity to the entire key so its border, glyph and shadow fade together.
func (state *recordingToolbarState) drawKeycaps(list *DisplayList, selection Rect, keys []recordingKeycap, now time.Time, scale float32) {
	row := layoutRecordingKeycaps(selection, keys, now, scale, func(label string) float32 {
		return recordingKeycapWidth(state.overlay, recordingKeycapText(label), scale)
	})
	// Align to the same physical origin as the encoder's integer tile blit.
	rasterScale := max(float32(1), list.RasterScale)
	list.PushClipRect(selection)
	for _, key := range row {
		key.rect.X = float32(math.Round(float64(key.rect.X*rasterScale))) / rasterScale
		key.rect.Y = float32(math.Round(float64(key.rect.Y*rasterScale))) / rasterScale
		bounds := key.rect
		bounds.Height += 2 * scale
		if key.opacity < 1 {
			list.BeginOpacity(bounds, key.opacity)
		}
		paintRecordingKeycap(state.overlay, list, key.rect, recordingKeycapText(key.label), scale)
		if key.opacity < 1 {
			list.EndOpacity(bounds, key.opacity)
		}
	}
	list.PopClipRect()
}

// Only the serial capture loop owns this cache. Discard tiles when their key
// disappears so a take never accumulates a history of the user's input.
type recordingKeycapCache struct {
	scale, rasterScale float32
	tiles              map[string]*image.RGBA
}

// Composite just the small keycap tiles into the encoder's BGR0 crop.
func (cache *recordingKeycapCache) renderPixels(target *image.RGBA, clip image.Rectangle, keys []recordingKeycap, now time.Time, uiScale, captureScale float32) {
	if target == nil || len(keys) == 0 {
		cache.tiles = nil
		return
	}
	// Retina scales the bitmap, whereas physical-coordinate desktops enlarge the chrome.
	scale := uiScale * captureScale
	rasterScale := min(captureScale, float32(4))
	if cache.scale != scale || cache.rasterScale != rasterScale || cache.tiles == nil {
		cache.scale, cache.rasterScale = scale, rasterScale
		cache.tiles = make(map[string]*image.RGBA)
	}
	area := Rect{X: float32(clip.Min.X), Y: float32(clip.Min.Y), Width: float32(clip.Dx()), Height: float32(clip.Dy())}
	row := layoutRecordingKeycaps(area, keys, now, scale, func(label string) float32 {
		if cache.tiles[label] == nil {
			cache.tiles[label] = renderRecordingKeycapTile(recordingKeycapText(label), scale, rasterScale)
		}
		return float32(cache.tiles[label].Bounds().Dx())
	})
	for label := range cache.tiles {
		if !slices.ContainsFunc(keys, func(key recordingKeycap) bool {
			return key.label == label && now.Before(key.expiresAt)
		}) {
			delete(cache.tiles, label)
		}
	}
	for _, key := range row {
		tile := cache.tiles[key.label]
		origin := image.Pt(int(math.Round(float64(key.rect.X))), int(math.Round(float64(key.rect.Y))))
		dst := tile.Bounds().Add(origin).Intersect(clip)
		var mask image.Image
		if key.opacity < 1 {
			mask = image.NewUniform(color.Alpha{A: uint8(math.Round(float64(key.opacity * 255)))})
		}
		draw.DrawMask(target, dst, tile, dst.Min.Sub(origin), mask, image.Point{}, draw.Over)
	}
}

// Reserve enough space to measure and paint in a single native call, then trim
// the tile to its measured width before reusing it across video frames.
func renderRecordingKeycapTile(label string, scale, rasterScale float32) *image.RGBA {
	logicalScale := scale / rasterScale
	maxWidth := int(math.Ceil(float64(min(512, 32+utf8.RuneCountInString(label)*18)) * float64(scale)))
	height := int(math.Ceil(float64((recordingKeycapHeight + 2) * scale)))
	var width int
	tile, err := woxui.RenderOffscreen(maxWidth, height, rasterScale, func(win *Window, list *DisplayList) {
		w := recordingKeycapWidth(win, label, logicalScale)
		width = min(maxWidth, int(math.Ceil(float64(w*rasterScale))))
		paintRecordingKeycap(win, list, Rect{Width: w, Height: recordingKeycapHeight * logicalScale}, label, logicalScale)
	})
	if err != nil {
		tile = recordingKeycapFallback(label, scale)
		width = tile.Bounds().Dx()
	}
	tile = tile.SubImage(image.Rect(0, 0, width, height)).(*image.RGBA)
	swapRecordingFrameRedBlue(tile)
	return tile
}

// Headless sessions may lack a GTK display. Keep recording even when native
// text cannot be rasterized, using the editor's OpenType fallback.
func recordingKeycapFallback(label string, scale float32) *image.RGBA {
	r := Rect{Width: recordingKeycapWidth(nil, label, scale), Height: recordingKeycapHeight * scale}
	tile := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(float64(r.Width))), int(math.Ceil(float64(r.Height+2*scale)))))
	radius := recordingKeycapRadius * scale
	raster := vector.NewRasterizer(tile.Bounds().Dx(), tile.Bounds().Dy())
	screenshotEditorRectRasterPath(raster, r, radius, 1, 1, image.Point{}, false)
	raster.Draw(tile, tile.Bounds(), image.NewUniform(color.NRGBA{R: 44, G: 44, B: 46, A: 238}), image.Point{})
	drawScreenshotEditorPixelRect(tile, tile.Bounds(), screenshotEditorAnnotation{rect: r, cornerRadius: radius}, scale, 1, 1, color.RGBA{R: 51, G: 51, B: 51, A: 51})
	drawScreenshotEditorPixelCenteredTextWithFont(tile, tile.Bounds(), label, image.Pt(int(r.Width/2), int(r.Height/2)), 14*scale, color.RGBA{255, 255, 255, 255}, recordingKeycapExportFont())
	return tile
}
