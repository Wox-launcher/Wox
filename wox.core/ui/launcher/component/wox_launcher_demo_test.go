package component

import (
	"testing"

	"wox/common"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A preview uses the same free span as the text and accessory it displays.
func TestDemoQueryFreeSpace(t *testing.T) {
	var got woxui.Rect
	set := &ThemeSurfaceSet{
		Views: common.ThemeSurfaces{"QueryBox": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{MinFreeWidth: 80}}}},
		Items: map[string]*woxwidget.ImageSurface{"QueryBox": {Underlay: func(_ *woxui.DisplayList, r woxui.Rect, _ float32) { got = r }}},
	}
	p := LauncherDemoProps{Theme: Theme{Surfaces: set}, Opacity: 1,
		QueryParts:     []LauncherDemoQueryPart{{Text: "海湾", Selected: true}, {Caret: true}, {Text: " maps"}},
		QueryAccessory: woxwidget.Container{Width: 40, Height: 20}}
	builder := demoQuery(p, 55, 255).(woxwidget.TextLayoutBuilder)
	for _, width := range []float32{500, 120, 420} {
		box := builder.Build(woxui.Size{Width: width, Height: 55}, fixedWidthMeasurer{charWidth: 10}).(woxwidget.Container)
		box.Surface.Paint(&woxui.DisplayList{}, woxui.Rect{Width: width, Height: 55}, 0)
		// Left padding, seven characters and caret use 80. The accessory,
		// its gap and the right padding use 58.
		want := woxui.Rect{X: 80, Width: max(0, width-138), Height: 55}
		if got != want {
			t.Fatalf("preview %v: got %v, want %v", width, got, want)
		}
	}
}

// The panel preview only mutes the selection for the frames in which it is visible.
func TestDemoActionPanelInactiveSelection(t *testing.T) {
	active, hover := woxui.Color{R: 80, A: 255}, woxui.Color{G: 50, A: 60}
	props := LauncherDemoProps{
		Width: 600, Height: 300, Opacity: 1, Results: []LauncherDemoResult{{Title: "Document", Selected: true}},
		Theme: Theme{SelectedBackground: active, ResultItemHoverBackgroundColor: &hover},
	}
	for _, progress := range []float32{0, .5, 1, 0} {
		props.ActionProgress = progress
		demo := WoxLauncherDemo(props).(woxwidget.Clip).Child.(woxwidget.Stack)
		row := demo.Children[2].Child.(woxwidget.Container)
		want := active
		if progress > 0 {
			want = hover
		}
		if row.Color != want || !props.Results[0].Selected || props.Results[0].Hovered {
			t.Fatalf("progress %v: row color %v, source %+v", progress, row.Color, props.Results[0])
		}
	}
}

// TestDemoEditorGeometry keeps explicit zero corners and asymmetric spacing visible in the editor.
func TestDemoEditorGeometry(t *testing.T) {
	zero := 0
	geometry := &LauncherDemoGeometry{AppPadding: woxwidget.Insets{Left: 2, Top: 4, Right: 6, Bottom: 8}, ResultPadding: woxwidget.Insets{Left: 3, Top: 5, Right: 7}, ItemPadding: woxwidget.Insets{Left: 9, Top: 2, Right: 11, Bottom: 4}, ActionPadding: woxwidget.Insets{Left: 2, Top: 3, Right: 4, Bottom: 5}, ToolbarPadding: woxwidget.Insets{Left: 7, Right: 9}}
	props := LauncherDemoProps{Width: 600, Height: 400, Opacity: 1, ShowQuery: true, ShowToolbar: true, Geometry: geometry, Theme: Theme{QuerySeparatorThickness: &zero, ResultItemActiveIndicatorWidth: &zero}, Results: []LauncherDemoResult{{Title: "Result"}}}
	demo := WoxLauncherDemo(props).(woxwidget.Clip).Child.(woxwidget.Stack)
	query := demo.Children[2]
	if query.Left != 2 || query.Top != 4 || query.Right != 6 || query.Child.(woxwidget.Container).Radius != 0 {
		t.Fatal("query lost zero corners or asymmetric window padding")
	}
	rowSlot := demo.Children[3]
	row := rowSlot.Child.(woxwidget.Container)
	if rowSlot.Left != 5 || rowSlot.Right != 13 || rowSlot.Top != 64 || row.Padding != geometry.ItemPadding || row.Radius != 0 {
		t.Fatal("result lost edited spacing or zero corners")
	}
	panel := demoActionPanel(props, 300, 220, 255).(woxwidget.Container)
	if panel.Padding != geometry.ActionPadding {
		t.Fatal("action padding ignored")
	}
	children := panel.Child.(woxwidget.Flex).Children
	actionQuery := children[len(children)-1].(woxwidget.Container).Child.(woxwidget.Container)
	if actionQuery.Radius != 0 {
		t.Fatal("action query zero corners ignored")
	}
	toolbar := demoToolbar(props, 40, 12, 255).(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Stack)
	if toolbar.Children[2].Child.(woxwidget.Container).Padding != geometry.ToolbarPadding {
		t.Fatal("toolbar padding ignored")
	}
}

