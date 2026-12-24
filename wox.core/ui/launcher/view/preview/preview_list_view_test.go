package preview

import (
	"fmt"
	"strings"
	"testing"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestPreviewListEmptyIcon keeps plain lists text-only and protects the message at larger densities.
func TestPreviewListEmptyIcon(t *testing.T) {
	props := PreviewListProps{Width: 280, Height: 180, Empty: "No items",
		Theme: woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: 1.2}}}
	if _, ok := PreviewList(props).(woxwidget.Align).Child.(woxwidget.TextBlock); !ok {
		t.Fatal("ordinary lists should not inherit the folder icon")
	}
	props.EmptyIcon = icons.ControlFolderOpen
	column := PreviewList(props).(woxwidget.Align).Child.(woxwidget.Flex)
	if image := column.Children[0].(woxwidget.Image); image.Width != 48 || image.Height != 48 || column.Gap != props.Theme.Controls.Scaled(8) {
		t.Fatalf("unscaled empty state: image=%+v gap=%v", image, column.Gap)
	}
	props.Height = 60
	if label, ok := PreviewList(props).(woxwidget.Align).Child.(woxwidget.TextBlock); !ok || label.Value != props.Empty {
		t.Fatal("short pane should retain the message without the icon")
	}
}

// TestPreviewListScroll reaches the last supplied file, and switching results restores the top.
func TestPreviewListScroll(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.2} {
		props := PreviewListProps{ID: "one", Width: 240, Height: 144,
			Theme:     woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: density, Dark: density == 1}},
			OnTooltip: func(bool, string, woxui.Rect) {},
		}
		lastLoaded := false
		for i := 0; i < 10; i++ {
			item := PreviewListItem{Title: fmt.Sprintf("很长的文件名-%d.mp4", i), FilePath: fmt.Sprintf("/one/%d.mp4", i)}
			if i%2 == 0 {
				item.Subtitle = "/one"
			}
			props.Items = append(props.Items, item)
		}
		props.Items[9].Icon = func() *woxui.Image { lastLoaded = true; return nil }
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return PreviewList(props) })
		t.Cleanup(host.Dispose)
		host.AttachServices(terminalPreviewHostServices{})
		boundsFor := func(id string) (woxui.Rect, bool) {
			for _, node := range host.Snapshot().Tree.Nodes {
				if node.AutomationID == id {
					return node.Bounds, true
				}
			}
			return woxui.Rect{}, false
		}
		frame := woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 360, Height: 216}}
		host.Frame(&woxui.DisplayList{}, frame)
		if lastLoaded {
			t.Fatal("requested icon for an offscreen file")
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 100, Y: 55}, Scroll: woxui.Point{Y: -700}})
		host.Frame(&woxui.DisplayList{}, frame)
		if rect, ok := boundsFor("preview-list-row-9"); !ok || !lastLoaded || rect.Y < 0 || rect.Y+rect.Height > props.Height || rect.Height != props.Theme.Controls.Scaled(36) {
			t.Fatalf("density %.1f: last row unreachable or clipped: %+v, loaded=%v", density, rect, lastLoaded)
		}
		props.ID = "two"
		host.Frame(&woxui.DisplayList{}, frame)
		if rect, ok := boundsFor("preview-list-row-0"); !ok || rect.Y != props.Theme.Controls.Scaled(8) {
			t.Fatalf("density %.1f: inherited another preview's scroll: %+v", density, rect)
		}
	}
}

func TestPreviewListTruncatedFileName(t *testing.T) {
	name := "20261223_101808_很长的录屏文件名_wox_recording_trimmed.mp4"
	text := previewListText(name, woxui.TextStyle{Size: 13}, woxui.Color{}, true).(woxwidget.TextLayoutBuilder)
	elided := text.Build(woxui.Size{Width: 190}, previewTagTestMeasurer{}).(woxwidget.TruncatedText).Child.(woxwidget.Text)
	if !strings.HasPrefix(elided.Value, "2026") || !strings.Contains(elided.Value, "…") || !strings.HasSuffix(elided.Value, "_trimmed.mp4") {
		t.Fatalf("lost distinguishing suffix: %q", elided.Value)
	}
	if full := text.Build(woxui.Size{Width: 600}, previewTagTestMeasurer{}).(woxwidget.Text); full.Value != name {
		t.Fatalf("changed fitting filename: %q", full.Value)
	}
}

func TestPreviewListLoadingAndMissingIcons(t *testing.T) {
	image := &woxui.Image{}
	props := PreviewListProps{Items: []PreviewListItem{{Loading: true}, {Icon: func() *woxui.Image { return image }}, {}}}
	icon := func(index int) woxwidget.Widget {
		row := previewListRow(props, props.Items[index], index, 300, 36, true).(woxwidget.Semantics)
		return row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0]
	}
	if indicator, ok := icon(0).(woxwidget.LoopAnimation); !ok || indicator.Key != "wox-loading-indicator" {
		t.Fatalf("loading icon = %#v", icon(0))
	}
	if got, ok := icon(1).(woxwidget.Image); !ok || got.Source != image {
		t.Fatalf("ordinary icon = %#v", icon(1))
	}
	if got, ok := icon(2).(woxwidget.Painter); !ok || got.Paint != nil || got.Width != PreviewListIconSize {
		t.Fatalf("expected transparent icon space, got %#v", icon(2))
	}
}
