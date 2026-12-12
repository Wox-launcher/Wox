package component

import (
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

func TestWoxSectionHeaderAllocatesRemainingWidthToTitle(t *testing.T) {
	action := woxwidget.Container{Width: 40, Height: 32}
	header := WoxSectionHeader(SectionHeaderProps{Label: "General", Width: 300, Action: action, ActionWidth: 40}).(woxwidget.Container)
	row := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)

	title, ok := row.Children[0].(woxwidget.Expanded)
	if !ok {
		t.Fatalf("section title slot = %T, want Expanded", row.Children[0])
	}
	alignment, ok := title.Child.(woxwidget.Align)
	if !ok || alignment.Height != 42 || alignment.Vertical != 0.5 {
		t.Fatalf("section title alignment = %#v, want a full-height centered slot", title.Child)
	}
	if row.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatalf("section header alignment = %v, want vertical center", row.CrossAxisAlignment)
	}
	label := alignment.Child.(woxwidget.Text)
	if label.Value != "GENERAL" || label.Style.Size != SettingsSectionTitleFontSize {
		t.Fatalf("cased section label = %+v, want 11 uppercase", label)
	}
	slot, ok := row.Children[1].(woxwidget.Constrained)
	if !ok || slot.MinWidth != 40 || slot.MaxWidth != 40 || !slot.FillWidth {
		t.Fatalf("section action slot = %#v, want constrained 40px width", row.Children[1])
	}
}

func TestWoxSectionHeaderKeepsUncasedLabelsReadable(t *testing.T) {
	header := WoxSectionHeader(SectionHeaderProps{Label: "启动", Width: 300}).(woxwidget.Container)
	title := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if title.Value != "启动" || title.Style.Size != SettingsLabelFontSize || title.Style.Weight != woxui.FontWeightSemibold {
		t.Fatalf("uncased section label = %+v, want 13 semibold without case folding", title)
	}
}

// Inline metadata must remain subordinate to the section title as interface density changes.
func TestWoxSectionHeaderMetadataHierarchy(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.2} {
		theme := ControlTheme{DensityScale: density, Text: woxui.Color{R: 245, A: 255}, TextSecondary: woxui.Color{R: 168, A: 255}}
		for _, label := range []string{"首页布局", "Homepage layout"} {
			header := WoxSectionHeader(SectionHeaderProps{Label: label, Description: "已添加 3 个，最多 4 个", Width: 400, Theme: theme}).(woxwidget.Container)
			row := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
			heading := row.Children[0].(woxwidget.Expanded).Child.(woxwidget.Semantics)
			inline := heading.Child.(woxwidget.Container).Child.(woxwidget.Wrap)
			title, detail := inline.Children[0].(woxwidget.TextBlock), inline.Children[1].(woxwidget.TextBlock)
			require.Less(t, detail.Style.Size, title.Style.Size)
			require.Equal(t, theme.Scaled(10), detail.Style.Size)
			require.Equal(t, woxui.FontWeightRegular, detail.Style.Weight)
			require.Equal(t, woxui.FontWeightSemibold, title.Style.Weight)
			require.Equal(t, theme.Text, title.Color)
			require.Equal(t, theme.TextSecondary, detail.Color)
		}
	}
}

// A narrow title slot may wrap its description while the action retains its width.
func TestWoxSectionHeaderWrapsDescription(t *testing.T) {
	for _, width := range []float32{400, 190} {
		header := WoxSectionHeader(SectionHeaderProps{
			Label: "Homepage layout", Description: "3 added, maximum 4", Width: width,
			Action: woxwidget.Keyed{Key: "actions", Child: woxwidget.Container{Width: 100, Height: 32}},
		})
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{woxwidget.Keyed{Key: "header", Child: header}}}
		})
		host.AttachServices(&hotkeyRecorderHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 150}, PixelSize: woxui.PixelSize{Width: int(width * 2), Height: 300}, Scale: 2})
		rect, ok := host.BoundsForKey("header")
		require.True(t, ok)
		actions, ok := host.BoundsForKey("actions")
		require.True(t, ok)
		require.Equal(t, width-100, actions.X)
		require.Equal(t, float32(100), actions.Width)
		if width == 400 {
			require.Equal(t, float32(43), rect.Height)
		} else {
			require.Greater(t, rect.Height, float32(43))
		}
		require.Empty(t, host.Snapshot().Diagnostics)
		host.Dispose()
	}
}
