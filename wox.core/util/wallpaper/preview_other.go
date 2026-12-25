//go:build !darwin

package wallpaper

import (
	"image"
	"os"
)

// DecodePreview leaves resizing to the shared preview pipeline on platforms without subsampling.
func DecodePreview(file *os.File, _ int) (image.Image, error) {
	source, _, err := image.Decode(file)
	return source, err
}
