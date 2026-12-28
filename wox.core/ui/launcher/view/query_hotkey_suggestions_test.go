package view

import (
	"fmt"
	"testing"

	ui "wox/ui/runtime"
	w "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Measure each part against the full selection background, including rows with taller keycaps.
func TestQueryHotkeySuggestionRowCentering(t *testing.T) {
	for _, keys := range [][]string{nil, {"Caps Lock", "V"}} {
		p := HotkeySuggestionProps{Item: func(int) HotkeySuggestion {
			return HotkeySuggestion{Label: "剪贴板历史", Query: "clipboard", Keys: keys}
		}}
		row := hotkeySuggestionRow(p, 0, 480, 36).(w.Semantics)
		content := row.Child.(w.Gesture).Child.(w.Container)
		children := content.Child.(w.Align).Child.(w.Flex).Children
		if len(keys) > 0 {
			require.Len(t, children, 4)
		}
		for i, child := range children {
			key := w.Key(fmt.Sprintf("part-%d", i))
			if expanded, ok := child.(w.Expanded); ok {
				expanded.Child = w.Keyed{Key: key, Child: expanded.Child}
				children[i] = expanded
			} else {
				children[i] = w.Keyed{Key: key, Child: child}
			}
		}
		host := w.NewHost(func(ui.FrameInfo) w.Widget { return row })
		host.AttachServices(catalogTallFontServices{})
		for _, scale := range []float32{1, 1.5, 2} {
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 480, Height: 36}, PixelSize: ui.PixelSize{Width: int(480 * scale), Height: int(36 * scale)}, Scale: scale})
			for i := range children {
				bounds, found := host.BoundsForKey(w.Key(fmt.Sprintf("part-%d", i)))
				require.True(t, found)
				require.InDelta(t, 18, bounds.Y+bounds.Height/2, .5, "part %d at scale %g", i, scale)
			}
		}
		host.Dispose()
	}
}
