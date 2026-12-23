package view

import (
	"image"
	"testing"
	ui "wox/ui/runtime"
	"wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Compare paint bounds because the row can center the line slot while the glyphs still draw at its top.
func TestFeatureTipCentersMessageWithIcons(t *testing.T) {
	icon, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	require.NoError(t, err)
	for _, scale := range []float32{1.25, 2} {
		p := FeatureTipProps{Width: 320, Height: 34, Bulb: icon, Close: icon, Message: "Pin live metrics", DismissLabel: "Dismiss"}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return FeatureTip(p) })
		host.AttachServices(translatedLabelHostServices{})
		actual := &ui.DisplayList{}
		host.Frame(actual, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: int(p.Width * scale), Height: int(p.Height*scale + 0.5)}, Scale: scale})
		host.Dispose()

		// The 16-unit bulb, 12-unit text and 14-unit close icon share a center at y=17.
		expected := &ui.DisplayList{}
		expected.DrawImage(icon, ui.Rect{X: 12, Y: 9, Width: 16, Height: 16})
		expected.DrawText(p.Message, ui.Rect{X: 34, Y: 11, Width: 240, Height: 12}, ui.TextStyle{Size: 12}, p.Theme.TextSecondary)
		expected.DrawImage(icon, ui.Rect{X: 287, Y: 10, Width: 14, Height: 14})
		require.NoError(t, actual.Compare(expected), "scale %v", scale)
	}
}
