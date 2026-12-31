package launcher

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"wox/util/autostart"
	"wox/util/diagnostic"

	"wox/common/icons"
	"wox/network"
	"wox/setting"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const settingsTitleBarHeight = launcherview.SettingsTitleBarHeight

func (a *App) buildSettings(frame woxui.FrameInfo) woxwidget.Widget {
	snapshot := a.settingsSnapshot()
	a.syncWidgetPreview(a.settingsWindow.open && a.widgets.managerVisible(snapshot.tab))
	snapshot.general.Data.EnableOfflineMode = network.IsOffline()
	snapshot.palette.DensityScale = a.appearance.densityMetrics.normalized().scale
	items := settingItemsForSnapshot(snapshot)
	if snapshot.row >= len(items) && len(items) > 0 {
		snapshot.row = len(items) - 1
	}
	width := frame.Size.Width
	height := frame.Size.Height
	contentHeight := max(float32(0), height-settingsTitleBarHeight)
	pageHeight := max(float32(0), height-launcherview.SettingsPageTop(runtime.GOOS))
	railWidth := woxcomponent.SettingsRailWidth(width)
	var page woxwidget.Widget
	if editor := snapshot.tableEditor; editor != nil && editor.definition.defaultApps {
		page = a.defaultAppsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if network.IsOffline() && (snapshot.tab == "cloud" || (snapshot.tab == "plugins" && snapshot.plugins.PluginsStore) || (snapshot.tab == "theme" && snapshot.theme.ThemesMode == "store")) {
		page = launcherview.OfflineSettingsView(launcherview.OfflineSettingsProps{Width: width - railWidth, Height: pageHeight, Theme: snapshot.palette, Icon: a.imageForTint(fromCoreImage(icons.Get(icons.StatusOffline)), &snapshot.palette.TextSecondary, physicalImageSize(48, frame.Scale*snapshot.palette.Scaled(1))), Window: a.settingsWindow.settingsNativeWindow(), Title: a.language.translate("i18n:ui_offline_title"), Description: a.language.translate("i18n:ui_offline_unavailable"), SettingsLabel: a.language.translate("i18n:ui_offline_open_settings"), OnSettings: func() { a.selectSettingTab("privacy") }})
	} else if snapshot.tab == "plugins" {
		page = a.pluginSettings.buildPluginSettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "theme" {
		page = a.buildSettingsThemePage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "ai" {
		page = a.aiSettings.buildAISettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "data" {
		page = a.dataSettings.buildDataSettingsPage(snapshot, width-railWidth, pageHeight)
	} else if snapshot.tab == "cloud" {
		page = a.cloudSettings.buildCloudSettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "runtime" {
		page = a.runtimeSettings.buildRuntimeSettingsPage(snapshot, items, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "processes" {
		page = a.runtimeSettings.buildPluginProcessesPage(snapshot, items, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "usage" {
		page = a.buildUsageSettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "about" {
		page = a.buildAboutSettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else if snapshot.tab == "privacy" {
		page = a.buildPrivacySettingsPage(snapshot, width-railWidth, pageHeight, frame.Scale)
	} else {
		page = a.buildSettingsPage(snapshot, items, width-railWidth, pageHeight, frame.Scale)
	}
	var overlay woxwidget.Widget
	var overlayLeft float32
	var overlayTop float32
	if editor := snapshot.tableEditor; editor != nil && editor.definition.defaultApps {
		switch {
		case editor.appPicker != nil:
			overlay = a.formTables.buildFormTableAppPicker(editor.appPicker, snapshot.palette, width, height, frame.Scale)
		case editor.choicePicker != nil:
			overlay = a.formTables.buildFormTableChoicePicker(editor.choicePicker, snapshot.palette, width, height, frame.Scale)
		case editor.queryVariable != nil:
			overlay = a.formTables.buildFormTableQueryVariablePicker(editor.queryVariable, snapshot.palette, width, height, frame.Scale)
		}
	} else if snapshot.tableEditor != nil {
		overlay = a.formTables.buildFormTableOverlay(snapshot.tableEditor, snapshot.palette, width, height, frame.Scale)
	} else if a.pluginSettings.page != nil {
		overlay = a.pluginSettings.buildSettingDialog(snapshot.palette, width, height, frame.Scale)
	} else if snapshot.plugins.ModelManager != nil {
		overlay = a.pluginSettings.buildModelManagerOverlay(snapshot.plugins.ModelManager, snapshot.palette, width, height, frame.Scale)
	} else if snapshot.general.DeveloperTokenRotationPending {
		overlay = a.generalSettings.buildDeveloperTokenRotationDialog(snapshot.palette)
	} else if snapshot.general.ShowDisplayPicker != nil {
		overlay = a.buildShowDisplayPickerOverlay(snapshot, width, height)
	} else if snapshot.general.ChoicePicker != nil {
		overlay = a.generalSettings.buildSettingChoicePickerOverlay(snapshot.general.ChoicePicker, snapshot.palette, width, height, frame.Scale)
	} else if snapshot.cloud.ConfigNotesOpen {
		overlay = a.cloudSettings.buildCloudConfigNotesOverlay(snapshot, width, height, frame.Scale)
	} else if snapshot.cloud.StorageDialogOpen {
		overlay = a.cloudSettings.buildCloudStorageOverlay(snapshot, width, height, frame.Scale)
	} else if snapshot.cloud.BackupsDialogOpen {
		overlay = a.cloudSettings.buildCloudPluginBackupsOverlay(snapshot, width, height, frame.Scale)
	} else if snapshot.cloud.PluginDialog != nil {
		overlay = a.cloudSettings.buildCloudPluginExclusionOverlay(snapshot.cloud.PluginDialog, snapshot.palette, width, height, frame.Scale)
	} else if snapshot.cloud.Form != nil {
		overlay = a.cloudSettings.buildCloudFormOverlay(snapshot.cloud.Form, snapshot.palette, width, height)
	} else if snapshot.privacy.Sample != "" {
		overlay = a.buildPrivacySampleOverlay(snapshot, width, height)
	} else if snapshot.tab == "theme" && snapshot.theme.AutoEditor != nil {
		overlay = a.themeSettings.buildAutoThemeEditorOverlay(snapshot, width, height, frame.Scale)
	} else if a.settingsWindow.demo != nil {
		overlay, overlayLeft, overlayTop = a.buildSettingsDemoOverlay(snapshot, width, height, frame.Scale)
	}
	if snapshot.tableEditor != nil && a.settingsWindow.demo != nil {
		demo, left, top := a.buildSettingsDemoOverlay(snapshot, width, height, frame.Scale)
		overlay = woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
			{Child: overlay},
			{Left: left, Top: top, Child: demo},
		}}
		overlayLeft, overlayTop = 0, 0
	}
	if snapshot.tooltip != nil && a.pluginSettings.page == nil {
		tooltip, left, top := launcherview.SettingsInlineTooltipOverlay(launcherview.SettingsInlineTooltipProps{
			Width: width, Height: height, Anchor: snapshot.tooltip.Anchor, Message: snapshot.tooltip.Text, Side: snapshot.tooltip.Side, Theme: snapshot.palette,
			Window: a.settingsWindow.settingsNativeWindow(),
		})
		if tooltip != nil {
			if overlay == nil {
				overlay = tooltip
				overlayLeft = left
				overlayTop = top
			} else {
				overlay = woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
					{Left: overlayLeft, Top: overlayTop, Child: overlay},
					{Left: left, Top: top, Child: tooltip},
				}}
				overlayLeft = 0
				overlayTop = 0
			}
		}
	}
	return launcherview.SettingsWindow(launcherview.SettingsWindowProps{
		Width: width, Height: height, PageID: snapshot.tab, Platform: runtime.GOOS, RailWidth: railWidth, Theme: snapshot.palette,
		TitleBar: a.buildSettingsTitleBar(snapshot, width, railWidth, frame.WindowFocused, frame.Scale), Rail: a.buildSettingsRail(snapshot, railWidth, contentHeight, frame.Scale), Page: page,
		Overlay: overlay, OverlayLeft: overlayLeft, OverlayTop: overlayTop,
	})
}

// Use the shared destructive dialog so Cancel has initial keyboard focus.
func (c *generalSettingsController) buildDeveloperTokenRotationDialog(theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxcomponent.WoxConfirmationDialog(woxcomponent.ConfirmationDialogProps{
		ID: "developer-token-rotation", Theme: theme, Destructive: true,
		Title:        c.language.translate("i18n:ui_dev_rotate_token"),
		Message:      c.language.translate("i18n:ui_dev_rotate_tips"),
		CancelLabel:  c.language.translate("i18n:ui_cancel"),
		ConfirmLabel: c.language.translate("i18n:ui_dev_rotate"),
		OnCancel:     func() { c.finishDeveloperTokenRotation(false) },
		OnConfirm:    func() { c.finishDeveloperTokenRotation(true) },
	})
}

func (a *App) settingsWindowTitle() string {
	title := a.language.translate("i18n:ui_settings_window_title")
	if title == "" {
		return "Wox Settings"
	}
	return title
}

func (a *App) buildSettingsTitleBar(snapshot settingsSnapshot, width, railWidth float32, windowFocused bool, imageScale float32) woxwidget.Widget {
	title := a.settingsWindowTitle()
	titleStyle := woxui.TextStyle{Size: snapshot.palette.Scaled(13), Weight: woxui.FontWeightSemibold}
	titleWidth := float32(160)
	if window := a.settingsWindow.settingsNativeWindow(); window != nil {
		if metrics, err := window.MeasureText(title, titleStyle); err == nil {
			titleWidth = metrics.Size.Width + 24
		}
	}
	// The caption draws this at 20 logical px. A 256 px raster filtered down in GL softens the mark.
	return launcherview.SettingsTitleBar(launcherview.SettingsTitleBarProps{
		Width: width, RailWidth: railWidth, Title: title, TitleWidth: titleWidth, Platform: runtime.GOOS, AppIcon: a.imageForSurface(appIconImageSource, physicalImageSize(20, imageScale), settingsPalette().Background),
		Theme: snapshot.palette, Active: windowFocused,
		OnDrag: func() {
			if window := a.settingsWindow.settingsNativeWindow(); window != nil {
				_ = window.StartDragging()
			}
		},
		OnMinimize: func() {
			if window := a.settingsWindow.settingsNativeWindow(); window != nil {
				_ = window.Minimize()
			}
		},
		OnClose: func() {
			util.Go(a.lifecycleCtx, "close settings window", func() {
				if err := a.closeSettings(); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "close settings window failed: "+diagnostic.ErrorKind(err))
				}
			})
		},
	})
}

// buildSettingsThemePage mounts installed and store theme catalogs under one portable route.
func (a *App) buildSettingsThemePage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	innerWidth, bodyHeight := woxcomponent.SettingsCatalogContentSize(width, height)
	body := a.themeSettings.buildThemeCatalog(snapshot, innerWidth, bodyHeight, imageScale)
	return launcherview.SettingsThemePage(launcherview.SettingsThemePageProps{
		Width: width, Height: height, Body: body,
	})
}

func (a *App) buildSettingsRail(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	specs := settingNavSpecs(snapshot.isDev)
	activeID := activeSettingNavID(snapshot.tab, snapshot.plugins.PluginsStore, snapshot.theme.ThemesMode)
	items := make([]launcherview.SettingsNavItem, 0, len(specs))
	for _, spec := range specs {
		selected := spec.id == activeID
		foreground := snapshot.palette.TextSecondary
		if selected {
			foreground = snapshot.palette.SelectionText
		}
		var icon *woxui.Image
		if source := settingNavIconSource(spec.id); source.ImageData != "" {
			icon = a.imageForTint(source, &snapshot.palette.TextSecondary, physicalImageSize(18, imageScale))
			if selected {
				// Keep the cached SVG shape while its selected tint is rasterized asynchronously.
				if selectedIcon := a.imageForTint(source, &foreground, physicalImageSize(18, imageScale)); selectedIcon != nil {
					icon = selectedIcon
				}
			}
		}
		items = append(items, launcherview.SettingsNavItem{
			ID: spec.id, Label: a.settingNavLabel(spec), FallbackIcon: spec.icon, Icon: icon, Depth: spec.depth, Parent: spec.parent, Selected: selected,
			OnTap: func() { a.selectSettingsNavItem(spec) },
		})
	}
	innerWidth := width - 28
	searchAreaHeight := float32(58)
	viewportHeight := max(float32(1), height-searchAreaHeight-28)
	return launcherview.SettingsRail(launcherview.SettingsRailProps{
		Width: width, Height: height, Items: items,
		SearchBox: a.buildSettingsSearchBox(snapshot, innerWidth, imageScale), SearchPanel: a.buildSettingsSearchResultPanel(snapshot, innerWidth, viewportHeight, imageScale),
		ShowSearch: snapshot.search.Panel && strings.TrimSpace(snapshot.search.Query.Text) != "", Theme: snapshot.palette,
	})
}

func (a *App) settingNavLabel(spec settingNavSpec) string {
	translated := a.language.translate("i18n:" + spec.labelKey)
	if translated == "" || translated == strings.ReplaceAll(spec.labelKey, "_", " ") {
		return spec.fallback
	}
	return translated
}

func (a *App) activeSettingsNavLabel(snapshot settingsSnapshot) string {
	activeID := activeSettingNavID(snapshot.tab, snapshot.plugins.PluginsStore, snapshot.theme.ThemesMode)
	for _, spec := range settingNavSpecs(snapshot.isDev) {
		if spec.id == activeID {
			return a.settingNavLabel(spec)
		}
	}
	return a.language.translate("i18n:ui_tray_open_setting_window")
}

// buildSettingsSearchBox owns the settings window's default text-input focus and native IME cursor.
func (a *App) buildSettingsSearchBox(snapshot settingsSnapshot, width, imageScale float32) woxwidget.Widget {
	placeholder := a.language.translate("i18n:ui_setting_search_placeholder")
	iconTint := snapshot.palette.TextSecondary
	return launcherview.SettingsSearchBox(launcherview.SettingsSearchBoxProps{
		Width: width, Placeholder: placeholder, State: snapshot.search.Query, Focused: snapshot.search.Focused, Controller: a.settingsSearch.Editor(),
		SearchIcon: a.imageForTint(settingControlIconSource("search"), &iconTint, physicalImageSize(18, imageScale)), Window: a.settingsWindow.settingsNativeWindow(), Theme: snapshot.palette,
		OnFocus: func() { a.settingsSearch.focusSettingsSearch(false) }, OnClear: a.settingsSearch.clearSettingsSearch,
		OnKey: a.settingsSearch.onSettingsSearchKey, OnFocusChange: a.settingsSearch.setSettingsSearchFocused, OnChanged: func(value string) { _ = a.settingsSearch.setSettingsSearchValue(value) }, OnSetValue: a.settingsSearch.setSettingsSearchValue,
	})
}

// buildSettingsSearchResultPanel overlays navigation without shifting the rail while the query changes.
func (a *App) buildSettingsSearchResultPanel(snapshot settingsSnapshot, width, availableHeight, imageScale float32) woxwidget.Widget {
	results := a.settingsSearch.settingsSearchResults(snapshot)
	items := make([]launcherview.SettingsSearchResult, 0, len(results))
	for index, result := range results {
		iconTint := snapshot.palette.TextSecondary
		if index == snapshot.search.Selected {
			iconTint = snapshot.palette.SelectionText
		}
		icon := a.imageForTint(settingsSearchResultIconSource(result), &iconTint, physicalImageSize(24, imageScale))
		if (result.kind == settingsSearchPlugin || result.kind == settingsSearchPluginSetting) && result.icon.ImageData != "" {
			if pluginIcon := a.imageForSurface(result.icon, physicalImageSize(24, imageScale), settingsPalette().Background); pluginIcon != nil {
				icon = pluginIcon
			}
		}
		items = append(items, launcherview.SettingsSearchResult{
			Title: result.title, Subtitle: a.settingsSearchResultTypeLabel(result.kind) + " · " + result.subtitle, Icon: icon,
			OnHover: func() { a.settingsSearch.selectSettingsSearchResult(index) }, OnTap: func() { a.settingsSearch.activateSettingsSearchResult(result) },
		})
	}
	emptyMessage := a.language.translate("i18n:ui_setting_search_empty")
	if len(results) == 0 {
		if snapshot.search.Loading {
			emptyMessage = a.language.translate("i18n:ui_cloud_sync_plugin_exclusions_loading")
		} else if snapshot.search.Error != "" {
			emptyMessage = snapshot.search.Error
		}
	}
	return launcherview.SettingsSearchResults(launcherview.SettingsSearchResultsProps{
		Width: width, AvailableHeight: availableHeight, Results: items, Selected: snapshot.search.Selected,
		EmptyMessage: emptyMessage, Theme: snapshot.palette,
	})
}

// Section matches share the sidebar icon when the destination has one.
func settingsSearchResultIconSource(result settingsSearchResult) woxImage {
	switch result.kind {
	case settingsSearchSection:
		if icon := settingNavIconSource(result.navID); icon.ImageData != "" {
			return icon
		}
	case settingsSearchPlugin:
		return settingNavIconSource("plugins")
	case settingsSearchPluginSetting:
		return settingControlIconSource("settings-suggest")
	}
	return settingControlIconSource("tune")
}

func (a *App) settingsSearchResultTypeLabel(kind settingsSearchResultKind) string {
	switch kind {
	case settingsSearchPlugin:
		return a.language.translate("i18n:ui_setting_search_type_plugin")
	case settingsSearchPluginSetting:
		return a.language.translate("i18n:ui_setting_search_type_plugin_setting")
	case settingsSearchSection:
		return a.language.translate("i18n:ui_setting_search_type_setting")
	default:
		return a.language.translate("i18n:ui_setting_search_type_setting")
	}
}

func (a *App) buildSettingsPage(snapshot settingsSnapshot, items []settingItem, width, height, imageScale float32) woxwidget.Widget {
	if a.widgets.managerVisible(snapshot.tab) {
		return a.widgetManagerPage(snapshot, width, height, imageScale)
	}
	contentWidth := launcherview.SettingsPageContentWidth(width)
	children := make([]woxwidget.Widget, 0, len(items)+9)
	description := a.settingsPageDescription(snapshot.tab)
	if command := snapshot.general.Data.ManagedUpdateCommand; snapshot.tab == "updates" && command != "" {
		description = fmt.Sprintf(a.language.translate("i18n:plugin_update_homebrew_instructions"), command)
	}
	children = append(children, a.buildSettingsPageHeader(
		a.activeSettingsNavLabel(snapshot),
		description,
		contentWidth,
		snapshot.palette,
	))
	var keepVisibleKey woxwidget.Key
	var pageScroll *woxwidget.ScrollController
	var navigationHotkeyRow woxwidget.Widget
	var fullscreenHotkeyRow woxwidget.Widget
	generalTablesAt := -1
	currentSection := ""
	nestedSettingIndent := snapshot.palette.Scaled(woxcomponent.SettingsNestedIndent)
	nestedWidth := max(float32(0), contentWidth-nestedSettingIndent)
	// Indent dependent labels while keeping controls on the shared right edge.
	indentSetting := func(row woxwidget.Widget) woxwidget.Widget {
		return woxwidget.Container{Width: contentWidth, Padding: woxwidget.Insets{Left: nestedSettingIndent}, Child: row}
	}
	for index, item := range items {
		item = a.generalSettings.localizedSettingItem(item)
		if item.key == "HolidayDecorations" {
			item.description = a.holidayDecorationDescription(time.Now())
		}
		if index == snapshot.row {
			keepVisibleKey = woxwidget.Key("setting-row-" + item.key)
		}
		rowWidth := contentWidth
		if item.sectionRoot != "" {
			rowWidth = nestedWidth
		}
		if item.key == "ShowDisplay" {
			a.ensureShowDisplays()
		}
		var row woxwidget.Widget
		if item.key == "HomepageWidgets" {
			row = a.homepageWidgetSettingRow(snapshot, rowWidth)
		} else {
			row = a.generalSettings.buildSettingRow(snapshot, item, index, rowWidth, woxui.Color{}, imageScale)
		}
		target := woxwidget.Widget(woxwidget.Keyed{Key: woxwidget.Key("setting-row-" + item.key), Child: woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{
			Width: rowWidth, Highlighted: snapshot.highlight == "built-in:"+item.key, Child: row, Theme: snapshot.palette,
		})})
		if item.sectionRoot != "" {
			target = indentSetting(target)
		}
		// Keep the built-in rows' save/search callbacks inside the hotkey group.
		if snapshot.tab == "hotkey" && snapshot.hotkey.Form != nil {
			switch item.key {
			case "NavigationBindings":
				navigationHotkeyRow = target
				continue
			case "IgnoreHotkeysOnFullscreen":
				fullscreenHotkeyRow = target
				continue
			}
		}
		// Insert the query tables before Network without reordering the built-in sections.
		if snapshot.tab == "general" && item.key == "HttpProxyEnabled" {
			generalTablesAt = len(children)
		}
		section := a.settingsSectionLabel(snapshot.tab, item.sectionKey())
		if section != currentSection {
			currentSection = section
			children = append(children, a.buildSettingsSectionHeader(section, contentWidth, snapshot.palette))
		}
		children = append(children, target)
	}
	if snapshot.tab == "hotkey" && snapshot.hotkey.Form != nil {
		pageScroll = snapshot.hotkey.PageScroll
		children = append(children, a.buildSettingsSectionHeader(a.language.translate("i18n:ui_global_hotkeys"), contentWidth, snapshot.palette))
		hotkeyForm := *snapshot.hotkey.Form
		hotkeyForm.active = snapshot.hotkey.Focused
		callbacks := formFieldCallbacks{
			idPrefix: "hotkey-settings", labelWidth: 550, settingsLayout: true, imageScale: imageScale,
			focus: a.hotkeySettings.focusHotkeySettingsField, openTable: a.hotkeySettings.openHotkeySettingsTable, recordKey: a.hotkeySettings.recordHotkeySettingsField,
		}
		for index, definition := range hotkeyForm.definitions {
			if definition.Value.Key == "ActionPanelHotkey" {
				children = append(children, a.buildSettingsSectionHeader(a.language.translate("i18n:ui_in_app_hotkeys"), contentWidth, snapshot.palette))
			}
			// On Wayland the app-exclusion table is absent; keep the switch before
			// query hotkeys, immediately after the available hotkey recorders.
			if definition.Type == "table" && fullscreenHotkeyRow != nil {
				children = append(children, fullscreenHotkeyRow)
				fullscreenHotkeyRow = nil
			}
			if hotkeyForm.active && index == hotkeyForm.focused {
				keepVisibleKey = formFieldRowKey("settings-hotkey", index)
			}
			fieldWidth := contentWidth
			if definition.nested {
				fieldWidth = nestedWidth
			}
			field := a.buildFormField(hotkeyForm, callbacks, snapshot.palette, index, definition, fieldWidth, 0)
			if definition.nested {
				field = indentSetting(field)
			}
			target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{
				Width: contentWidth, Highlighted: snapshot.highlight == "built-in:"+definition.Value.Key, Child: field, Theme: snapshot.palette,
			})
			children = append(children, woxwidget.Keyed{Key: formFieldRowKey("settings-hotkey", index), Child: target})
			if definition.Value.Key == "QueryHotkeys" {
				if hint := a.shortcutHint(snapshot, contentWidth, imageScale); hint != nil {
					children = append(children, hint)
				}
			}
			if definition.Value.Key == "ActionPanelHotkey" && navigationHotkeyRow != nil {
				children = append(children, navigationHotkeyRow)
			}
		}
	}
	if snapshot.tab == "hotkey" && a.hotkeySettings.shortcuts.disabled {
		children = append(children, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "query-shortcuts-enable", Label: a.language.translate("i18n:ui_shortcut_enable"), Variant: woxcomponent.ButtonText,
			Disabled: snapshot.saving, Theme: snapshot.palette, Height: snapshot.palette.Scaled(32),
			OnTap: func() { a.hotkeySettings.setShortcutSuggestionsDisabled(false) },
		}))
	}
	if snapshot.tab == "general" && snapshot.general.Form != nil {
		generalForm := *snapshot.general.Form
		generalForm.active = snapshot.general.FormFocused
		tableRows := make([]woxwidget.Widget, 0, len(generalForm.definitions))
		callbacks := formFieldCallbacks{
			idPrefix: "general-settings", labelWidth: 550, settingsLayout: true, imageScale: imageScale,
			focus: a.hotkeySettings.focusGeneralQuerySettingsField, openTable: a.hotkeySettings.openGeneralQuerySettingsTable,
		}
		for index, definition := range generalForm.definitions {
			if generalForm.active && index == generalForm.focused {
				keepVisibleKey = formFieldRowKey("settings-general", index)
			}
			field := a.buildFormField(generalForm, callbacks, snapshot.palette, index, definition, contentWidth, 0)
			target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{
				Width: contentWidth, Highlighted: snapshot.highlight == "built-in:"+definition.Value.Key, Child: field, Theme: snapshot.palette,
			})
			tableRows = append(tableRows, woxwidget.Keyed{Key: formFieldRowKey("settings-general", index), Child: target})
		}
		if generalTablesAt < 0 {
			generalTablesAt = len(children)
		}
		children = slices.Insert(children, generalTablesAt, tableRows...)
	}
	return launcherview.SettingsPage(launcherview.SettingsPageProps{Theme: snapshot.palette,
		ID: "settings-page-" + snapshot.tab, Width: width, Height: height, Children: children, KeepVisibleKey: keepVisibleKey, ScrollController: pageScroll,
	})
}

