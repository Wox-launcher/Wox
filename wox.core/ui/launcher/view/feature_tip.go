package view

import (
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

const FeatureTipCloseID = "feature-tip-dismiss"

type FeatureTipProps struct {
	Width, Height         float32
	Theme                 component.ControlTheme
	Bulb, Close           *ui.Image
	Message, DismissLabel string
	Actions               []component.ButtonProps
	OnDismiss             func()
	OnHover               func(bool, ui.Rect)
}

// FeatureTip reserves room for the close target even when translations are long.
func FeatureTip(p FeatureTipProps) widget.Widget {
	t := p.Theme
	gap, inset := t.Scaled(6), t.Scaled(12)
	bulb, closeSize, hit := t.Scaled(16), t.Scaled(14), t.Scaled(28)
	children := []widget.Widget{
		widget.Image{Source: p.Bulb, Width: bulb, Height: bulb},
		widget.Expanded{Child: widget.Semantics{
			AutomationID: "launcher.feature-tip", Role: ui.AccessibilityRoleText, Label: p.Message, ReadOnly: true,
			Child: widget.TextBlock{
				Value: p.Message, Style: ui.TextStyle{Size: t.Scaled(12)}, Color: t.TextSecondary,
				LineHeight: t.Scaled(18), AlignmentY: 0.5, MaxLines: 1, HardEllipsis: true,
			},
		}},
	}
	// Preserve a readable fragment of the message ahead of long translated links.
	available := p.Width - 2*inset - bulb - hit - gap*float32(2+len(p.Actions))
	maxActionWidth := max(1, (available-t.Scaled(72))/float32(max(1, len(p.Actions))))
	for _, action := range p.Actions {
		action.Theme = t
		action.Variant = component.ButtonText
		action.Paint = &component.ControlPaint{Foreground: &t.Link}
		action.Height = hit
		action.Padding = widget.Insets{Left: gap, Right: gap}
		action.FontSize = 12
		action.HardEllipsis = true
		children = append(children, widget.Constrained{MaxWidth: maxActionWidth, Child: component.WoxButton(action)})
	}
	children = append(children, component.WoxIconButton(component.IconButtonProps{
		ID: FeatureTipCloseID, Label: p.DismissLabel, Width: hit, Height: hit, Radius: gap,
		Icon:            widget.Image{Source: p.Close, Width: closeSize, Height: closeSize},
		HoverBackground: t.Hover, FocusRingColor: t.Focus, OnTap: p.OnDismiss, OnHoverAt: p.OnHover,
	}))
	return widget.Container{Width: p.Width, Height: p.Height, Padding: widget.Insets{Left: inset, Right: inset},
		Child: widget.Align{Height: p.Height, Vertical: 0.5, Child: widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: gap, Children: children}}}
}
