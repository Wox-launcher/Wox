package launcher

import (
	"slices"
	"time"

	"wox/common"
	"wox/common/icons"
	"wox/common/widget"
	"wox/plugin"
	"wox/ui/launcher/view"
	"wox/util"
	"wox/util/diagnostic"
)

// Host commands and plugin action IDs have separate namespaces, including in the searchable panel.
type widgetCommand string

const (
	widgetPluginAction       widgetCommand = ""
	widgetShowError          widgetCommand = "error"
	widgetRefresh            widgetCommand = "refresh"
	widgetManage             widgetCommand = "manage"
	widgetConfigurePlugin    widgetCommand = "configure-plugin"
	widgetRemove             widgetCommand = "remove"
	widgetPreviousPage       widgetCommand = "previous-page"
	widgetNextPage           widgetCommand = "next-page"
	widgetMoveLeft           widgetCommand = "move-left"
	widgetMoveRight          widgetCommand = "move-right"
	widgetShrink             widgetCommand = "shrink"
	widgetGrow               widgetCommand = "grow"
	widgetPinToDesktop       widgetCommand = "pin-to-desktop"
	widgetSettingsPath                     = "/general/widgets"
	legacyWidgetSettingsPath               = "/appearance/widgets"
)

func isWidgetSettingsPath(path string) bool {
	return path == widgetSettingsPath || path == legacyWidgetSettingsPath
}

// The footer shows the selected item's or page-specific Enter target; layout commands live in the Actions panel.
func (c widgetCard) actionPanelEntries(selectedItemID string) []actionPanelEntry {
	primary := c.primaryAction(selectedItemID)
	var entries []actionPanelEntry
	if c.Snapshot != nil {
		var order []string
		if selected := c.selectedItemActions(selectedItemID); len(selected) > 0 {
			order = slices.Clone(selected)
		} else {
			order = slices.Clone(c.pageActions())
		}
		if c.Snapshot.CardActionIds == nil {
			for _, action := range c.Snapshot.Actions {
				order = append(order, action.Id)
			}
		} else {
			order = append(order, c.Snapshot.CardActionIds...)
			if m := c.Snapshot.Media; m != nil {
				order = append(order, m.PlayPauseActionId, m.NextActionId, m.PreviousActionId)
			}
		}
		// Digits follow visible positions, including read-only rows. A shared
		// action shows its first shortcut in the panel but accepts all of them.
		first, end := c.pages.Range()
		itemHotkeys := make(map[string][]string, end-first)
		for i := first; i < end; i++ {
			ids := c.Snapshot.ItemActions(c.declaration.Template, i)
			if len(ids) == 0 {
				continue
			}
			if c.Snapshot.CardActionIds != nil {
				order = append(order, ids...)
			}
			if shortcut := view.WidgetItemHotkey(i - first + 1); shortcut != "" {
				itemHotkeys[ids[0]] = append(itemHotkeys[ids[0]], shortcut)
			}
		}
		descriptors := make(map[string]widget.Action, len(c.Snapshot.Actions))
		for _, action := range c.Snapshot.Actions {
			descriptors[action.Id] = action
		}
		for _, actionID := range order {
			action, exists := descriptors[actionID]
			if !exists {
				continue
			}
			delete(descriptors, actionID)

			id := "widget-" + c.Id + "-action-" + action.Id
			icon := action.PanelIconName
			if icon == "" {
				icon = view.WidgetActionIcon(c.Snapshot.Media, action.Id)
			}
			entry := actionPanelEntry{
				ID: id, Key: id, Name: action.Title, ToolbarTitle: action.ToolbarTitle, SearchAliases: action.SearchAliases,
				Icon:   fromCoreImage(icons.Get(icon)),
				Source: actionPanelSourceWidget, WidgetInstanceID: c.Id, WidgetActionID: action.Id,
				IsDefault: action.Id == primary, PanelHotkeys: itemHotkeys[action.Id],
			}
			if entry.IsDefault {
				entry.Hotkey = "enter"
			} else if media := c.Snapshot.Media; media != nil {
				switch action.Id {
				case media.PlayPauseActionId:
					entry.Hotkey = primaryHotkey("p")
				case media.PreviousActionId:
					entry.Hotkey = "alt+left"
				case media.NextActionId:
					entry.Hotkey = "alt+right"
				}
			}
			entries = append(entries, entry)
		}
	}
	add := func(command widgetCommand, label, icon, hotkey string) {
		id := "widget-" + c.Id + "-" + string(command)
		entry := actionPanelEntry{ID: id, Key: id, Name: "i18n:" + label, Icon: fromCoreImage(icons.Get(icon)), Hotkey: hotkey,
			Source: actionPanelSourceWidget, WidgetInstanceID: c.Id, WidgetCommand: command, IsSystemAction: true}
		if command == widgetRefresh && primary == "" {
			entry.IsDefault, entry.Hotkey = true, "enter"
		}
		entries = append(entries, entry)
	}
	add(widgetRefresh, "ui_refresh", icons.ActionUpdate, "")
	if c.failed {
		add(widgetShowError, "ui_widget_show_error", icons.ActionError, "")
	}
	// Paging commands mirror the Ctrl+Shift+Up/Down chord and hide at the boundaries, where the page does not wrap.
	if c.pages.Count() > 1 {
		if c.pages.Index > 0 {
			add(widgetPreviousPage, "ui_widget_previous_page", icons.ActionMoveUp, primaryHotkey("shift+up"))
		}
		if c.pages.Index < c.pages.Count()-1 {
			add(widgetNextPage, "ui_widget_next_page", icons.ActionMoveDown, primaryHotkey("shift+down"))
		}
	}
	if c.leftID != "" {
		add(widgetMoveLeft, "ui_widget_left", icons.ActionMoveLeft, primaryHotkey("alt+left"))
	}
	if c.rightID != "" {
		add(widgetMoveRight, "ui_widget_right", icons.ActionMoveRight, primaryHotkey("alt+right"))
	}
	if (c.leftID != "" || c.rightID != "") && c.rowRight-c.rowLeft < 1 && c.rowCardCount > 1 && c.rowCardCount < widget.CardsPerRow {
		if c.Width > widget.MinWidth {
			add(widgetShrink, "ui_widget_shrink", icons.ActionRemove, primaryHotkey("-"))
		}
		if c.Width < widget.MaxWidth(c.rowCardCount) {
			add(widgetGrow, "ui_widget_grow", icons.ActionAdd, primaryHotkey("="))
		}
	}
	add(widgetPinToDesktop, "ui_desktop_widget_pin", icons.ActionPin, "")
	add(widgetManage, "ui_widget_manage", icons.ActionSettings, "")
	if action := c.pluginSettings; action != nil {
		id := "widget-" + c.Id + "-" + string(widgetConfigurePlugin)
		entries = append(entries, actionPanelEntry{
			ID: id, Key: id, Name: action.Name, SearchAliases: action.SearchAliases,
			Icon: fromCoreImage(action.Icon), TailIcon: fromCoreImage(action.TailIcon),
			IsSystemAction: action.IsSystemAction, Source: actionPanelSourceWidget, WidgetInstanceID: c.Id, WidgetCommand: widgetConfigurePlugin,
		})
	}
	add(widgetRemove, "ui_widget_remove_from_homepage", icons.ActionRemoveFromHomepage, "")
	return entries
}