// buildSettingsPageHeader keeps built-in pages aligned with Flutter's wide settings form.
func (a *App) buildSettingsPageHeader(title, description string, width float32, palette woxcomponent.ControlTheme) woxwidget.Widget {
	return woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{
		Title: title, Description: description, Width: width, Theme: palette,
	})
}

func (a *App) settingsPageDescription(tab string) string {
	switch tab {
	case "general":
		return a.language.translate("i18n:ui_general_description")
	case "appearance":
		return a.language.translate("i18n:ui_ui_description")
	case "hotkey":
		return a.language.translate("i18n:ui_hotkeys_description")
	case "debug":
		return a.language.translate("i18n:ui_debug_description")
	case "updates":
		return a.language.translate("i18n:ui_update_description")
	default:
		return ""
	}
}

func (a *App) buildSettingsSectionHeader(label string, width float32, palette woxcomponent.ControlTheme) woxwidget.Widget {
	return woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: label, Width: width, Theme: palette})
}

func (a *App) settingsSectionLabel(tab, key string) string {
	if tab == "general" {
		switch key {
		case "EnableAutostart", "HideOnStart":
			return a.language.translate("i18n:ui_general_section_startup")
		case "UsePinYin", "SwitchInputMethodABC":
			return a.language.translate("i18n:ui_general_section_input_search")
		case "DeveloperAPIEnabled":
			return a.language.translate("i18n:ui_general_section_developer")
		case "HttpProxyEnabled":
			return a.language.translate("i18n:ui_network")
		default:
			return a.language.translate("i18n:ui_general_section_launch")
		}
	}
	if tab == "appearance" {
		switch key {
		case "LangCode":
			return a.language.translate("i18n:ui_general_section_language")
		case "MaxResultCount":
			return a.language.translate("i18n:ui_ui_section_results")
		case "EnableGlance":
			return a.language.translate("i18n:ui_ui_section_glance")
		default:
			return a.language.translate("i18n:ui_ui_section_launcher")
		}
	}
	if tab == "updates" {
		return a.language.translate("i18n:ui_update_section_updates")
	}
	return ""
}