func TestDemoCustomChromePreservesAlpha(t *testing.T) {
	for _, alpha := range []uint8{0, 128, 255} {
		background := woxui.Color{R: 23, G: 42, B: 61, A: alpha}
		demo := WoxLauncherDemo(LauncherDemoProps{Width: 600, Height: 400, Opacity: 1, Background: background, Theme: Theme{AppWindowChrome: true, Background: background}}).(woxwidget.Clip).Child.(woxwidget.Stack)
		if tint := demo.Children[1].Child.(woxwidget.Container).Color; tint != background {
			t.Fatalf("custom chrome tint = %+v, want %+v", tint, background)
		}
	}
}

// TestDemoCustomChromeCorners keeps omitted and explicit radii consistent with the native window.
func TestDemoCustomChromeCorners(t *testing.T) {
	zero, rounded := 0, 28
	for _, radius := range []*int{nil, &zero, &rounded} {
		demo := WoxLauncherDemo(LauncherDemoProps{
			Width: 400, Height: 240, Opacity: 1, ShowToolbar: true,
			Theme: Theme{AppWindowChrome: true, AppBorderRadius: radius},
		}).(woxwidget.Clip)
		children := demo.Child.(woxwidget.Stack).Children
		want := woxui.DefaultWindowCornerRadius
		if radius != nil {
			want = float32(*radius)
		}
		border := children[len(children)-1].Child.(woxwidget.Container)
		want = min(want, min(border.Width, border.Height)/2)
		if border.Radius != want {
			t.Fatalf("preview radius = %g, want %g", border.Radius, want)
		}
	}
}

// Locator outlines follow each scaled key, including the two keys in the secondary action.
func TestDemoToolbarHotkeyHighlight(t *testing.T) {
	flash := woxui.Color{R: 255, A: 255}
	theme := Theme{Controls: ControlTheme{DensityScale: 1.2}}
	for _, target := range []LauncherDemoHighlightTarget{LauncherDemoHighlightNone, LauncherDemoHighlightHotkey, LauncherDemoHighlightToolbarPrimaryHotkey} {
		toolbar := demoToolbar(LauncherDemoProps{Width: 600, Theme: theme, HighlightTarget: target, HighlightColor: flash}, 40, 12, 255).(woxwidget.Container)
		content := toolbar.Child.(woxwidget.Clip).Child.(woxwidget.Stack).Children[2].Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
		primary := content.Children[1].(woxwidget.Container).Child
		for index, chip := range []woxwidget.Widget{primary, content.Children[3]} {
			keys := chip.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
			if len(keys.Children) != index+1 || keys.Gap != 5 {
				t.Fatalf("shortcut %d: got %d keys with gap %v", index, len(keys.Children), keys.Gap)
			}
			for _, child := range keys.Children {
				key := child.(woxwidget.Stack)
				wantHighlight := target == LauncherDemoHighlightHotkey || index == 0 && target == LauncherDemoHighlightToolbarPrimaryHotkey
				if wantHighlight {
					border := key.Children[1].Child.(woxwidget.Container)
					key = key.Children[0].Child.(woxwidget.Stack)
					if border.Width != key.Width || border.Height != key.Height || border.Radius != 5 || border.BorderColor != flash {
						t.Fatal("hotkey highlight must follow the keycap bounds")
					}
				}
				if key.Height != 24 || key.Children[2].Child.(woxwidget.Align).Child.(woxwidget.Text).Style.Size != 13 {
					t.Fatal("preview must use the same large keycaps as the live toolbar")
				}
			}
		}
	}
}

// A fade applies once to the finished group, preserving transparent theme overrides.
func TestDemoHotkeyOpacityAndSelection(t *testing.T) {
	active, transparent := woxui.Color{G: 100, A: 140}, woxui.Color{}
	props := LauncherDemoProps{Theme: Theme{ActionItemActiveHotkeyFontColor: &active, ActionItemActiveHotkeyBackgroundColor: &transparent}}
	chip, _ := demoHotkey(props, HotkeyProps{Selected: true, Labels: []string{"J"}, Background: active}, 128, false)
	fade := chip.(woxwidget.Opacity)
	key := fade.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Stack)
	if fade.Value != float32(128)/255 || key.Children[0].Child.(woxwidget.Container).Color != transparent || key.Children[2].Child.(woxwidget.Align).Child.(woxwidget.Text).Color != active {
		t.Fatal("preview fade changed selected or transparent keycap colors")
	}
}

