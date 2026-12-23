package textoverlay

import (
	"image"
	"runtime"
	"sync"
	"time"

	"wox/setting"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/overlay"
)

const (
	runtimeTextDefaultWidth = float32(400)
	runtimeTextMinimumWidth = float32(100)
	DefaultFontSize         = float32(14)
	runtimeTextPaddingX     = float32(18)
	runtimeTextPaddingY     = float32(12)
	// runtimeTextSystemCornerRadius is the Linux tooltip outline. Windows and
	// macOS clip the overlay window themselves and must not stroke a second radius.
	runtimeTextSystemCornerRadius = float32(14)
	runtimeTextLeadingGap         = float32(8)
	runtimeTextCloseSize          = float32(20)
	runtimeTextCloseGap           = float32(8)
	runtimeTextCopySize           = float32(28)
	runtimeTextCopyGap            = float32(8)
	runtimeTextBottomPadding      = float32(4)
	runtimeTextTitleBarHeight     = float32(40)
	runtimeTextTitleButtonSize    = float32(32)
	runtimeTextTitleIconSize      = float32(20)
	runtimeTextTooltipHeight      = float32(28)
	runtimeTextTooltipGap         = float32(4)
	runtimeToastActionGap         = float32(16)
	runtimeToastExtraWidth        = float32(8)
)

// defaultTextOverlayBackground matches the launcher palette when no theme is registered.
var defaultTextOverlayBackground = woxui.Color{R: 24, G: 29, B: 38, A: 242}

var (
	runtimeTextOverlays  = map[string]*runtimeTextOverlay{}
	runtimeTextOverlaysM sync.Mutex
)

type runtimeTextLayout struct {
	windowSize       woxui.Size
	contentSize      woxui.Size
	titleBarHeight   float32
	viewportHeight   float32
	textWidth        float32
	textLayout       woxwidget.TextBlockLayout
	scrollable       bool
	toastActionWidth float32
	toastActionBelow bool
	toastTitleLayout woxwidget.TextBlockLayout
}

type runtimeTextOverlay struct {
	id        string
	options   Options
	window    *woxui.Window
	scroll    *woxwidget.ScrollController
	layout    runtimeTextLayout
	icon      *woxui.Image
	tipIcon   *woxui.Image
	titleIcon *woxui.Image

	hovered      bool
	followBottom bool
	copied       bool
	copyHovered  bool
	copyAnchor   woxui.Rect
	autoClose    *time.Timer
	copyFeedback *time.Timer
}

// showRuntimeTextOverlay uses the shared Go UI runtime for every text overlay.
func showRuntimeTextOverlay(opts Options) bool {
	if opts.Window.ID == "" {
		return false
	}
	applyTextOverlayTheme(&opts)
	icon, err := runtimeOverlayImage(opts.Icon)
	if err != nil {
		return false
	}
	tipIcon, err := runtimeOverlayImage(opts.TooltipIcon)
	if err != nil {
		return false
	}
	titleIcon, err := runtimeOverlayImage(opts.TitleIcon)
	if err != nil {
		return false
	}

	runtimeTextOverlaysM.Lock()
	instance := runtimeTextOverlays[opts.Window.ID]
	created := instance == nil
	if created {
		instance = &runtimeTextOverlay{id: opts.Window.ID, scroll: woxwidget.NewScrollController(0)}
		runtimeTextOverlays[instance.id] = instance
	}
	runtimeTextOverlaysM.Unlock()
	instance.options = opts
	instance.icon = icon
	instance.tipIcon = tipIcon
	instance.titleIcon = titleIcon
	instance.followBottom = opts.FollowScroll && (created || instance.followBottom || instance.scroll.Offset() >= instance.scroll.MaxOffset()-1)
	shown := overlay.ShowWindow(opts.Window, overlay.View{
		Kind: "text",
		Measure: func(window *woxui.Window, workArea woxui.Rect) woxui.Size {
			instance.window = window
			instance.layout = instance.measure(window, workArea)
			return instance.layout.windowSize
		},
		Build: func(window *woxui.Window, frame woxui.FrameInfo) woxwidget.Widget {
			instance.window = window
			return instance.build(frame)
		},
		OnPointer: func(event woxui.PointerEvent) { instance.hovered = event.Kind != woxui.PointerLeave },
		OnDispose: instance.dispose,
	})
	if shown {
		instance.restartAutoClose()
	}
	return shown
}

func runtimeOverlayImage(source image.Image) (*woxui.Image, error) {
	if source == nil {
		return nil, nil
	}
	return woxui.NewImage(source)
}

func (instance *runtimeTextOverlay) dispose() {
	instance.stopTimers()
	runtimeTextOverlaysM.Lock()
	if runtimeTextOverlays[instance.id] == instance {
		delete(runtimeTextOverlays, instance.id)
	}
	runtimeTextOverlaysM.Unlock()
}

