// Package desktopwidget owns independent, single-card pinned desktop widget windows,
// their multi-monitor geometry, occlusion-aware timers, and transient right-click menu.
// It consumes shared rendering from ui/widgetview and never imports ui/launcher.
package desktopwidget

import (
	"wox/plugin"
	"wox/ui/contract"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
)

// ThemeSnapshot carries the resolved launcher palette and chrome metrics used by desktop cards.
type ThemeSnapshot struct {
	Theme        component.Theme
	Dark         bool
	FontFamily   string
	CornerRadius float32
	DensityScale float32
}

// Deps supplies narrow host capabilities to the desktop widget controller.
type Deps struct {
	Widgets           contract.Widgets
	Windows           *ui.WindowManager
	RunOnUI           func(label string, fn func()) error
	Theme             func() ThemeSnapshot
	Translate         func(key string) string
	Image             func(src string, pixels int, surface ui.Color) *ui.Image
	TintedImage       func(src string, pixels int, tint *ui.Color) *ui.Image
	OpenSettings      func(instanceID string) error
	RunPluginSettings func(action *plugin.QueryResultAction)
	ShowToast         func(message string)
}