// TestDemoActionDividerHighlight makes even a transparent divider discoverable without changing layout.
func TestDemoActionDividerHighlight(t *testing.T) {
	transparent := woxui.Color{}
	flash := woxui.Color{R: 255, G: 100, A: 255}
	props := LauncherDemoProps{Theme: Theme{ActionContainerDividerColor: &transparent}, HighlightTarget: LauncherDemoHighlightActionDivider, HighlightColor: flash}
	panel := demoActionPanel(props, 300, 200, 255).(woxwidget.Container)
	highlight := panel.Child.(woxwidget.Flex).Children[1].(woxwidget.Stack)
	line := highlight.Children[0].Child.(woxwidget.Align).Child.(woxwidget.Container)
	overlay := highlight.Children[1].Child.(woxwidget.Container)
	if highlight.Height != demoActionHeaderGap || line.Color != transparent || overlay.BorderColor != flash || overlay.BorderWidth != 2 {
		t.Fatal("divider highlight lost geometry, alpha or visible outline")
	}
}

// TestDemoActionPanelBorder preserves edge opacity and explicit width in previews.
func TestDemoActionPanelBorder(t *testing.T) {
	color := woxui.Color{R: 80, G: 150, B: 100, A: 90}
	for _, width := range []float32{0, 1, 2} {
		panel := demoActionPanel(LauncherDemoProps{Theme: Theme{ActionBorder: color, ActionBorderWidth: width, ActionContainerRadius: 12, ActionItemRadius: 6}}, 300, 200, 128).(woxwidget.Container)
		row := panel.Child.(woxwidget.Flex).Children[2].(woxwidget.Container)
		if !panel.Floating {
			t.Fatal("action preview must use the live panel's frosted material")
		}
		if panel.Radius != 12 || row.Radius != 6 {
			t.Fatalf("preview radii = %v/%v", panel.Radius, row.Radius)
		}
		if panel.BorderWidth != width || panel.BorderColor != demoColorOpacity(color, float32(128)/255) {
			t.Fatalf("width %v: unexpected preview border %#v", width, panel)
		}
	}
}

