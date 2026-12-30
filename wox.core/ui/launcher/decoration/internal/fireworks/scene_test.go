package fireworks

import (
	"image"
	"image/color"
	"testing"

	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

// A short viewport must reveal the bottom half without compressing the top.
func TestSceneryClipsAboveViewport(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := range 6 {
		for x := range 12 {
			pixels.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			pixels.SetRGBA(x, y+6, color.RGBA{B: 255, A: 255})
		}
	}
	texture, err := ui.NewImageFromPackedRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	size := ui.Size{Width: 8, Height: 4}
	doc, err := woxview.NewDecoration(Scenery(texture, size, 8))
	if err != nil {
		t.Fatal(err)
	}
	painter := woxview.NewDecorationPainter(nil, nil)
	defer painter.Close()
	var list ui.DisplayList
	painter.Paint(doc, woxview.BuildProps{DisplayScale: 1.5}, &list, ui.Rect{Width: 8, Height: 4}, 0, 0, 1)
	renderer, _ := ui.NewSoftwareRenderer(8, 4)
	if err := renderer.Render(&list); err != nil {
		t.Fatal(err)
	}
	if pixel := renderer.RGBA().RGBAAt(3, 1); pixel.B < 200 || pixel.R > 0 {
		t.Fatalf("top half leaked into visible scenery: %v", pixel)
	}
}
