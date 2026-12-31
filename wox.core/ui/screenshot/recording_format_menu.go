package screenshot

import (
	"strings"
	"wox/common/icons"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// recordingFormatMenu owns the transient popup; the selected export format lives with the take.
type recordingFormatMenu struct {
	owner    *recordingToolbarState
	window   *ManagedWindow
	host     *woxwidget.Host
	size     Size
	scale    float32
	selected recordingExportFormat
}

// The format trigger fills the two capture option slots without moving Save or Close.
func drawRecordingFormatTrigger(list *DisplayList, window woxwidget.HostServices, bounds Rect, format recordingExportFormat, disabled, open, hovered bool, scale float32) {
	ink, background := recordingInk, Color{R: 44, G: 44, B: 47, A: 255}
	if disabled {
		ink = recordingDisabled
	} else if open || hovered {
		background = screenshotToolbarHover
	}
	inset := 4 * scale
	list.FillRoundedRect(Rect{X: bounds.X + inset, Y: bounds.Y + inset, Width: bounds.Width - 2*inset, Height: bounds.Height - 2*inset}, 7*scale, background)
	chevron := icons.ControlChevronDown
	if open {
		chevron = icons.ControlChevronUp
	}
	caption := strings.ToUpper(format.extension())
	if format == recordingExportWebP {
		caption = "WebP"
	}
	label := bounds
	label.Width -= 16 * scale
	drawRecordingLabel(list, window, label, caption, 13*scale, ink)
	arrow := bounds
	arrow.X += 44 * scale
	arrow.Width = 28 * scale
	drawScreenshotEditorToolbarIconSized(list, chevron, arrow, ink, scale, 16)
}

// Center the menu on its trigger and flip it above the bar near a display edge.
func recordingFormatMenuBounds(frame Rect, toolbar, anchor Rect, scale, width float32) Rect {
	margin := 8 * scale
	width = min(width, max(float32(1), frame.Width-2*margin))
	height := min(108*scale, max(float32(1), frame.Height-2*margin))
	x := toolbar.X + anchor.X + (anchor.Width-width)/2
	x = min(max(frame.X+margin, x), max(frame.X+margin, frame.X+frame.Width-width-margin))
	y := toolbar.Y + toolbar.Height + margin
	if y+height > frame.Y+frame.Height-margin {
		y = toolbar.Y - height - margin
	}
	y = min(max(frame.Y+margin, y), max(frame.Y+margin, frame.Y+frame.Height-height-margin))
	return Rect{X: x, Y: y, Width: width, Height: height}
}

// openFormatMenu uses a separate screenshot-level surface so the menu can extend beyond the toolbar.
func (state *recordingToolbarState) openFormatMenu() {
	state.mu.Lock()
	if state.finishing || state.cancelled || state.session == nil || state.session.currentState() != recordingStateSave {
		state.mu.Unlock()
		return
	}
	// A full-screen capture can place the toolbar on a different monitor.
	scale := max(float32(1), state.expandedBounds.Height/recordingToolbarHeight)
	displays := state.platform.recordingWorkAreas
	if len(displays) == 0 {
		displays = state.platform.displayCandidates
	}
	frame := screenshotEditorToolbarFrame(state.expandedBounds, Rect{Width: state.frameSize.Width, Height: state.frameSize.Height}, displays)
	width := 184 * scale
	labels := state.options.RecordingTooltips
	for _, label := range []string{labels.FormatMP4, labels.FormatGIF, labels.FormatWebP} {
		width = max(width, screenshotEditorMeasuredTextWidth(state.window, label, TextStyle{Size: 13 * scale})+56*scale)
	}
	bounds := recordingFormatMenuBounds(frame, state.expandedBounds, state.formatRect, scale, width)
	menu := &recordingFormatMenu{owner: state, scale: scale, size: Size{Width: bounds.Width, Height: bounds.Height}, selected: state.exportFormat}
	state.formatMenu = menu
	state.mu.Unlock()
	state.hideToolbarHint()
	if state.window != nil {
		_ = state.window.Invalidate()
	}
	menu.host = woxwidget.NewHost(menu.build)
	manager := state.options.WindowManager
	if manager == nil {
		manager = NewWindowManager()
	}
	managed, _, err := manager.Open("wox.screenshot.recording.format", WindowOptions{
		Title: state.options.RecordingTooltips.Format, Size: menu.size, Role: WindowRoleScreenshot, Topmost: true,
		OnFrame: menu.host.Frame, OnPointer: menu.host.Pointer, OnKey: menu.key,
		OnFocus: menu.focusChanged,
		OnClosed: func() {
			menu.window = nil
			menu.host.Dispose()
			state.mu.Lock()
			if state.formatMenu == menu {
				state.formatMenu = nil
			}
			state.mu.Unlock()
		},
	})
	if err == nil {
		menu.window = managed
		menu.host.Attach(managed.Window())
		err = managed.Window().SetFontFamily(state.options.FontFamily)
	}
	if err == nil {
		err = setScreenshotScrollingWindowBounds(managed.Window(), state.platform, bounds, state.frameSize)
	}
	if err == nil {
		_, err = managed.Show()
	}
	if err != nil {
		state.closeFormatMenu()
		state.setFinishError(err)
	}
}

// focusChanged leaves trigger clicks to toolbarPointer: native blur arrives before its pointer-down.
func (menu *recordingFormatMenu) focusChanged(event woxui.FocusEvent) {
	if menu.host != nil {
		menu.host.SetWindowFocused(event.Active)
	}
	if event.Active {
		return
	}
	state := menu.owner
	state.mu.Lock()
	current := state.formatMenu == menu
	state.mu.Unlock()
	if !current {
		return
	}
	if state.platform.cursorPosition != nil {
		if pointer := state.platform.cursorPosition(); pointer != nil {
			state.mu.Lock()
			local := Point{X: pointer.X - state.expandedBounds.X, Y: pointer.Y - state.expandedBounds.Y}
			onTrigger := screenshotEditorRectContains(state.formatRect, local)
			state.mu.Unlock()
			if onTrigger {
				return
			}
		}
	}
	state.closeFormatMenu()
}

// closeFormatMenu detaches before closing native resources to allow focus and close callbacks to reenter.
func (state *recordingToolbarState) closeFormatMenu() {
	state.mu.Lock()
	menu := state.formatMenu
	state.formatMenu = nil
	state.mu.Unlock()
	if menu == nil {
		return
	}
	if menu.window != nil {
		_ = menu.window.Close()
	} else if menu.host != nil {
		menu.host.Dispose()
	}
	if state.window != nil {
		_ = state.window.Invalidate()
	}
}

// build keeps popup hover, focus, activation, and labels on the shared button component.
func (menu *recordingFormatMenu) build(_ FrameInfo) woxwidget.Widget {
	labels := menu.owner.options.RecordingTooltips
	theme := menu.owner.options.Theme
	theme.DensityScale = menu.scale
	theme.Surface = screenshotToolbarSurface
	theme.Text = recordingInk
	theme.SelectionBackground = recordingSelected
	theme.SelectionText = Color{R: 149, G: 202, B: 255, A: 255}
	theme.Focus = recordingBlue
	scale := menu.scale
	children := make([]woxwidget.Widget, 0, 3)
	for index, label := range []string{labels.FormatMP4, labels.FormatGIF, labels.FormatWebP} {
		format := recordingExportFormat(index)
		selected := format == menu.selected
		variant, hover := woxcomponent.ButtonText, screenshotToolbarHover
		if selected {
			variant, hover = woxcomponent.ButtonSelected, recordingSelected
		}
		children = append(children, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "recording.format." + format.extension(), Label: label, FontSize: 13, Selected: selected,
			Width: menu.size.Width - 12*scale, Height: 32 * scale,
			Padding: woxwidget.Insets{Left: 11 * scale, Right: 30 * scale}, Radius: 7 * scale,
			AlignLeading: true, Variant: variant, HoverBackground: &hover, Theme: theme, OnTap: func() { menu.choose(format) },
		}))
	}
	// Keep the checkmark decorative so each full row is one accessible hit target.
	return woxwidget.Stack{Width: menu.size.Width, Height: menu.size.Height, Children: []woxwidget.StackChild{
		{Child: woxwidget.Container{
			Width: menu.size.Width, Height: menu.size.Height, Color: theme.Surface, Radius: 12 * scale,
			BorderWidth: scale, BorderColor: Color{R: 255, G: 255, B: 255, A: 25}, Padding: woxwidget.UniformInsets(6 * scale),
			Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}}},
		{Left: menu.size.Width - 32*scale, Top: (13 + 32*float32(menu.selected)) * scale, Child: woxwidget.Image{Width: 18 * scale, Height: 18 * scale, Source: woxcomponent.IconImage(icons.ControlCheck, 18*scale, recordingBlue)}},
	}}
}