func (instance *runtimeTextOverlay) stopTimers() {
	overlay.Close(instance.copyTooltipID())
	if instance.autoClose != nil {
		instance.autoClose.Stop()
		instance.autoClose = nil
	}
	if instance.copyFeedback != nil {
		instance.copyFeedback.Stop()
		instance.copyFeedback = nil
	}
}

func (instance *runtimeTextOverlay) restartAutoClose() {
	if instance.autoClose != nil {
		instance.autoClose.Stop()
		instance.autoClose = nil
	}
	if instance.options.AutoCloseSeconds <= 0 {
		return
	}
	instance.autoClose = time.AfterFunc(time.Duration(instance.options.AutoCloseSeconds)*time.Second, instance.tryAutoClose)
}

func (instance *runtimeTextOverlay) tryAutoClose() {
	_ = woxui.Call(func() {
		runtimeTextOverlaysM.Lock()
		current := runtimeTextOverlays[instance.id]
		runtimeTextOverlaysM.Unlock()
		if current != instance {
			return
		}
		if instance.hovered {
			instance.autoClose = time.AfterFunc(250*time.Millisecond, instance.tryAutoClose)
			return
		}
		overlay.RequestClose(instance.id)
	})
}

func (instance *runtimeTextOverlay) measure(window *woxui.Window, workArea woxui.Rect) runtimeTextLayout {
	style := woxui.TextStyle{Size: textOverlayFontSize(instance.options)}
	if instance.options.ToastTitle != "" {
		style.Size = textOverlayScaled(12)
	}
	leadingWidth := float32(0)
	if instance.options.Loading || instance.icon != nil {
		leadingWidth = float32(instance.options.IconSize)
		if leadingWidth <= 0 {
			leadingWidth = 24
		}
	}
	tipWidth := float32(0)
	if instance.tipIcon != nil {
		tipWidth = float32(instance.options.TooltipIconSize)
		if tipWidth <= 0 {
			tipWidth = 18
		}
	}
	titleBarHeight := float32(0)
	if runtimeTextUsesTitleBar(instance.options) {
		titleBarHeight = runtimeTextTitleBarHeight
	}
	closeReserve := float32(0)
	if instance.options.Closable && titleBarHeight == 0 {
		closeReserve = runtimeTextCloseSize + runtimeTextCloseGap
	}
	leadingReserve := leadingWidth
	if leadingWidth > 0 {
		leadingReserve += textOverlayIconTextGap(instance.options)
	}
	tipReserve := tipWidth
	if tipWidth > 0 {
		tipReserve += runtimeTextLeadingGap
	}
	hotkeyReserve := textOverlayHotkeyWidth(window, instance.options.HotkeyLabels)
	if hotkeyReserve > 0 {
		hotkeyReserve += runtimeTextLeadingGap
	}

	natural, _ := window.MeasureText(instance.options.Message, style)
	naturalTextWidth := natural.Size.Width
	if instance.options.ToastTitle != "" {
		title, _ := window.MeasureText(instance.options.ToastTitle, woxui.TextStyle{Size: textOverlayFontSize(instance.options), Weight: woxui.FontWeightSemibold})
		naturalTextWidth = max(naturalTextWidth, title.Size.Width)
	}
	padding := textOverlayPadding(instance.options)
	reservedWidth := leadingReserve + tipReserve + hotkeyReserve + closeReserve + padding.Left + padding.Right
	windowWidth := reservedWidth + naturalTextWidth
	actionWidth := float32(0)
	inlineReservedWidth := reservedWidth
	if instance.options.ToastActionLabel != "" {
		label, _ := window.MeasureText(instance.options.ToastActionLabel, woxui.TextStyle{Size: textOverlayScaled(12)})
		actionWidth = label.Size.Width + textOverlayScaled(24)
		inlineReservedWidth += actionWidth + textOverlayScaled(runtimeToastActionGap)
		windowWidth = inlineReservedWidth + naturalTextWidth + textOverlayScaled(runtimeToastExtraWidth)
	}
	if titleBarHeight > 0 && (instance.options.Title != "" || instance.titleIcon != nil) {
		titleWidth := float32(0)
		if instance.options.Title != "" {
			title, _ := window.MeasureText(instance.options.Title, woxui.TextStyle{Size: textOverlayScaled(13), Weight: woxui.FontWeightSemibold})
			titleWidth = title.Size.Width
		}
		titleLeading := float32(12)
		if instance.titleIcon != nil {
			titleLeading = 40
		}
		actionWidth := float32(12)
		if instance.options.Closable {
			actionWidth += runtimeTextTitleButtonSize + 2
		}
		if instance.options.ShowCopyButton {
			actionWidth += runtimeTextTitleButtonSize + 2
		}
		windowWidth = max(windowWidth, titleLeading+titleWidth+actionWidth)
	}
	maxWidth := float32(instance.options.Window.MaxWidth)
	if maxWidth <= 0 {
		maxWidth = runtimeTextDefaultWidth
	}
	maxWidth = min(maxWidth, workArea.Width)
	minWidth := float32(instance.options.Window.MinWidth)
	if minWidth <= 0 {
		minWidth = runtimeTextMinimumWidth
	}
	minWidth = min(minWidth, maxWidth)
	windowWidth = min(max(windowWidth, minWidth), maxWidth)
	if instance.options.Window.Width > 0 {
		windowWidth = min(max(float32(instance.options.Window.Width), minWidth), maxWidth)
	}

	contentWidth := max(float32(1), windowWidth-padding.Left-padding.Right)
	textWidth := max(float32(1), windowWidth-reservedWidth)
	actionBelow := false
	if actionWidth > 0 {
		inlineTextWidth, fits := toastInlineTextWidth(windowWidth, inlineReservedWidth, naturalTextWidth)
		actionBelow = !fits
		if fits {
			textWidth = inlineTextWidth
		}
	}
	textLayout := woxwidget.LayoutTextBlock(window, instance.options.Message, style, textWidth, 0, 0)
	textHeight := textLayout.Size.Height + runtimeTextBottomPadding
	var toastTitleLayout woxwidget.TextBlockLayout
	if instance.options.ToastTitle != "" {
		toastTitleLayout = woxwidget.LayoutTextBlock(window, instance.options.ToastTitle, woxui.TextStyle{Size: textOverlayFontSize(instance.options), Weight: woxui.FontWeightSemibold}, textWidth, 0, 0)
		textHeight += toastTitleLayout.Size.Height + textOverlayScaled(4)
	}
	rowHeight := max(textHeight, leadingWidth)
	if actionWidth > 0 && !actionBelow {
		rowHeight = max(rowHeight, textOverlayScaled(28))
	}
	if len(instance.options.HotkeyLabels) > 0 {
		rowHeight = max(rowHeight, 20)
	}
	if instance.options.Closable {
		rowHeight = max(rowHeight, runtimeTextCloseSize)
	}
	copyReserve := float32(0)
	if instance.options.ShowCopyButton && titleBarHeight == 0 {
		copyReserve = runtimeTextCopySize + runtimeTextCopyGap
	}
	if actionBelow {
		copyReserve += textOverlayScaled(36)
	}
	naturalHeight := titleBarHeight + rowHeight + copyReserve + padding.Top + padding.Bottom
	maxHeight := workArea.Height
	if instance.options.Window.MaxHeight > 0 {
		maxHeight = min(maxHeight, float32(instance.options.Window.MaxHeight))
	}
	windowHeight := runtimeTextWindowHeight(naturalHeight, float32(instance.options.Window.Height), maxHeight)
	contentHeight := max(float32(1), windowHeight-titleBarHeight-padding.Top-padding.Bottom)
	viewportHeight := max(float32(1), contentHeight-copyReserve)

	return runtimeTextLayout{
		windowSize:     woxui.Size{Width: windowWidth, Height: windowHeight},
		contentSize:    woxui.Size{Width: contentWidth, Height: contentHeight},
		titleBarHeight: titleBarHeight,
		viewportHeight: viewportHeight,
		textWidth:      textWidth,
		textLayout:     textLayout,
		// Compare against naturalHeight before padding round-trips can lose a float32 ULP
		// and falsely mark an unclamped overlay as scrollable.
		scrollable:       windowHeight < naturalHeight && textHeight > viewportHeight,
		toastActionWidth: min(actionWidth, contentWidth),
		toastActionBelow: actionBelow,
		toastTitleLayout: toastTitleLayout,
	}
}

