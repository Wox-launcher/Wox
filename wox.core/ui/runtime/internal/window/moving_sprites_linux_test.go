//go:build linux

package window

import (
	"image"
	"image/color"
	"testing"
	"time"
)

// Exercise actual GL instance uploads, source sampling and retained compositing.
// The fixture explicitly enables GL in Mesa software CI contexts too.
func TestLinuxRetainedSpritePlanes(t *testing.T) {
	target, skip, err := newLinuxOffscreenTarget(32, 32)
	if skip {
		t.Skip("requires a GTK display or Xvfb")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer target.destroy()
	atlasPixels := image.NewRGBA(image.Rect(0, 0, 2, 1))
	red, green, blue, base := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}, color.RGBA{17, 29, 33, 255}
	atlasPixels.SetRGBA(0, 0, red)
	atlasPixels.SetRGBA(1, 0, green)
	atlas, err := NewImageFromPackedRGBA(atlasPixels)
	if err != nil {
		t.Fatal(err)
	}
	d := &DisplayList{compositorSize: Size{Width: 16, Height: 16}, RasterScale: 2}
	bounds := Rect{Width: 16, Height: 16}
	d.FillRect(bounds, Color{R: 17, G: 29, B: 33, A: 255})
	plane := func(kind SpritePlane, sourceX, startX float32) {
		s := SpriteTranslation{Plane: kind, Duration: time.Second, SampledAt: time.Now(), Delta: Point{Y: 8}}
		src := Rect{X: sourceX, Width: 1, Height: 1}
		items := []AtlasSprite{{Source: src, Destination: Rect{X: startX, Y: 1, Width: 2, Height: 2}}, {Source: src, Destination: Rect{X: 8, Y: 1, Width: 2, Height: 2}}}
		if !d.DrawMovingSprites(bounds, atlas, items, s) {
			t.Fatalf("plane %d rejected", kind)
		}
	}
	plane(SpriteBehindContent, 0, 1)
	d.FillRect(Rect{X: 7, Width: 5, Height: 16}, Color{B: 255, A: 255})
	plane(SpriteAboveContent, 1, 13)
	if _, err = target.render(d, 2); err != nil {
		t.Fatal(err)
	}
	sample := func(list *DisplayList, at time.Duration) *image.RGBA {
		pixels, e := target.sampleSprites(list, at)
		if e != nil {
			t.Fatal(e)
		}
		return &image.RGBA{Pix: pixels, Stride: 128, Rect: image.Rect(0, 0, 32, 32)}
	}
	first := sample(d, 0)
	if first.RGBAAt(3, 3) != red || first.RGBAAt(17, 3) != green || first.RGBAAt(27, 3) != green || first.RGBAAt(17, 11) != blue {
		t.Fatal("incorrect layer order or texture bleed")
	}
	middle := sample(nil, 500*time.Millisecond)
	if middle.RGBAAt(3, 3) != base || middle.RGBAAt(3, 11) != red || middle.RGBAAt(17, 11) != green {
		t.Fatal("wrong displacement or retained trails")
	}
	d.frontSprites = nil
	end := sample(d, 2*time.Second)
	if end.RGBAAt(3, 19) != red || end.RGBAAt(17, 19) != blue || end.RGBAAt(27, 19) != base {
		t.Fatal("motion did not stop or stale foreground remained")
	}
	// A foreground-only plane must leave both the outline and outer corners intact.
	d.backSprites = nil
	d.frontSprites = &movingSprites{atlas: atlas, SpriteTranslation: SpriteTranslation{Plane: SpriteAboveContent, Radius: 6, Inset: 1, Duration: time.Second, SampledAt: time.Now()},
		sprites: []AtlasSprite{{Source: Rect{X: 1, Width: 1, Height: 1}, Destination: bounds}}}
	front := sample(d, 0)
	if front.RGBAAt(0, 0).A != 0 || front.RGBAAt(16, 0) == green || front.RGBAAt(16, 4) != green {
		t.Fatalf("foreground clip: corner %v, rim %v, inside %v", front.RGBAAt(0, 0), front.RGBAAt(16, 0), front.RGBAAt(16, 4))
	}
	target.trimStorage(true)
	if cache, frame := target.storageBytes(); cache != 0 || frame != 0 {
		t.Fatalf("hidden resources %d %d", cache, frame)
	}
}
