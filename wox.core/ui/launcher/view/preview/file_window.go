package preview

import (
	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

// FileWindowHeader keeps the close action outside the native preview's hit-test region.
func FileWindowHeader(title, closeLabel string, theme component.ControlTheme, onClose func()) widget.Widget {
	scale := theme.Scaled
	return widget.Align{Height: scale(48), Vertical: 0.5, Child: widget.Container{Padding: widget.Insets{Left: scale(18), Right: scale(10)}, Child: widget.Flex{
		Axis: widget.Horizontal, Gap: scale(12), CrossAxisAlignment: widget.CrossAxisCenter,
		Children: []widget.Widget{
			widget.Expanded{Flex: 1, Child: widget.TextBlock{Value: title, MaxLines: 1, Style: woxui.TextStyle{Size: scale(14), Weight: woxui.FontWeightSemibold}, Color: theme.BodyText}},
			component.WoxButton(component.ButtonProps{ID: "file-window-close", Label: closeLabel, Hotkey: "esc", Theme: theme, Variant: component.ButtonMuted, Height: scale(30), Radius: scale(7), OnTap: onClose}),
		},
	}}}
}
