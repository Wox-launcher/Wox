package component

import (
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	woxsvg "wox/util/svg"
)

func TestWoxLoadingIndicatorUsesLoopAnimation(t *testing.T) {
	indicator := WoxLoadingIndicator(20, woxui.Color{R: 10, G: 20, B: 30, A: 255}).(woxwidget.LoopAnimation)
	if indicator.Duration <= 0 {
		t.Fatal("loading indicator does not animate")
	}
	if _, ok := indicator.Builder(0.5).(woxwidget.Painter); !ok {
		t.Fatal("loading indicator does not paint its rotating ring")
	}
}

func TestWoxProgressIndicatorKeepsDeterminateAndIndeterminateStatesDistinct(t *testing.T) {
	color := woxui.Color{R: 10, G: 20, B: 30, A: 255}
	determinate := WoxProgressIndicator(14, 10, false, color).(woxwidget.Image)
	if determinate.Source == nil || determinate.Width != 14 || determinate.Height != 14 {
		t.Fatal("determinate toolbar progress did not render its compact ring")
	}
	if _, ok := WoxProgressIndicator(14, 10, true, color).(woxwidget.LoopAnimation); !ok {
		t.Fatal("indeterminate toolbar progress did not animate")
	}
}

// Sample the middle of each quadrant to avoid antialiasing at arc endpoints.
func TestWoxProgressIndicatorGrowsClockwise(t *testing.T) {
	for _, progress := range []int{0, 25, 50, 75, 100} {
		img, err := woxsvg.Render(toolbarProgressSVG(progress), 64, 64)
		if err != nil {
			t.Fatal(err)
		}
		for i, xy := range [][2]int{{49, 15}, {49, 49}, {15, 49}, {15, 15}} {
			filled := img.RGBAAt(xy[0], xy[1]).A > 128
			if filled != (i < progress/25) {
				t.Fatalf("%d%% progress: quadrant %d filled=%v", progress, i, filled)
			}
		}
	}
}