// TestDemoToolbarIndependentDivider checks the same theme geometry and alpha as production.
func TestDemoToolbarIndependentDivider(t *testing.T) {
	for _, width := range []float32{0, 2} {
		color := woxui.Color{R: 40, G: 100, B: 80, A: 80}
		props := LauncherDemoProps{Width: 600, Opacity: 0.5, Theme: Theme{ToolbarBorder: color, ToolbarBorderWidth: width}}
		toolbar := demoToolbar(props, 40, 12, 128).(woxwidget.Container)
		divider := toolbar.Child.(woxwidget.Clip).Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Painter)
		if divider.Height != width {
			t.Fatalf("divider height = %v, want %v", divider.Height, width)
		}
		actual, expected := &woxui.DisplayList{}, &woxui.DisplayList{}
		bounds := woxui.Rect{Width: 600, Height: width}
		divider.Paint(actual, bounds)
		if width > 0 {
			expected.FillRect(bounds, demoColorOpacity(color, 0.5))
		}
		if err := actual.Compare(expected); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDemoResultActiveLeftBorder keeps theme previews consistent with launcher selection.
func TestDemoResultActiveLeftBorder(t *testing.T) {
	color := woxui.Color{R: 40, G: 160, A: 255}
	for _, selected := range []bool{false, true} {
		row := demoResultRow(LauncherDemoProps{Theme: Theme{SelectedBorderLeftWidth: 4, SelectedBorderLeftColor: color, Cursor: woxui.Color{A: 255}}}, LauncherDemoResult{Title: "Title", Selected: selected}, 300, 56, 128).(woxwidget.Container)
		want := float32(0)
		if selected {
			want = 4
		}
		if row.LeftBorderWidth != want || (selected && row.LeftBorderColor != demoColorOpacity(color, float32(128)/255)) {
			t.Fatalf("selected=%t: unexpected preview border %#v", selected, row)
		}
	}
}

func TestWoxLauncherDemoOwnsSharedWindowChrome(t *testing.T) {
	backdrop := &woxui.Image{}
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 240, Backdrop: backdrop, Background: woxui.Color{A: 180}, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		Theme: Theme{QueryText: woxui.Color{A: 255}, PreviewSplit: woxui.Color{A: 90}}, Query: "query",
		Results: []LauncherDemoResult{{Title: "result"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children

	if image := children[0].Child.(woxwidget.Image); image.Source != backdrop || image.Fit != woxwidget.ImageFitCover {
		t.Fatalf("launcher demo backdrop = %#v, want covered wallpaper crop", children[0].Child)
	}
	border := children[len(children)-1].Child.(woxwidget.Container)
	if border.Radius != 12 || border.BorderWidth != 1 {
		t.Fatalf("launcher demo border = %#v, want shared 12px window chrome", border)
	}
	toolbar := children[len(children)-2].Child.(woxwidget.Container).Child.(woxwidget.Clip)
	fill := toolbar.Child.(woxwidget.Stack).Children[0]
	if fill.Top != -12 {
		t.Fatalf("toolbar fill top = %v, want the rounded material extended above the footer clip", fill.Top)
	}
	if box := fill.Child.(woxwidget.Container); !box.Floating || box.Radius != 12 || box.Height != toolbar.Height+12 {
		t.Fatalf("toolbar fill = %#v, want floating material clipped to the 12px window corners", box)
	}
}

func TestDemoToolbarRespectsThemeMaterial(t *testing.T) {
	material := woxui.DefaultFloatingMaterialStyle()
	material.Brightness = .3
	for _, tc := range []struct {
		name            string
		backgroundAlpha uint8
		tint            woxui.Color
		material        *woxui.FloatingMaterialStyle
		floating        bool
	}{
		{"clear", 191, woxui.Color{}, nil, false},
		{"glass", 148, woxui.Color{R: 22, G: 22, B: 26, A: 4}, nil, false},
		{"dark", 224, woxui.Color{R: 27, G: 30, B: 37, A: 4}, nil, false},
		{"light", 232, woxui.Color{R: 249, G: 251, B: 255, A: 4}, nil, false},
		{"strong tint", 191, woxui.Color{R: 35, G: 41, B: 51, A: 178}, nil, true},
		{"opaque window", 255, woxui.Color{A: 4}, nil, true},
		{"custom blur", 191, woxui.Color{}, &material, true},
	} {
		props := LauncherDemoProps{Width: 520, Opacity: 1, Theme: Theme{
			Background: woxui.Color{A: tc.backgroundAlpha}, ToolbarBackground: tc.tint, ToolbarMaterial: tc.material,
		}}
		toolbar := demoToolbar(props, 40, 12, 255).(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Stack)
		fill := toolbar.Children[0].Child.(woxwidget.Container)
		if fill.Floating != tc.floating || fill.Color != tc.tint || fill.Material != tc.material {
			t.Errorf("%s: floating=%t color=%v material=%v", tc.name, fill.Floating, fill.Color, fill.Material)
		}
	}
}

func TestWoxLauncherDemoKeepsThemedChromeWhileFading(t *testing.T) {
	backdrop := &woxui.Image{Width: 10, Height: 10}
	background := woxui.Color{R: 22, G: 22, B: 26, A: 180}
	fading := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 240, Backdrop: backdrop, Background: background, ShowQuery: true, ShowToolbar: true,
		Theme: Theme{QueryText: woxui.Color{A: 255}, Background: background}, Query: "query", Opacity: .4,
	}).(woxwidget.Clip)
	children := fading.Child.(woxwidget.Stack).Children
	if image := children[0].Child.(woxwidget.Image); image.Source != backdrop {
		t.Fatal("fading demo dropped the blurred wallpaper underlay")
	}
	if mica := children[1].Child.(woxwidget.Container); mica.Color.A != demoMicaColor(background).A {
		t.Fatalf("fading mica alpha = %d, want rest chrome so the window does not punch through the previous scene", mica.Color.A)
	}
}

func TestWoxLauncherDemoKeepsQuietWindowHairline(t *testing.T) {
	glass := launcherDemoBorderColor(t, woxui.Color{R: 255, G: 255, B: 255, A: 41})
	if glass != (woxui.Color{R: 255, G: 255, B: 255, A: 41}) {
		t.Fatalf("glass hairline = %#v, want the theme's 0.16 white split", glass)
	}
	opaque := launcherDemoBorderColor(t, woxui.Color{R: 255, G: 255, B: 255, A: 255})
	if opaque.A != demoWindowBorderMaxAlpha {
		t.Fatalf("opaque split alpha = %d, want capped window chrome %d", opaque.A, demoWindowBorderMaxAlpha)
	}
}

func launcherDemoBorderColor(t *testing.T, split woxui.Color) woxui.Color {
	t.Helper()
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 180, Opacity: 1, ShowQuery: true, Theme: Theme{PreviewSplit: split}, Query: "query",
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	return children[len(children)-1].Child.(woxwidget.Container).BorderColor
}

func TestWoxLauncherDemoCentersResultContent(t *testing.T) {
	row := demoResultRow(LauncherDemoProps{Theme: Theme{}}, LauncherDemoResult{Title: "Result", Subtitle: "Subtitle", Tail: "P1"}, 400, 56, 255).(woxwidget.Container)
	content := row.Child.(woxwidget.Flex)
	text := content.Children[1].(woxwidget.Clip).Child.(woxwidget.Align)
	icon := content.Children[0].(woxwidget.Align)
	tail := content.Children[2].(woxwidget.Align)

	labels := text.Child.(woxwidget.Flex).Children
	titleStyle := labels[0].(woxwidget.Text).Style
	subtitleStyle := labels[1].(woxwidget.Text).Style
	tailStyle := tail.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Text).Style
	if titleStyle.Size != 14 || titleStyle.Weight != woxui.FontWeightMedium || subtitleStyle.Weight != woxui.FontWeightRegular || tailStyle.Weight != woxui.FontWeightRegular {
		t.Fatalf("demo title/subtitle/tail styles = %+v / %+v / %+v, want 14 medium / regular / regular", titleStyle, subtitleStyle, tailStyle)
	}
	if row.Width != 400 || row.Height != 56 || row.Padding.Top != 3 || icon.Height != 50 || text.Height != 50 || tail.Height != 50 || text.Vertical != .5 {
		t.Fatalf("result alignment = %#v, want vertically centered shared row", content)
	}
}

