package desktopwidget

import (
	"slices"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
	"wox/util/screen"
)

const (
	menuWindowID = ui.WindowID("desktop-widget-menu")
	menuWidth    = float32(252)
	menuPad      = float32(6)
	menuMaxH     = float32(480)
)

// menuWindow hosts a single shared, activating transient popup menu so small desktop cards
// never clip menus and hiding restores focus to the previously active foreign application.
type menuWindow struct {
	controller *Controller
	managed    *ui.ManagedWindow
	window     *ui.Window
	host       *widget.Host
	items      []component.MenuItem
	ownerID    string
	scrollable bool
	open       bool
}

// menuMetrics computes exact menu height from WoxMenuList's row height and only enables scrolling
// when the menu exceeds the display work area cap.
func menuMetrics(itemCount int, t component.ControlTheme, workAreaHeight float32) (height float32, scrollable bool) {
	padY := t.Scaled(menuPad)
	rowHeight := t.Scaled(component.SettingsControlHeight)
	natural := 2*padY + rowHeight*float32(itemCount)
	maxHeight := t.Scaled(menuMaxH)
	if workAreaHeight > 0 {
		maxHeight = min(maxHeight, max(rowHeight+2*padY, workAreaHeight-t.Scaled(32)))
	}
	if natural > maxHeight {
		return maxHeight, true
	}
	return natural, false
}

func (m *menuWindow) show(w *desktopWindow, itemID string, anchor ui.Point, displayID string) {
	items := m.buildItems(w, itemID)
	if len(items) == 0 {
		return
	}
	m.items = items
	m.ownerID = w.id
	snap := m.controller.deps.Theme()
	t := snap.Theme.Controls
	width := t.Scaled(menuWidth)
	displays, _ := screen.ListDisplays()
	_, initialDisplay := ClampMenuRect(anchor, displayID, ui.Size{Width: width, Height: t.Scaled(component.SettingsControlHeight)}, displays)
	height, scrollable := menuMetrics(len(items), t, float32(initialDisplay.WorkArea.Height))
	m.scrollable = scrollable
	rect, display := ClampMenuRect(anchor, displayID, ui.Size{Width: width, Height: height}, displays)

	if m.managed == nil || m.managed.Lifecycle() == ui.WindowLifecycleClosed {
		host := widget.NewHost(m.build)
		managed, _, err := m.controller.deps.Windows.Open(menuWindowID, ui.WindowOptions{
			Title:         "Wox Widget Menu",
			Size:          ui.Size{Width: rect.Width, Height: rect.Height},
			Role:          ui.WindowRoleUtility,
			Nonactivating: false,
			Topmost:       true,
			HideOnBlur:    true,
			OnFrame:       host.Frame,
			OnPointer:     host.Pointer,
			OnKey: func(e ui.KeyEvent) bool {
				if e.Down && e.Key == ui.KeyEscape {
					m.hide()
					return true
				}
				return host.Key(e)
			},
			OnFocus: func(e ui.FocusEvent) {
				host.SetWindowFocused(e.Active)
				if !e.Active && m.open {
					m.open = false
					m.ownerID = ""
					m.controller.onMenuClosed()
				}
			},
			OnClosed: func() {
				m.open = false
				m.ownerID = ""
				m.managed = nil
				m.window = nil
				host.Dispose()
				m.controller.onMenuClosed()
			},
		})
		if err != nil {
			host.Dispose()
			return
		}
		m.managed = managed
		m.window = managed.Window()
		m.host = host
		host.Attach(m.window)
	}
	_ = m.window.SetAppearance(snap.Dark)
	if snap.FontFamily != "" {
		_ = m.window.SetFontFamily(snap.FontFamily)
	}
	if display.ID != "" || !display.WorkArea.IsEmpty() {
		_ = m.window.SetBoundsOnDisplay(rect, display)
	} else {
		_ = m.window.SetBounds(rect)
	}
	m.open = true
	m.controller.onCardAutoPagePauseChanged(w.id)
	_, _ = m.managed.Show()
	_ = m.window.Invalidate()
}

