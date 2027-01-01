package component

import (
	"testing"

	woxui "wox/ui/runtime"
)

// Core Text can put a standalone lam outside the joined lam-alef. Exercise
// native shaping, including UTF-16 offsets and the trailing RTL space margin.
func TestPreviewCoreTextCarets(t *testing.T) {
	for _, scale := range []int{1, 2} {
		_, err := woxui.RenderOffscreen(200*scale, 40*scale, float32(scale), func(w *woxui.Window, _ *woxui.DisplayList) {
			style := woxui.TextStyle{Size: 24}
			_, xs, err := w.MeasureTextCarets("a😀b", style)
			if err != nil || len(xs) != 3 || xs[2] <= xs[1] {
				t.Errorf("scale %d: scalar positions %v, %v", scale, xs, err)
			}
			for _, value := range []string{"لا", "אב "} {
				lines := previewVisualLines(textFieldLines(value, w, style, 200, true), value, 200, w, style, nil)
				line := lines[0]
				previous := float32(201)
				for i := 0; i <= line.end; i++ {
					x := textFieldCaretX(line, i, w, style)
					if x < line.indent || x >= previous || textFieldOffsetForX(line, x, w, style) != i {
						t.Errorf("scale %d %q offset %d: x=%v, previous=%v, indent=%v", scale, value, i, x, previous, line.indent)
					}
					previous = x
				}
				if value == "אב " {
					space, _ := w.MeasureText(" ", style)
					width := textFieldCaretX(line, 2, w, style) - line.indent
					if width < space.Size.Width-0.1 || width > space.Size.Width+0.1 {
						t.Errorf("scale %d: trailing space width %v, want %v", scale, width, space.Size.Width)
					}
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