func (c *generalSettingsController) localizedSettingItem(item settingItem) settingItem {
	keys := map[string][2]string{
		"HolidayDecorations": {"ui_holiday_decorations", "ui_holiday_decorations_tips"},
		"EnableAutostart":    {"ui_autostart", "ui_autostart_tips"}, "HideOnStart": {"ui_hide_on_start", "ui_hide_on_start_tips"},
		"LaunchMode": {"ui_launch_mode", "ui_launch_mode_tips"}, "StartPage": {"ui_start_page", "ui_start_page_tips"},
		"IgnoreHotkeysOnFullscreen": {"ui_hotkey_ignore_fullscreen", "ui_hotkey_ignore_fullscreen_tips"},
		"NavigationBindings":        {"ui_navigation_bindings", "ui_navigation_bindings_tips"},
		"HideOnLostFocus":           {"ui_hide_on_lost_focus", "ui_hide_on_lost_focus_tips"}, "UsePinYin": {"ui_use_pinyin", "ui_use_pinyin_tips"},
		"SwitchInputMethodABC": {"ui_switch_input_method_abc", "ui_switch_input_method_abc_tips"}, "LangCode": {"ui_lang", "ui_lang_tips"},
		"ShowDisplay":  {"ui_show_position_screen", "ui_show_position_screen_tips"},
		"ShowPosition": {"ui_show_position", "ui_show_position_tips"}, "ShowTray": {"ui_show_tray", "ui_show_tray_tips"},
		"AppWidth": {"ui_app_width", "ui_app_width_tips"}, "UiDensity": {"ui_interface_size", "ui_interface_size_tips"},
		"AppFontFamily": {"ui_app_font_family", "ui_app_font_family_tips"}, "EnableQueryCompletionHint": {"ui_query_completion_hint", "ui_query_completion_hint_tips"},
		"DefaultApps":            {"ui_default_apps", "ui_default_apps_tips"},
		"HomepageWidgets":        {"ui_widget_enable", "ui_widget_enable_tips"},
		"ShowHomepageResults":    {"ui_homepage_results", "ui_homepage_results_tips"},
		"HomepageMaxResultCount": {"ui_homepage_max_result_count", "ui_homepage_max_result_count_tips"},
		"MaxResultCount":         {"ui_max_result_count", "ui_max_result_count_tips"}, "EnableGlance": {"ui_glance_enable", "ui_glance_enable_tips"},
		"HideGlanceIcon": {"ui_glance_hide_icon", "ui_glance_hide_icon_tips"}, "PrimaryGlance": {"ui_glance_primary", "ui_glance_primary_tips"},
		"DeveloperAPIEnabled": {"ui_dev_api", "ui_dev_tips"},
		"DeveloperAPIPort":    {"ui_dev_port", ""},
		"DeveloperAPIToken":   {"ui_dev_token", ""},
		"HttpProxyEnabled":    {"ui_proxy_enabled", ""}, "HttpProxyUrl": {"ui_proxy_url", "ui_proxy_url_tips"},
		"CustomPythonPath": {"ui_runtime_python_path", "ui_runtime_python_path_tips"}, "CustomNodejsPath": {"ui_runtime_nodejs_path", "ui_runtime_nodejs_path_tips"},
		"PluginIdleExitSeconds": {"ui_runtime_processes_idle_exit", "ui_runtime_processes_idle_exit_tips"},
		"EnablePluginStandby":   {"ui_runtime_processes_enable_standby", "ui_runtime_processes_enable_standby_tips"},
		"CloudSyncServerUrl":    {"ui_cloud_sync_server_url", "ui_cloud_sync_server_url_tips"},
		"ShowScoreTail":         {"ui_debug_show_score_tail", "ui_debug_show_score_tail_tips"}, "ShowPerformanceTail": {"ui_debug_show_performance_tail", "ui_debug_show_performance_tail_tips"},
		"ShowPerformanceTailBatch": {"ui_debug_show_performance_tail_batch", "ui_debug_show_performance_tail_batch_tips"}, "ShowPerformanceTailPluginQuery": {"ui_debug_show_performance_tail_plugin_query", "ui_debug_show_performance_tail_plugin_query_tips"},
		"ShowPerformanceTailBackendPrepared": {"ui_debug_show_performance_tail_backend_prepared", "ui_debug_show_performance_tail_backend_prepared_tips"}, "ShowPerformanceTailUiReceived": {"ui_debug_show_performance_tail_ui_received", "ui_debug_show_performance_tail_ui_received_tips"},
		"DebugHolidayDecoration": {"ui_debug_holiday_decoration", "ui_debug_holiday_decoration_tips"},
		"DebugHomepageHighlight": {"ui_debug_homepage_highlight", "ui_debug_homepage_highlight_tips"},
		"DebugQueryShortcuts":    {"ui_debug_query_shortcuts", "ui_debug_query_shortcuts_tips"},
		"EnableOfflineMode":      {"ui_offline_title", "ui_offline_description"},
		"EnableAutoUpdate":       {"ui_enable_auto_update", "ui_enable_auto_update_tips"}, "ReleaseChannel": {"ui_release_channel", "ui_release_channel_tips"},
	}
	if pair, ok := keys[item.key]; ok {
		item.title = c.language.translate("i18n:" + pair[0])
		if pair[1] != "" {
			item.description = c.language.translate("i18n:" + pair[1])
		}
	}
	if item.key == "IgnoreHotkeysOnFullscreen" && item.disabled {
		item.description = c.language.translate("i18n:ui_hotkey_ignore_fullscreen_unavailable")
	}
	for index := range item.choices {
		item.choices[index].label = c.localizedSettingChoiceLabel(item.key, item.choices[index])
	}
	return item
}