// toastInlineTextWidth compares the window against the required width before
// subtracting reserved space, so rounding cannot move the button on an exact fit.
func toastInlineTextWidth(windowWidth, reservedWidth, naturalTextWidth float32) (width float32, fits bool) {
	minimumTextWidth := max(1, min(textOverlayScaled(200), naturalTextWidth))
	if windowWidth < reservedWidth+minimumTextWidth {
		return 0, false
	}
	return max(minimumTextWidth, windowWidth-reservedWidth), true
}

func textOverlayIconTextGap(options Options) float32 {
	if options.IconTextGap > 0 {
		return textOverlayScaled(options.IconTextGap)
	}
	return runtimeTextLeadingGap
}

func runtimeTextUsesTitleBar(options Options) bool {
	return options.Title != "" || options.TitleIcon != nil || options.ShowCopyButton
}

func runtimeTextWindowHeight(natural, requested, maximum float32) float32 {
	if requested > 0 {
		natural = requested
	}
	if maximum <= 0 {
		maximum = natural
	}
	return max(runtimeTextPaddingY*2+1, min(natural, maximum))
}

func (instance *runtimeTextOverlay) build(frame woxui.FrameInfo) woxwidget.Widget {
	layout := instance.layout
	chrome := overlay.CurrentThemeChrome()
	textColor := chrome.Foreground
	mutedColor := textOverlayMutedColor(chrome)
	style := woxui.TextStyle{Size: textOverlayFontSize(instance.options)}
	messageColor := textColor
	if instance.options.ToastTitle != "" {
		style.Size = textOverlayScaled(12)
		// A titled toast treats its message as secondary text in either theme.
		messageColor.A = uint8(uint16(messageColor.A) * 2 / 3)
	}
	text := instance.overlayMessage(layout, style, messageColor, chrome)
	var textContent woxwidget.Widget = text
	if layout.scrollable {
		messageViewportHeight := layout.viewportHeight
		if instance.options.ToastTitle != "" {
			messageViewportHeight = max(1, messageViewportHeight-layout.toastTitleLayout.Size.Height-textOverlayScaled(4))
		}
		var keepVisible *woxwidget.ScrollRange
		if instance.followBottom {
			end := layout.textLayout.Size.Height + runtimeTextBottomPadding
			keepVisible = &woxwidget.ScrollRange{Start: end, End: end}
		}
		textContent = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: "text-overlay-scroll", Content: text, Width: layout.textWidth, Height: messageViewportHeight,
			ContentHeight: layout.textLayout.Size.Height + runtimeTextBottomPadding, Controller: instance.scroll,
			KeepVisible: keepVisible, ThumbColor: mutedColor, AlwaysShowScrollbar: true,
			OnOffsetChanged: func(offset float32) {
				instance.followBottom = instance.options.FollowScroll && offset >= instance.scroll.MaxOffset()-1
			},
		})
	}
	if instance.options.ToastTitle != "" {
		textContent = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: textOverlayScaled(4), Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: instance.options.ToastTitle, Style: woxui.TextStyle{Size: textOverlayFontSize(instance.options), Weight: woxui.FontWeightSemibold}, Color: textColor, Width: layout.textWidth, Layout: &layout.toastTitleLayout},
			textContent,
		}}
	}

	row := []woxwidget.Widget{}
	var leading woxwidget.Widget
	if instance.options.Loading {
		size := float32(instance.options.IconSize)
		if size <= 0 {
			size = 24
		}
		leading = woxcomponent.WoxLoadingIndicator(size, textColor)
	} else if instance.icon != nil {
		size := float32(instance.options.IconSize)
		if size <= 0 {
			size = 24
		}
		leading = woxwidget.Image{Source: instance.icon, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	}
	if leading != nil {
		textContent = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: textOverlayIconTextGap(instance.options), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{leading, textContent}}
	}
	if layout.toastActionWidth > 0 && !layout.toastActionBelow {
		textContent = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: textOverlayScaled(runtimeToastActionGap), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{textContent, instance.toastButton(chrome)}}
	}
	row = append(row, textContent)
	if chip := textOverlayHotkeyChip(instance.window, instance.options.HotkeyLabels, chrome); chip != nil {
		row = append(row, chip)
	}
	if instance.tipIcon != nil {
		size := float32(instance.options.TooltipIconSize)
		if size <= 0 {
			size = 18
		}
		row = append(row, woxwidget.Image{Source: instance.tipIcon, Width: size, Height: size, Fit: woxwidget.ImageFitContain})
	}
	toastChrome := instance.options.ToastTitle != "" || instance.options.ToastActionLabel != ""
	if instance.options.Closable && layout.titleBarHeight == 0 && !toastChrome {
		row = append(row, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "text-overlay-close", Label: "Close", Icon: woxcomponent.CloseGlyph(14, textColor),
			Width: runtimeTextCloseSize, Height: runtimeTextCloseSize, Radius: runtimeTextCloseSize / 2,
			HoverBackground: textOverlayHoverFill(chrome), OnTap: func() { overlay.RequestClose(instance.id) },
		}))
	}
	crossAxis := woxwidget.CrossAxisCenter
	rowHeight := max(layout.textLayout.Size.Height+runtimeTextBottomPadding, runtimeTextCloseSize)
	if instance.options.Loading || instance.icon != nil {
		iconSize := float32(instance.options.IconSize)
		if iconSize <= 0 {
			iconSize = 24
		}
		rowHeight = max(rowHeight, iconSize)
	}
	rowWidget := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: runtimeTextLeadingGap, CrossAxisAlignment: crossAxis, Children: row}
	children := []woxwidget.StackChild{}
	if toastChrome && instance.options.Closable {
		children = append(children, woxwidget.StackChild{Right: 0, Top: 0, AnchorRight: true, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "text-overlay-close", Label: "Close", Icon: woxcomponent.CloseGlyph(14, textColor),
			Width: runtimeTextCloseSize, Height: runtimeTextCloseSize, Radius: runtimeTextCloseSize / 2,
			HoverBackground: textOverlayHoverFill(chrome), OnTap: func() { overlay.RequestClose(instance.id) },
		})})
	}
	if layout.scrollable {
		children = append(children, woxwidget.StackChild{Top: 0, Child: rowWidget})
	} else {
		// Center the row vertically: rowHeight carries the bottom padding slack,
		// so a top-aligned Stack child would leave the text visually off-center.
		children = append(children, woxwidget.StackChild{Child: woxwidget.Align{Width: layout.contentSize.Width, Height: layout.viewportHeight, Horizontal: 0, Vertical: 0.5, Child: rowWidget}})
	}
	if instance.options.ShowCopyButton && layout.titleBarHeight == 0 {
		label := instance.options.CopyButtonTooltip
		if instance.copied && instance.options.CopyButtonSuccessTooltip != "" {
			label = instance.options.CopyButtonSuccessTooltip
		}
		icon := woxcomponent.CopyGlyph(14, textColor)
		background := woxui.Color{R: 255, G: 255, B: 255, A: 35}
		if instance.copied {
			background = woxui.Color{R: 45, G: 112, B: 82, A: 220}
		}
		children = append(children, woxwidget.StackChild{Right: 0, Bottom: 0, AnchorRight: true, AnchorBottom: true, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "text-overlay-copy", Label: label, Icon: icon, Width: runtimeTextCopySize, Height: runtimeTextCopySize, Radius: 6,
			Background: background, HoverBackground: woxui.Color{R: 255, G: 255, B: 255, A: 55}, OnTap: instance.copy,
		})})
	}

	if layout.toastActionBelow {
		children = append(children, woxwidget.StackChild{Bottom: 0, AnchorBottom: true, Child: instance.toastButton(chrome)})
	}
	content := woxwidget.Stack{Width: layout.contentSize.Width, Height: layout.contentSize.Height, Children: children}
	radius, borderWidth, borderColor := runtimeTextWindowChrome(runtime.GOOS)
	rootChildren := []woxwidget.StackChild{{Child: woxwidget.Container{
		Width: frame.Size.Width, Height: frame.Size.Height,
		Color:  chrome.Background,
		Radius: radius, BorderWidth: borderWidth, BorderColor: borderColor,
	}}}
	if layout.titleBarHeight > 0 {
		rootChildren = append(rootChildren, woxwidget.StackChild{Child: instance.buildTitleBar(frame.Size.Width, frame.WindowFocused, chrome)})
	}
	padding := textOverlayPadding(instance.options)
	rootChildren = append(rootChildren, woxwidget.StackChild{Left: padding.Left, Top: layout.titleBarHeight + padding.Top, Child: content})
	root := woxwidget.Stack{Width: frame.Size.Width, Height: frame.Size.Height, Children: rootChildren}
	if instance.options.OnClick != nil {
		return woxwidget.Gesture{ID: "text-overlay-click", OnTap: func() { instance.options.OnClick() }, Child: root}
	}
	return root
}

