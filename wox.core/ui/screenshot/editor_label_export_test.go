package screenshot

import (
	"bytes"
	"errors"
	"image"
	"runtime"
	"strings"
	"testing"

	woxui "wox/ui/runtime"
)

// Compare the editor's actual glyphs and badge geometry with the exported crop,
// including marks that have not received a measurement frame before confirmation.
func TestScreenshotLabelExportMatchesPreview(t *testing.T) {
	frame := Size{Width: 480, Height: 256}
	selection := Rect{X: 24, Y: 16, Width: 420, Height: 218}
	for _, scales := range [][2]float32{{1, 1}, {1.25, 1}, {1.5, 1.25}, {1, 2}, {2, 1}} {
		chrome, capture := scales[0], scales[1]
		marks := []screenshotEditorAnnotation{
			{tool: screenshotEditorToolText, start: Point{X: 32.5, Y: 18.25}, fontSize: 20, text: "为什么 Wox\n\nAV 文字", color: Color{R: 255, G: 255, B: 255, A: 255}},
			{tool: screenshotEditorToolNumber, start: Point{X: 24, Y: 192}, number: 1, fontSize: 14},
			{tool: screenshotEditorToolNumber, start: Point{X: 160.5, Y: 191.25}, number: 12, fontSize: 20},
			{tool: screenshotEditorToolNumber, start: Point{X: 371, Y: 190}, number: 123, fontSize: 22},
		}
		preview := renderLabelPreview(t, append([]screenshotEditorAnnotation(nil), marks...), frame, chrome, capture)
		source := image.NewRGBA(preview.Bounds())
		exported, err := exportScreenshotSelection(source, marks, selection, frame, chrome, nil, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		assertScreenshotLabelPixels(t, preview, exported)
	}
}

// A wide, previously measured run crosses the bitmap tile boundary on a
// display with a negative origin. No glyphs may disappear at the seam.
func TestScreenshotLabelExportAcrossTiles(t *testing.T) {
	frame := Size{Width: 3200, Height: 96}
	selection := Rect{X: 11, Y: 5, Width: 3000, Height: 70}
	marks := []screenshotEditorAnnotation{{tool: screenshotEditorToolText, start: Point{X: 20, Y: 12}, fontSize: 24, text: strings.Repeat("Wi测试 ", 64)}}
	preview := renderLabelPreview(t, marks, frame, 1, 1)
	origin := image.Pt(-3200, -96)
	source := image.NewRGBA(preview.Bounds().Add(origin))
	output, err := renderScreenshotEditorAnnotations(source, marks, selection, frame, 1)
	if err != nil {
		t.Fatal(err)
	}
	preview.Rect = source.Rect
	assertScreenshotLabelPixels(t, preview, output)
}

// The second composite excludes highlighter ink but must retain the same labels.
func TestScreenshotLabelHighlighterUnderlay(t *testing.T) {
	frame := Size{Width: 240, Height: 120}
	selection := Rect{Width: frame.Width, Height: frame.Height}
	source := image.NewRGBA(image.Rect(0, 0, 240, 120))
	marks := []screenshotEditorAnnotation{
		{tool: screenshotEditorToolHighlighter, points: []Point{{X: 10, Y: 35}, {X: 220, Y: 35}}, strokeRadius: 12},
		{tool: screenshotEditorToolText, start: Point{X: 12, Y: 20}, text: "Label", fontSize: 24},
		{tool: screenshotEditorToolNumber, start: Point{X: 150, Y: 35}, number: 23},
	}
	_, clean, err := compositeScreenshotEditorAnnotations(source, marks, selection, frame, 1)
	if err != nil {
		t.Fatal(err)
	}
	labels, err := renderScreenshotEditorAnnotations(source, marks[1:], selection, frame, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(clean.(*image.RGBA).Pix, labels.Pix) {
		t.Fatal("highlighter changed the clean label underlay")
	}
}

// renderLabelPreview runs the same measurement pass as the editor before drawing.
func renderLabelPreview(t *testing.T, marks []screenshotEditorAnnotation, frame Size, chrome, capture float32) *image.RGBA {
	t.Helper()
	width, height := int(frame.Width*capture), int(frame.Height*capture)
	return renderScreenshotPreview(t, width, height, capture, func(window *Window, list *DisplayList) {
		for i := range marks {
			marks[i].measureLabel(window, chrome)
		}
		drawScreenshotEditorAnnotations(list, window, marks, nil, frame, chrome)
	})
}

// Native bitmap tests need a running display on GTK.
func renderScreenshotPreview(t *testing.T, width, height int, scale float32, paint func(*Window, *DisplayList)) *image.RGBA {
	t.Helper()
	preview, err := woxui.RenderOffscreen(width, height, scale, paint)
	if err != nil {
		noGTK := runtime.GOOS == "linux" && (strings.Contains(err.Error(), "GTK runtime is not running") || strings.Contains(err.Error(), "requires a display"))
		if errors.Is(err, woxui.ErrPlatformUnsupported) || noGTK {
			t.Skipf("native preview unavailable: %v", err)
		}
		t.Fatal(err)
	}
	return preview
}

// Native antialiasing and draw.Over can round premultiplied coverage differently
// by one 8-bit step when two label edges overlap.
func assertScreenshotLabelPixels(t *testing.T, preview, exported *image.RGBA) {
	t.Helper()
	for y := exported.Rect.Min.Y; y < exported.Rect.Max.Y; y++ {
		for x := exported.Rect.Min.X; x < exported.Rect.Max.X; x++ {
			i, j := preview.PixOffset(x, y), exported.PixOffset(x, y)
			for channel := 0; channel < 4; channel++ {
				delta := int(preview.Pix[i+channel]) - int(exported.Pix[j+channel])
				if delta < -1 || delta > 1 {
					t.Fatalf("label mismatch at (%d,%d): preview %v, export %v", x, y, preview.RGBAAt(x, y), exported.RGBAAt(x, y))
				}
			}
		}
	}
}
