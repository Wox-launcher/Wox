package wallpaper

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// Test asymmetric colors so a bitmap orientation or byte-order regression is observable.
func TestDecodePreview(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 640, 320))
	draw.Draw(src, image.Rect(0, 0, 640, 160), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 160, 640, 320), image.NewUniform(color.RGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	file, err := os.Create(filepath.Join(t.TempDir(), "desktop.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, src, nil); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{128, 1024} {
		if _, err := file.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		image, err := DecodePreview(file, width)
		if err != nil {
			t.Fatal(err)
		}
		size := min(width, 640)
		if image.Bounds().Dx() != size || image.Bounds().Dy() != size/2 {
			t.Fatal(image.Bounds())
		}
		r, _, b, _ := image.At(30, 12).RGBA()
		bottom, _, blue, _ := image.At(30, size/2-12).RGBA()
		if r <= b || bottom >= blue {
			t.Fatal("wrong color or orientation")
		}
	}
}