// toastButton uses the shared button interaction and the overlay's theme colors.
func (instance *runtimeTextOverlay) toastButton(chrome overlay.ThemeChrome) woxwidget.Widget {
	background := textOverlayHoverFill(chrome)
	theme := woxcomponent.ControlTheme{InputBackground: background, ControlText: chrome.Foreground, Text: chrome.Foreground, Focus: chrome.Foreground, DensityScale: setting.CurrentUiDensityScale()}
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "toast-action", Label: instance.options.ToastActionLabel, Width: instance.layout.toastActionWidth,
		Height: textOverlayScaled(28), Radius: textOverlayScaled(14), FontSize: 12,
		Padding: woxwidget.Insets{Left: textOverlayScaled(12), Right: textOverlayScaled(12)}, Theme: theme,
		OnTap: instance.options.OnToastAction,
	})
}

// A clickable hint lets the panel handle taps on its label. Copyable results
// keep the text field so users can drag to select part of the message.
func (instance *runtimeTextOverlay) overlayMessage(layout runtimeTextLayout, style woxui.TextStyle, color woxui.Color, chrome overlay.ThemeChrome) woxwidget.Widget {
	if instance.options.CenterContent || (instance.options.OnClick != nil && !instance.options.ShowCopyButton) {
		return woxwidget.TextBlock{
			Value: instance.options.Message, Style: style, Color: color, Width: layout.textWidth,
			LineHeight: layout.textLayout.LineHeight, Centered: instance.options.CenterContent, Layout: &layout.textLayout,
		}
	}
	lineHeight := layout.textLayout.LineHeight
	if lineHeight <= 0 {
		lineHeight = style.Size + 6
	}
	lines := woxcomponent.TextFieldVisualLineCount(instance.options.Message, instance.window, style, layout.textWidth, nil)
	height := max(lineHeight, layout.textLayout.Size.Height, float32(max(1, lines))*lineHeight+1)
	id := "text-overlay-message"
	if instance.id != "" {
		id += "-" + instance.id
	}
	return woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: id, Label: instance.options.Message, Width: layout.textWidth, Height: height,
		Padding: woxwidget.Insets{Bottom: 1}, Transparent: true, DisableHover: true,
		Style: style, LineHeight: lineHeight, TextColor: color, Value: instance.options.Message,
		ReadOnly: true, MaxLines: max(8, lines+4), Window: instance.window, Theme: textOverlayFieldTheme(chrome),
	})
}

