package view

import (
	"wox/common/icons"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

const DeveloperTokenRevealKey = "setting-button-DeveloperAPIToken"

// Token is empty unless the reveal control is currently held.
type DeveloperTokenRowProps struct {
	Title, Token                                    string
	RevealLabel, CopyLabel, RotateLabel, RotateHint string
	Width                                           float32
	Theme                                           component.ControlTheme
	Disabled                                        bool
	OnReveal                                        func(bool)
	OnCopy, OnRotate                                func()
}

// DeveloperTokenRow lets long tokens wrap in the space left by the three controls.
func DeveloperTokenRow(p DeveloperTokenRowProps) widget.Widget {
	const size = component.SettingsControlHeight
	theme := p.Theme
	hide := func(inside bool) {
		if !inside {
			p.OnReveal(false)
		}
	}
	eye := component.WoxIconButton(component.IconButtonProps{
		ID: DeveloperTokenRevealKey, Label: p.RevealLabel, Width: size, Height: size, Radius: 4,
		Icon:       component.IconGlyph(icons.UsageVisibility, theme.Scaled(17), theme.BodyText),
		Background: theme.Surface, HoverBackground: component.ControlHoverColor(theme.Surface, theme.BodyText),
		Selected: p.Token != "", FocusRingColor: theme.Focus, Disabled: p.Disabled,
		OnHoverAt:     func(inside bool, _ ui.Rect) { hide(inside) },
		OnFocusChange: hide,
		OnKey: func(event ui.KeyEvent) bool {
			if event.Key != ui.KeySpace && event.Key != ui.KeyEnter {
				return false
			}
			if !event.Down || !event.Repeat && !event.Composing && !p.Disabled {
				p.OnReveal(event.Down)
			}
			return true
		},
	})
	// Observed presses also end when the pointer leaves the window or focus is lost.
	reveal := widget.Gesture{ID: "developer-token-hold", ObserveDescendants: true, OnPressChange: func(pressed bool) {
		if !pressed || !p.Disabled {
			p.OnReveal(pressed)
		}
	}, Child: eye}
	controls := widget.Flex{Axis: widget.Horizontal, Gap: 8, CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
		component.WoxTooltip(component.TooltipProps{Key: "developer-token-reveal-hint", Theme: theme, Message: p.RevealLabel, Child: reveal}),
		component.WoxButton(component.ButtonProps{
			ID: "setting-button-DeveloperAPICopy", Label: p.CopyLabel, Variant: component.ButtonSurface, Theme: theme,
			Disabled: p.Disabled, OnTap: p.OnCopy,
		}),
		component.WoxTooltip(component.TooltipProps{Key: "developer-token-rotate-hint", Theme: theme, Message: p.RotateHint,
			Child: component.WoxButton(component.ButtonProps{
				ID: "setting-button-DeveloperAPIRotate", Label: p.RotateLabel, Variant: component.ButtonSurface, Theme: theme,
				Disabled: p.Disabled, OnTap: p.OnRotate,
			}),
		}),
	}}
	value := p.Token
	if value == "" {
		value = "••••••••••••••••"
	}
	return component.WoxSettingField(component.SettingFieldProps{
		Label: p.Title, Description: value, Width: p.Width, Gap: 16, Theme: theme,
		Padding: widget.Insets{Left: settingRowHorizontalInset, Right: settingRowHorizontalInset, Bottom: 5}, Child: controls,
	})
}