func TestWoxLauncherDemoResultTailPadsHorizontalText(t *testing.T) {
	row := demoResultRow(LauncherDemoProps{Theme: Theme{}}, LauncherDemoResult{Title: "Result", Tail: "已就绪"}, 400, 56, 255).(woxwidget.Container)
	tail := row.Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Container)
	inner := tail.Child.(woxwidget.Align)
	if tail.Padding.Left != 7 || tail.Padding.Right != 7 || tail.Width != 47 || inner.Width != 33 {
		t.Fatalf("result tail = width %v padding %#v inner %v, want 7px inset around CJK text", tail.Width, tail.Padding, inner.Width)
	}
}

// TestDemoTailSelection keeps tag geometry stable when only the selection fill changes.
func TestDemoTailSelection(t *testing.T) {
	radius, horizontal, vertical := 5, 6, 2
	normal, selected := woxui.Color{}, woxui.Color{R: 238, A: 12}
	theme := Theme{
		ResultItemTailPaddingHorizontal: &horizontal, ResultItemTailPaddingVertical: &vertical, ResultItemTailBorderRadius: &radius,
		ResultItemTailBackgroundColor: &normal, ResultItemActiveTailBackgroundColor: &selected,
	}
	for _, active := range []bool{false, true} {
		row := demoResultRow(LauncherDemoProps{Theme: theme}, LauncherDemoResult{Title: "Weather", Tail: "Plugin Store", Selected: active}, 400, 56, 255).(woxwidget.Container)
		tail := row.Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Container)
		want := normal
		if active {
			want = selected
		}
		if tail.Height != 18 || tail.Radius != 5 || tail.Padding.Left != 6 || tail.Padding.Right != 6 || tail.Color != want {
			t.Fatalf("selected %t: unexpected preview tag %+v", active, tail)
		}
	}
}

func TestWoxLauncherDemoKeepsQueryPartsAdjacent(t *testing.T) {
	query := demoQuery(LauncherDemoProps{Opacity: 1, QueryParts: []LauncherDemoQueryPart{
		{Text: "wpm", Color: woxui.Color{A: 255}}, {Text: " install", Color: woxui.Color{A: 255}},
	}}, 55, 255).(woxwidget.Container)
	querySlot := query.Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align)
	parts := querySlot.Child.(woxwidget.Flex)

	if _, firstIsText := parts.Children[0].(woxwidget.Text); !firstIsText {
		t.Fatalf("query part = %T, want directly measured text", parts.Children[0])
	}
	if _, secondIsText := parts.Children[1].(woxwidget.Text); !secondIsText {
		t.Fatalf("query part = %T, want adjacent directly measured text", parts.Children[1])
	}
	if parts.CrossAxisAlignment != woxwidget.CrossAxisCenter || parts.Children[0].(woxwidget.Text).Style.Size != QueryFontSize {
		t.Fatalf("query alignment = %#v, want production query typography and centerline", parts)
	}
	if querySlot.Height != 55 || querySlot.Vertical != .5 {
		t.Fatalf("query slot alignment = %#v, want full-height vertical center", querySlot)
	}
}

// The growing result must not paint through a transparent toolbar.
func TestDemoTransparentToolbarDuringReveal(t *testing.T) {
	for _, background := range []woxui.Color{{A: 255}, {R: 255, G: 255, B: 255, A: 255}} {
		props := LauncherDemoProps{
			Width: 520, Height: 192, Opacity: 1, ShowQuery: true, ShowToolbar: true, TransparentToolbar: true,
			Theme:       Theme{Background: background, ToolbarBackground: woxui.Color{R: 255, A: 255}, ToolbarBorderWidth: 1},
			FadeResults: true, ResultsOpacity: .5, Results: []LauncherDemoResult{{Title: "2", Selected: true}},
		}
		demo := LauncherDemoWindow(props)
		children := demo.Child.(woxwidget.Stack).Children
		row, toolbar := children[len(children)-3], children[len(children)-2]
		clip := row.Child.(woxwidget.Clip)
		if clip.Height <= 0 || row.Top+clip.Height != toolbar.Top {
			t.Fatal("revealed result should stop at the toolbar")
		}
		actions := toolbar.Child.(woxwidget.Container)
		if actions.Floating || actions.Color.A != 0 || actions.Surface != nil || actions.Height+toolbar.Top != demo.Height {
			t.Fatal("transparent toolbar should leave the window background visible")
		}
		if len(actions.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children) != 4 {
			t.Fatal("both action labels and shortcuts should remain visible")
		}
	}
}

func TestWoxLauncherDemoCollapsesFadedResults(t *testing.T) {
	results := []LauncherDemoResult{{Title: "One"}, {Title: "Two"}, {Title: "Three"}}
	hidden := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 260, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		FadeResults: true, ResultsOpacity: 0, Results: results,
	}).(woxwidget.Clip)
	shown := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 260, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		FadeResults: true, ResultsOpacity: 1, Results: results,
	}).(woxwidget.Clip)

	if hidden.Height != 113 {
		t.Fatalf("collapsed faded demo height = %.0f, want query plus toolbar only", hidden.Height)
	}
	if shown.Height <= hidden.Height {
		t.Fatalf("visible demo height = %.0f, collapsed height = %.0f, want results to grow the window", shown.Height, hidden.Height)
	}
}

