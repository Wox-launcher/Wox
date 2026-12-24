package view

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// GlanceBoundaryKey identifies the retained launcher Glance accessory.
const GlanceBoundaryKey woxwidget.Key = "query-glance-boundary"

const (
	GlanceIconSize = float32(14)
	glanceIconGap  = float32(5)
	glancePadding  = float32(8)
)

// GlanceWidth rounds the same logical slots as the view and leaves room for text overhang.
func GlanceWidth(textWidth float32, hasIcon bool, densityScale float32) float32 {
	width := textWidth + 2*scaledLauncherSize(glancePadding, densityScale) + scaledLauncherSize(4, densityScale)
	if hasIcon {
		width += scaledLauncherSize(GlanceIconSize, densityScale) + scaledLauncherSize(glanceIconGap, densityScale)
	}
	return min(scaledLauncherSize(192, densityScale), max(scaledLauncherSize(44, densityScale), width))
}

// MeasureGlanceWidth reserves space for the same single line that the accessory paints.
func MeasureGlanceWidth(measurer woxwidget.TextMeasurer, text string, hasIcon bool, densityScale float32) float32 {
	label := glanceLabel(text, densityScale)
	metrics, _ := measurer.MeasureText(label.Value, label.Style)
	return GlanceWidth(metrics.Size.Width, hasIcon, densityScale)
}

// glanceLabel keeps short values intrinsic and ellipsizes long ones at a grapheme boundary.
func glanceLabel(text string, densityScale float32) woxwidget.TextBlock {
	return woxwidget.TextBlock{
		Value: strings.Join(strings.Fields(text), " "), Style: woxui.TextStyle{Size: scaledLauncherSize(woxcomponent.GlanceFontSize, densityScale)},
		MaxLines: 1, HardEllipsis: true, ShrinkWrap: true, LineHeight: scaledLauncherSize(18, densityScale), AlignmentY: .5,
	}
}

// glanceContent lets the label use exactly the width left by the icon and insets,
// including when the host allocates less space than the requested width.
func glanceContent(label woxwidget.TextBlock, icon woxwidget.Widget, width, densityScale float32, alignment woxwidget.MainAxisAlignment) woxwidget.Container {
	padding := scaledLauncherSize(glancePadding, densityScale)
	return woxwidget.Container{
		Width: width, Height: scaledLauncherSize(30, densityScale), Radius: scaledLauncherSize(5, densityScale),
		Padding: woxwidget.Insets{Left: padding, Right: padding},
		Child: woxwidget.Align{Vertical: .5, Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: scaledLauncherSize(glanceIconGap, densityScale), MainAxisAlignment: alignment,
			CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{icon, woxwidget.Flexible{Child: label}},
		}},
	}
}

// GlanceProps contains the display state and actions for the query-box glance accessory.
type GlanceProps struct {
	Text         string
	Tooltip      string
	Width        float32
	Icon         *woxui.Image
	Theme        woxcomponent.Theme
	DensityScale float32
	OnTap        func()                         `boundary:"stable"`
	OnHover      func(bool, string, woxui.Rect) `boundary:"stable"`
}

// Equal compares every render dependency for the Glance accessory.
func (p GlanceProps) Equal(other GlanceProps) bool {
	return p.Text == other.Text && p.Tooltip == other.Tooltip && p.Width == other.Width && p.Icon == other.Icon && p.Theme == other.Theme && p.DensityScale == other.DensityScale
}

type glanceViewState struct {
	hovered bool
}

// GlanceView builds the retained compact query-box glance accessory.
func GlanceView(props GlanceProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: "query-glance-state", Type: (*glanceViewState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &glanceViewState{} },
	}
}

// GlanceBoundary retains the accessory until its prepared content changes.
func GlanceBoundary(props GlanceProps) woxwidget.Widget {
	return woxwidget.Boundary[GlanceProps]{
		Key: GlanceBoundaryKey, Label: "header:glance", Props: props,
		Build: func(props GlanceProps) woxwidget.Widget { return GlanceView(props) },
	}
}

// InitState starts the accessory outside its transient hover state.
func (s *glanceViewState) InitState(_ woxwidget.StateContext, _ any) {
	s.hovered = false
}

// DidUpdateWidget preserves hover while immutable glance content is refreshed.
func (s *glanceViewState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

// Build composes immutable glance content with locally owned hover state.
func (s *glanceViewState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(GlanceProps)
	var icon woxwidget.Widget
	if props.Icon != nil {
		size := scaledLauncherSize(GlanceIconSize, props.DensityScale)
		icon = woxwidget.Image{Source: props.Icon, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	}
	label := glanceLabel(props.Text, props.DensityScale)
	foreground, background := props.Theme.GlanceColors(s.hovered)
	label.Color = foreground
	content := glanceContent(label, icon, props.Width, props.DensityScale, woxwidget.MainAxisStart)
	content.Color = background
	tooltip := strings.TrimSpace(props.Tooltip)
	if tooltip == "" {
		tooltip = strings.TrimSpace(props.Text)
	}
	return woxwidget.Gesture{ID: "query-glance", OnTap: props.OnTap, OnHoverAt: func(inside bool, bounds woxui.Rect) {
		if inside != s.hovered {
			context.SetState(func() { s.hovered = inside })
		}
		if props.OnHover != nil {
			props.OnHover(inside, tooltip, bounds)
		}
	}, Child: content}
}

// Dispose releases no resources because tooltip ownership remains with the launcher.
func (s *glanceViewState) Dispose() {}