// Recheck the instance and apply edits against the latest stored layout even if the panel was open during a refresh.
func (a *App) activateWidgetCardAction(entry actionPanelEntry) {
	card := a.focusedWidgetCard()
	if card == nil || card.Id != entry.WidgetInstanceID {
		return
	}
	if entry.WidgetCommand == widgetPluginAction && (card.Snapshot == nil || !slices.ContainsFunc(card.Snapshot.Actions, func(act widget.Action) bool { return act.Id == entry.WidgetActionID })) {
		return
	}
	var err error
	errorKey := "ui_widget_save_failed"
	switch entry.WidgetCommand {
	case widgetConfigurePlugin:
		if action := card.pluginSettings; action != nil {
			a.actions.resetActionPanelLocked()
			action.Action(a.lifecycleCtx, plugin.ActionContext{ResultActionId: action.Id})
		}
	case widgetPinToDesktop:
		a.actions.hideActionPanel()
		if a.desktopWidgets != nil {
			err = a.desktopWidgets.PinFromHomepage(card.Instance, card.declaration.RefreshIntervalSeconds > 0)
		}
	case widgetManage:
		a.actions.resetActionPanelLocked()
		err = a.openSettings(settingWindowContext{Path: widgetSettingsPath, Param: card.Id})
		errorKey = "ui_about_menu_open_settings_failed"
	case widgetPluginAction:
		a.actions.hideActionPanel()
		a.runWidgetAction(card.Id, entry.WidgetActionID)
	case widgetShowError:
		a.actions.hideActionPanel()
		if detail := a.widgetService().LastError(card.Id); detail != "" {
			a.toolbar.applySystemToolbarMessage(toolbarMessage{ID: "widget-refresh-error", Title: a.language.translate(detail)}, common.SystemToolbarPriorityWarning, 10*time.Second)
		}
	case widgetRefresh:
		a.actions.hideActionPanel()
		a.widgetService().Refresh(widget.Manual, card.Id)
	case widgetPreviousPage:
		// Paging keeps the panel open so repeated page turns stay in the same menu.
		a.selectWidgetCardPage(card.Id, card.pages.Index-1)
	case widgetNextPage:
		a.selectWidgetCardPage(card.Id, card.pages.Index+1)
	case widgetMoveLeft, widgetMoveRight, widgetGrow, widgetShrink, widgetRemove:
		err = a.widgetService().Edit(func(layout *widget.Layout) error {
			i := layout.Index(entry.WidgetInstanceID)
			if i < 0 {
				return nil
			}
			switch entry.WidgetCommand {
			case widgetMoveLeft:
				if j := layout.Index(card.leftID); j >= 0 && j < i {
					layout.Move(i, j)
				}
			case widgetMoveRight:
				if j := layout.Index(card.rightID); j > i {
					layout.Move(i, j)
				}
			case widgetShrink:
				layout.SetWidth(i, layout.Instances[i].Width-1)
			case widgetGrow:
				layout.SetWidth(i, layout.Instances[i].Width+1)
			case widgetRemove:
				layout.Remove(i)
			}
			return nil
		})
	}
	if err != nil {
		a.reportWidgetActionError(string(entry.WidgetCommand), errorKey, err)
	}
}

func (a *App) reportWidgetActionError(action, key string, err error) {
	util.GetLogger().Warn(a.lifecycleCtx, "widget action "+action+" failed: "+diagnostic.ErrorKind(err))
	a.toolbar.applySystemToolbarMessage(toolbarMessage{ID: "widget-action-error", Title: a.language.translate("i18n:" + key)}, common.SystemToolbarPriorityWarning, 4*time.Second)
}
