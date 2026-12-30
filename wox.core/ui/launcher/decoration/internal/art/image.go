package art

import (
	"image"
	"image/draw"

	ui "wox/ui/runtime"
)

// FreezeImage takes ownership of a finished, tightly packed canvas.
// Identical pixel layouts let draw.Src premultiply in place without a second atlas.
// Holiday rasters are analytically antialiased at backing density, so mark them
// supersampled to unlock fast linear sampling on Windows WARP.
func FreezeImage(canvas *image.NRGBA) *ui.Image {
	rgba := &image.RGBA{Pix: canvas.Pix, Stride: canvas.Stride, Rect: canvas.Rect}
	draw.Draw(rgba, rgba.Bounds(), canvas, canvas.Rect.Min, draw.Src)
	img, _ := ui.NewSupersampledRGBA(rgba)
	return img
}

// FreezeTransientImage wraps a packed premultiplied RGBA frame that will be replaced
// as an animation advances, keeping intermediate frames out of persistent native caches.
func FreezeTransientImage(rgba *image.RGBA) *ui.Image {
	img, _ := ui.NewSupersampledFrameRGBA(rgba)
	return img
}
