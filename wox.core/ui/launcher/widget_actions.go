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
	widgetPluginAction    widgetCommand = ""
	widgetRefresh         widgetCommand = "refresh"
	widgetManage          widgetCommand = "manage"
	widgetConfigurePlugin widgetCommand = "configure-plugin"
	widgetRemove          widgetCommand = "remove"
	widgetMoveLeft        widgetCommand = "move-left"
	widgetMoveRight       widgetCommand = "move-right"
	widgetShrink          widgetCommand = "shrink"
	widgetGrow            widgetCommand = "grow"
	widgetSettingsPath                  = "/appearance/widgets"
)

// The footer shows the page-specific Enter target; layout commands live in the Actions panel.
func (c widgetCard) actionPanelEntries() []actionPanelEntry {
	primary := c.primaryAction()
	var entries []actionPanelEntry
	if c.Snapshot != nil {
		for _, action := range c.Snapshot.Actions {
			id := "widget-" + c.Id + "-action-" + action.Id
			entry := actionPanelEntry{ID: id, Key: id, Name: action.Title, ToolbarTitle: action.ToolbarTitle, SearchAliases: action.SearchAliases, Icon: fromCoreImage(icons.Get(view.WidgetActionIcon(c.Snapshot.Media, action.Id))),
				Source: actionPanelSourceWidget, WidgetInstanceID: c.Id, WidgetActionID: action.Id, IsDefault: action.Id == primary}
			if entry.IsDefault {
				entry.Hotkey = "enter"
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
	add(widgetRefresh, "ui_refresh", icons.ControlRefresh, "")
	if c.leftID != "" {
		add(widgetMoveLeft, "ui_widget_left", icons.ControlArrowLeft, primaryHotkey("alt+left"))
	}
	if c.rightID != "" {
		add(widgetMoveRight, "ui_widget_right", icons.ControlArrowRight, primaryHotkey("alt+right"))
	}
	if (c.leftID != "" || c.rightID != "") && c.layoutCount < widget.MaxCards {
		if c.Width > widget.MinWidth {
			add(widgetShrink, "ui_widget_shrink", icons.ControlRemove, primaryHotkey("-"))
		}
		if c.Width < widget.MaxWidth(c.layoutCount) {
			add(widgetGrow, "ui_widget_grow", icons.ControlAdd, primaryHotkey("="))
		}
	}
	add(widgetManage, "ui_widget_manage", icons.ActionSettings, "")
	if action := c.pluginSettings; action != nil {
		id := "widget-" + c.Id + "-" + string(widgetConfigurePlugin)
		entries = append(entries, actionPanelEntry{
			ID: id, Key: id, Name: action.Name, SearchAliases: action.SearchAliases,
			Icon: fromCoreImage(action.Icon), TailIcon: fromCoreImage(action.TailIcon),
			IsSystemAction: action.IsSystemAction, Source: actionPanelSourceWidget, WidgetInstanceID: c.Id, WidgetCommand: widgetConfigurePlugin,
		})
	}
	add(widgetRemove, "ui_widget_remove_from_homepage", icons.ActionDelete, "")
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
	case widgetManage:
		a.actions.resetActionPanelLocked()
		err = a.openSettings(settingWindowContext{Path: widgetSettingsPath, Param: card.Id})
		errorKey = "ui_about_menu_open_settings_failed"
	case widgetPluginAction:
		a.actions.hideActionPanel()
		a.runWidgetAction(card.Id, entry.WidgetActionID)
	case widgetRefresh:
		a.actions.hideActionPanel()
		a.widgetService().Refresh(widget.Manual, card.Id)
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
		util.GetLogger().Warn(a.lifecycleCtx, "widget action "+string(entry.WidgetCommand)+" failed: "+diagnostic.ErrorKind(err))
		a.toolbar.applySystemToolbarMessage(toolbarMessage{ID: "widget-action-error", Title: a.language.translate("i18n:" + errorKey)}, common.SystemToolbarPriorityWarning, 4*time.Second)
	}
}
