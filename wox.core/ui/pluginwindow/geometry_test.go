package pluginwindow

import (
	"testing"

	"wox/plugin"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

// The two monitors have different scales and the secondary starts at a negative desktop origin.
func TestRestoreLogicalWindowFrame(t *testing.T) {
	primary := screen.Display{ID: "main", Primary: true, Scale: 2, WorkArea: screen.Rect{X: 0, Y: 24, Width: 1440, Height: 876}}
	left := screen.Display{ID: "left", Scale: 1.25, WorkArea: screen.Rect{X: -1280, Y: -180, Width: 1280, Height: 1000}}
	for _, tt := range []struct {
		name        string
		b           plugin.WindowBounds
		displays    []screen.Display
		wantDisplay string
		want        ui.Rect
	}{
		{"unchanged", plugin.WindowBounds{X: -1100, Y: -50, Width: 500, Height: 400}, []screen.Display{primary, left}, "left", ui.Rect{X: -1100, Y: -50, Width: 500, Height: 400}},
		{"moved monitor", plugin.WindowBounds{DisplayID: "left", X: 300, Y: 30, Width: 600, Height: 400}, []screen.Display{primary, left}, "left", ui.Rect{X: -600, Y: 30, Width: 600, Height: 400}},
		{"disconnected", plugin.WindowBounds{DisplayID: "left", X: -1500, Y: -80, Width: 1800, Height: 960}, []screen.Display{primary}, "main", ui.Rect{Y: 24, Width: 1440, Height: 876}},
		{"minimum", plugin.WindowBounds{X: 1420, Y: 880, Width: 100, Height: 90}, []screen.Display{left, primary}, "main", ui.Rect{X: 1140, Y: 700, Width: 300, Height: 200}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := frameDisplay(tt.b, tt.displays)
			if got := clampFrame(tt.b, d.WorkArea, ui.Size{Width: 300, Height: 200}); d.ID != tt.wantDisplay || got != tt.want {
				t.Fatalf("restored %s %+v, want %s %+v", d.ID, got, tt.wantDisplay, tt.want)
			}
		})
	}
}