func (c *generalSettingsController) localizedSettingChoiceLabel(key string, choice settingChoice) string {
	if key == "DebugHolidayDecoration" {
		if choice.value == "" {
			return c.language.translate("i18n:ui_debug_holiday_decoration_auto")
		}
		return c.language.translate(choice.label)
	}
	if key == "DebugHomepageHighlight" {
		if choice.value == "" {
			return c.language.translate("i18n:ui_debug_holiday_decoration_auto")
		}
		return c.language.translate(choice.label)
	}
	choiceKeys := map[string]map[string]string{
		"LaunchMode":    {"fresh": "ui_launch_mode_fresh", "continue": "ui_launch_mode_continue"},
		"StartPage":     {"blank": "ui_start_page_blank", "homepage": "ui_start_page_homepage"},
		"ShowPosition":  {"mouse_screen": "ui_show_position_mouse_screen", "active_screen": "ui_show_position_active_screen", "last_location": "ui_show_position_last_location", "specific_screen": "ui_show_position_specific_screen"},
		"UiDensity":     {"compact": "ui_interface_size_compact", "normal": "ui_interface_size_normal", "comfortable": "ui_interface_size_comfortable", "large": "ui_interface_size_large"},
		"AppFontFamily": {"": "ui_app_font_family_system_default"},
		"NavigationBindings": {
			string(setting.NavigationBindingModeOff):    "ui_disabled",
			string(setting.NavigationBindingModeCustom): "ui_navigation_bindings_custom",
		},
		"CloudSyncServerUrl": {"https://sync.woxlauncher.com": "ui_cloud_sync_server_url_production", "http://127.0.0.1:8787": "ui_cloud_sync_server_url_local"},
		"ReleaseChannel":     {"stable": "ui_release_channel_stable", "beta": "ui_release_channel_beta"},
	}
	if valueKeys := choiceKeys[key]; valueKeys != nil {
		if labelKey := valueKeys[choice.value]; labelKey != "" {
			return c.language.translate("i18n:" + labelKey)
		}
	}
	return choice.label
}