// key supports arrow selection, Enter to commit, and Escape to dismiss without cancelling the recording.
func (menu *recordingFormatMenu) key(event KeyEvent) bool {
	if event.Down {
		switch event.Key {
		case KeyEscape:
			menu.owner.closeFormatMenu()
			return true
		case KeyArrowUp, KeyArrowDown:
			delta := 1
			if event.Key == KeyArrowUp {
				delta = 2
			}
			menu.selected = recordingExportFormat((int(menu.selected) + delta) % 3)
			menu.host.RequestFocus(woxwidget.Key("recording.format." + menu.selected.extension()))
			if menu.window != nil {
				_ = menu.window.Window().Invalidate()
			}
			return true
		case KeyEnter:
			if menu.host.FocusedKey() != "" {
				return menu.host.Key(event)
			}
			menu.choose(menu.selected)
			return true
		}
	}
	return menu.host.Key(event)
}

// choose commits only while the finalized take still accepts export options.
func (menu *recordingFormatMenu) choose(format recordingExportFormat) {
	state := menu.owner
	state.mu.Lock()
	if format.valid() && !state.finishing && !state.cancelled && state.session != nil && state.session.currentState() == recordingStateSave {
		state.exportFormat = format
	}
	state.mu.Unlock()
	state.closeFormatMenu()
}
