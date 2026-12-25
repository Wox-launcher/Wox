package view

import (
	"image"
	"image/color"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestPluginIconBackdropContrastAndTransparency(t *testing.T) {
	bg := woxui.Color{R: 24, G: 24, B: 27, A: 255}
	black := color.RGBA{A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, tc := range []struct {
		name                 string
		ink                  color.RGBA
		coverage, highlights int
		want                 bool
	}{
		{"transparent", black, 0, 0, false},
		{"black glyph", black, 50, 0, true},
		{"gray glyph", color.RGBA{R: 37, G: 37, B: 39, A: 255}, 50, 0, true},
		{"translucent black", color.RGBA{A: 90}, 50, 0, true},
		{"dark blue brand", color.RGBA{B: 60, A: 255}, 50, 0, false},
		{"white glyph", white, 50, 0, false},
		{"opaque tile", black, 100, 0, false},
		{"rounded tile", black, 80, 0, false},
		{"transparent surround", black, 79, 0, true},
		{"mixed artwork", black, 50, 5, false},
		{"small highlight", black, 50, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := image.NewRGBA(image.Rect(0, 0, 10, 10))
			for i := 0; i < tc.coverage; i++ {
				pixel := tc.ink
				if i < tc.highlights {
					pixel = white
				}
				source.SetRGBA(i%10, i/10, pixel)
			}
			img, err := woxui.NewImage(source)
			if err != nil {
				t.Fatal(err)
			}
			if got := pluginIconNeedsBackdrop(img, bg); got != tc.want {
				t.Fatalf("backdrop = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPluginCatalogBackdropPreservesImageAcrossSizesAndThemes(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.SetRGBA(0, 0, color.RGBA{A: 255})
	img, err := woxui.NewImage(source)
	if err != nil {
		t.Fatal(err)
	}
	theme := woxcomponent.ControlTheme{Dark: true, Background: woxui.Color{A: 255}, TextSecondary: woxui.Color{R: 165, G: 165, B: 165, A: 255}}
	for _, size := range []float32{PluginListIconSize, 46} {
		tile := pluginCatalogIcon(img, size, woxui.Color{}, theme).(woxwidget.Container)
		art := tile.Child.(woxwidget.Align).Child.(woxwidget.Image)
		if tile.Width != size || tile.Height != size || tile.Color != theme.TextSecondary || art.Source != img || art.Width != size*0.75 || art.Height != art.Width {
			t.Fatalf("unexpected backdrop or artwork at size %g", size)
		}
	}
	light := theme
	light.Dark = false
	contrasting := theme
	contrasting.Background = woxui.Color{R: 95, G: 95, B: 95, A: 255}
	for _, other := range []woxcomponent.ControlTheme{light, contrasting} {
		art := pluginCatalogIcon(img, 32, woxui.Color{}, other).(woxwidget.Image)
		if art.Source != img || art.Width != 32 || art.Height != 32 {
			t.Fatal("expected original image at full size")
		}
	}
}