// textOverlayFieldTheme maps overlay chrome onto the selection colors a read-only field needs.
func textOverlayFieldTheme(chrome overlay.ThemeChrome) woxcomponent.ControlTheme {
	selection := woxui.Color{R: 255, G: 255, B: 255, A: 61}
	selectionText := chrome.Foreground
	if chrome.Light {
		selection = woxui.Color{R: 82, G: 157, B: 247, A: 204}
		selectionText = woxui.Color{R: 255, G: 255, B: 255, A: 255}
	}
	return woxcomponent.ControlTheme{
		Background:              chrome.Background,
		Focus:                   chrome.Foreground,
		TextSelectionBackground: selection,
		TextSelectionText:       selectionText,
		InputText:               chrome.Foreground,
		BodyText:                chrome.Foreground,
	}
}

// applyTextOverlayTheme matches native vibrancy and painted chrome to the Wox theme.
func textOverlayHotkeyWidth(window *woxui.Window, labels []string) float32 {
	if len(labels) == 0 {
		return 0
	}
	_, width := woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
		Labels: labels, Foreground: overlay.CurrentThemeChrome().Foreground, FontSize: textOverlayScaled(11), Compact: true, Window: window,
	})
	return width
}

func textOverlayHotkeyChip(window *woxui.Window, labels []string, chrome overlay.ThemeChrome) woxwidget.Widget {
	if len(labels) == 0 {
		return nil
	}
	background := woxui.Color{R: 255, G: 255, B: 255, A: 28}
	border := woxui.Color{R: 255, G: 255, B: 255, A: 70}
	if chrome.Light {
		background = woxui.Color{R: 0, G: 0, B: 0, A: 20}
		border = woxui.Color{R: 0, G: 0, B: 0, A: 50}
	}
	chip, _ := woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
		Labels: labels, Foreground: chrome.Foreground, Background: background, Border: border,
		FontSize: textOverlayScaled(11), Compact: true, Window: window,
	})
	return chip
}

