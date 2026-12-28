//go:build windows

package window

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"
	"time"
)

// Use the launcher's WARP configuration with real composition surfaces, even
// when the test window is unmapped. A silent raster fallback must fail this test.
func TestWindowsMovingSpriteLifecycle(t *testing.T) {
	if os.Getenv("WOX_WINDOW_NATIVE_TEST") != "1" {
		t.Skip("set WOX_WINDOW_NATIVE_TEST=1 for native window integration")
	}
	defer ConfigureSoftwareRendering(SoftwareRenderingEnabled())
	ConfigureSoftwareRendering(true)
	pixels := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := range 4 {
		for x := range 8 {
			pixels.SetRGBA(x, y, color.RGBA{R: 180, G: uint8(x * 24), A: 255})
		}
	}
	atlas, err := NewImageFromPackedRGBA(pixels)
	if err != nil {
		t.Fatal(err)
	}
	err = Run(func() error {
		w, err := Open(WindowOptions{Size: Size{Width: 320, Height: 180}, Transparent: true})
		if err != nil {
			return err
		}
		defer w.Close()
		r := w.native.renderer
		initial := r.residentBytes()
		for _, scale := range []float32{1, 1.5, 2} {
			size := Size{Width: float32(r.width) / scale, Height: float32(r.height) / scale}
			bounds := Rect{Width: size.Width, Height: size.Height}
			for _, mask := range []SpritePlane{SpriteBehindContent | SpriteAboveContent, SpriteBehindContent, SpriteAboveContent, 0} {
				d := &DisplayList{compositorSize: size, RasterScale: scale}
				d.FillRoundedRect(bounds, 8, Color{R: 21, G: 38, B: 56, A: 255})
				for _, plane := range []SpritePlane{SpriteBehindContent, SpriteAboveContent} {
					if plane == SpriteAboveContent {
						d.FillRect(Rect{X: 10, Y: 10, Width: 20, Height: 20}, Color{B: 255, A: 255})
					}
					if mask&plane == 0 {
						continue
					}
					items := []AtlasSprite{
						{Source: Rect{Width: 4, Height: 4}, Destination: Rect{X: 12, Y: 12, Width: 2, Height: 2}},
						{Source: Rect{X: 4, Width: 4, Height: 4}, Destination: Rect{X: 44, Y: -10, Width: 2, Height: 2}},
					}
					if mask == SpriteBehindContent {
						items = items[:1]
					}
					motion := SpriteTranslation{Plane: plane, Radius: 8, SampledAt: time.Now(), Duration: 750 * time.Millisecond, Delta: Point{X: -12, Y: 120}}
					if plane == SpriteAboveContent {
						motion.Inset = 1
					}
					if !d.DrawMovingSprites(bounds, atlas, items, motion) {
						return fmt.Errorf("plane %d rejected", plane)
					}
				}
				if err := r.render(d, scale); err != nil {
					return err
				}
				if r.spritesDisabled || r.spritePlanes != mask {
					return fmt.Errorf("unexpected composition state %v", r.spritePlanes)
				}
				if mask != 0 && r.residentBytes() <= initial {
					return fmt.Errorf("missing sprite atlas")
				}
				if mask == 0 && r.residentBytes() != initial {
					return fmt.Errorf("stale sprite atlas after detach")
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
