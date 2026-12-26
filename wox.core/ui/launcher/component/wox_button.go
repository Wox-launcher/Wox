package component

import (
	"strings"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ButtonVariant selects one of the shared Wox button treatments.
type ButtonVariant uint8

const (
	ButtonSecondary ButtonVariant = iota
	ButtonPrimary
	ButtonOutline
	ButtonMuted
	ButtonSelected
	ButtonSurface
	ButtonText
	ButtonOutlinedSurface
)

// ButtonProps describes one themed, focusable Wox button.
type ButtonProps struct {
	ID    string
	Label string
	// Hotkey is a display hint. The owner handles the actual shortcut.
	Hotkey string
	// Role defaults to Button; link actions reuse the same keyboard and focus behavior.
	Role woxui.AccessibilityRole
	Icon *woxui.Image
	// IconOpacity optionally fades the icon independently of the label.
	IconOpacity      *float32
	TrailingIcon     *woxui.Image
	TrailingLabel    string
	IconSize         float32
	TrailingIconSize float32
	IconGap          float32
	// IntrinsicWidth sizes the button to its label/icon content. Omitted Width already does this;
	// keep the flag for call sites that want the intent to be explicit.
	IntrinsicWidth bool
	// HardEllipsis truncates the label at a grapheme boundary and sizes it to the visible text.
	HardEllipsis bool
	// LabelLines reserves centered lines for a wrapped action. Ordinary labels use one line.
	LabelLines int
	Width      float32
	// Height overrides the ordinary 32-unit action when a catalog row must fill its slot.
	Height float32
	// MinHitHeight centers the painted button in a taller interaction frame.
	// Zero keeps the hit target and the painted height identical.
	MinHitHeight float32
	// AlignLeading is for full-width disclosure rows; ordinary actions stay centered.
	AlignLeading bool
	Radius       float32
	Padding      woxwidget.Insets
	FontSize     float32
	// FontWeight overrides the default regular button label. Leave zero unless
	// a specific surface needs extra emphasis.
	FontWeight woxui.FontWeight
	Disabled   bool
	// Selected marks the active choice when several buttons form one selector.
	Selected        bool
	Variant         ButtonVariant
	HoverBackground *woxui.Color
	Cursor          woxui.PointerCursor
	OnTap           func()
	// Pan callbacks allow domain rows to reuse button chrome during pointer reordering.
	OnPanStart         func(woxui.Point)
	OnPanUpdate        func(woxui.Point)
	OnPanEnd           func()
	OnSecondaryTapDown func(woxui.Point)
	OnHoverAt          func(bool, woxui.Rect)
	OnTrailingHoverAt  func(bool, woxui.Rect)
	OnFocusChange      func(bool)
	OnKey              func(woxui.KeyEvent) bool
	Theme              ControlTheme
	Paint              *ControlPaint
}

// WoxButton builds a button with shared visuals, keyboard activation, and accessibility semantics.
func WoxButton(props ButtonProps) woxwidget.Widget {
	height := float32(32)
	if props.Height > 0 {
		height = props.Height
	}
	radius := float32(4)
	padding := woxwidget.Insets{Left: 12, Right: 12}
	fontSize := CompactButtonFontSize
	fontWeight := woxui.FontWeightRegular
	if props.FontWeight != 0 {
		fontWeight = props.FontWeight
	}
	if props.Radius > 0 {
		radius = props.Radius
	}
	if props.Padding != (woxwidget.Insets{}) {
		padding = props.Padding
	}
	if props.FontSize > 0 {
		fontSize = props.FontSize
	}
	fontSize = props.Theme.Scaled(fontSize)
	// Keep a whole-unit label slot. fontSize*1.35 produced fractional padding and
	// left CJK ink off the button centerline.
	labelLineHeight := props.Theme.Scaled(18)
	labelLines := max(1, props.LabelLines)
	contentHeight := labelLineHeight * float32(labelLines)
	if labelLines > 1 {
		height = max(height, contentHeight)
	}

	background := props.Theme.InputBackground
	foreground := props.Theme.ControlText
	border := woxui.Color{}
	switch props.Variant {
	case ButtonPrimary:
		background = props.Theme.Accent
		foreground = props.Theme.AccentText
	case ButtonOutline:
		background = woxui.Color{}
		foreground = props.Theme.Text
		border = props.Theme.Text
	case ButtonMuted:
		background = withAlpha(props.Theme.TextSecondary, 72)
		foreground = props.Theme.Text
	case ButtonSelected:
		background = props.Theme.SelectionBackground
		foreground = props.Theme.SelectionText
	case ButtonSurface:
		background = props.Theme.Surface
		foreground = props.Theme.BodyText
	case ButtonText:
		background = woxui.Color{}
		foreground = props.Theme.Text
	case ButtonOutlinedSurface:
		background = props.Theme.InputBackground
		foreground = props.Theme.Text
		border = props.Theme.Text
	}

	onTap := props.OnTap
	if props.Disabled {
		foreground = withAlpha(foreground, DisabledContentAlpha)
		if border.A != 0 {
			border = withAlpha(border, DisabledContentAlpha)
		}
		onTap = nil
		props.OnPanStart, props.OnPanUpdate, props.OnPanEnd, props.OnSecondaryTapDown = nil, nil, nil, nil
	}
	borderWidth := boolFloat(border.A != 0)
	if paint := props.Paint; paint != nil {
		if paint.Background != nil {
			background = *paint.Background
		}
		if paint.Foreground != nil {
			foreground = *paint.Foreground
		}
		if paint.BorderColor != nil {
			border = *paint.BorderColor
		}
		if paint.BorderWidth != nil {
			borderWidth = *paint.BorderWidth
		}
		if paint.Radius != nil {
			radius = *paint.Radius
		}
	}
	actions := []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}
	if props.Disabled {
		actions = nil
	}
	key := woxwidget.Key(props.ID)
	label := woxwidget.TextBlock{
		Value: props.Label, Height: contentHeight, LineHeight: labelLineHeight, MaxLines: labelLines, Centered: labelLines > 1, AlignmentY: 0.5, ShrinkWrap: true, HardEllipsis: props.HardEllipsis,
		Style: woxui.TextStyle{Size: fontSize, Weight: fontWeight}, Color: foreground,
	}
	var child woxwidget.Widget = label
	var accessoryWidth float32
	if props.Icon != nil {
		iconSize := props.IconSize
		if iconSize <= 0 {
			iconSize = 16
		}
		contentHeight = max(contentHeight, iconSize)
		iconGap := props.IconGap
		if iconGap <= 0 {
			iconGap = 8
		}
		accessoryWidth += iconSize + iconGap
		var icon woxwidget.Widget = woxwidget.Image{Source: props.Icon, Width: iconSize, Height: iconSize}
		if props.IconOpacity != nil {
			icon = woxwidget.Opacity{Value: *props.IconOpacity, Child: icon}
		}
		// Cap the label after reserving the icon. Keep shrink wrapping so short
		// labels and their icons are still centered together.
		if props.Width > 0 && !props.IntrinsicWidth {
			caption := label
			caption.Width = max(0, props.Width-padding.Left-padding.Right-accessoryWidth)
			child = caption
		}
		child = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: iconGap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			icon,
			child,
		}}
	}
	if props.TrailingIcon != nil {
		iconSize := props.TrailingIconSize
		if iconSize <= 0 {
			iconSize = 15
		}
		contentHeight = max(contentHeight, iconSize)
		accessoryWidth += iconSize + 6
		icon := woxwidget.Gesture{ID: props.ID + "-trailing", OnHoverAt: props.OnTrailingHoverAt, Child: woxwidget.Image{Source: props.TrailingIcon, Width: iconSize, Height: iconSize}}
		trailingLabel := props.TrailingLabel
		if trailingLabel == "" {
			trailingLabel = props.Label
		}
		child = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			child,
			woxwidget.Semantics{AutomationID: props.ID + "-trailing", Role: woxui.AccessibilityRoleButton, Label: trailingLabel, Child: icon},
		}}
	}
	var shortcut string
	if props.Hotkey != "" {
		keys := FormatHotkeyLabels(props.Hotkey)
		shortcut = strings.Join(keys, "+")
		for i, key := range keys {
			keys[i] = platformKeycapLabel(key)
		}
		hint := label
		hint.Value = strings.Join(keys, " ")
		hint.Style.Weight = woxui.FontWeightRegular
		hint.Color = withAlpha(foreground, uint8(float32(foreground.A)*0.72))
		gap := props.Theme.Scaled(10)
		// Prefer the full action label if a narrow pane cannot fit the hint.
		content := child
		child = woxwidget.TextLayoutBuilder{Build: func(size woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
			if measurer == nil || labelLines > 1 {
				return content
			}
			textSize, err := measurer.MeasureText(label.Value, label.Style)
			keySize, keyErr := measurer.MeasureText(hint.Value, hint.Style)
			if err != nil || keyErr != nil || accessoryWidth+textSize.Size.Width+gap+keySize.Size.Width > size.Width {
				return content
			}
			return woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: gap, Children: []woxwidget.Widget{content, hint}}
		}}
	}
	// Match Flutter WoxButton: omitted width follows label/icon content. A zero-width Align child
	// would otherwise expand to the Flex parent's full available width and clip or stretch labels.
	intrinsicWidth := props.IntrinsicWidth || props.Width <= 0
	var alignedChild woxwidget.Widget = woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: child}
	if props.AlignLeading {
		alignedChild = woxwidget.Align{Vertical: 0.5, Child: child}
	}
	buttonWidth := props.Width
	if intrinsicWidth {
		if padding.Top == 0 && padding.Bottom == 0 {
			verticalPadding := max(float32(0), (height-contentHeight)/2)
			padding.Top = verticalPadding
			padding.Bottom = verticalPadding
		}
		alignedChild = child
		buttonWidth = 0
	}
	// Intrinsic buttons cannot wrap content in Align: a zero-width Align expands to
	// the parent Flex width. Integer vertical padding around the 18px label slot
	// keeps the label on the centerline without fractional insets.
	content := hoverable(key, props.Disabled, func(hovered bool, onHoverAt func(bool, woxui.Rect)) woxwidget.Widget {
		buttonBackground := background
		if hovered {
			buttonBackground = controlHoverColor(background, foreground)
			if props.HoverBackground != nil {
				buttonBackground = *props.HoverBackground
			}
		}
		// Explicit state paint wins over the control's derived hover treatment.
		if props.Paint != nil && props.Paint.Background != nil {
			buttonBackground = *props.Paint.Background
		}
		face := props.Paint.paintContainer(props.ID, woxwidget.Container{
			Width: buttonWidth, Height: height, Radius: radius, Color: buttonBackground, BorderColor: border, BorderWidth: borderWidth, Padding: padding,
			Child: alignedChild,
		})
		if props.MinHitHeight > height {
			// Center along the vertical axis only so intrinsic buttons still hug their label.
			face = woxwidget.Container{Height: props.MinHitHeight, Child: woxwidget.Flex{
				Axis: woxwidget.Vertical, MainAxisAlignment: woxwidget.MainAxisCenter, Children: []woxwidget.Widget{face},
			}}
		}
		return woxwidget.Gesture{ID: props.ID, Cursor: props.Cursor, OnTap: onTap, OnPanStart: props.OnPanStart, OnPanUpdate: props.OnPanUpdate, OnPanEnd: props.OnPanEnd, OnSecondaryTapDown: props.OnSecondaryTapDown, OnHoverAt: func(inside bool, bounds woxui.Rect) {
			onHoverAt(inside, bounds)
			if props.OnHoverAt != nil {
				props.OnHoverAt(inside, bounds)
			}
		}, Child: face}
	})
	role := props.Role
	if role == "" {
		role = woxui.AccessibilityRoleButton
	}
	return woxwidget.Semantics{
		Key: key, AutomationID: props.ID, Role: role, Label: props.Label, Description: shortcut,
		Actions: actions, Disabled: props.Disabled, Selected: props.Selected,
		Child: woxwidget.Focusable{Key: key, Disabled: props.Disabled, FocusRingColor: props.Theme.Focus, FocusRingRadius: radius, OnKey: func(event woxui.KeyEvent) bool {
			if props.OnKey != nil && props.OnKey(event) {
				return true
			}
			if event.Key != woxui.KeyEnter && event.Key != woxui.KeySpace {
				return false
			}
			if event.Down && onTap != nil {
				onTap()
			}
			return true
		}, OnFocusChange: props.OnFocusChange, Child: content},
	}
}

func boolFloat(enabled bool) float32 {
	if enabled {
		return 1
	}
	return 0
}
