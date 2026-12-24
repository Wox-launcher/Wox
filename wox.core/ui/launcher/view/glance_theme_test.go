package view

import (
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Capture the final measured line, including any ellipsis, without relying on native fonts.
type glanceTestMeasurer struct {
	translatedLabelHostServices
	line string
}

func (m *glanceTestMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	m.line = text
	return m.translatedLabelHostServices.MeasureText(text, style)
}

// TestGlanceFitsMeasuredWidth exercises the actual parent constraint as well as the normal cap.
func TestGlanceFitsMeasuredWidth(t *testing.T) {
	const weather = "未来两小时有小雨，请注意携带雨伞"
	icon := &woxui.Image{}
	for _, tc := range []struct {
		text  string
		width float32
		icon  *woxui.Image
		want  string
	}{
		{weather, 192, icon, "未来两小时有小雨，请注…"},
		{weather, 192, nil, "未来两小时有小雨，请注意携…"},
		{weather, 100, icon, "未来两小…"},
		{strings.Repeat("i", 24), 192, icon, strings.Repeat("i", 24)},
		{"  CPU \n   62%  ", 192, icon, "CPU 62%"},
	} {
		measurer := &glanceTestMeasurer{}
		props := GlanceProps{Text: tc.text, Width: 192, Icon: tc.icon}
		live := (&glanceViewState{}).Build(woxwidget.StateContext{}, props)
		woxwidget.MeasureStateless(measurer, live, tc.width)
		if measurer.line != tc.want {
			t.Errorf("width %g, icon=%t: live label %q, want %q", tc.width, tc.icon != nil, measurer.line, tc.want)
		}
		if tc.icon != nil {
			demo := onboardingGlanceQueryAccessory(tc.text, tc.icon, woxui.Color{})
			woxwidget.MeasureStateless(measurer, demo, tc.width)
			if measurer.line != tc.want {
				t.Errorf("width %g: demo label %q, want %q", tc.width, measurer.line, tc.want)
			}
		}
	}
}

// TestGlanceHoverKeepsFullText verifies that only the painted label is shortened.
func TestGlanceHoverKeepsFullText(t *testing.T) {
	const weather = "未来两小时有小雨，请注意携带雨伞"
	for _, tooltip := range []string{"", "Weather details"} {
		var hovered string
		taps := 0
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return GlanceBoundary(GlanceProps{
				Text: weather, Width: 100, Tooltip: tooltip, OnTap: func() { taps++ },
				OnHover: func(inside bool, text string, _ woxui.Rect) {
					if inside {
						hovered = text
					}
				},
			})
		})
		t.Cleanup(host.Dispose)
		host.AttachServices(translatedLabelHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 30}, PixelSize: woxui.PixelSize{Width: 150, Height: 45}, Scale: 1.5})
		point := woxui.Point{X: 90, Y: 15}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point, Button: woxui.PointerButtonPrimary})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: point, Button: woxui.PointerButtonPrimary})
		want := tooltip
		if want == "" {
			want = weather
		}
		if hovered != want || taps != 1 {
			t.Fatalf("tooltip %q, taps %d, want %q and one tap", hovered, taps, want)
		}
	}
}

// The query box reserves the same icon and gap that Glance paints at each density.
func TestGlanceAccessoryMetrics(t *testing.T) {
	for _, tc := range []struct{ density, font, icon, gap, height float32 }{
		{0.9, 12, 13, 5, 27}, {1, 13, 14, 5, 30}, {1.1, 14, 15, 6, 33}, {1.2, 16, 17, 6, 36},
	} {
		width := GlanceWidth(64, true, tc.density)
		if width-GlanceWidth(64, false, tc.density) != tc.icon+tc.gap {
			t.Errorf("density %v: unexpected icon slot in width %v", tc.density, width)
		}
		props := GlanceProps{Text: "140.9 MB", Width: width, DensityScale: tc.density, Icon: &woxui.Image{}}
		box := (&glanceViewState{}).Build(woxwidget.StateContext{}, props).(woxwidget.Gesture).Child.(woxwidget.Container)
		row := box.Child.(woxwidget.Align).Child.(woxwidget.Flex)
		icon := row.Children[0].(woxwidget.Image)
		label := row.Children[1].(woxwidget.Flexible).Child.(woxwidget.TextBlock)
		textWidth := box.Width - box.Padding.Left - box.Padding.Right - icon.Width - row.Gap
		if box.Height != tc.height || icon.Width != tc.icon || icon.Height != tc.icon || row.Gap != tc.gap || label.Style.Size != tc.font || textWidth < 64 {
			t.Errorf("density %v: height %v, icon %vx%v, gap %v, font %v, text width %v", tc.density, box.Height, icon.Width, icon.Height, row.Gap, label.Style.Size, textWidth)
		}
	}
}

// TestGlanceThemeColors covers normal/hover rendering, transparency and legacy alpha.
func TestGlanceThemeColors(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, hovered := range []bool{false, true} {
			text, normal, hover := woxui.Color{R: 30, A: 40}, woxui.Color{B: 40, A: 50}, woxui.Color{}
			theme := woxcomponent.Theme{QueryText: woxui.Color{R: 100, A: 200}}
			if custom {
				theme.GlanceFontColor, theme.GlanceIconColor, theme.GlanceBackgroundColor, theme.GlanceHoverBackgroundColor = &text, &hover, &normal, &hover
			}
			state := &glanceViewState{hovered: hovered}
			built := state.Build(woxwidget.StateContext{}, GlanceProps{Text: "12:00", Width: 100, Theme: theme, DensityScale: 1}).(woxwidget.Gesture).Child.(woxwidget.Container)
			label := built.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Flexible).Child.(woxwidget.TextBlock)
			wantText, wantBackground := woxui.Color{R: 100, A: 160}, woxui.Color{}
			if hovered {
				wantBackground = woxui.Color{R: 100, A: 20}
			}
			if custom {
				wantText, wantBackground = text, normal
				if hovered {
					wantBackground = hover
				}
				if theme.GlanceIconTint() != hover {
					t.Fatal("transparent icon tint lost")
				}
			}
			if label.Color != wantText || built.Color != wantBackground {
				t.Fatalf("custom=%v hover=%v: unexpected colors", custom, hovered)
			}
		}
	}
}
