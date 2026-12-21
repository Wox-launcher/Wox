package edition2026

import (
	"time"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// The default story shows the actual apps by launch count. WallApps is capped,
// so the overflow count must come from the full report.
func (s *session) appGrid(width float32, elapsed time.Duration) woxwidget.Widget {
	report := &s.deps.Report
	count := min(len(report.WallApps), 9)
	columns := min(3, count)
	if count == 4 {
		columns = 2
	}
	cellW := width / float32(columns)
	iconSize := min(float32(64), cellW*.48)
	if count <= 4 {
		iconSize = min(float32(96), cellW*.48)
	}
	rows := []woxwidget.Widget{}
	for start := 0; start < count; start += columns {
		cells := []woxwidget.Widget{}
		for i := start; i < min(count, start+columns); i++ {
			app := report.WallApps[i]
			var cell woxwidget.Widget
			if i == 8 && report.DistinctApps > 9 {
				cell = woxwidget.Text{Value: "+" + formatComma(int64(report.DistinctApps-i)), Style: woxui.TextStyle{Size: 24, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber}
			} else {
				img := s.resolveIcon(app.Icon, "friends:"+app.ID, 96)
				cell = woxwidget.Flex{
					Axis:               woxwidget.Vertical,
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Gap:                10,
					Children: []woxwidget.Widget{
						s.iconBadge(img, firstRuneUpper(app.Name), iconSize, i == 0),
						woxwidget.TextBlock{Value: app.Name, Width: cellW - 10, Centered: true, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: 12}, Color: colorTextPrimary},
					},
				}
			}
			t := staggerAlpha(elapsed, 160+i*70, 380)
			cells = append(cells, woxwidget.Opacity{Value: t, Child: woxwidget.Transform{
				Matrix: woxui.TranslationTransform(0, 12*(1-t)),
				Child:  woxwidget.Align{Width: cellW, Height: iconSize + 30, Horizontal: .5, Vertical: .5, Child: cell},
			}})
		}
		rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisCenter, Children: cells})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 24, Children: rows}
}
