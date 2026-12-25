package overlay

import (
	"math"

	"wox/common"
	woxui "wox/ui/runtime"
)

// SVGImage keeps a single overlay's vector source across theme and display changes.
type SVGImage struct {
	source        string
	width, height float64
	dark          bool
	image         *woxui.Image
}

// NewSVGImage validates the source before showing a window, without allocating pixels.
func NewSVGImage(source common.WoxImage) (*SVGImage, error) {
	data, err := source.SVGSource()
	if err != nil {
		return nil, err
	}
	vector := &SVGImage{source: data}
	if err := vector.parse(!CurrentThemeChrome().Light); err != nil {
		return nil, err
	}
	return vector, nil
}

func (v *SVGImage) IntrinsicSize() (float64, float64) { return v.width, v.height }

// Retain the raw source for overlays that stay open across appearance changes.
func (v *SVGImage) parse(dark bool) error {
	icon, err := common.ParseSVG(v.source, dark)
	if err != nil {
		return err
	}
	v.width, v.height = icon.IntrinsicSize()
	v.dark = dark
	v.image = woxui.NewScalableImage(max(1, int(math.Round(v.width))), max(1, int(math.Round(v.height))), func(w, h int) *woxui.Image {
		rgba, err := icon.Render(w, h)
		if err != nil {
			return nil
		}
		pixels, _ := woxui.NewImageFromPackedRGBA(rgba)
		return pixels
	})
	return nil
}

// ForTheme switches the parsed document only when the window appearance changes.
func (v *SVGImage) ForTheme(dark bool) *woxui.Image {
	if dark != v.dark && v.parse(dark) != nil {
		return nil
	}
	return v.image
}
