package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const OfflineIndicatorSize = 30

// OfflineIndicatorView builds the compact disconnected Wi-Fi icon button shown when offline mode is enabled.
func OfflineIndicatorView(theme woxcomponent.Theme, density float32, label string, open func(), hover func(bool, woxui.Rect)) woxwidget.Widget {
	size := scaledLauncherSize(OfflineIndicatorSize, density)
	_, idle := theme.GlanceColors(false)
	_, hovered := theme.GlanceColors(true)
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: "launcher.query.offline", Label: label, Width: size, Height: size, Radius: scaledLauncherSize(5, density),
		Background: idle, HoverBackground: hovered, FocusRingColor: theme.Cursor, OnTap: open, OnHoverAt: hover,
		Icon: woxcomponent.OfflineGlyph(scaledLauncherSize(18, density), theme.GlanceIconTint()),
	})
}
