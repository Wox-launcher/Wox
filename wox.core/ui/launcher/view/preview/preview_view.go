package preview

import (
	"fmt"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	PreviewTagHeight          float32 = 22
	PreviewTagGap             float32 = 8
	previewSurfaceRadius      float32 = 8
	previewSurfaceBorderWidth float32 = 1
	// NativeSurfaceRadius keeps inset native surfaces concentric with the preview shell.
	NativeSurfaceRadius = previewSurfaceRadius - previewSurfaceBorderWidth
)

// PreviewProps contains the content and metadata rendered by the generic preview shell.
type PreviewProps struct {
	Width      float32
	Height     float32
	Tags       []PreviewTag
	Action     *PreviewAction
	Body       woxwidget.Widget
	Theme      woxcomponent.Theme
	Window     *woxui.Window
	OnTagHover func(bool, string, woxui.Rect)
	FullBleed  bool
}

// PreviewAction describes an optional compact footer button aligned beside preview tags.
type PreviewAction struct {
	ID     string
	Label  string
	Hotkey string
	OnTap  func()
}

// PreviewTag keeps compact metadata text and its explanatory tooltip together.
type PreviewTag struct {
	Label          string
	Tooltip        string
	MiddleEllipsis bool
}

// PreviewLayout contains the body dimensions shared by the adapter and preview shell.
type PreviewLayout struct {
	BodyWidth   float32
	BodyHeight  float32
	InnerWidth  float32
	InnerHeight float32
}

// ResolvePreviewLayout calculates the body size after optional metadata tags are reserved.
func ResolvePreviewLayout(width, height float32, hasTags bool, theme woxcomponent.Theme, fullBleed bool) PreviewLayout {
	innerWidth, innerHeight := width, height
	border := float32(0)
	if !fullBleed {
		innerWidth = max(float32(0), width-26)
		innerHeight = max(float32(0), height-22)
		border = 2
	}
	bodyHeight := innerHeight
	if hasTags {
		bodyHeight = max(float32(0), innerHeight-theme.Controls.Scaled(PreviewTagHeight)-theme.Controls.Scaled(PreviewTagGap))
	}
	return PreviewLayout{BodyWidth: max(float32(0), innerWidth-border), BodyHeight: max(float32(0), bodyHeight-border), InnerWidth: innerWidth, InnerHeight: innerHeight}
}

// PreviewView builds the generic preview surface and its optional metadata tags.
func PreviewView(props PreviewProps) woxwidget.Widget {
	hasAction := props.Action != nil && strings.TrimSpace(props.Action.Label) != ""
	hasFooter := len(props.Tags) > 0 || hasAction
	layout := ResolvePreviewLayout(props.Width, props.Height, hasFooter, props.Theme, props.FullBleed)
	surfaceHeight := layout.BodyHeight
	body := props.Body
	if !props.FullBleed {
		surfaceHeight += 2
		body = previewSurface(body, props.Theme, layout.InnerWidth, surfaceHeight)
	}
	children := []woxwidget.StackChild{{Child: body}}
	if hasFooter {
		var footer woxwidget.Widget
		if hasAction {
			footer = previewFooter(props.Tags, *props.Action, props.Theme, props.Window, layout.InnerWidth, props.OnTagHover)
		} else {
			footer = PreviewTags(props.Tags, props.Theme, props.Window, layout.InnerWidth, props.OnTagHover)
		}
		children = append(children, woxwidget.StackChild{Top: surfaceHeight + props.Theme.Controls.Scaled(PreviewTagGap), Child: footer})
	}
	padding := woxwidget.Insets{}
	if !props.FullBleed {
		padding = woxwidget.Insets{Left: 14, Top: 12, Right: 12, Bottom: 10}
	}
	return woxwidget.Container{
		Width: props.Width, Height: props.Height, Padding: padding,
		Child: woxwidget.Stack{Width: layout.InnerWidth, Height: layout.InnerHeight, Children: children},
	}
}

