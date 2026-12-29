package window

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"
)

// A promoted toolbar must still mask rows in the swap chain, including when
// only part of the list is redrawn. The control above the toolbar stays visible.
func TestWindowsUnderlayClearRect(t *testing.T) {
	_, draw := windowsTransformTarget(t, 200, 100)
	for _, scale := range []float32{1, 1.25, 1.5, 2.5} {
		d := &DisplayList{}
		d.FillRect(Rect{Width: 80, Height: 40}, Color{A: 255})
		draw(d, scale)
		d.SetNativeDamage(Rect{Width: 40, Height: 40})
		d.commands = append(d.commands, displayCommand{kind: displayCommandClearRect, rect: Rect{Y: 24, Width: 80, Height: 16}})
		d.FillRect(Rect{X: 8, Y: 28, Width: 8, Height: 8}, Color{A: 255})
		got := draw(d, scale)
		y := int(24 * scale)
		if got.RGBAAt(1, y-1).A != 255 || got.RGBAAt(1, y).A != 0 ||
			got.RGBAAt(int(40*scale), y).A != 255 || got.RGBAAt(int(12*scale), int(32*scale)).A != 255 {
			t.Fatalf("incorrect underlay clear at scale %g", scale)
		}
	}
}

// Exercise real WARP composition, including a changed suffix, scale transition
// and hide. A silent fallback to the swap chain must fail this test.
func TestWindowsLayerSceneLifecycle(t *testing.T) {
	if os.Getenv("WOX_WINDOW_NATIVE_TEST") != "1" {
		t.Skip("set WOX_WINDOW_NATIVE_TEST=1 for native window integration")
	}
	defer ConfigureSoftwareRendering(SoftwareRenderingEnabled())
	ConfigureSoftwareRendering(true)
	img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 32, 64)))
	if err != nil {
		t.Fatal(err)
	}
	var recorder LayerRecorder
	scene := recorder.Paint(1, func(d *DisplayList) {
		motion := LayerAnimation{Loop: true, Offset: time.Second / 4, Frames: []LayerKeyframe{
			{Opacity: 1, Scale: 1}, {At: time.Second, X: 32, Y: 8, Rotation: 1, Scale: 1.5, Opacity: .3, Cubic: true, ControlY2: 1},
		}}
		recorder.Group(d, Point{X: 20, Y: 20}, motion, func() {
			d.FillRoundedRect(Rect{Width: 40, Height: 40}, 6, Color{R: 255, A: 200})
			recorder.Group(d, Point{}, motion, func() {
				recorder.Atlas(d, Rect{Width: 32, Height: 32}, img, LayerAtlas{Columns: 1, Rows: 2, Frames: []int{0, 1, 1, 0}, Step: time.Second / 4, Loop: true})
			})
		})
	})
	if scene == nil {
		t.Fatal("recording failed")
	}
	defer scene.Close()
	err = Run(func() error {
		w, err := Open(WindowOptions{Size: Size{Width: 320, Height: 180}, Transparent: true})
		if err != nil {
			return err
		}
		defer w.Close()
		r := w.native.renderer
		initial := r.residentBytes()
		now := time.Now()
		for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5, 1} {
			size := Size{Width: float32(r.width) / scale, Height: float32(r.height) / scale}
			for _, count := range []int{1, 2, 2, 1, 0, 1} {
				d := &DisplayList{compositorSize: size, layerCompositor: true, bitmapLayers: true, RasterScale: scale}
				for i := 0; i < count; i++ {
					if !d.DrawLayerScene(Rect{Width: size.Width, Height: size.Height}, scene, now.Add(-time.Duration(i)*time.Second)) {
						return fmt.Errorf("rejected scene %d", i)
					}
				}
				if err := r.render(d, scale); err != nil {
					return err
				}
				want := initial + int64(count*(int(40*scale)*int(40*scale)*4+32*64*4))
				if r.spritesDisabled || len(r.layers) != count || r.residentBytes() != want {
					return fmt.Errorf("scale %g, scenes %d: retained %d bytes, want %d", scale, count, r.residentBytes(), want)
				}
			}
			r.clearSprites()
			if r.residentBytes() != initial || len(r.layers) != 0 {
				return fmt.Errorf("hide retained layers at scale %g", scale)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