func (m *menuWindow) hide() {
	if !m.open {
		return
	}
	m.open = false
	m.ownerID = ""
	if m.managed != nil && m.managed.Lifecycle() != ui.WindowLifecycleClosed {
		_ = m.managed.Hide()
	}
	m.controller.onMenuClosed()
}

func (m *menuWindow) close() {
	m.open = false
	m.ownerID = ""
	if m.managed != nil && m.managed.Lifecycle() != ui.WindowLifecycleClosed {
		_ = m.managed.Close()
	}
	m.managed = nil
	m.window = nil
}

func (m *menuWindow) build(frame ui.FrameInfo) widget.Widget {
	snap := m.controller.deps.Theme()
	t := snap.Theme.Controls
	bg, _, border := desktopCardSurface(snap.Theme, snap.Dark)
	bg.A = 242
	padX := t.Scaled(menuPad)
	padY := t.Scaled(menuPad)
	return widget.Container{
		Width:       frame.Size.Width,
		Height:      frame.Size.Height,
		Color:       bg,
		BorderWidth: 1,
		BorderColor: border,
		Radius:      t.Scaled(8),
		Padding:     widget.Insets{Left: padX, Right: padX, Top: padY, Bottom: padY},
		Child: component.WoxMenuList(component.MenuListProps{
			ID:         "desktop-widget-context-menu",
			Items:      m.items,
			Theme:      t,
			Width:      max(1, frame.Size.Width-2*padX),
			Height:     max(1, frame.Size.Height-2*padY),
			Scrollable: m.scrollable,
			Autofocus:  true,
		}),
	}
}