func TestWoxLauncherDemoUsesProductionLauncherGeometry(t *testing.T) {
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 600, Height: 320, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		Results: []LauncherDemoResult{{Title: "Result"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	query := children[2]
	result := children[3]

	if query.Left != 10 || query.Top != 10 || result.Left != 10 || result.Top != 73 || result.Child.(woxwidget.Container).Height != 56 {
		t.Fatalf("launcher geometry = query %.0f/%.0f result %.0f/%.0f/%.0f", query.Left, query.Top, result.Left, result.Top, result.Child.(woxwidget.Container).Height)
	}
}

func TestWoxLauncherDemoUsesAuthoredQueryGeometry(t *testing.T) {
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 600, Height: 320, Opacity: 1, ShowQuery: true, ShowToolbar: true,
		Theme:   Theme{QueryRadius: 16, AppPadding: woxwidget.Insets{Left: 12, Top: 12, Right: 12, Bottom: 12}},
		Results: []LauncherDemoResult{{Title: "Result"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	query := children[2]
	if query.Left != 12 || query.Top != 12 {
		t.Fatalf("query inset = %.0f/%.0f, want authored AppPadding 12", query.Left, query.Top)
	}
	if box := query.Child.(woxwidget.Container); box.Radius != 16 {
		t.Fatalf("query radius = %.0f, want authored QueryBoxBorderRadius 16", box.Radius)
	}
}

func TestWoxLauncherDemoHonorsCatalogTypeOverrides(t *testing.T) {
	query := demoQuery(LauncherDemoProps{Opacity: 1, Query: "Preview", QueryFontSize: 14}, 40, 255).(woxwidget.Container)
	text := query.Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if query.Height != 40 || text.Style.Size != 14 {
		t.Fatalf("catalog query = height %.0f size %.0f, want compact 40/14", query.Height, text.Style.Size)
	}
}

func TestWoxLauncherDemoResultTailUsesTailColor(t *testing.T) {
	subtitle := woxui.Color{R: 10, G: 20, B: 30, A: 255}
	tail := woxui.Color{R: 200, G: 80, B: 40, A: 255}
	selectedTail := woxui.Color{R: 40, G: 180, B: 90, A: 255}
	theme := Theme{ResultSubtitle: subtitle, ResultTail: tail, SelectedTail: selectedTail}

	normal := demoResultRow(LauncherDemoProps{Theme: theme}, LauncherDemoResult{Title: "Result", Subtitle: "Subtitle", Tail: "P1"}, 400, 56, 255).(woxwidget.Container)
	if got := launcherDemoResultTailText(t, normal); got != tail {
		t.Fatalf("unselected result tail color = %#v, want %#v", got, tail)
	}
	if got := launcherDemoResultSubtitleText(t, normal); got != subtitle {
		t.Fatalf("result subtitle color = %#v, want %#v", got, subtitle)
	}

	selected := demoResultRow(LauncherDemoProps{Theme: theme}, LauncherDemoResult{Title: "Result", Subtitle: "Subtitle", Tail: "P1", Selected: true}, 400, 56, 255).(woxwidget.Container)
	if got := launcherDemoResultTailText(t, selected); got != selectedTail {
		t.Fatalf("selected result tail color = %#v, want %#v", got, selectedTail)
	}
}

func launcherDemoResultTailText(t *testing.T, row woxwidget.Container) woxui.Color {
	t.Helper()
	tail := row.Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Container)
	return tail.Child.(woxwidget.Align).Child.(woxwidget.Text).Color
}

func launcherDemoResultSubtitleText(t *testing.T, row woxwidget.Container) woxui.Color {
	t.Helper()
	labels := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Clip).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	return labels.Children[1].(woxwidget.Text).Color
}

func TestWoxLauncherDemoHighlightsSelectedResultTail(t *testing.T) {
	row := demoResultRow(LauncherDemoProps{
		Theme: Theme{}, HighlightTarget: LauncherDemoHighlightSelectedTail, HighlightColor: woxui.Color{A: 255},
	}, LauncherDemoResult{Title: "Result", Tail: "Live", Selected: true}, 400, 56, 255).(woxwidget.Container)
	tail := row.Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Stack)
	if overlay := tail.Children[1].Child.(woxwidget.Container); overlay.BorderWidth != 2 {
		t.Fatalf("selected result tail highlight = %#v, want a local 2px highlight", overlay)
	}
}

func TestWoxLauncherDemoHighlightsOnlyResultSubtitle(t *testing.T) {
	row := demoResultRow(LauncherDemoProps{
		Theme: Theme{}, HighlightTarget: LauncherDemoHighlightResultSubtitle, HighlightColor: woxui.Color{A: 255},
	}, LauncherDemoResult{Title: "Result", Subtitle: "Subtitle"}, 400, 56, 255).(woxwidget.Container)
	labels := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Clip).Child.(woxwidget.Align).Child.(woxwidget.Flex)

	if _, titleHighlighted := labels.Children[0].(woxwidget.Container); titleHighlighted {
		t.Fatal("result title was highlighted while locating subtitle")
	}
	if subtitle, ok := labels.Children[1].(woxwidget.Container); !ok || subtitle.BorderWidth != 2 {
		t.Fatalf("result subtitle highlight = %#v, want a local 2px highlight", labels.Children[1])
	}
}

