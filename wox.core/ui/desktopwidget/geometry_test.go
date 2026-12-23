package desktopwidget

import (
	"testing"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

func TestResolveFrameMultiMonitorAndNegativeOrigin(t *testing.T) {
	displays := []screen.Display{
		{ID: "primary", Primary: true, WorkArea: screen.Rect{X: 0, Y: 0, Width: 1440, Height: 900}},
		{ID: "left", Primary: false, WorkArea: screen.Rect{X: -1920, Y: 0, Width: 1920, Height: 1080}},
	}

	// Saved position on negative-origin secondary monitor preserves coordinates.
	r, d := ResolveFrame(&widgetmodel.DesktopPosition{X: -1800, Y: 100, DisplayID: "left"}, widgetmodel.DesktopSizeMedium, 1, nil, displays)
	require.Equal(t, "left", d.ID)
	require.Equal(t, float32(-1800), r.X)
	require.Equal(t, float32(100), r.Y)
	require.Equal(t, float32(360), r.Width)
	require.Equal(t, float32(180), r.Height)

	// Disconnected monitor falls back to primary and clamps into work area.
	r, d = ResolveFrame(&widgetmodel.DesktopPosition{X: 5000, Y: 5000, DisplayID: "gone"}, widgetmodel.DesktopSizeSmall, 1, nil, displays)
	require.Equal(t, "primary", d.ID)
	require.Equal(t, float32(1440-240), r.X)
	require.Equal(t, float32(900-120), r.Y)
}

func TestResolveFrameCascadesNewCardsWithoutOverlap(t *testing.T) {
	displays := []screen.Display{
		{ID: "primary", Primary: true, WorkArea: screen.Rect{X: 0, Y: 0, Width: 1440, Height: 900}},
	}
	first, _ := ResolveFrame(nil, widgetmodel.DesktopSizeMedium, 1, nil, displays)
	second, _ := ResolveFrame(nil, widgetmodel.DesktopSizeMedium, 1, []ui.Rect{first}, displays)
	require.False(t, rectsOverlap(first, second), "second card %+v should not overlap first %+v", second, first)
}

func TestClampMenuRectStaysInsideWorkArea(t *testing.T) {
	displays := []screen.Display{
		{ID: "primary", Primary: true, WorkArea: screen.Rect{X: 0, Y: 0, Width: 1280, Height: 720}},
	}
	rect, _ := ClampMenuRect(ui.Point{X: 1250, Y: 700}, "", ui.Size{Width: 236, Height: 220}, displays)
	require.Equal(t, float32(1280-236), rect.X)
	require.Equal(t, float32(720-220), rect.Y)
}

func TestClampMenuRectMixedDPIHonorsDisplayID(t *testing.T) {
	// Overlapping logical ranges: 100% primary (0..1920) and 200% secondary (960..2880).
	displays := []screen.Display{
		{ID: "primary", Primary: true, Scale: 1, WorkArea: screen.Rect{X: 0, Y: 0, Width: 1920, Height: 1080}},
		{ID: "secondary", Primary: false, Scale: 2, WorkArea: screen.Rect{X: 960, Y: 0, Width: 1920, Height: 1080}},
	}
	rect, selected := ClampMenuRect(ui.Point{X: 1100, Y: 200}, "secondary", ui.Size{Width: 236, Height: 220}, displays)
	require.Equal(t, "secondary", selected.ID)
	require.Equal(t, float32(1100), rect.X)
	require.Equal(t, float32(200), rect.Y)
}