func (m *menuWindow) buildItems(w *desktopWindow, itemID string) []component.MenuItem {
	tr := m.controller.deps.Translate
	wrap := func(fn func()) func() {
		return func() {
			m.hide()
			if fn != nil {
				fn()
			}
		}
	}
	var items []component.MenuItem

	// 1. Contextual plugin actions (selected item first, then card actions).
	if s := w.instance.Snapshot; s != nil && len(s.Actions) > 0 {
		var order []string
		if itemID != "" {
			first, end := w.pages.Range()
			for i := first; i < end; i++ {
				if s.ItemID(w.decl.Template, i) == itemID {
					order = append(order, s.ItemActions(w.decl.Template, i)...)
					break
				}
			}
		}
		if s.CardActionIds == nil {
			for _, a := range s.Actions {
				order = append(order, a.Id)
			}
		} else {
			order = append(order, s.CardActionIds...)
			if media := s.Media; media != nil {
				order = append(order, media.PlayPauseActionId, media.NextActionId, media.PreviousActionId)
			}
		}
		seen := make(map[string]bool, len(order))
		for _, id := range order {
			if id == "" || seen[id] {
				continue
			}
			idx := slices.IndexFunc(s.Actions, func(a widgetmodel.Action) bool { return a.Id == id })
			if idx < 0 {
				continue
			}
			seen[id] = true
			action := s.Actions[idx]
			actionID := action.Id
			items = append(items, component.MenuItem{
				ID:       "action-" + actionID,
				Label:    action.Title,
				Icon:     widgetview.WidgetActionIcon(s.Media, actionID),
				OnSelect: wrap(func() { m.controller.runAction(w.id, actionID) }),
			})
		}
	}

	// 2. Refresh, error details, and paging.
	items = append(items, component.MenuItem{
		ID:       "refresh",
		Label:    tr("i18n:ui_refresh"),
		Icon:     icons.ControlRefresh,
		OnSelect: wrap(func() { m.controller.deps.Widgets.Refresh(widgetmodel.Manual, w.id) }),
	})
	if w.failed {
		items = append(items, component.MenuItem{
			ID:    "show-error",
			Label: tr("i18n:ui_widget_show_error"),
			Icon:  icons.ActionError,
			OnSelect: wrap(func() {
				if detail := m.controller.deps.Widgets.LastError(w.id); detail != "" && m.controller.deps.ShowToast != nil {
					m.controller.deps.ShowToast(tr(detail))
				}
			}),
		})
	}
	if w.pages.Count() > 1 {
		if w.pages.Index > 0 {
			items = append(items, component.MenuItem{
				ID:       "prev-page",
				Label:    tr("i18n:ui_widget_previous_page"),
				Icon:     icons.ActionMoveUp,
				OnSelect: wrap(func() { w.selectPage(w.pages.Index - 1) }),
			})
		}
		if w.pages.Index < w.pages.Count()-1 {
			items = append(items, component.MenuItem{
				ID:       "next-page",
				Label:    tr("i18n:ui_widget_next_page"),
				Icon:     icons.ActionMoveDown,
				OnSelect: wrap(func() { w.selectPage(w.pages.Index + 1) }),
			})
		}
	}

	// 3. Size presets, layer, and lock state.
	currentSize := w.instance.SizePreset.Normalized()
	for _, entry := range []struct {
		preset widgetmodel.DesktopSizePreset
		label  string
	}{
		{widgetmodel.DesktopSizeSmall, tr("i18n:ui_desktop_widget_size_small")},
		{widgetmodel.DesktopSizeMedium, tr("i18n:ui_desktop_widget_size_medium")},
		{widgetmodel.DesktopSizeLarge, tr("i18n:ui_desktop_widget_size_large")},
		{widgetmodel.DesktopSizeExtraLargeTall, tr("i18n:ui_desktop_widget_size_xlarge_tall")},
	} {
		preset := entry.preset
		items = append(items, component.MenuItem{
			ID:       "size-" + string(preset),
			Label:    entry.label,
			Selected: currentSize == preset,
			OnSelect: wrap(func() { _ = m.controller.SetPreset(w.id, preset) }),
		})
	}

	isTopmost := w.instance.Layer.Normalized() == widgetmodel.DesktopLayerTopmost
	topmostLabel := tr("i18n:ui_desktop_widget_always_on_top")
	items = append(items, component.MenuItem{
		ID:       "toggle-topmost",
		Label:    topmostLabel,
		Icon:     icons.ActionPin,
		Selected: isTopmost,
		OnSelect: wrap(func() {
			next := widgetmodel.DesktopLayerTopmost
			if isTopmost {
				next = widgetmodel.DesktopLayerDesktop
			}
			_ = m.controller.SetLayer(w.id, next)
		}),
	})
	lockLabel := tr("i18n:ui_desktop_widget_lock_position")
	if w.instance.Locked {
		lockLabel = tr("i18n:ui_desktop_widget_unlock_position")
	}
	items = append(items, component.MenuItem{
		ID:       "toggle-lock",
		Label:    lockLabel,
		Icon:     icons.ActionLock,
		Selected: w.instance.Locked,
		OnSelect: wrap(func() { _ = m.controller.SetLocked(w.id, !w.instance.Locked) }),
	})

	// 4. Settings, duplicate, and remove.
	items = append(items, component.MenuItem{
		ID:    "settings",
		Label: tr("i18n:ui_widget_settings"),
		Icon:  icons.ActionSettings,
		OnSelect: wrap(func() {
			if m.controller.deps.OpenSettings != nil {
				_ = m.controller.deps.OpenSettings(w.id)
			}
		}),
	})
	if w.pluginSet != nil && m.controller.deps.RunPluginSettings != nil {
		action := w.pluginSet
		items = append(items, component.MenuItem{
			ID:       "plugin-settings",
			Label:    tr(action.Name),
			Icon:     icons.ActionSettings,
			OnSelect: wrap(func() { m.controller.deps.RunPluginSettings(action) }),
		})
	}
	items = append(items, component.MenuItem{
		ID:       "duplicate",
		Label:    tr("i18n:ui_desktop_widget_duplicate"),
		Icon:     icons.ActionCopy,
		OnSelect: wrap(func() { _ = m.controller.Duplicate(w.id) }),
	})
	items = append(items, component.MenuItem{
		ID:       "remove",
		Label:    tr("i18n:ui_desktop_widget_remove"),
		Icon:     icons.ActionDelete,
		OnSelect: wrap(func() { _ = m.controller.Remove(w.id) }),
	})
	return items
}
