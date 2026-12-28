package window

import (
	"image"
	"math"
	"testing"
	"time"
)

// Compositing is opt-in. A rotated or clipped field cannot replace the base.
func TestSpritePlaneEligibility(t *testing.T) {
	bounds := Rect{Width: 240, Height: 140}
	var list DisplayList
	if list.SupportsSpritePlane(bounds) {
		t.Fatal("offscreen plane")
	}
	list.compositorSize = Size{Width: 240, Height: 140}
	list.PushClipRoundedRect(bounds, 18)
	if !list.SupportsSpritePlane(bounds) {
		t.Fatal("rounded window not supported")
	}
	list.PushClipRect(Rect{X: 12, Width: 220, Height: 140})
	if list.SupportsSpritePlane(bounds) {
		t.Fatal("nested clip promoted")
	}
	list.PopClipRect()
	list.PushTransform(ScaleTransform(.5, .5))
	if list.SupportsSpritePlane(bounds) {
		t.Fatal("scaled preview promoted")
	}
	list.PopTransform()
	list.BeginSnapshotScope(Point{})
	capture := list.BeginSnapshot(bounds)
	if capture == nil {
		t.Fatal("snapshot unavailable")
	}
	if list.SupportsSpritePlane(bounds) {
		t.Fatal("snapshot lost its contents")
	}
	list.EndSnapshot(capture)
	list.EndSnapshotScope()
}

// The base and the moving images must survive or fall back together.
func TestMovingSpritesFrameOwnership(t *testing.T) {
	bounds := Rect{Width: 400, Height: 200}
	base := Color{R: 16, G: 32, B: 48, A: 255}
	atlas, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 4, 8)))
	if err != nil {
		t.Fatal(err)
	}
	sprites := []AtlasSprite{
		{Source: Rect{Width: 4, Height: 8}, Destination: Rect{X: 2, Width: 2, Height: 4}},
		{Source: Rect{Width: 4, Height: 8}, Destination: Rect{Y: -12, Width: 2, Height: 4}},
	}
	motion := SpriteTranslation{Plane: SpriteBehindContent, Radius: 12, Duration: time.Second, SampledAt: time.Now(), Delta: Point{Y: 100}}
	list := &DisplayList{compositorSize: Size{Width: 400, Height: 200}, RasterScale: 2}
	list.FillRoundedRect(bounds, 12, base)
	list.PushClipRoundedRect(bounds, 12)
	for _, item := range []AtlasSprite{
		{Source: Rect{Width: 0, Height: 8}, Destination: sprites[0].Destination},
		{Source: Rect{X: 1, Width: 4, Height: 8}, Destination: sprites[0].Destination},
		{Source: sprites[0].Source, Destination: Rect{Y: float32(math.NaN()), Width: 2, Height: 4}},
	} {
		if list.DrawMovingSprites(bounds, atlas, []AtlasSprite{sprites[0], item}, motion) || list.spritePlanes() != 0 || list.commands[0].color != base || list.ImageDrawCount() != 0 {
			t.Fatal("invalid batch partially committed")
		}
	}
	if !list.DrawMovingSprites(bounds, atlas, sprites, motion) || list.backSprites.fill != base || list.commands[0].color.A != 0 || list.ImageDrawCount() != 1 {
		t.Fatal("base, atlas or visible count lost")
	}
	motion.Plane = SpriteAboveContent
	if !list.DrawMovingSprites(bounds, atlas, sprites, motion) || list.DrawMovingSprites(bounds, atlas, sprites, motion) {
		t.Fatal("expected a single front plane")
	}
	if list.spritePlanes() != SpriteBehindContent|SpriteAboveContent {
		t.Fatal("partial paints must track both planes")
	}
	list.reset()
	if list.backSprites != nil || list.frontSprites != nil || list.SupportsSpritePlane(bounds) {
		t.Fatal("recycled list retained a plane")
	}

	list.compositorSize = Size{Width: 400, Height: 200}
	list.FillRoundedRect(bounds, 12, base)
	list.DrawImage(atlas, bounds)
	motion.Plane = SpriteBehindContent
	if list.DrawMovingSprites(bounds, atlas, sprites, motion) || list.commands[0].color != base {
		t.Fatal("promotion changed an existing image backdrop")
	}
}

// The first submitted frame after any plane switch replaces the whole
// retained surface. Stable planes keep partial damage.
func TestSpritePlaneDamage(t *testing.T) {
	partial := Rect{X: 42, Y: 3, Width: 9, Height: 12}
	for _, previous := range []SpritePlane{0, SpriteBehindContent, SpriteAboveContent, SpriteBehindContent | SpriteAboveContent} {
		for _, next := range []SpritePlane{0, SpriteBehindContent, SpriteAboveContent, SpriteBehindContent | SpriteAboveContent} {
			list := &DisplayList{}
			list.SetNativeDamage(partial)
			if next&SpriteBehindContent != 0 {
				list.backSprites = &movingSprites{}
			}
			if next&SpriteAboveContent != 0 {
				list.frontSprites = &movingSprites{}
			}
			want := Rect{}
			if next == previous {
				want = partial
			}
			if list.resolveSpriteDamage(previous) != next || list.NativeDamage() != want {
				t.Fatalf("%v -> %v: damage %v", previous, next, list.NativeDamage())
			}
		}
	}
}
