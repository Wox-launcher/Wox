//go:build linux

package desktopwidget

import (
	"testing"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

// Preserve saved positions when GTK configures a Wayland toplevel at synthetic (0,0).
func TestGNOMEWithoutWidgetBridgeKeepsLayout(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	w := &desktopWindow{boundsFn: func() (ui.Rect, error) {
		t.Fatal("GTK does not have a compositor origin")
		return ui.Rect{}, nil
	}}
	frame := ui.Rect{X: 290, Y: 175, Width: 360, Height: 180}
	w.placement = w.preparePlacement(frame)
	require.NotNil(t, w.placement)
	require.Empty(t, w.placement.appID)
	w.onBoundsChanged()
	require.Nil(t, w.pendingPos)
	bounds, err := w.currentBounds()
	require.NoError(t, err)
	require.Equal(t, frame, bounds)
	t.Setenv("GNOME_DESKTOP_SESSION_ID", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("XDG_SESSION_DESKTOP", "plasma")
	t.Setenv("DESKTOP_SESSION", "plasma")
	t.Setenv("GDMSESSION", "")
	require.Nil(t, w.preparePlacement(frame))
}

// A real origin can be zero. Only Shell's move notification may save it.
func TestGNOMEWidgetMoveRestoresLogicalOrigin(t *testing.T) {
	displays := []screen.Display{
		{ID: "primary", Primary: true, Scale: 1, WorkArea: screen.Rect{Width: 1280, Height: 720}},
		{ID: "left", Scale: 2, WorkArea: screen.Rect{X: -1280, Y: -200, Width: 1280, Height: 720}},
	}
	card := widgetmodel.DesktopInstance{Instance: widgetmodel.Instance{Id: "sample"}, SizePreset: widgetmodel.DesktopSizeMedium}
	svc := &fakeWidgetsService{desktop: widgetmodel.DesktopLayout{Instances: []widgetmodel.DesktopInstance{card}}}
	c := NewController(Deps{Widgets: svc, Theme: func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} }})
	c.listDisplaysFn = func() ([]screen.Display, error) { return displays, nil }
	w := &desktopWindow{controller: c, id: card.Id, instance: card, placement: &compositorPlacement{
		bounds: ui.Rect{Width: 360, Height: 180},
	}}
	c.windows[w.id] = w
	w.movedByCompositor(-1060, -90)
	saved := svc.desktop.Instances[0].Position
	require.Equal(t, &widgetmodel.DesktopPosition{X: -1060, Y: -90, DisplayID: "left"}, saved)
	restored, _ := ResolveFrame(saved, card.SizePreset, 1, nil, displays)
	require.Equal(t, w.placement.bounds, restored)
	w.placement.bypassSnap = true
	w.movedByCompositor(0, 0)
	w.close()
	w.movedByCompositor(400, 300)
	require.Equal(t, &widgetmodel.DesktopPosition{DisplayID: "primary"}, svc.desktop.Instances[0].Position)
}
