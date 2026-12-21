package wrappedui

import (
	"image"
	"testing"
	woxui "wox/ui/runtime"
	"wox/wrapped"

	"github.com/stretchr/testify/require"
)

func TestComputeTargetBounds(t *testing.T) {
	display := wrapped.Rect{X: 100, Y: 50, Width: 1728, Height: 1080}
	bounds := ComputeTargetBounds(display, DefaultWindowWidth, DefaultWindowHeight)
	require.Equal(t, float32(1040), bounds.Width)
	require.Equal(t, float32(660), bounds.Height)
	require.InDelta(t, 100+(1728-1040)/2, bounds.X, 0.5)
	require.InDelta(t, 50+(1080-660)/2, bounds.Y, 0.5)

	// Narrow display clamps cleanly.
	smallDisplay := wrapped.Rect{X: 0, Y: 0, Width: 900, Height: 600}
	clamped := ComputeTargetBounds(smallDisplay, DefaultWindowWidth, DefaultWindowHeight)
	require.Equal(t, float32(852), clamped.Width)
	require.Equal(t, float32(552), clamped.Height)
}

func TestComputeHandoffGeometry(t *testing.T) {
	winBounds := ComputeTargetBounds(wrapped.Rect{X: 0, Y: 0, Width: 1728, Height: 1080}, DefaultWindowWidth, DefaultWindowHeight)

	// Centered launcher maps directly to relative coordinates.
	origin := wrapped.LaunchOrigin{
		HasOrigin:      true,
		LauncherBounds: wrapped.Rect{X: winBounds.X + 145, Y: winBounds.Y + 200, Width: 750, Height: 475},
		QueryBarHeight: 58,
		QueryText:      "2026",
	}
	geo := ComputeHandoffGeometry(origin, winBounds)
	require.True(t, geo.Active)
	require.InDelta(t, 145, geo.Start.X, 0.5)
	require.InDelta(t, 200, geo.Start.Y, 0.5)
	require.Equal(t, float32(58), geo.Start.Height)

	// Far-off-corner launcher clamps within edge flight margin.
	farOrigin := wrapped.LaunchOrigin{
		HasOrigin:      true,
		LauncherBounds: wrapped.Rect{X: -1200, Y: -800, Width: 750, Height: 475},
	}
	farGeo := ComputeHandoffGeometry(farOrigin, winBounds)
	require.True(t, farGeo.Active)
	require.Equal(t, float32(-80), farGeo.Start.X)
	require.Equal(t, float32(-60), farGeo.Start.Y)

	// Missing origin falls back to non-active handoff.
	noOrigin := ComputeHandoffGeometry(wrapped.LaunchOrigin{}, winBounds)
	require.False(t, noOrigin.Active)
}

func TestComputePixelCropRectScales(t *testing.T) {
	portrait := woxui.Rect{X: 40, Y: 24, Width: 360, Height: 540}

	for _, tc := range []struct {
		name  string
		scale float32
	}{
		{"1x", 1},
		{"1.5x", 1.5},
		{"2x", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			px := image.Rect(0, 0, int(DefaultWindowWidth*tc.scale), int(DefaultWindowHeight*tc.scale))

			// Empty crop falls back to full content area excluding footer.
			land := computePixelCropRect(px, DefaultWindowWidth, DefaultWindowHeight, woxui.Rect{})
			require.Equal(t, 0, land.Min.X)
			require.Equal(t, 0, land.Min.Y)
			require.Equal(t, int(DefaultWindowWidth*tc.scale), land.Max.X)
			require.Equal(t, int((DefaultWindowHeight-FooterHeight)*tc.scale), land.Max.Y)

			// Explicit portrait crop scales cleanly.
			port := computePixelCropRect(px, DefaultWindowWidth, DefaultWindowHeight, portrait)
			require.Equal(t, int(40*tc.scale+0.5), port.Min.X)
			require.Equal(t, int(24*tc.scale+0.5), port.Min.Y)
			require.Equal(t, int((40+360)*tc.scale+0.5), port.Max.X)
			require.Equal(t, int((24+540)*tc.scale+0.5), port.Max.Y)
		})
	}
}
