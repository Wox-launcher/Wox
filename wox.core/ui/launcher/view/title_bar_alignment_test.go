package view

import (
	"testing"

	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestChatWindowTitleBarIcon(t *testing.T) {
	theme := woxcomponent.Theme{PreviewText: woxui.Color{R: 230, A: 255}, ResultSubtitle: woxui.Color{G: 160, A: 255}}
	for _, density := range []float32{0.85, 1, 1.15} {
		chatBar := ChatWindowTitleBar(ChatWindowTitleBarProps{Width: 800, Platform: "windows", Icon: &woxui.Image{}, Header: &previewview.ChatHeaderProps{DensityScale: density, Theme: theme}}).(woxwidget.Stack)
		icon := chatBar.Children[2]
		image := icon.Child.(woxwidget.Align).Child.(woxwidget.Image)
		if icon.Left != 12 || image.Source == nil || image.Width != 20 || image.Height != 20 {
			t.Fatal("Chat title bar must show its AI icon before the sidebar")
		}
	}
}