func applyTextOverlayTheme(opts *Options) {
	overlay.ApplyThemeAppearance(&opts.Window)
}

// textOverlayTitleSlot places the title like Notes and image overlay chrome:
// centered on macOS, leading-aligned on Windows and Linux.
func textOverlayTitleSlot(goos string, width, leading, reservedWidth float32) (left, slot, horizontal float32) {
	if goos == "darwin" {
		return 0, width, 0.5
	}
	return leading, reservedWidth, 0
}

func textOverlaySurfaceFill() woxui.Color {
	return overlay.CurrentThemeChrome().Background
}

func textOverlayMutedColor(chrome overlay.ThemeChrome) woxui.Color {
	if chrome.Light {
		return woxui.Color{R: chrome.Foreground.R, G: chrome.Foreground.G, B: chrome.Foreground.B, A: 160}
	}
	return woxui.Color{R: 230, G: 230, B: 230, A: 235}
}

func textOverlayHairline(chrome overlay.ThemeChrome) woxui.Color {
	if chrome.Light {
		return woxui.Color{R: 0, G: 0, B: 0, A: 40}
	}
	return woxui.Color{R: 255, G: 255, B: 255, A: 76}
}

func textOverlayHoverFill(chrome overlay.ThemeChrome) woxui.Color {
	if chrome.Light {
		return woxui.Color{R: 0, G: 0, B: 0, A: 20}
	}
	return woxui.Color{R: 255, G: 255, B: 255, A: 20}
}

// textOverlayScaled applies the current interface size to an authored overlay size.
func textOverlayScaled(size float32) float32 {
	return setting.ScaleUiDensity(size, setting.PeekUiDensity())
}

// textOverlayFontSize resolves the message font size, defaulting to the shared
// overlay size when the caller did not request a custom one. Both paths follow UiDensity.
func textOverlayFontSize(options Options) float32 {
	size := options.FontSize
	if size <= 0 {
		size = DefaultFontSize
	}
	return textOverlayScaled(size)
}

// textOverlayPadding resolves the panel padding, defaulting to the shared
// overlay padding when the caller did not request a custom one.
func textOverlayPadding(options Options) woxwidget.Insets {
	if options.Padding != (woxwidget.Insets{}) {
		return options.Padding
	}
	return woxwidget.Insets{Left: runtimeTextPaddingX, Top: runtimeTextPaddingY, Right: runtimeTextPaddingX, Bottom: runtimeTextPaddingY}
}