func TestWoxLauncherDemoPreservesTransparentThemeColors(t *testing.T) {
	transparent := woxui.Color{R: 255, G: 255, B: 255}
	if demoColorOpacity(transparent, 1).A != 0 {
		t.Fatal("transparent demo color became opaque")
	}
	mica := demoMicaColor(woxui.Color{R: 22, G: 22, B: 26, A: 133})
	if mica.A < 163 || mica.A > 219 {
		t.Fatalf("demo mica alpha = %d, want 0.64-0.86", mica.A)
	}
}

func TestWoxLauncherDemoUsesLightUnderlayForLightThemesWithoutBackdrop(t *testing.T) {
	lightBg := woxui.Color{R: 236, G: 240, B: 240, A: 165}
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 240, Background: lightBg, ShowQuery: true, ShowToolbar: true,
		Theme: Theme{QueryText: woxui.Color{A: 255}, Background: lightBg}, Query: "query", Opacity: 1,
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	underlay := children[0].Child.(woxwidget.Container)
	if underlay.Color.R < 200 || underlay.Color.G < 200 || underlay.Color.B < 200 {
		t.Fatalf("light theme fallback underlay = %#v, want bright neutral instead of black", underlay.Color)
	}
	mica := demoMicaColor(lightBg)
	if mica.A < 214 || mica.A > 240 {
		t.Fatalf("light demo mica alpha = %d, want 0.84-0.94", mica.A)
	}
}

func TestDemoActionPanelLabelsAndFooter(t *testing.T) {
	props := LauncherDemoProps{
		Width: 600, Opacity: 1, ActionProgress: 1, Query: "wox search",
		PanelLabels: LauncherDemoPanelLabels{Header: "操作", Search: "搜索操作…", Select: "选择", Close: "关闭"},
		Theme:       Theme{ActionQueryBackground: woxui.Color{A: 48}},
	}
	panel := demoActionPanel(props, 300, 220, 255).(woxwidget.Container)
	rows := panel.Child.(woxwidget.Flex).Children
	search := rows[len(rows)-1].(woxwidget.Container).Child.(woxwidget.Container)
	hint := search.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.TextBlock)
	if rows[0].(woxwidget.Text).Value != "操作" || search.Color != props.Theme.ActionQueryBackground || hint.Value != "搜索操作…" {
		t.Fatal("the demo should show panel guidance independent of the launcher query")
	}
	toolbar := demoToolbar(props, 40, 12, 255).(woxwidget.Container)
	content := toolbar.Child.(woxwidget.Clip).Child.(woxwidget.Stack).Children[2].Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if content.Children[0].(woxwidget.Flexible).Child.(woxwidget.TextBlock).Value != "选择" || content.Children[2].(woxwidget.Flexible).Child.(woxwidget.TextBlock).Value != "关闭" {
		t.Fatal("the demo footer should follow the open panel")
	}
}