func (c *generalSettingsController) localizedSettingChoiceTooltip(key string, choice settingChoice) string {
	tooltipKeys := map[string]map[string]string{
		"LaunchMode":     {"fresh": "ui_launch_mode_fresh_tips", "continue": "ui_launch_mode_continue_tips"},
		"StartPage":      {"blank": "ui_start_page_blank_tips", "homepage": "ui_start_page_homepage_tips"},
		"ReleaseChannel": {"stable": "ui_release_channel_stable_tips", "beta": "ui_release_channel_beta_tips"},
	}
	if valueKeys := tooltipKeys[key]; valueKeys != nil {
		if tooltipKey := valueKeys[choice.value]; tooltipKey != "" {
			return c.language.translate("i18n:" + tooltipKey)
		}
	}
	return ""
}

func (c *generalSettingsController) buildSettingRow(snapshot settingsSnapshot, item settingItem, index int, width float32, background woxui.Color, imageScale float32) woxwidget.Widget {
	offlinePaused := snapshot.general.Data.EnableOfflineMode && item.key == "EnableAutoUpdate"
	if offlinePaused {
		item.disabled = true
		item.value = "false"
		item.description = c.language.translate("i18n:ui_offline_paused")
	}
	kind := "choice"
	value := settingValueLabel(item)
	state := woxui.TextEditingState{Text: item.value}
	focused := snapshot.general.EditKey == item.key
	if item.key == "EnableAutostart" {
		switch {
		case snapshot.general.Data.Autostart == autostart.RequiresApproval && util.IsWindows():
			item.description = c.language.translate("i18n:ui_autostart_windows_approval")
		case snapshot.general.Data.Autostart == autostart.RequiresApproval:
			item.description = c.language.translate("i18n:ui_autostart_approval")
		case snapshot.general.Data.Autostart == autostart.Unavailable || snapshot.general.Data.AutostartFailed:
			item.description = c.language.translate("i18n:ui_autostart_failed")
		case snapshot.general.Data.Autostart == autostart.Invalid || snapshot.general.Data.Autostart == autostart.Stale:
			item.description = c.language.translate("i18n:ui_autostart_invalid")
		}
	}
	if item.key == "DeveloperAPIPort" && (snapshot.general.DeveloperFeedback == "ui_dev_error" || snapshot.general.Data.DeveloperAPIEnabled && !snapshot.general.Data.DeveloperAPIActive) {
		item.description = c.language.translate("i18n:ui_dev_error")
	}
	if item.key == "StartPage" {
		selected := setting.NormalizeStartPage(setting.StartPage(item.value))
		options := make([]launcherview.StartPageSettingOption, 0, len(item.choices))
		for _, choice := range item.choices {
			preview := launcherview.StartPagePreviewBlank
			if setting.NormalizeStartPage(setting.StartPage(choice.value)) == setting.StartPageHomepage {
				preview = launcherview.StartPagePreviewHomepage
			}
			options = append(options, launcherview.StartPageSettingOption{
				ID:          launcherview.StartPageOptionID(choice.value),
				Value:       choice.value,
				Label:       choice.label,
				Description: c.localizedSettingChoiceTooltip(item.key, choice),
				Preview:     preview,
				Selected:    setting.NormalizeStartPage(setting.StartPage(choice.value)) == selected,
			})
		}
		return launcherview.StartPageSettingRow(launcherview.StartPageSettingRowProps{
			ID:          item.key,
			Title:       item.title,
			Description: item.description,
			Width:       width,
			Disabled:    item.disabled || snapshot.saving,
			Theme:       snapshot.palette,
			Window:      c.settings.settingsNativeWindow(),
			Options:     options,
			OnSelect: func(value string) {
				c.selectSettingRow(index)
				if c.settings.saving || item.disabled {
					return
				}
				if setting.NormalizeStartPage(setting.StartPage(value)) == selected {
					return
				}
				for _, choice := range item.choices {
					if choice.value == value {
						c.EndEdit()
						c.SetChoicePicker(nil)
						c.SetShowDisplayPicker(nil)
						c.startGeneralSettingSave("save setting choice", item, choice)
						return
					}
				}
			},
		})
	}
	if item.key == "DeveloperAPIToken" {
		token := ""
		if snapshot.general.DeveloperTokenVisible {
			token = c.developerToken()
		}
		copyLabel := c.language.translate("i18n:ui_dev_copy")
		if snapshot.general.DeveloperFeedback == "ui_dev_copied" {
			copyLabel = c.language.translate("i18n:ui_dev_copied")
		}
		return launcherview.DeveloperTokenRow(launcherview.DeveloperTokenRowProps{
			Title: item.title, Token: token, Width: width, Theme: snapshot.palette, Disabled: snapshot.saving,
			RevealLabel: c.language.translate("i18n:ui_dev_hold_to_show"), CopyLabel: copyLabel,
			RotateLabel: c.language.translate("i18n:ui_dev_rotate"), RotateHint: c.language.translate("i18n:ui_dev_rotate_tips"),
			OnReveal: c.showDeveloperToken, OnCopy: c.copyDeveloperToken, OnRotate: c.requestDeveloperTokenRotation,
		})
	}
	if item.key == defaultAppsKey {
		t := snapshot.palette
		manage := woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "default-apps-manage", Label: c.language.translate("i18n:ui_cloud_storage_manage"), Theme: t, Disabled: snapshot.saving,
			FontSize: woxcomponent.ButtonFontSize, Height: t.Scaled(woxcomponent.SettingsControlHeight),
			OnTap: func() { c.selectSettingRow(index); c.openOrActivateSetting() },
		})
		return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{Label: item.title, Description: item.description, Width: width, Child: manage, Theme: t})
	}
	if item.key == "ShowDisplay" {
		kind = "button"
		value = showDisplayButtonLabel(snapshot.general.Data.ShowDisplay, snapshot.general.ShowDisplays, snapshot.general.ShowDisplaysLoaded, !util.IsLinux(), c.language.translate)
	} else if item.text {
		kind = "text"
		if focused {
			state = snapshot.general.Editing
		}
		value = item.value
	} else if isBooleanSettingItem(item) {
		kind = "bool"
		value = item.value
	}
	var valueLeading *woxui.Image
	if source := item.icons[item.value]; source.ImageData != "" {
		if item.preserveIconColor {
			valueLeading = c.imageForSurface(source, physicalImageSize(18, imageScale), settingsPalette().Background)
		} else {
			valueLeading = c.imageForTint(source, &snapshot.palette.Text, physicalImageSize(18, imageScale))
		}
	}
	var stepper woxcomponent.NumberStepper
	if item.key == "DeveloperAPIPort" {
		stepper = c.settingNumberStepper(item, state.Text, 1, 65535)
		item.disabled = item.disabled || snapshot.saving
	}
	return launcherview.SettingRow(launcherview.SettingRowProps{
		Stepper: stepper,
		ID:      item.key, Title: item.title, Description: item.description, Value: value, ValueTrailing: item.trailers[item.value], ValueLeading: valueLeading,
		Width: width, Background: background, Disabled: item.disabled, PreserveLabelColor: offlinePaused,
		Kind: kind, ControlWidth: item.controlWidth, BrowseFile: item.browseFile, Editing: state, Focused: focused, Window: c.settings.settingsNativeWindow(), Theme: snapshot.palette,
		OnTap:       func() { c.selectSettingRow(index); c.openOrActivateSetting() },
		OnChoiceTap: func(anchor woxui.Rect) { c.selectSettingRow(index); c.openSettingChoicePickerAt(item, anchor) },
		OnFocus:     func() { c.selectSettingRow(index); c.startBuiltInSettingEdit(item, -1) },
		OnBlur:      func() { c.blurBuiltInSettingEdit(item) },
		OnChanged:   func(value string) { c.setBuiltInSettingEditValue(item, value) }, OnKey: c.onBuiltInSettingsEditorKey,
		OnBrowse: func() { c.selectSettingRow(index); c.browseBuiltInSettingFile(item) },
	})
}

// A pointer-down may already have blurred the editor. Step the pending draft
// and commit once through the same transaction as other built-in settings.
func (c *generalSettingsController) settingNumberStepper(item settingItem, value string, minimum, maximum int) woxcomponent.NumberStepper {
	if pending := c.settings.pendingBuiltInText; pending != nil && pending.key == item.key {
		value = pending.value
	}
	return woxcomponent.NumberStepper{
		Next: func(delta int) (string, bool) {
			return formNumberStep(value, formValidatorValue{IsInteger: true, HasRange: true, Min: minimum, Max: maximum}, delta)
		},
		OnStep: func(next string) {
			if c.settings.saving {
				return
			}
			if c.EditKey() == item.key {
				c.cancelBuiltInSettingEdit()
			}
			c.startGeneralSettingSave("step numeric setting", item, settingChoice{value: next, label: next})
		},
	}
}