// runtimeTextWindowChrome returns the widget-drawn window outline. Windows DWM
// and macOS NSVisualEffectView already clip the overlay, so a second 14px stroke
// reads as double corners. Linux without compositor blur paints a rounded
// outline on a square GTK window. Linux compositor blur is a rectangle, so
// the overlay stays square instead of leaking the desktop at the corners.
func runtimeTextWindowChrome(goos string) (radius, borderWidth float32, borderColor woxui.Color) {
	if goos == "linux" {
		radius = woxui.NativeWindowCornerRadius(runtimeTextSystemCornerRadius)
		if radius <= 0 {
			return 0, 0, woxui.Color{}
		}
		return radius, 1, woxui.Color{R: 255, G: 255, B: 255, A: 30}
	}
	return 0, 0, woxui.Color{}
}

// runtimeTextCopyTooltip builds the compact copy-feedback overlay.
func runtimeTextCopyTooltip(width float32, label string, style woxui.TextStyle, foreground woxui.Color) woxwidget.Container {
	radius, borderWidth, borderColor := runtimeTextWindowChrome(runtime.GOOS)
	return woxwidget.Container{
		Width: width, Height: runtimeTextTooltipHeight,
		Color:  textOverlaySurfaceFill(),
		Radius: radius, BorderWidth: borderWidth, BorderColor: borderColor,
		Child: woxwidget.Align{Width: width, Height: runtimeTextTooltipHeight, Horizontal: .5, Vertical: .5, Child: woxwidget.TextBlock{
			Value: label, Width: width - 16, Height: 18, MaxLines: 1, Centered: true, Style: style, Color: foreground,
		}},
	}
}

func (instance *runtimeTextOverlay) buildTitleBar(width float32, active bool, chrome overlay.ThemeChrome) woxwidget.Widget {
	foreground := chrome.Foreground
	hoverBackground := textOverlayHoverFill(chrome)
	titleSurface := woxwidget.Widget(woxwidget.Container{Width: width, Height: runtimeTextTitleBarHeight})
	if instance.options.Window.Movable {
		// Caption drag sits behind copy/close. Dialog overlays wrap the body in
		// OnTap (copy/activate), which would otherwise capture title-bar presses
		// before the window-level overlay drag layer behind the content can start.
		titleSurface = woxwidget.Gesture{ID: "text-overlay-title-drag", OnDragStart: func() {
			if instance.window != nil {
				_ = instance.window.StartDragging()
			}
		}, Child: titleSurface}
	}
	children := []woxwidget.StackChild{
		{Child: titleSurface},
		{Top: runtimeTextTitleBarHeight - 1, Child: woxwidget.Container{Width: width, Height: 1, Color: textOverlayHairline(chrome)}},
	}
	closeWidth := float32(46)
	actionWidth := float32(0)
	if instance.options.Closable && runtime.GOOS != "darwin" {
		actionWidth += closeWidth
	}
	if instance.options.ShowCopyButton {
		actionWidth += runtimeTextTitleButtonSize
	}
	if instance.options.Closable && runtime.GOOS != "darwin" && instance.options.ShowCopyButton {
		actionWidth += 2
	}
	actionsLeft := width - actionWidth
	leading := float32(12)
	if runtime.GOOS == "darwin" && instance.options.Closable {
		leading = 44
	}
	reservedWidth := max(float32(0), actionsLeft-leading-8)
	titleLeft, titleSlot, titleAlign := textOverlayTitleSlot(runtime.GOOS, width, leading, reservedWidth)
	var titleRow []woxwidget.Widget
	if instance.titleIcon != nil {
		titleRow = append(titleRow, woxwidget.Image{Source: instance.titleIcon, Width: runtimeTextTitleIconSize, Height: runtimeTextTitleIconSize, Fit: woxwidget.ImageFitContain})
	}
	if instance.options.Title != "" {
		textWidth := reservedWidth
		if instance.titleIcon != nil {
			textWidth = max(float32(0), reservedWidth-runtimeTextTitleIconSize-8)
		}
		titleRow = append(titleRow, woxwidget.TextBlock{
			Value: instance.options.Title, Width: textWidth, MaxLines: 1, ShrinkWrap: true,
			Style: woxui.TextStyle{Size: textOverlayScaled(13), Weight: woxui.FontWeightSemibold}, Color: foreground,
		})
	}
	if len(titleRow) > 0 {
		// macOS centers the icon+title cluster in the window; Windows and Linux
		// keep that cluster on the leading edge, matching Notes and image overlay.
		children = append(children, woxwidget.StackChild{Left: titleLeft, Child: woxwidget.Align{
			Width: titleSlot, Height: runtimeTextTitleBarHeight, Horizontal: titleAlign, Vertical: 0.5,
			Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: titleRow},
		}})
	}
	right := width - 6
	if instance.options.Closable {
		background := woxui.Color{}
		if chrome.Light {
			background = woxui.Color{R: 255, G: 255, B: 255, A: 255}
		}
		children = append(children, woxwidget.StackChild{Child: woxcomponent.WindowCloseChrome(woxcomponent.WindowCloseChromeProps{
			ID: "text-overlay-close", Width: width, Platform: runtime.GOOS, Theme: woxcomponent.ControlTheme{Background: background, ChromeText: foreground}, Active: active,
			OnClose: func() { overlay.RequestClose(instance.id) },
		})})
		if runtime.GOOS != "darwin" {
			right = width - closeWidth - 2
		}
	}
	if instance.options.ShowCopyButton {
		label := instance.options.CopyButtonTooltip
		if label == "" {
			label = "Copy"
		}
		background := woxui.Color{}
		if instance.copied {
			if instance.options.CopyButtonSuccessTooltip != "" {
				label = instance.options.CopyButtonSuccessTooltip
			}
			background = woxui.Color{R: 45, G: 112, B: 82, A: 220}
		}
		children = append(children, woxwidget.StackChild{Left: right - runtimeTextTitleButtonSize, Top: 4, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "text-overlay-copy", Label: label, Icon: woxcomponent.CopyGlyph(15, foreground),
			Width: runtimeTextTitleButtonSize, Height: runtimeTextTitleButtonSize, Radius: 5,
			Background: background, HoverBackground: hoverBackground, OnTap: instance.copy, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				instance.copyHovered = inside
				instance.copyAnchor = bounds
				if inside {
					instance.showCopyTooltip()
				} else {
					overlay.Close(instance.copyTooltipID())
				}
			},
		})})
	}
	return woxwidget.Stack{Width: width, Height: runtimeTextTitleBarHeight, Children: children}
}