func TestWoxLauncherDemoActionRowsLeadWithIcons(t *testing.T) {
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 400, Height: 280, Opacity: 1, ShowQuery: true, ShowToolbar: true, ActionProgress: 1,
		Query: "query", ActionCopy: "Copy", ActionMore: "More",
		Results: []LauncherDemoResult{{Title: "result"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	panel := children[len(children)-2].Child.(woxwidget.Container)
	rows := panel.Child.(woxwidget.Flex).Children
	if len(rows) < 4 {
		t.Fatalf("action panel children = %d, want header, divider, and two action rows", len(rows))
	}
	for index, row := range []woxwidget.Widget{rows[2], rows[3]} {
		content := row.(woxwidget.Container).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Clip).Child.(woxwidget.Flex)
		if len(content.Children) < 2 {
			t.Fatalf("action row %d children = %d, want leading icon plus label", index, len(content.Children))
		}
		iconSlot := content.Children[0].(woxwidget.Align)
		if iconSlot.Width != 37 || iconSlot.Height != 38 || iconSlot.Vertical != .5 {
			t.Fatalf("action row %d icon align = %#v, want a 37x38 vertically centered slot", index, iconSlot)
		}
		center := iconSlot.Child.(woxwidget.Container).Child.(woxwidget.Align)
		icon, ok := center.Child.(woxwidget.Image)
		if !ok || icon.Source == nil || icon.Width != 20 || icon.Height != 20 || center.Width != 22 || center.Horizontal != .5 {
			t.Fatalf("action row %d icon = %#v, want the shared 20px action glyph", index, iconSlot.Child)
		}
		label := content.Children[1].(woxwidget.Align)
		if label.Height != 38 || label.Vertical != .5 {
			t.Fatalf("action row %d label align = %#v, want vertically centered in the row", index, label)
		}
	}
}

func TestWoxLauncherDemoActionPanelFitsActionRowsBelowQuery(t *testing.T) {
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 600, Height: 320, Opacity: 1, ShowQuery: true, ShowToolbar: true, ActionProgress: 1,
		Query: "query", Results: []LauncherDemoResult{{Title: "One"}, {Title: "Two"}, {Title: "Three"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	slot := children[len(children)-2]
	panel := slot.Child.(woxwidget.Container)
	if panel.Height != demoActionPanelHeight() {
		t.Fatalf("action panel height = %v, want content height %v for two actions", panel.Height, demoActionPanelHeight())
	}
	if slot.Top < 65 {
		t.Fatalf("action panel top = %v, want to stay below the query box", slot.Top)
	}
}

func TestWoxLauncherDemoReservesPreviewAboveToolbar(t *testing.T) {
	demo := WoxLauncherDemo(LauncherDemoProps{
		Width: 600, Height: 320, Opacity: 1, ShowQuery: true, ShowToolbar: true, ResultWidth: 350,
		Preview: woxwidget.Container{Width: 234, Height: 201},
		Results: []LauncherDemoResult{{Title: "One"}, {Title: "Two"}, {Title: "Three"}},
	}).(woxwidget.Clip)
	children := demo.Child.(woxwidget.Stack).Children
	preview := children[len(children)-3]
	toolbar := children[len(children)-2]
	previewClip := preview.Child.(woxwidget.Clip)

	if gap := toolbar.Top - (preview.Top + previewClip.Height); gap != 10 {
		t.Fatalf("preview/toolbar gap = %.0f, want 10px app padding above the toolbar", gap)
	}
}

func TestWoxLauncherDemoHidesPreviewUntilTypedQueryResultsFadeIn(t *testing.T) {
	props := LauncherDemoProps{
		Width: 600, Height: 320, Opacity: 1, ShowQuery: true, ShowToolbar: true, ResultWidth: 350,
		Preview: woxwidget.Container{Width: 234, Height: 201}, FadeResults: true,
		Results: []LauncherDemoResult{{Title: "One"}, {Title: "Two"}, {Title: "Three"}},
	}
	typing := WoxLauncherDemo(props).(woxwidget.Clip)
	if typing.Height != 113 {
		t.Fatalf("typed-query demo height before results = %.0f, want query plus toolbar", typing.Height)
	}
	props.ResultsOpacity = 1
	done := WoxLauncherDemo(props).(woxwidget.Clip)
	children := done.Child.(woxwidget.Stack).Children
	if done.Height != 320 {
		t.Fatalf("typed-query demo height after results = %.0f, want the preview pane", done.Height)
	}
	if _, ok := children[len(children)-3].Child.(woxwidget.Clip); !ok {
		t.Fatal("typed-query demo dropped the preview after results appeared")
	}
}

func TestDemoCornerLocatorKeepsContentAndUsesUnfilledPainter(t *testing.T) {
	child := woxwidget.Container{Width: 100, Height: 40}
	for _, radius := range []float32{0, 8, 100} {
		result := demoHighlight(child, 100, 40, radius, true, woxui.Color{R: 255, A: 255}, true).(woxwidget.Stack)
		if len(result.Children) != 2 {
			t.Fatal("locator must preserve content and add one overlay")
		}
		painter, ok := result.Children[1].Child.(woxwidget.Painter)
		if !ok || painter.Width != 100 || painter.Height != 40 {
			t.Fatal("corner locator must not use a filled rectangle")
		}
		painter.Paint(&woxui.DisplayList{}, woxui.Rect{X: 10, Y: 20, Width: 100, Height: 40})
	}
}

// Real artwork follows the row fade without inheriting the placeholder background or tint.
func TestLauncherDemoResultArtwork(t *testing.T) {
	source := &woxui.Image{Width: 56, Height: 56}
	result := LauncherDemoResult{Icon: source, Glyph: "=", GlyphColor: woxui.Color{R: 255, A: 255}}
	icon := func(alpha uint8) woxwidget.Widget {
		row := demoResultRow(LauncherDemoProps{}, result, 400, 56, alpha).(woxwidget.Container)
		return row.Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child
	}
	image := icon(255).(woxwidget.Image)
	if image.Source != source || image.Width != 28 || image.Height != 28 || image.Fit != woxwidget.ImageFitContain {
		t.Fatalf("unexpected demo icon: %+v", image)
	}
	fade := icon(128).(woxwidget.Opacity)
	if fade.Value != float32(128)/255 || fade.Child.(woxwidget.Image).Source != source {
		t.Fatal("the original icon must fade with the result")
	}
	result.Icon = nil
	if _, ok := icon(255).(woxwidget.Container); !ok {
		t.Fatal("glyph-only demos must retain their tinted background")
	}
}
