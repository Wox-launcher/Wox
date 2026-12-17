package decoration

import (
	"image"
	"image/draw"

	ui "wox/ui/runtime"
)

// freezeImage takes ownership of a finished, tightly packed canvas.
// Identical pixel layouts let draw.Src premultiply in place without a second atlas.
func freezeImage(canvas *image.NRGBA) *ui.Image {
	rgba := &image.RGBA{Pix: canvas.Pix, Stride: canvas.Stride, Rect: canvas.Rect}
	draw.Draw(rgba, rgba.Bounds(), canvas, canvas.Rect.Min, draw.Src)
	img, _ := ui.NewImageFromPackedRGBA(rgba)
	return img
}