func previewSurface(body woxwidget.Widget, theme woxcomponent.Theme, width, height float32) woxwidget.Widget {
	background, border := previewColorWithOpacity(theme.PreviewText, 0.035), previewColorWithOpacity(theme.PreviewSplit, 0.45)
	if theme.PreviewBackgroundColor != nil {
		background = *theme.PreviewBackgroundColor
	}
	if theme.PreviewBorderColor != nil {
		border = *theme.PreviewBorderColor
	}
	radius := previewSurfaceRadius
	if theme.PreviewBorderRadius != nil {
		radius = float32(*theme.PreviewBorderRadius)
	}
	radius = min(radius, max(float32(0), min(width, height)/2))
	contentWidth := max(float32(0), width-2)
	contentHeight := max(float32(0), height-2)
	return woxwidget.Container{
		Width: width, Height: height, Radius: radius, Color: background, Surface: theme.Surfaces.Get("Preview"),
		BorderColor: border, BorderWidth: previewSurfaceBorderWidth, Padding: woxwidget.UniformInsets(previewSurfaceBorderWidth),
		Child: woxwidget.Clip{Width: contentWidth, Height: contentHeight, Child: body},
	}
}

// PreviewTags builds the metadata pills shared by real and theme-editor previews.
func PreviewTags(tags []PreviewTag, theme woxcomponent.Theme, measurer woxwidget.TextMeasurer, width float32, onHover func(bool, string, woxui.Rect)) woxwidget.Widget {
	children := make([]woxwidget.Widget, 0, len(tags))
	contentWidth := float32(0)
	height := theme.Controls.Scaled(PreviewTagHeight)
	padding := theme.Controls.Scaled(7)
	gap := theme.Controls.Scaled(6)
	minChipWidth := theme.Controls.Scaled(28)
	maxChipWidth := min(theme.Controls.Scaled(220), max(minChipWidth, width))
	for index, tag := range tags {
		label := strings.TrimSpace(tag.Label)
		if label == "" {
			continue
		}
		style := woxui.TextStyle{Size: theme.Controls.Scaled(11)}
		displayLabel := label
		if tag.MiddleEllipsis {
			displayLabel, _ = woxwidget.EllipsizeMiddle(measurer, label, style, max(float32(0), maxChipWidth-2*padding))
		}
		measuredWidth := float32(0)
		if measurer != nil {
			if metrics, err := measurer.MeasureText(displayLabel, style); err == nil {
				measuredWidth = metrics.Size.Width
			}
		}
		chipWidth := min(max(minChipWidth, measuredWidth+2*padding), maxChipWidth)
		if len(children) > 0 {
			contentWidth += gap
		}
		background := previewColorWithOpacity(theme.PreviewText, 0.035)
		border := previewColorWithOpacity(theme.PreviewPropertyTitle, 0.48)
		foreground := previewColorWithOpacity(theme.PreviewPropertyContent, 0.9)
		// V2 overrides carry their exact alpha; legacy opacity rules apply only when absent.
		if theme.PreviewTagBackgroundColor != nil {
			background = *theme.PreviewTagBackgroundColor
		}
		if theme.PreviewTagBorderColor != nil {
			border = *theme.PreviewTagBorderColor
		}
		if theme.PreviewTagFontColor != nil {
			foreground = *theme.PreviewTagFontColor
		}
		radius := theme.Controls.Scaled(8)
		if theme.PreviewTagBorderRadius != nil {
			radius = min(theme.Controls.Scaled(float32(*theme.PreviewTagBorderRadius)), height/2)
		}
		pill := woxwidget.Container{
			Width: chipWidth, Height: height, Radius: radius, Color: background,
			BorderColor: border, BorderWidth: 1,
			Padding: woxwidget.Insets{Left: padding, Right: padding},
			Child:   woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Text{Value: displayLabel, Style: style, Color: foreground}},
		}
		tooltip := strings.TrimSpace(tag.Tooltip)
		if tooltip == "" {
			tooltip = label
		}
		if onHover != nil {
			id := fmt.Sprintf("preview-tag-%d", index)
			pill = woxwidget.Container{Width: chipWidth, Height: height, Child: woxwidget.Semantics{
				Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleText, Label: displayLabel, Description: tooltip,
				Child: woxwidget.Gesture{
					ID: id, OnHoverAt: func(inside bool, bounds woxui.Rect) { onHover(inside, tooltip, bounds) }, Child: pill,
				},
			}}
		}
		children = append(children, pill)
		contentWidth += chipWidth
	}
	// Keep a stable key so this strip is a retained ScrollView, not a clip-only
	// primitive. Map the vertical mouse wheel because this footer is not nested
	// inside another scroller and Windows wheels rarely emit a horizontal delta.
	return woxwidget.ScrollView{
		Key: "preview-tags", Width: width, Height: height, ContentWidth: max(width, contentWidth),
		Horizontal: true, MapVerticalWheel: true,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: children},
	}
}