func (instance *runtimeTextOverlay) copyTooltipID() string {
	return instance.id + ".copy-tooltip"
}

func (instance *runtimeTextOverlay) copyTooltipLabel() string {
	if instance.copied && instance.options.CopyButtonSuccessTooltip != "" {
		return instance.options.CopyButtonSuccessTooltip
	}
	if instance.options.CopyButtonTooltip != "" {
		return instance.options.CopyButtonTooltip
	}
	return "Copy"
}

func runtimeTextCopyTooltipAnchor(windowBounds, buttonBounds woxui.Rect) (float64, float64) {
	return float64(windowBounds.X + buttonBounds.X + buttonBounds.Width/2), float64(windowBounds.Y + buttonBounds.Y - runtimeTextTooltipGap)
}

// showCopyTooltip places feedback above the title bar in a separate window so it cannot cover the body text.
func (instance *runtimeTextOverlay) showCopyTooltip() {
	if instance.window == nil {
		return
	}
	windowBounds, err := instance.window.Bounds()
	if err != nil {
		return
	}
	label := instance.copyTooltipLabel()
	style := woxui.TextStyle{Size: textOverlayScaled(11), Weight: woxui.FontWeightSemibold}
	metrics, _ := instance.window.MeasureText(label, style)
	width := max(float32(48), metrics.Size.Width+16)
	x, y := runtimeTextCopyTooltipAnchor(windowBounds, instance.copyAnchor)
	foreground := overlay.CurrentThemeChrome().Foreground
	tooltipWindow := overlay.WindowOptions{
		ID: instance.copyTooltipID(), Topmost: true, AbsolutePosition: true, Anchor: overlay.AnchorBottomCenter,
		OffsetX: x, OffsetY: y, Width: float64(width), Height: float64(runtimeTextTooltipHeight),
	}
	overlay.ApplyThemeAppearance(&tooltipWindow)
	overlay.ShowWindow(tooltipWindow, overlay.View{Kind: "text-copy-tooltip", Build: func(_ *woxui.Window, _ woxui.FrameInfo) woxwidget.Widget {
		return runtimeTextCopyTooltip(width, label, style, foreground)
	}})
}

// copy runs the caller's clipboard action and keeps feedback state inside the runtime host.
func (instance *runtimeTextOverlay) copy() {
	if instance.options.OnClick == nil || !instance.options.OnClick() {
		return
	}
	instance.copied = true
	_ = instance.window.Invalidate()
	if instance.copyHovered {
		instance.showCopyTooltip()
	}
	if instance.copyFeedback != nil {
		instance.copyFeedback.Stop()
	}
	instance.copyFeedback = time.AfterFunc(1200*time.Millisecond, func() {
		_ = woxui.Call(func() {
			instance.copied = false
			_ = instance.window.Invalidate()
			if instance.copyHovered {
				instance.showCopyTooltip()
			}
		})
	})
}
