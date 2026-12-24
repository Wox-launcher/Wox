package preview

import (
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// The normal 440-unit preview fits three groups, nine bindings and one line of help.
func TestHotkeyOverviewViewportAndScroll(t *testing.T) {
	entry := HotkeyOverviewPreviewEntry{Action: "Open Wox", RawShortcut: "cmd+space", Labels: []string{"Cmd", "Space"}, Source: "Settings"}
	detail := HotkeyOverviewPreviewEntry{Action: "Close current window", Detail: "Hides the Launcher.", RawShortcut: "cmd+w", Labels: []string{"Cmd", "W"}, Source: "Built-in"}
	props := HotkeyOverviewPreviewProps{
		Width: 772, Height: 440, Theme: testHotkeyOverviewTheme(),
		HotkeyOverview: HotkeyOverview{Title: "Hotkeys", Count: "10 shortcuts", Sections: []HotkeyOverviewPreviewSection{
			{Title: "Global", Source: entry.Source, Entries: []HotkeyOverviewPreviewEntry{entry, entry}},
			{Title: "Wox windows", Source: detail.Source, Entries: []HotkeyOverviewPreviewEntry{entry, detail}},
			{Title: "Launcher", Entries: []HotkeyOverviewPreviewEntry{entry, entry, entry, entry, entry, entry}},
		}},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return HotkeyOverviewPreviewView(props) })
	t.Cleanup(host.Dispose)
	host.AttachServices(terminalPreviewHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 2, PixelSize: woxui.PixelSize{Width: 1544, Height: 880}}
	bounds := func(id string) woxui.Rect {
		t.Helper()
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == id {
				return node.Bounds
			}
		}
		t.Fatalf("missing %s", id)
		return woxui.Rect{}
	}
	host.Frame(&woxui.DisplayList{}, frame)
	if first, help, ninth := bounds("preview.hotkeys.0.0"), bounds("preview.hotkeys.1.1"), bounds("preview.hotkeys.2.4"); first.Y != 40 || first.Height != 32 || help.Height != 48 || ninth.Y+ninth.Height != 424 {
		t.Fatalf("first=%+v help=%+v ninth=%+v", first, help, ninth)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 140, Y: 112}, Scroll: woxui.Point{Y: -120}})
	host.Frame(&woxui.DisplayList{}, frame)
	if last := bounds("preview.hotkeys.2.5"); last.Y+last.Height != 424 {
		t.Fatalf("last row unreachable: %+v", last)
	}
	props.ID = "filtered"
	host.Frame(&woxui.DisplayList{}, frame)
	if first := bounds("preview.hotkeys.0.0"); first.Y != 40 {
		t.Fatalf("new search inherited stale scroll: %+v", first)
	}
}

// Long localized text and a wide chord must reflow without overflowing the preview.
func TestHotkeyOverviewNarrowLayout(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := testHotkeyOverviewTheme()
		theme.Controls.DensityScale = density
		theme.Controls.Dark = density <= 1
		entry := HotkeyOverviewPreviewEntry{RawShortcut: "ctrl+shift+alt+printscreen", Labels: []string{"Ctrl", "Shift", "Alt", "PrintScreen"},
			Action: strings.Repeat("在系统浏览器中打开网页预览", 3), Detail: strings.Repeat("Search for selected text ", 3), Source: "用户"}
		props := HotkeyOverviewPreviewProps{Width: 176, Height: 550, Theme: theme,
			HotkeyOverview: HotkeyOverview{Sections: []HotkeyOverviewPreviewSection{{Title: "快捷键查询", Entries: []HotkeyOverviewPreviewEntry{entry}}}}}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return HotkeyOverviewPreviewView(props) })
		t.Cleanup(host.Dispose)
		host.AttachServices(terminalPreviewHostServices{})
		if err := host.SetRepaintDebugMode(woxwidget.RepaintDebugVerify); err != nil {
			t.Fatal(err)
		}
		frame := woxui.FrameInfo{Size: woxui.Size{Width: 176, Height: 550}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 264, Height: 825}}
		host.Frame(&woxui.DisplayList{}, frame)
		host.Frame(&woxui.DisplayList{}, frame)
		snapshot := host.Snapshot()
		if len(snapshot.Diagnostics) != 0 {
			t.Fatalf("density %v: %v", density, snapshot.Diagnostics)
		}
		found := false
		for _, node := range snapshot.Tree.Nodes {
			if node.AutomationID == "preview.hotkeys.0.0" {
				found = node.Label == entry.Action && node.Value == "Ctrl Shift Alt PrintScreen" && node.Bounds.Height > theme.Controls.Scaled(48) && node.Bounds.X+node.Bounds.Width <= props.Width
			}
		}
		if !found {
			t.Fatalf("density %v: missing or clipped shortcut: %+v", density, snapshot.Tree.Nodes)
		}
	}
}

// Typed aliases are literal text; only physical keys get the shared launcher keycaps.
func TestHotkeyOverviewRowHierarchy(t *testing.T) {
	props := HotkeyOverviewPreviewProps{Theme: testHotkeyOverviewTheme()}
	entry := HotkeyOverviewPreviewEntry{RawShortcut: "Cmd", Labels: []string{"Cmd"}, Action: "Example", Source: "User"}
	row := hotkeyOverviewEntryRow(props, entry, false, 600).(woxwidget.Container).Child.(woxwidget.Flex)
	title := row.Children[0].(woxwidget.Expanded).Child.(woxwidget.TextBlock)
	keys := row.Children[1].(woxwidget.Container)
	if title.Value != entry.Action || title.Style.Size != woxcomponent.ResultTitleFontSize || title.Style.Weight != woxcomponent.ResultTitleFontWeight || keys.Height != 20 || row.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatalf("unexpected label or keycap: %+v / %+v", title, keys)
	}
	entry.Alias = true
	row = hotkeyOverviewEntryRow(props, entry, true, 600).(woxwidget.Container).Child.(woxwidget.Flex)
	alias := row.Children[1].(woxwidget.Constrained).Child.(woxwidget.TextBlock)
	if alias.Value != "Cmd" || alias.Style.Family != woxui.FontFamilyMonospace {
		t.Fatalf("alias rendered as shortcut: %+v", alias)
	}
}

func testHotkeyOverviewTheme() woxcomponent.Theme {
	return woxcomponent.Theme{
		PreviewText:          woxui.Color{R: 240, G: 240, B: 240, A: 255},
		PreviewPropertyTitle: woxui.Color{R: 180, G: 180, B: 180, A: 255},
		PreviewSplit:         woxui.Color{R: 120, G: 120, B: 120, A: 40},
	}
}