// previewFooter pairs scrollable metadata pills with a trailing compact action button.
// When space is tight, tags yield first so the action and its shortcut remain reachable.
func previewFooter(tags []PreviewTag, action PreviewAction, theme woxcomponent.Theme, window *woxui.Window, width float32, onHover func(bool, string, woxui.Rect)) woxwidget.Widget {
	height := theme.Controls.Scaled(PreviewTagHeight)
	radius := theme.Controls.Scaled(8)
	if theme.PreviewTagBorderRadius != nil {
		radius = min(theme.Controls.Scaled(float32(*theme.PreviewTagBorderRadius)), height/2)
	}
	id := action.ID
	if id == "" {
		id = "preview-footer-action"
	}
	buttonTheme := theme.Controls
	buttonTheme.InputBackground = previewColorWithOpacity(theme.PreviewText, 0.08)
	buttonTheme.ControlText = theme.PreviewText
	hoverBackground := previewColorWithOpacity(theme.PreviewText, 0.14)
	borderColor := previewColorWithOpacity(theme.PreviewPropertyTitle, 0.55)
	borderWidth := float32(1)
	button := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID:              id,
		Label:           strings.TrimSpace(action.Label),
		Hotkey:          action.Hotkey,
		Height:          height,
		Radius:          radius,
		FontSize:        11,
		Padding:         woxwidget.Insets{Left: theme.Controls.Scaled(8), Right: theme.Controls.Scaled(8)},
		Variant:         woxcomponent.ButtonSecondary,
		HoverBackground: &hoverBackground,
		Paint:           &woxcomponent.ControlPaint{BorderColor: &borderColor, BorderWidth: &borderWidth},
		OnTap:           action.OnTap,
		Theme:           buttonTheme,
	})
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		activeMeasurer := measurer
		if activeMeasurer == nil {
			activeMeasurer = window
		}
		if len(tags) == 0 {
			return woxwidget.Align{Width: width, Height: height, Horizontal: 1, Child: button}
		}
		actionWidth := min(width, woxwidget.MeasureStateless(activeMeasurer, button, width).Width)
		gap := theme.Controls.Scaled(8)
		tagsWidth := width - actionWidth - gap
		if tagsWidth < theme.Controls.Scaled(48) {
			return woxwidget.Align{Width: width, Height: height, Horizontal: 1, Child: button}
		}
		return woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				PreviewTags(tags, theme, activeMeasurer, tagsWidth, onHover),
				button,
			},
		}
	}}
}

func previewColorWithOpacity(color woxui.Color, opacity float32) woxui.Color {
	opacity = min(max(float32(0), opacity), float32(1))
	color.A = uint8(opacity*255 + 0.5)
	return color
}

// PreviewLoading centers the shared loading ring in a deferred preview region.
func PreviewLoading(width, height float32, color woxui.Color) woxwidget.Widget {
	return woxwidget.Align{
		Width: width, Height: height, Horizontal: 0.5, Vertical: 0.5,
		Child: woxcomponent.WoxLoadingIndicator(20, color),
	}
}
