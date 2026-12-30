//go:build darwin

package window

import (
	"image"
	"math"
	"testing"

	"wox/ui/runtime/internal/graphics"
)

// Only the leading artwork belongs behind the raster. Keep opacity groups,
// non-window clips and later images in their original paint order.
func TestDarwinImageLayerPrefix(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 64, 64))
	art, err := graphics.NewSupersampledRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := graphics.NewSupersampledFrameRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	icon, err := NewImageFromPackedRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	d := &DisplayList{layerCompositor: true, compositorSize: Size{Width: 160, Height: 80}}
	d.TrackAnimationDamage()
	box := Rect{Width: 32, Height: 32}
	d.PushClipRect(Rect{Width: 160, Height: 80})
	d.DrawImage(art, box)
	d.PushTransform(RotationTransform(.03))
	d.DrawImage(art, box)
	d.DrawImage(frame, box)
	d.DrawImage(art, box)
	d.PopTransform()
	d.PopClipRect()
	if end := darwinImageLayerEnd(d); end != 3 {
		t.Fatalf("prefix ended at %d", end)
	}
	for name, change := range map[string]func(*DisplayList){
		"offscreen":  func(d *DisplayList) { d.layerCompositor = false },
		"opaque":     func(d *DisplayList) { d.clearColor.A = 255 },
		"clip":       func(d *DisplayList) { d.commands[0].rect.Width-- },
		"icon":       func(d *DisplayList) { d.commands[1].image = icon },
		"static":     func(d *DisplayList) { d.commands[2].transformed = false },
		"rounded":    func(d *DisplayList) { d.commands[2].radius = 1 },
		"atlas":      func(d *DisplayList) { d.commands[2].imageSource = box },
		"geometry":   func(d *DisplayList) { d.commands[2].rect.X = float32(math.NaN()) },
		"opacity":    func(d *DisplayList) { d.commands[2].kind = displayCommandBeginOpacity },
		"readback":   func(d *DisplayList) { d.commands[4].kind = displayCommandFloatingMaterial },
		"erase":      func(d *DisplayList) { d.commands[4].kind = displayCommandClearRect },
		"scene":      func(d *DisplayList) { d.layers = []layerPresentation{{}} },
		"incomplete": func(d *DisplayList) { d.damage = box },
	} {
		next := *d
		next.commands = append([]displayCommand(nil), d.commands...)
		change(&next)
		if darwinImageLayerEnd(&next) != 0 {
			t.Errorf("%s requires raster drawing", name)
		}
	}
	large, err := graphics.NewSupersampledRGBA(image.NewRGBA(image.Rect(0, 0, 256, 256)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		art  *Image
		want int
	}{{art, 12}, {large, 4}} {
		list := &DisplayList{layerCompositor: true, compositorSize: d.compositorSize}
		list.TrackAnimationDamage()
		list.PushTransform(RotationTransform(.03))
		for range 16 {
			list.DrawImage(tc.art, box)
		}
		list.PopTransform()
		if end := darwinImageLayerEnd(list); end != tc.want {
			t.Fatalf("expected %d layers for %d px artwork, got %d", tc.want, tc.art.Width, end)
		}
	}
	if step := testDarwinLayerPoses(); step != 0 {
		t.Fatalf("native layer geometry or reuse failed at step %d", step)
	}
}

// A moving layer still submits when the raster is unchanged. An animated
// opacity group on top must only damage its own physical footprint.
func TestDarwinImageLayerDamage(t *testing.T) {
	art, err := graphics.NewSupersampledRGBA(image.NewRGBA(image.Rect(0, 0, 64, 64)))
	if err != nil {
		t.Fatal(err)
	}
	for _, scale := range []float32{1, 1.5, 2} {
		makeFrame := func(angle, alpha float32) *darwinRenderFrame {
			size := Size{Width: 160, Height: 80}
			d := &DisplayList{layerCompositor: true, compositorSize: size, RasterScale: scale}
			d.TrackAnimationDamage()
			d.PushTransform(RotationTransform(angle))
			d.DrawImage(art, Rect{Width: 32, Height: 32})
			d.PopTransform()
			box := Rect{X: 110, Y: 8, Width: 16, Height: 20}
			d.BeginOpacity(box, alpha)
			d.FillRect(box, Color{A: 255})
			d.EndOpacity(box, alpha)
			return &darwinRenderFrame{frame: FrameInfo{Size: size, Scale: scale}, displayList: d, imageLayerEnd: darwinImageLayerEnd(d)}
		}
		a, b, c := makeFrame(.01, .5), makeFrame(.02, .5), makeFrame(.03, .8)
		if r := b.damageRegions(a); r == nil || r.unchanged == 0 {
			t.Fatalf("layer-only change damaged raster at %g", scale)
		}
		if r := c.damageRegions(b); r == nil || r.count != 1 || r.rects[0].x < 108 || r.rects[0].width > 20.01 {
			t.Fatalf("lost local opacity damage at %g: %+v", scale, r)
		}
		flat := makeFrame(0, .8)
		if c.damageRegions(flat) != nil || flat.damageRegions(c) != nil {
			t.Fatal("plane change retained stale pixels")
		}
	}
}
