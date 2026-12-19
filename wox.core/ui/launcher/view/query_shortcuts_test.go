package view

import (
	"testing"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// In a narrow pane the actions move below the labels without clipping the recorder.
func TestQueryShortcutRowLayout(t *testing.T) {
	for _, width := range []float32{300, 350, 740} {
		row := QueryShortcutHint(QueryShortcutHintProps{
			Title: "为常用查询推荐的快捷键", Width: width, Theme: woxcomponent.ControlTheme{DensityScale: 1.2},
			DisableLabel: "Turn off suggestions", Disable: func() {},
			Rows: []QueryShortcutProps{{ID: "shortcut", Label: "Clipboard — a very long translated plugin name", Query: "clipboard fav", Labels: []string{"Ctrl", "Option", "F"}, AddLabel: "Adicionar", DismissLabel: "不再推荐", Status: "快捷键已被占用，请重新录制", Record: func() {}, Blur: func() {}, Add: func() {}, Dismiss: func() {}}},
		})
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return row })
		host.AttachServices(translatedLabelHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 360}, PixelSize: woxui.PixelSize{Width: int(width * 2), Height: 720}, Scale: 2})
		for _, id := range []woxwidget.Key{"query-shortcuts-disable", "shortcut", "shortcut-add", "shortcut-dismiss"} {
			rect, ok := host.BoundsForKey(id)
			if !ok || rect.Width <= 0 || rect.X < 14 || rect.X+rect.Width > width-14 || rect.Y+rect.Height > 360 {
				t.Errorf("width %v, %s bounds %+v, found %v", width, id, rect, ok)
			}
		}
		field, _ := host.BoundsForKey("shortcut")
		add, _ := host.BoundsForKey("shortcut-add")
		dismiss, _ := host.BoundsForKey("shortcut-dismiss")
		if add.Y != dismiss.Y || add.Height != dismiss.Height || (width == 300 && add.Y < field.Y+field.Height) {
			t.Errorf("width %v: misaligned actions or missing wrap: %+v %+v %+v", width, field, add, dismiss)
		}
		disable, _ := host.BoundsForKey("query-shortcuts-disable")
		if disable.Y+disable.Height > field.Y || disable.X+disable.Width < width-15 {
			t.Errorf("width %v: section action must precede the rows and align right: %+v", width, disable)
		}
		host.Dispose()
	}
}
