package launcher

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"wox/common/icons"
	"wox/network"

	woxplugin "wox/plugin"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

// buildPluginSettingsPage maps plugin state into the shared catalog and detail views.
func (c *pluginSettingsController) buildPluginSettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	innerWidth, innerHeight := woxcomponent.SettingsCatalogContentSize(width, height)
	listWidth := woxcomponent.SettingsCatalogListWidth(innerWidth)
	detailWidth := max(float32(0), innerWidth-listWidth-woxcomponent.SettingsCatalogDividerGutter)
	return launcherview.PluginSettingsPage(launcherview.PluginSettingsPageProps{
		Width:       width,
		Height:      height,
		List:        c.pluginListProps(snapshot, listWidth, innerHeight, imageScale),
		Detail:      c.pluginDetailProps(snapshot, detailWidth, innerHeight, imageScale),
		FilterPanel: c.pluginFilterPanelProps(snapshot),
		Theme:       snapshot.palette,
	})
}

// pluginListProps resolves localized catalog labels, images, selection, and callbacks.
func (c *pluginSettingsController) pluginListProps(snapshot settingsSnapshot, width, height, imageScale float32) launcherview.PluginListProps {
	plugins := snapshot.plugins
	filtered := filterPlugins(plugins.Plugins, plugins.PluginSearch.Text, plugins.PluginFilters, plugins.PluginsStore, snapshot.general.Data.UsePinYin)
	placeholderKey := "i18n:ui_search_plugins"
	if len(filtered) == 1 {
		placeholderKey = "i18n:ui_search_plugins_one"
	}
	iconTint := snapshot.palette.Text
	selectedIconTint := snapshot.palette.SelectionText
	installedTint := woxui.Color{R: 56, G: 176, B: 92, A: 255}
	props := launcherview.PluginListProps{
		Width: width, Height: height,
		Placeholder:           fmt.Sprintf(c.language.translate(placeholderKey), len(filtered)),
		Search:                plugins.PluginSearch,
		Focused:               plugins.PluginSearchFocused,
		Window:                c.settings.settingsNativeWindow(),
		FilterIcon:            c.imageForTint(settingControlIconSource("filter"), &snapshot.palette.TextSecondary, physicalImageSize(16, imageScale)),
		SandboxedIcon:         c.imageForSurface(fromCoreImage(icons.Get(icons.PluginSandboxed)), physicalImageSize(16, imageScale), settingsPalette().Background),
		SystemIcon:            c.systemPluginIcon(imageScale),
		WidgetsIcon:           c.imageForSurface(fromCoreImage(icons.Get(icons.SysWidgets)), physicalImageSize(16, imageScale), settingsPalette().Background),
		InstalledIcon:         c.imageForTint(settingControlIconSource("check-circle"), &installedTint, physicalImageSize(20, imageScale)),
		InstalledSelectedIcon: c.imageForTint(settingControlIconSource("check-circle"), &selectedIconTint, physicalImageSize(20, imageScale)),
		FilterLabel:           c.language.translate("i18n:ui_filter_placeholder"),
		FilterActive:          plugins.PluginFilters.applied(plugins.PluginsStore),
		Theme:                 snapshot.palette,
		OnSandboxedHover: func(inside bool, anchor woxui.Rect) {
			c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_sandboxed_tooltip"), anchor)
		},
		OnSystemHover: c.onSystemPluginHover,
		OnWidgetsHover: func(inside bool, anchor woxui.Rect) {
			c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_widgets_badge_tooltip"), anchor)
		},
		OnClear:     c.clearPluginSearch,
		OnSearchKey: c.onPluginSearchKey, OnSearchFocusChange: c.setPluginSearchFocused,
		OnSearchChanged: func(value string) { _ = c.setPluginSearchValue(value) }, OnSetSearchValue: c.setPluginSearchValue,
		OnFilter: c.togglePluginFilterPanel,
	}
	if plugins.PluginsLoading && len(plugins.Plugins) == 0 {
		props.Message = c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_loading")
		return props
	}
	if plugins.PluginsError != "" && len(plugins.Plugins) == 0 {
		props.Message = plugins.PluginsError
		props.MessageError = true
		return props
	}

	c.applyPluginCatalogEmptyState(&props, plugins, filtered, iconTint, imageScale)
	props.Entries = c.pluginListEntries(snapshot, filtered, imageScale)
	props.ResolveIcon = c.pluginListIconResolver(filtered, imageScale)
	return props
}

func (c *pluginSettingsController) systemPluginIcon(imageScale float32) *woxui.Image {
	return c.imageForSurface(fromCoreImage(icons.Get(icons.PluginSystem)), physicalImageSize(16, imageScale), settingsPalette().Background)
}

func (c *pluginSettingsController) onSystemPluginHover(inside bool, anchor woxui.Rect) {
	c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_system_badge_tooltip"), anchor)
}

// pluginListIconResolver decodes a catalog icon at the row's physical size.
// The list asks for it only while the row is on screen. Decoding every store
// icon at 256px overflows the shared image cache, and visible rows then
// flicker between artwork and the fallback color.
func (c *pluginSettingsController) pluginListIconResolver(filtered []filteredPlugin, imageScale float32) func(string) *woxui.Image {
	icons := make(map[string]woxImage, len(filtered))
	for _, entry := range filtered {
		icons[entry.plugin.ID] = entry.plugin.Icon
	}
	size := physicalImageSize(launcherview.PluginListIconSize, imageScale)
	background := settingsPalette().Background
	return func(id string) *woxui.Image {
		source, ok := icons[id]
		if !ok {
			return nil
		}
		return c.imageForSurface(source, size, background)
	}
}

func pluginSuspendedOffline(plugin pluginSettingsPlugin) bool {
	if plugin.IsSystem {
		return false
	}
	return network.IsOffline() && woxplugin.IsRuntimeSuspendedOffline(woxplugin.ConvertToRuntime(plugin.Runtime))
}

// pluginListEntries builds catalog rows. Installed plugins group by enabled state.
// Store plugins group by catalog, with the official store first. A single visible
// catalog stays a flat list so the header is not repeated above every row.
func (c *pluginSettingsController) pluginListEntries(snapshot settingsSnapshot, filtered []filteredPlugin, imageScale float32) []launcherview.PluginListEntry {
	plugins := snapshot.plugins
	visibleIndex := 0
	sourceIcons := make(map[string]*woxui.Image)
	appendItem := func(entries []launcherview.PluginListEntry, entry filteredPlugin) []launcherview.PluginListEntry {
		index := entry.index
		plugin := entry.plugin
		status := strings.TrimSpace(plugin.Version + "  " + plugin.Author)
		sortMetric := ""
		if plugins.PluginsStore {
			status = strings.TrimSpace(plugin.Author)
			sortMetric = plugins.PluginFilters.storeSort.MetricLabel(plugin.storeSortKey())
		}
		if plugin.IsUpgradable {
			status = strings.TrimSpace(c.language.translate("i18n:ui_update") + "  " + status)
		}
		badge := ""
		if pluginSuspendedOffline(plugin) {
			badge = c.language.translate("i18n:ui_plugin_offline_paused")
		}
		var sourceIcon *woxui.Image
		var onSourceHover func(bool, woxui.Rect)
		if source := plugin.source; !plugins.PluginsStore && source.ID != "" && !source.Icon.IsEmpty() {
			// Resolve each launcher mark once per list, including pending image loads.
			var found bool
			sourceIcon, found = sourceIcons[source.ID]
			if !found {
				sourceIcon = c.imageForSurface(fromCoreImage(source.Icon), physicalImageSize(16, imageScale), settingsPalette().Background)
				sourceIcons[source.ID] = sourceIcon
			}
			onSourceHover = func(inside bool, anchor woxui.Rect) {
				c.setSettingChoiceTooltip(inside, fmt.Sprintf(c.language.translate("i18n:ui_plugin_source_badge_tooltip"), source.Name), anchor)
			}
		}
		itemIndex := visibleIndex
		visibleIndex++
		return append(entries, launcherview.PluginListEntry{
			ID: plugin.ID,
			Item: launcherview.PluginListItem{
				ID: plugin.ID, Name: plugin.Name, Status: status, SortMetric: sortMetric, Badge: badge,
				SourceIcon: sourceIcon, OnSourceHover: onSourceHover,
				ShowSandboxedIcon: strings.EqualFold(plugin.Runtime, "wasm"), ShowSystemIcon: plugin.IsSystem, ShowWidgetsIcon: len(plugin.Widgets) > 0, ShowInstalledIcon: plugins.PluginsStore && plugin.IsInstalled,
				FallbackColor: resultColors[itemIndex%len(resultColors)], Selected: index == plugins.PluginSelected,
				Highlighted: snapshot.highlight == "plugin:"+plugin.ID, Disabled: plugin.IsDisable,
				OnSelect: func() { c.selectPlugin(index) },
			},
		})
	}
	if plugins.PluginsStore {
		sections := groupStorePlugins(filtered, plugins.PluginFilters.storeSort)
		showHeaders := len(sections) > 1
		entries := make([]launcherview.PluginListEntry, 0, len(filtered)+len(sections))
		for _, section := range sections {
			if showHeaders {
				label, icon := c.pluginStoreSection(section.ID, imageScale)
				entries = append(entries, launcherview.PluginListEntry{ID: section.ID, Header: label, HasHeaderIcon: true, HeaderIcon: icon})
			}
			for _, entry := range section.Plugins {
				entries = appendItem(entries, entry)
			}
		}
		return entries
	}
	sections := groupInstalledPlugins(filtered)
	entries := make([]launcherview.PluginListEntry, 0, len(filtered)+len(sections))
	for _, section := range sections {
		label := c.language.translate("i18n:ui_setting_plugin_section_enabled")
		if section.ID == pluginSectionDisabled {
			label = c.language.translate("i18n:ui_setting_plugin_section_disabled")
		}
		entries = append(entries, launcherview.PluginListEntry{ID: section.ID, Header: label})
		for _, entry := range section.Plugins {
			entries = appendItem(entries, entry)
		}
	}
	return entries
}

// pluginStoreSection resolves one catalog title and its brand mark.
func (c *pluginSettingsController) pluginStoreSection(storeID string, imageScale float32) (string, *woxui.Image) {
	label, source := woxplugin.PluginStorePresentation(storeID)
	label = c.language.translate(label)
	if !c.imagesReady() || source.IsEmpty() {
		return label, nil
	}
	size := physicalImageSize(launcherview.PluginListSectionIconSize, imageScale)
	return label, c.imageForSurface(fromCoreImage(source), size, settingsPalette().Background)
}

func (c *pluginSettingsController) applyPluginCatalogEmptyState(props *launcherview.PluginListProps, plugins pluginSettingsSnapshot, filtered []filteredPlugin, iconTint woxui.Color, imageScale float32) {
	if len(filtered) > 0 {
		return
	}
	emptyIconTint := iconTint
	emptyIconTint.A = 160
	props.EmptyIcon = c.imageForTint(settingControlIconSource("search"), &emptyIconTint, physicalImageSize(24, imageScale))
	if len(plugins.Plugins) > 0 {
		props.EmptyTitle = c.language.translate("i18n:ui_no_matches")
		props.EmptyDescription = c.language.translate("i18n:ui_setting_catalog_search_empty_subtitle")
		return
	}
	props.EmptyTitle = c.language.translate("i18n:ui_setting_plugin_empty_data")
	props.EmptyDescription = c.language.translate("i18n:ui_setting_plugin_empty_subtitle")
}

// pluginDetailProps maps the selected plugin into an empty, store, or editable detail view.
func (c *pluginSettingsController) pluginDetailProps(snapshot settingsSnapshot, width, height, imageScale float32) launcherview.PluginDetailProps {
	plugins := snapshot.plugins
	emptyIconTint := snapshot.palette.Text
	emptyIconTint.A = 160
	props := launcherview.PluginDetailProps{
		Width: width, Height: height, EmptyLabel: c.language.translate("i18n:ui_setting_plugin_empty_data"),
		EmptyTitle: c.language.translate("i18n:ui_setting_plugin_empty_data"), EmptyDescription: c.language.translate("i18n:ui_setting_plugin_empty_subtitle"),
		EmptyIcon: c.imageForTint(settingControlIconSource("search"), &emptyIconTint, physicalImageSize(24, imageScale)), Window: c.settings.settingsNativeWindow(),
		Theme: snapshot.palette,
	}
	if plugins.PluginSelected < 0 || plugins.PluginSelected >= len(plugins.Plugins) {
		return props
	}
	plugin := plugins.Plugins[plugins.PluginSelected]
	if plugins.PluginForm == nil {
		props.Store = c.pluginStoreDetailProps(snapshot, plugin, width, imageScale)
		return props
	}

	form := plugins.PluginForm
	editor := &launcherview.PluginEditorProps{
		Header:   c.pluginHeaderProps(snapshot, plugin, imageScale),
		ScrollID: "plugin-detail-" + plugin.ID,
		Error:    plugins.PluginOperationError,
	}
	// Plugin-owned settings and Wox-owned process controls are separate sections, each with its own label column.
	var settingDefinitions, processDefinitions []formDefinition
	for _, definition := range form.definitions[1:] {
		if isPluginProcessSettingKey(definition.Value.Key) {
			processDefinitions = append(processDefinitions, definition)
		} else {
			settingDefinitions = append(settingDefinitions, definition)
		}
	}
	innerWidth := max(float32(0), width-2*woxcomponent.SettingsCatalogDetailInset)
	labelWidth := c.pluginFormLabelWidth(settingDefinitions, innerWidth)
	if plugin.HasNativeSettings {
		labelWidth = max(labelWidth, c.pluginFormLabelWidth([]formDefinition{{Value: formDefinitionValue{Label: "i18n:ui_plugin_native_settings_title"}}}, innerWidth))
	}
	callbacks := formFieldCallbacks{
		idPrefix:   "plugin-settings",
		labelWidth: labelWidth,
		imageScale: imageScale,
		focus:      c.focusPluginFormField,
		blur:       c.blurPluginFormField,
		change:     c.changePluginFormChoice,
		setText:    c.setPluginFormText,
		stepText: func(index int, value string) {
			c.setPluginFormText(index, value)
			c.submitPluginSettings()
		},
		pickPath:          c.pickPluginFormPath,
		onKey:             c.onPluginSettingsKey,
		openTable:         c.openFormTable,
		openChoice:        c.openPluginFormChoice,
		openAIModelChoice: c.openPluginAIModelChoice,
		setAIModelName:    c.setPluginAIModelName,
		finishAIModelEdit: c.finishPluginAIModelEdit,
		openAISettings:    c.openPluginAISettings,
		openModel:         c.openPluginModelManager,
		recordKey:         c.recordPluginFormHotkey,
		runServiceAction:  c.runPluginServiceAction,
		openLink:          c.openPluginSettingLink,
		serviceBusy:       plugins.PluginSettingAction.actionID != "",
		fieldErrors:       form.fieldErrors,
	}
	if plugins.PluginSettingAction.pluginID == plugin.ID {
		callbacks.serviceError = plugins.PluginSettingAction.errorText
	}
	editor.DescriptionDetail = c.pluginStoreDetailProps(snapshot, plugin, width, imageScale)
	metadata := c.pluginPrivacyMetadataProps(snapshot, plugin, imageScale)
	editor.Metadata = &metadata
	keywordDefinition := form.definitions[0]
	keywordTable := c.formTables.formTableFieldProps(form.formFieldsSnapshot, callbacks, snapshot.palette, 0, keywordDefinition, innerWidth, 0)
	keywordTable.Title = ""
	keywordTable.Description = c.language.translate("i18n:ui_plugin_trigger_keywords_tip")
	inactiveReason := pluginGlobalTriggerInactiveReason(c.language, plugin, form.values)
	hasGlobalTrigger := false
	staticRowKeywords := make([]string, len(keywordTable.Rows))
	for index := range keywordTable.Rows {
		if len(keywordTable.Rows[index].Cells) > 0 {
			staticRowKeywords[index] = strings.TrimSpace(keywordTable.Rows[index].Cells[0].Text)
		}
		if len(keywordTable.Rows[index].Cells) > 0 && keywordTable.Rows[index].Cells[0].Text == "*" {
			hasGlobalTrigger = true
			keywordTable.Rows[index].Cells[0].Text = c.language.translate("i18n:ui_plugin_trigger_keyword_global")
			if inactiveReason != "" {
				keywordTable.Rows[index].Status = c.language.translate("i18n:ui_plugin_trigger_keyword_global_inactive")
				keywordTable.Rows[index].Cells[0].Tooltip = inactiveReason
			}
		}
	}
	c.addPluginKeywordQueryTests(&keywordTable, plugin.ID, form.values["TriggerKeywords"], imageScale)
	staticKeywords := make(map[string]struct{}, len(keywordTable.Rows))
	if decodedRows, err := c.formTables.cachedFormTableRows(form.values["TriggerKeywords"]); err == nil {
		for _, row := range decodedRows {
			if kw := strings.TrimSpace(fmt.Sprint(row["keyword"])); kw != "" {
				staticKeywords[kw] = struct{}{}
			}
		}
	}
	testKeywordIcon := c.pluginQueryTestIcon(keywordTable.Theme, imageScale)
	testKeywordLabel := c.language.translate("i18n:ui_plugin_test_keyword")
	rowKeywords := append([]string(nil), staticRowKeywords...)
	for runtimeIdx, keyword := range plugin.RuntimeTriggerKeywords {
		keyword = strings.TrimSpace(keyword)
		if keyword == "" {
			continue
		}
		if _, exists := staticKeywords[keyword]; exists {
			continue
		}
		kw := keyword
		rowKeywords = append(rowKeywords, kw)
		keywordTable.Rows = append(keywordTable.Rows, launcherview.FormTableRow{
			Index:    -(runtimeIdx + 1),
			ReadOnly: true,
			Cells: []launcherview.FormTableCell{{
				Text:    kw,
				Tooltip: c.language.translate("i18n:ui_plugin_trigger_keyword_dynamic_tooltip"),
			}},
			Status: c.language.translate("i18n:ui_plugin_trigger_keyword_dynamic"),
			LeadingActions: []launcherview.FormTableRowAction{
				c.pluginQueryTestActionWithIcon(testKeywordIcon, testKeywordLabel, func() {
					c.runPluginKeywordQueryTest(plugin.ID, kw)
				}),
			},
		})
	}
	c.applyPluginTriggerKeywordMetadata(&keywordTable, rowKeywords, plugin.TriggerKeywordMetadata, imageScale)
	c.addPluginHotkeyColumn(&keywordTable, form, rowKeywords, false)
	accent := snapshot.palette.Info
	keywordField := pluginSettingFieldWithError(launcherview.FormTableField(keywordTable), form.fieldErrors[keywordDefinition.Value.Key], 0, snapshot.palette)
	keywordRows := []woxwidget.Widget{woxwidget.Keyed{Key: pluginSettingRowKey(0), Child: keywordField}}
	if hasGlobalTrigger && inactiveReason != "" {
		// Explain the disabled global trigger next to the table, not only in a hover tooltip.
		warning := snapshot.palette.Warning
		notice := woxcomponent.WoxHintBox(woxcomponent.HintBoxProps{
			Text: inactiveReason, Width: innerWidth, MaxLines: 4, Accent: warning, Theme: snapshot.palette,
			Icon: c.imageForTint(settingNavIconSource("about"), &warning, physicalImageSize(16, imageScale)),
		})
		keywordRows = append(keywordRows, woxwidget.Keyed{Key: "plugin-global-trigger-inactive-notice", Child: woxwidget.Container{
			Padding: woxwidget.Insets{Top: 8},
			Child:   woxwidget.Semantics{AutomationID: "plugin-global-trigger-inactive-notice", Role: woxui.AccessibilityRoleText, Label: inactiveReason, Value: inactiveReason, Child: notice},
		}})
	}
	editor.Keywords = c.pluginDetailIntroFormProps(snapshot, imageScale, "", keywordRows, accent)
	editor.Keywords.SectionLabel = c.language.translate("i18n:ui_plugin_tab_trigger_keywords")
	editor.Commands = c.pluginCommandsFormProps(snapshot, plugin, innerWidth, imageScale, true, true, pluginFormTriggerKeywords(plugin, form.values))
	editor.Tools = c.pluginToolsTable(c.pluginToolsForSettings(plugin), innerWidth, snapshot.palette)
	editor.Widgets = editor.DescriptionDetail.Widgets

	keepVisibleKey := pluginSettingKeepVisibleKey(form.formFieldsSnapshot, 0)
	// buildRows keeps the shared form index so focus, saving, and search highlighting work in either section.
	buildRows := func(definitions []formDefinition, firstIndex int, rowCallbacks formFieldCallbacks) []woxwidget.Widget {
		built := make([]woxwidget.Widget, 0, len(definitions))
		for index, definition := range definitions {
			formIndex := firstIndex + index
			if definition.Value.Key == "wox.lifecycle.scheduled" && plugin.Process != nil && plugin.Process.IntervalSeconds > 0 {
				definition.Value.Suffix = woxplugin.FormatScheduleInterval(plugin.Process.IntervalSeconds, func(key string) string {
					return c.language.translate("i18n:" + key)
				})
			}
			if hasGlobalTrigger && definition.Value.Key == "wox.lifecycle.background" && plugin.Process != nil && plugin.Process.Mode != woxplugin.LifecycleBackground {
				// Keyword edits are unsaved form state, so keep the process help in sync with them.
				definition.Value.Tooltip = "i18n:ui_plugin_process_keep_resident_global_tooltip"
			}
			if snapshot.highlight == "plugin-setting:"+plugin.ID+"\x00"+definition.Value.Key {
				keepVisibleKey = pluginSettingRowKey(formIndex)
			}
			var field woxwidget.Widget
			if definition.Type == "woxview" {
				field = c.settingPageEntry(definition.Value, formIndex, innerWidth, rowCallbacks.labelWidth, snapshot.palette, definition.readOnly || plugin.IsDisable || pluginSuspendedOffline(plugin))
			} else {
				field = c.buildFormField(form.formFieldsSnapshot, rowCallbacks, snapshot.palette, formIndex, definition, innerWidth, 0)
			}
			if definition.Type == "table" || definition.Type == "app" || definition.Type == "ocrModel" {
				field = pluginSettingFieldWithError(field, form.fieldErrors[definition.Value.Key], formIndex, snapshot.palette)
			}
			target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{
				Width: innerWidth, Highlighted: snapshot.highlight == "plugin-setting:"+plugin.ID+"\x00"+definition.Value.Key, Child: field, Theme: snapshot.palette,
			})
			built = append(built, woxwidget.Keyed{Key: pluginSettingRowKey(formIndex), Child: target})
		}
		return built
	}
	rows := buildRows(settingDefinitions, 1, callbacks)
	processCallbacks := callbacks
	processCallbacks.labelWidth = c.pluginFormLabelWidth(processDefinitions, innerWidth)
	if len(processDefinitions) > 0 {
		rawProcessRows := buildRows(processDefinitions, 1+len(settingDefinitions), processCallbacks)
		processRows := make([]woxwidget.Widget, 0, len(rawProcessRows)+2)
		lastGroup := ""
		for idx, def := range processDefinitions {
			isRequested := def.Value.Key == "wox.lifecycle.scheduled" ||
				(def.Value.Key == "wox.lifecycle.background" && plugin.Process != nil && plugin.Process.Mode == woxplugin.LifecycleBackground)
			group := "user"
			headerKey := "i18n:ui_plugin_process_group_user"
			if isRequested {
				group = "requested"
				headerKey = "i18n:ui_plugin_process_group_requested"
			}
			if group != lastGroup {
				topPad := float32(0)
				if lastGroup != "" {
					topPad = snapshot.palette.Scaled(woxcomponent.SettingsContentGap)
				}
				processRows = append(processRows, woxwidget.Container{
					Width:   innerWidth,
					Padding: woxwidget.Insets{Top: topPad, Bottom: snapshot.palette.Scaled(woxcomponent.SettingsDescriptionGap)},
					Child: woxwidget.TextBlock{
						Value:         c.language.translate(headerKey),
						Width:         innerWidth,
						MinLineHeight: snapshot.palette.Scaled(16),
						Style:         woxui.TextStyle{Size: snapshot.palette.Scaled(11), Weight: woxui.FontWeightSemibold},
						Color:         snapshot.palette.TextSecondary,
					},
				})
				lastGroup = group
			}
			processRows = append(processRows, rawProcessRows[idx])
		}
		editor.Process = &launcherview.PluginFormProps{SectionLabel: c.language.translate("i18n:ui_plugin_tab_process"), Rows: processRows}
	}
	if plugin.HasNativeSettings {
		pluginID := plugin.ID
		buttonLabel := c.language.translate("i18n:ui_plugin_native_settings_open")
		disabled := c.nativeSettingsPluginID == pluginID
		onTap := func() { c.openNativePluginSettings(pluginID) }
		if pluginSuspendedOffline(plugin) {
			buttonLabel = c.language.translate("i18n:ui_plugin_offline_paused")
			disabled = true
			onTap = nil
		}
		field := launcherview.FormButtonField(launcherview.FormButtonFieldProps{
			ID: "plugin-native-settings-field", Label: c.language.translate("i18n:ui_plugin_native_settings_title"),
			Description: c.language.translate("i18n:ui_plugin_native_settings_description"),
			ButtonID:    "plugin-native-settings", ButtonLabel: buttonLabel,
			Disabled: disabled, Width: innerWidth, LabelWidth: callbacks.labelWidth, Theme: snapshot.palette,
			OnTap: onTap,
		})
		rows = append([]woxwidget.Widget{woxwidget.Keyed{Key: "plugin-native-settings-row", Child: field}}, rows...)
	}
	if form.statusError && strings.TrimSpace(form.status) != "" {
		status := woxwidget.TextBlock{
			Value: form.status, Width: innerWidth, LineHeight: 18,
			Style: woxui.TextStyle{Size: snapshot.palette.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: snapshot.palette.Error,
		}
		rows = append([]woxwidget.Widget{woxwidget.Keyed{Key: "plugin-settings-status", Child: status}}, rows...)
	}
	editor.Form = &launcherview.PluginFormProps{
		SectionLabel: c.language.translate("i18n:ui_plugin_tab_settings"),
		Rows:         rows, KeepVisibleKey: keepVisibleKey,
		EmptyTitle: c.language.translate("i18n:ui_plugin_no_settings"), EmptyDescription: c.language.translate("i18n:ui_plugin_no_settings_subtitle"),
	}
	props.Editor = editor
	return props
}

// pluginGlobalTriggerInactiveReason explains why a configured global trigger cannot run yet.
// It returns an empty string when the trigger is usable or the plugin is not process-managed.
func pluginGlobalTriggerInactiveReason(language *languageCatalog, plugin pluginSettingsPlugin, formValues map[string]string) string {
	if plugin.Process == nil {
		return ""
	}
	background := plugin.Process.Policy.Background
	if raw, ok := formValues["wox.lifecycle.background"]; ok {
		background = strings.EqualFold(strings.TrimSpace(raw), "true")
	}
	if background {
		return ""
	}
	if plugin.Process.Mode == woxplugin.LifecycleBackground {
		return language.translate("i18n:ui_plugin_trigger_keyword_global_inactive_background")
	}
	return language.translate("i18n:ui_plugin_trigger_keyword_global_inactive_keep_resident")
}

// pluginSettingFieldWithError attaches save errors to fields without their own error slot.
func pluginSettingFieldWithError(field woxwidget.Widget, message string, index int, palette woxcomponent.ControlTheme) woxwidget.Widget {
	if message == "" {
		return field
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{field, woxwidget.Semantics{
		AutomationID: fmt.Sprintf("plugin-settings-field-%d-error", index), Role: woxui.AccessibilityRoleText, Label: message, Value: message, LiveRegion: woxui.AccessibilityLiveRegionPolite,
		Child: woxwidget.TextBlock{Value: message, LineHeight: 16, Style: woxui.TextStyle{Size: palette.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: palette.Error},
	}}}
}

// openPluginSettingLink opens Markdown links from plugin setting help text.
func (c *pluginSettingsController) openPluginSettingLink(target string) {
	window := c.settings.settingsNativeWindow()
	if window == nil {
		return
	}
	if err := window.OpenExternalURL(target); err != nil {
		util.GetLogger().Error(c.lifecycleCtx, fmt.Sprintf("open plugin setting link failed: %s", diagnostic.ErrorKind(err)))
	}
}

// Reserve half the detail pane for controls when translated labels are long.
func (c *pluginSettingsController) pluginFormLabelWidth(definitions []formDefinition, width float32) float32 {
	window := c.settings.settingsNativeWindow()
	if window == nil {
		return min(120, width/2)
	}
	return c.measureFormLabelWidth(definitions, window, 0, width/2)
}

func pluginSettingRowKey(index int) woxwidget.Key {
	return woxwidget.Key(fmt.Sprintf("plugin-setting-row-%d", index))
}

// pluginSettingKeepVisibleKey maps form focus to a measured row in the plugin detail page.
func pluginSettingKeepVisibleKey(fields formFieldsSnapshot, firstVisible int) woxwidget.Key {
	// A newly selected plugin preselects a field without activating it. Scrolling to
	// that field would skip the description and jump again when screenshots load.
	if !fields.active || fields.focused < firstVisible || fields.focused >= len(fields.definitions) {
		return ""
	}
	return pluginSettingRowKey(fields.focused)
}

func (c *pluginSettingsController) pluginHeaderProps(snapshot settingsSnapshot, plugin pluginSettingsPlugin, imageScale float32) launcherview.PluginHeaderProps {
	props := launcherview.PluginHeaderProps{
		Name: plugin.Name, Version: plugin.Version, Author: plugin.Author, Statistics: c.pluginHeaderStatistics(snapshot, plugin, imageScale),
		Icon: c.imageForSurface(plugin.Icon, 256, settingsPalette().Background), FallbackColor: resultColors[snapshot.plugins.PluginSelected%len(resultColors)],
		MetadataActions: c.pluginMetadataActions(snapshot, plugin, imageScale), Management: c.pluginManagementActions(snapshot, plugin),
	}
	if plugin.IsDisable {
		props.DisabledLabel = c.language.translate("i18n:ui_plugin_filter_disabled")
	}
	return props
}

// pluginHeaderStatistics prepares optional catalog counts and their accessible hover labels.
func (c *pluginSettingsController) pluginHeaderStatistics(snapshot settingsSnapshot, plugin pluginSettingsPlugin, imageScale float32) []launcherview.PluginHeaderStatistic {
	statistics := make([]launcherview.PluginHeaderStatistic, 0, 2)
	for _, item := range []struct {
		id, icon, label string
		count           *int
	}{
		{"stars", icons.ControlStarFilled, "i18n:ui_plugin_store_sort_stars", plugin.StarCount},
		{"downloads", icons.ControlDownload, "i18n:ui_plugin_store_sort_downloads", plugin.DownloadCount},
	} {
		if item.count == nil {
			continue
		}
		value := fmt.Sprint(*item.count)
		label := c.language.translate(item.label) + ": " + value
		tint := snapshot.palette.TextSecondary
		statistics = append(statistics, launcherview.PluginHeaderStatistic{
			ID: item.id, Value: value, Icon: c.imageForTint(fromCoreImage(icons.Get(item.icon)), &tint, physicalImageSize(int(snapshot.palette.Scaled(14)+0.5), imageScale)),
			OnHover: func(inside bool, anchor woxui.Rect) { c.setSettingChoiceTooltip(inside, label, anchor) },
		})
	}
	return statistics
}

func (c *pluginSettingsController) pluginDetailIntroFormProps(snapshot settingsSnapshot, imageScale float32, intro string, rows []woxwidget.Widget, accent woxui.Color) *launcherview.PluginFormProps {
	return &launcherview.PluginFormProps{
		Rows:        rows,
		Intro:       intro,
		IntroIcon:   c.imageForTint(settingNavIconSource("about"), &accent, physicalImageSize(16, imageScale)),
		IntroAccent: accent,
	}
}

func (c *pluginSettingsController) pluginDetailEmptyFormProps(titleKey, subtitleKey string) *launcherview.PluginFormProps {
	return &launcherview.PluginFormProps{
		EmptyTitle:       c.language.translate(titleKey),
		EmptyDescription: c.language.translate(subtitleKey),
	}
}

// applyPluginTriggerKeywordMetadata attaches optional per-trigger icons and a Description column to a keyword table.
func (c *pluginSettingsController) applyPluginTriggerKeywordMetadata(table *launcherview.FormTableFieldProps, rowKeywords []string, metadata map[string]pluginTriggerKeywordMeta, imageScale float32) {
	if table == nil || len(metadata) == 0 {
		return
	}
	hasDescriptions := false
	for _, keyword := range rowKeywords {
		if meta, ok := metadata[keyword]; ok && strings.TrimSpace(meta.Description) != "" {
			hasDescriptions = true
			break
		}
	}
	if hasDescriptions && len(table.Columns) == 1 {
		table.Columns[0].Width = 180
		table.Columns = append(table.Columns, launcherview.FormTableColumn{
			Label: c.language.translate("i18n:ui_plugin_command_desc_column"),
		})
	}
	for index := range table.Rows {
		if index >= len(rowKeywords) || len(table.Rows[index].Cells) == 0 {
			continue
		}
		meta := metadata[rowKeywords[index]]
		if meta.Icon.ImageType != "" && meta.Icon.ImageData != "" {
			iconSource := meta.Icon
			table.Rows[index].Cells[0].IconSize = 16
			table.Rows[index].Cells[0].ResolveIcon = func() *woxui.Image {
				return c.imageForSurface(iconSource, physicalImageSize(16, imageScale), settingsPalette().Background)
			}
		}
		if hasDescriptions {
			table.Rows[index].Cells = append(table.Rows[index].Cells, launcherview.FormTableCell{Text: meta.Description})
		}
	}
}

// pluginKeywordsFormProps builds the keyword table with its shared title and help text.
func (c *pluginSettingsController) pluginKeywordsFormProps(snapshot settingsSnapshot, plugin pluginSettingsPlugin, width, imageScale float32, readOnly bool) *launcherview.PluginFormProps {
	if len(plugin.TriggerKeywords) == 0 {
		return c.pluginDetailEmptyFormProps("i18n:ui_plugin_no_trigger_keywords", "i18n:ui_plugin_no_trigger_keywords_subtitle")
	}
	rows := make([]launcherview.FormTableRow, 0, len(plugin.TriggerKeywords))
	rowKeywords := make([]string, 0, len(plugin.TriggerKeywords))
	for index, keyword := range plugin.TriggerKeywords {
		text := keyword
		if text == "*" {
			text = c.language.translate("i18n:ui_plugin_trigger_keyword_global")
		}
		rowKeywords = append(rowKeywords, strings.TrimSpace(keyword))
		rows = append(rows, launcherview.FormTableRow{Index: index, Cells: []launcherview.FormTableCell{{Text: text}}})
	}
	table := launcherview.FormTableFieldProps{
		ID: "plugin-keywords", Width: width, MaxHeight: 300, ExpandRows: true, InlineTitle: true, ReadOnly: readOnly,
		Description: c.language.translate("i18n:ui_plugin_trigger_keywords_tip"),
		Columns: []launcherview.FormTableColumn{
			{Label: c.language.translate("i18n:ui_plugin_trigger_keyword_column"), Tooltip: c.language.translate("i18n:ui_plugin_trigger_keyword_tooltip")},
		},
		Rows: rows, EmptyLabel: c.language.translate("i18n:ui_plugin_no_trigger_keywords"), Theme: snapshot.palette,
	}
	c.applyPluginTriggerKeywordMetadata(&table, rowKeywords, plugin.TriggerKeywordMetadata, imageScale)
	accent := snapshot.palette.Info
	form := c.pluginDetailIntroFormProps(snapshot, imageScale, "", []woxwidget.Widget{
		woxwidget.Keyed{Key: "plugin-keyword-table", Child: launcherview.FormTableField(table)},
	}, accent)
	form.SectionLabel = c.language.translate("i18n:ui_plugin_tab_trigger_keywords")
	return form
}

func (c *pluginSettingsController) pluginCommandsFormProps(snapshot settingsSnapshot, plugin pluginSettingsPlugin, width, imageScale float32, readOnly, testable bool, testTriggers []string) *launcherview.PluginFormProps {
	if len(plugin.Commands) == 0 {
		return c.pluginDetailEmptyFormProps("i18n:ui_plugin_no_commands", "i18n:ui_plugin_no_commands_subtitle")
	}
	commands := append([]pluginCommand(nil), plugin.Commands...)
	sort.SliceStable(commands, func(i, j int) bool { return commands[i].Command < commands[j].Command })
	rows := make([]launcherview.FormTableRow, 0, len(commands))
	for index, command := range commands {
		rows = append(rows, launcherview.FormTableRow{Index: index, Cells: []launcherview.FormTableCell{{Text: command.Command}, {Text: command.Description}}})
	}
	table := launcherview.FormTableFieldProps{
		ID: "plugin-commands", Width: width, MaxHeight: 300, ExpandRows: true, InlineTitle: true, ReadOnly: readOnly,
		Description: c.language.translate("i18n:ui_plugin_commands_tip"),
		Columns: []launcherview.FormTableColumn{
			{Label: c.language.translate("i18n:ui_plugin_command_name_column"), Width: 120},
			{Label: c.language.translate("i18n:ui_plugin_command_desc_column")},
		},
		Rows: rows, EmptyLabel: c.language.translate("i18n:ui_plugin_no_commands"), OperationLabel: c.language.translate("i18n:ui_operation"),
		OnTooltip: c.setSettingChoiceTooltip, Theme: snapshot.palette,
	}
	if testable {
		table.Window = c.settings.settingsNativeWindow()
		table.InfoIcon = c.imageForTint(settingNavIconSource("about"), &table.Theme.Text, physicalImageSize(14, imageScale))
		c.addPluginCommandQueryTests(&table, commands, testTriggers, imageScale)
		names := make([]string, len(commands))
		for i, cmd := range commands {
			names[i] = cmd.Command
		}
		c.addPluginHotkeyColumn(&table, snapshot.plugins.PluginForm, names, true)
	}
	accent := snapshot.palette.Info
	form := c.pluginDetailIntroFormProps(snapshot, imageScale, "", []woxwidget.Widget{
		woxwidget.Keyed{Key: "plugin-command-table", Child: launcherview.FormTableField(table)},
	}, accent)
	form.SectionLabel = c.language.translate("i18n:ui_plugin_tab_commands")
	return form
}

// pluginToolsTable lists the selected plugin's tools.
func (c *pluginSettingsController) pluginToolsTable(items []contract.PluginContribution, width float32, theme woxcomponent.ControlTheme) *launcherview.PluginFormProps {
	const id = "plugin-tools"
	if len(items) == 0 {
		return nil
	}
	items = slices.Clone(items)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	hasDescriptions := slices.ContainsFunc(items, func(item contract.PluginContribution) bool { return item.Description != "" })
	columns := []launcherview.FormTableColumn{{Label: c.language.translate("i18n:ui_plugin_tool_name_column")}}
	if hasDescriptions {
		columns[0].Width = 160
		columns = append(columns, launcherview.FormTableColumn{Label: c.language.translate("i18n:ui_plugin_tool_desc_column")})
	}
	rows := make([]launcherview.FormTableRow, 0, len(items))
	for index, item := range items {
		cells := []launcherview.FormTableCell{{Text: item.Name}}
		if hasDescriptions {
			cells = append(cells, launcherview.FormTableCell{Text: item.Description})
		}
		rows = append(rows, launcherview.FormTableRow{Index: index, Cells: cells})
	}
	table := launcherview.FormTableFieldProps{
		ID: id, Width: width, MaxHeight: 300, ExpandRows: true, InlineTitle: true, ReadOnly: true,
		Description: c.language.translate("i18n:ui_plugin_tools_tip"), Columns: columns, Rows: rows, Theme: theme,
	}
	return &launcherview.PluginFormProps{
		SectionLabel: c.language.translate("i18n:ui_plugin_tab_tools"),
		Rows:         []woxwidget.Widget{woxwidget.Keyed{Key: woxwidget.Key(id + "-table"), Child: launcherview.FormTableField(table)}},
	}
}

func (c *pluginSettingsController) pluginToolsForSettings(plugin pluginSettingsPlugin) []contract.PluginContribution {
	if listed := c.listInstalledPluginTools(plugin.ID); len(listed) > 0 {
		return listed
	}
	return plugin.Tools
}

func (c *pluginSettingsController) listInstalledPluginTools(pluginID string) []contract.PluginContribution {
	if lookup, ok := c.services.(contract.SettingsLookupServices); ok && pluginID != "" {
		return lookup.InstalledPluginTools(c.lifecycleCtx, pluginID)
	}
	return nil
}

// addPluginKeywordQueryTests puts a launcher test action first in each keyword row's operation column.
// Global "*" keywords are skipped because they have no typed prefix to preview.
func (c *pluginSettingsController) addPluginKeywordQueryTests(table *launcherview.FormTableFieldProps, pluginID, value string, imageScale float32) {
	rows, err := c.formTables.cachedFormTableRows(value)
	if err != nil {
		return
	}
	icon := c.pluginQueryTestIcon(table.Theme, imageScale)
	label := c.language.translate("i18n:ui_plugin_test_keyword")
	for viewIndex := range table.Rows {
		sourceIndex := table.Rows[viewIndex].Index
		if sourceIndex < 0 || sourceIndex >= len(rows) {
			continue
		}
		keyword := strings.TrimSpace(fmt.Sprint(rows[sourceIndex]["keyword"]))
		if keyword == "*" {
			continue
		}
		table.Rows[viewIndex].LeadingActions = append(table.Rows[viewIndex].LeadingActions, c.pluginQueryTestActionWithIcon(icon, label, func() {
			c.runPluginKeywordQueryTest(pluginID, keyword)
		}))
	}
}

// addPluginCommandQueryTests puts a launcher test action first in each command row's operation column.
func (c *pluginSettingsController) addPluginCommandQueryTests(table *launcherview.FormTableFieldProps, commands []pluginCommand, triggers []string, imageScale float32) {
	icon := c.pluginQueryTestIcon(table.Theme, imageScale)
	label := c.language.translate("i18n:ui_plugin_test_command")
	for viewIndex := range table.Rows {
		sourceIndex := table.Rows[viewIndex].Index
		if sourceIndex < 0 || sourceIndex >= len(commands) {
			continue
		}
		command := commands[sourceIndex].Command
		table.Rows[viewIndex].LeadingActions = append(table.Rows[viewIndex].LeadingActions, c.pluginQueryTestActionWithIcon(icon, label, func() {
			c.runPluginCommandQueryTest(triggers, command)
		}))
	}
}

func (c *pluginSettingsController) pluginQueryTestIcon(theme woxcomponent.ControlTheme, imageScale float32) *woxui.Image {
	tint := theme.TextSecondary
	return c.imageForTint(settingControlIconSource("bolt"), &tint, physicalImageSize(16, imageScale))
}

// pluginQueryTestAction is the shared bolt icon used by keyword and command test buttons.
func (c *pluginSettingsController) pluginQueryTestAction(theme woxcomponent.ControlTheme, imageScale float32, label string, onTap func()) launcherview.FormTableRowAction {
	return c.pluginQueryTestActionWithIcon(c.pluginQueryTestIcon(theme, imageScale), label, onTap)
}

func (c *pluginSettingsController) pluginQueryTestActionWithIcon(icon *woxui.Image, label string, onTap func()) launcherview.FormTableRowAction {
	return launcherview.FormTableRowAction{
		ID: "test-query", Label: label, Icon: icon,
		OnTap: onTap,
		OnHover: func(inside bool, anchor woxui.Rect) {
			c.setSettingChoiceTooltip(inside, label, anchor)
		},
	}
}

// runPluginKeywordQueryTest opens the launcher as if the user typed this trigger keyword.
func (c *pluginSettingsController) runPluginKeywordQueryTest(pluginID, keyword string) {
	if queryText := pluginKeywordQueryText(keyword); queryText != "" {
		c.runQueryTest(newInputQuery(queryText))
		return
	}
	if strings.TrimSpace(keyword) != "*" || strings.TrimSpace(pluginID) == "" {
		return
	}
	query := newInputQuery("")
	query.QueryScope = queryScope{Plugins: []queryScopePlugin{{PluginID: pluginID}}}
	c.runQueryTest(query)
}

// runPluginCommandQueryTest opens the launcher as if the user entered this plugin command.
func (c *pluginSettingsController) runPluginCommandQueryTest(triggerKeywords []string, command string) {
	if queryText := pluginCommandQueryText(triggerKeywords, command); queryText != "" {
		c.runQueryTest(newInputQuery(queryText))
	}
}

// pluginMetadataProps restores Flutter's non-editing plugin detail tabs from core metadata.
func (c *pluginSettingsController) pluginMetadataProps(plugin pluginSettingsPlugin, tab string) launcherview.PluginMetadataProps {
	props := launcherview.PluginMetadataProps{}
	switch tab {
	case "description":
		props.DescriptionOnly = true
		props.Description = plugin.Description
	case "privacy":
		return c.pluginPrivacyMetadataProps(settingsSnapshot{palette: settingsPalette()}, plugin, 1)
	}
	return props
}

// pluginPrivacyMetadataProps partitions privacy disclosure into WASM sandboxed,
// built-in system, and third-party unsandboxed plugins so non-WASM plugins never
// display a misleading "requires no data access" message.
func (c *pluginSettingsController) pluginPrivacyMetadataProps(snapshot settingsSnapshot, plugin pluginSettingsPlugin, imageScale float32) launcherview.PluginMetadataProps {
	props := launcherview.PluginMetadataProps{
		Header: c.language.translate("i18n:ui_plugin_tab_privacy"),
	}
	isWasm := strings.EqualFold(plugin.Runtime, string(woxplugin.PLUGIN_RUNTIME_WASM))
	switch {
	case isWasm:
		props.Items = pluginPrivacyItemsWithAllActions(c.language, plugin, func(host string) {
			c.revokePluginNetworkHost(plugin.ID, host)
		}, func(path string) {
			c.revokePluginFilesystemPath(plugin.ID, path)
		}, func(path string) {
			c.revokePluginFilesystemWritePath(plugin.ID, path)
		})
	case plugin.IsSystem:
		props.Items = append([]launcherview.PluginMetadataItem{{
			Title:       c.language.translate("i18n:ui_plugin_privacy_builtin"),
			Description: c.language.translate("i18n:ui_plugin_privacy_builtin_desc"),
		}}, pluginFeaturePrivacyItems(c.language, plugin.Features)...)
	default:
		warning := snapshot.palette.Warning
		if warning.A == 0 {
			warning = settingsPalette().Warning
		}
		title := c.language.translate("i18n:ui_plugin_privacy_unsandboxed")
		if runtimeLabel := pluginRuntimeLabel(plugin.Runtime); runtimeLabel != "" {
			title = fmt.Sprintf(c.language.translate("i18n:ui_plugin_privacy_unsandboxed_with_runtime"), runtimeLabel)
		}
		props.Notice = &launcherview.PluginMetadataNotice{
			AutomationID: "plugin-privacy-unsandboxed-notice",
			Title:        title,
			Description:  c.language.translate("i18n:ui_plugin_privacy_unsandboxed_desc"),
			Icon:         c.imageForTint(fromCoreImage(icons.Get(icons.ControlWarning)), &warning, physicalImageSize(16, imageScale)),
		}
		// Omit WASM-only Permissions rows because Wox cannot enforce them outside the sandbox.
		props.Items = pluginFeaturePrivacyItems(c.language, plugin.Features)
	}
	if props.Notice == nil && len(props.Items) == 0 {
		props.EmptyTitle = c.language.translate("i18n:ui_plugin_no_data_access")
		props.EmptyDescription = c.language.translate("i18n:ui_plugin_no_data_access_subtitle")
	}
	return props
}

func pluginFeaturePrivacyItems(language *languageCatalog, features []pluginFeature) []launcherview.PluginMetadataItem {
	accesses := pluginPrivacyAccessesWithPermissions(features, nil)
	if len(accesses) == 0 {
		return nil
	}
	items := make([]launcherview.PluginMetadataItem, 0, len(accesses))
	for _, access := range accesses {
		items = append(items, launcherview.PluginMetadataItem{
			Title:       pluginPrivacyTitle(language, access),
			Description: pluginPrivacyDescription(language, access),
		})
	}
	return items
}

func pluginPrivacyItems(language *languageCatalog, plugin pluginSettingsPlugin) []launcherview.PluginMetadataItem {
	return pluginPrivacyItemsWithAllActions(language, plugin, nil, nil, nil)
}

func pluginPrivacyItemsWithActions(language *languageCatalog, plugin pluginSettingsPlugin, onRevokeNetworkHost func(string), onRevokeFilesystemPath func(string)) []launcherview.PluginMetadataItem {
	return pluginPrivacyItemsWithAllActions(language, plugin, onRevokeNetworkHost, onRevokeFilesystemPath, nil)
}

func pluginPrivacyItemsWithAllActions(language *languageCatalog, plugin pluginSettingsPlugin, onRevokeNetworkHost func(string), onRevokeFilesystemPath func(string), onRevokeFilesystemWritePath func(string)) []launcherview.PluginMetadataItem {
	var items []launcherview.PluginMetadataItem
	isWasm := strings.EqualFold(plugin.Runtime, "wasm")
	if isWasm {
		items = append(items, launcherview.PluginMetadataItem{
			Title:       language.translate("i18n:ui_plugin_privacy_sandboxed"),
			Description: language.translate("i18n:ui_plugin_privacy_sandboxed_desc"),
		})
	}
	hasDeclaredNetwork := plugin.Permissions != nil && len(plugin.Permissions.Network) > 0
	allowsCustomNetwork := plugin.Permissions != nil && plugin.Permissions.AllowCustomNetwork
	if hasDeclaredNetwork {
		items = append(items, launcherview.PluginMetadataItem{
			Title:       language.translate("i18n:ui_plugin_privacy_network"),
			Description: language.translate("i18n:ui_plugin_privacy_network_desc"),
			Entries:     slices.Clone(plugin.Permissions.Network),
		})
	} else if isWasm && !allowsCustomNetwork {
		items = append(items, launcherview.PluginMetadataItem{
			Title:       language.translate("i18n:ui_plugin_privacy_network"),
			Description: language.translate("i18n:ui_plugin_privacy_network_none_desc"),
		})
	}
	if allowsCustomNetwork {
		customItem := launcherview.PluginMetadataItem{
			Title: language.translate("i18n:ui_plugin_privacy_custom_network"),
		}
		if len(plugin.GrantedNetworkHosts) > 0 {
			customItem.Description = language.translate("i18n:ui_plugin_privacy_custom_network_desc")
			revokeLabel := language.translate("i18n:ui_plugin_privacy_revoke")
			for _, host := range plugin.GrantedNetworkHosts {
				h := host
				var onAction func()
				if onRevokeNetworkHost != nil {
					onAction = func() { onRevokeNetworkHost(h) }
				}
				customItem.ActionEntries = append(customItem.ActionEntries, launcherview.PluginMetadataActionEntry{
					ID:          "plugin-privacy-revoke-network-" + h,
					Label:       h,
					ActionLabel: revokeLabel,
					OnAction:    onAction,
				})
			}
		} else {
			customItem.Description = language.translate("i18n:ui_plugin_privacy_custom_network_empty_desc")
		}
		items = append(items, customItem)
	}
	if plugin.Permissions != nil && len(plugin.Permissions.URLSchemes) > 0 {
		items = append(items, launcherview.PluginMetadataItem{
			Title:       language.translate("i18n:ui_plugin_privacy_url_schemes"),
			Description: language.translate("i18n:ui_plugin_privacy_url_schemes_desc"),
			Entries:     slices.Clone(plugin.Permissions.URLSchemes),
		})
	}
	if plugin.Permissions != nil && plugin.Permissions.AllowCustomFilesystem {
		customFS := launcherview.PluginMetadataItem{
			Title: language.translate("i18n:ui_plugin_privacy_custom_filesystem"),
		}
		if len(plugin.GrantedFilesystemPaths) > 0 {
			customFS.Description = language.translate("i18n:ui_plugin_privacy_custom_filesystem_desc")
			revokeLabel := language.translate("i18n:ui_plugin_privacy_revoke")
			for _, path := range plugin.GrantedFilesystemPaths {
				p := path
				var onAction func()
				if onRevokeFilesystemPath != nil {
					onAction = func() { onRevokeFilesystemPath(p) }
				}
				customFS.ActionEntries = append(customFS.ActionEntries, launcherview.PluginMetadataActionEntry{
					ID:          "plugin-privacy-revoke-fs-" + p,
					Label:       p,
					ActionLabel: revokeLabel,
					OnAction:    onAction,
				})
			}
		} else {
			customFS.Description = language.translate("i18n:ui_plugin_privacy_custom_filesystem_empty_desc")
		}
		items = append(items, customFS)
	}
	declaresFSWrite := plugin.Permissions != nil && slices.ContainsFunc(plugin.Permissions.Capabilities, func(cap woxplugin.PluginCapability) bool {
		return strings.EqualFold(strings.TrimSpace(string(cap)), string(woxplugin.PluginCapabilityFilesystemWrite))
	})
	if (plugin.Permissions != nil && plugin.Permissions.AllowCustomFilesystem && declaresFSWrite) || len(plugin.GrantedFilesystemWritePaths) > 0 {
		customWriteFS := launcherview.PluginMetadataItem{
			Title: language.translate("i18n:ui_plugin_privacy_custom_filesystem_write"),
		}
		if len(plugin.GrantedFilesystemWritePaths) > 0 {
			customWriteFS.Description = language.translate("i18n:ui_plugin_privacy_custom_filesystem_write_desc")
			revokeLabel := language.translate("i18n:ui_plugin_privacy_revoke")
			for _, path := range plugin.GrantedFilesystemWritePaths {
				p := path
				var onAction func()
				if onRevokeFilesystemWritePath != nil {
					onAction = func() { onRevokeFilesystemWritePath(p) }
				}
				customWriteFS.ActionEntries = append(customWriteFS.ActionEntries, launcherview.PluginMetadataActionEntry{
					ID:          "plugin-privacy-revoke-fs-write-" + p,
					Label:       p,
					ActionLabel: revokeLabel,
					OnAction:    onAction,
				})
			}
		} else {
			customWriteFS.Description = language.translate("i18n:ui_plugin_privacy_custom_filesystem_write_empty_desc")
		}
		items = append(items, customWriteFS)
	}
	accesses := pluginPrivacyAccessesWithPermissions(plugin.Features, plugin.Permissions)
	for _, access := range accesses {
		item := launcherview.PluginMetadataItem{
			Title:       pluginPrivacyTitle(language, access),
			Description: pluginPrivacyDescription(language, access),
		}
		if access == "cap:filesystem_read" && len(plugin.AuthorizedDirectories) > 0 {
			item.Entries = slices.Clone(plugin.AuthorizedDirectories)
		}
		if access == "cap:filesystem_write" && plugin.Permissions != nil && len(plugin.Permissions.WriteExtensions) > 0 {
			item.Entries = slices.Clone(plugin.Permissions.WriteExtensions)
		}
		items = append(items, item)
	}
	return items
}

func pluginPrivacyAccesses(features []pluginFeature) []string {
	return pluginPrivacyAccessesWithPermissions(features, nil)
}

func pluginPrivacyAccessesWithPermissions(features []pluginFeature, permissions *woxplugin.MetadataPermissions) []string {
	accessSet := map[string]bool{}
	for _, feature := range features {
		if feature.Name == "queryEnv" {
			for key, value := range feature.Params {
				enabled, ok := value.(bool)
				if ok && enabled {
					accessSet[key] = true
					continue
				}
				if text, ok := value.(string); ok && strings.EqualFold(strings.TrimSpace(text), "true") {
					accessSet[key] = true
				}
			}
		}
		if feature.Name == "llm" || feature.Name == "ai" {
			accessSet["llm"] = true
		}
	}
	if permissions != nil {
		for _, cap := range permissions.Capabilities {
			switch strings.ToLower(strings.TrimSpace(string(cap))) {
			case string(woxplugin.PluginCapabilityAI):
				accessSet["llm"] = true
			case string(woxplugin.PluginCapabilityClipboardWrite),
				string(woxplugin.PluginCapabilityScreenshot),
				string(woxplugin.PluginCapabilityOSPermission),
				string(woxplugin.PluginCapabilityWindow),
				string(woxplugin.PluginCapabilityPluginTools),
				string(woxplugin.PluginCapabilityOpenURL),
				string(woxplugin.PluginCapabilityAlarm),
				string(woxplugin.PluginCapabilityAudio),
				string(woxplugin.PluginCapabilityFilesystemRead),
				string(woxplugin.PluginCapabilityFilesystemWrite),
				string(woxplugin.PluginCapabilityOpenFolder):
				accessSet["cap:"+strings.ToLower(strings.TrimSpace(string(cap)))] = true
			}
		}
	}
	order := []string{"requireActiveWindowName", "requireActiveWindowPid", "requireActiveWindowId", "requireActiveWindowIcon", "requireActiveWindowIsOpenSaveDialog", "requireActiveWindowIsOpenSaveDialogSelectFolder", "requireActiveBrowserUrl", "llm", "cap:clipboard_write", "cap:screenshot", "cap:os_permission", "cap:window", "cap:plugin_tools", "cap:open_url", "cap:alarm", "cap:audio", "cap:filesystem_read", "cap:filesystem_write", "cap:open_folder"}
	accesses := make([]string, 0, len(accessSet))
	for _, access := range order {
		if accessSet[access] {
			accesses = append(accesses, access)
			delete(accessSet, access)
		}
	}
	unknown := make([]string, 0, len(accessSet))
	for access := range accessSet {
		unknown = append(unknown, access)
	}
	sort.Strings(unknown)
	return append(accesses, unknown...)
}

func pluginPrivacyDescription(language *languageCatalog, access string) string {
	switch access {
	case "requireActiveWindowName":
		return language.translate("i18n:ui_plugin_privacy_window_name_desc")
	case "requireActiveWindowPid":
		return language.translate("i18n:ui_plugin_privacy_window_pid_desc")
	case "requireActiveWindowId":
		return language.translate("i18n:ui_plugin_privacy_window_id_desc")
	case "requireActiveWindowIcon":
		return language.translate("i18n:ui_plugin_privacy_window_icon_desc")
	case "requireActiveWindowIsOpenSaveDialog":
		return language.translate("i18n:ui_plugin_privacy_open_save_dialog_desc")
	case "requireActiveWindowIsOpenSaveDialogSelectFolder":
		return language.translate("i18n:ui_plugin_privacy_open_save_dialog_select_folder_desc")
	case "requireActiveBrowserUrl":
		return language.translate("i18n:ui_plugin_privacy_browser_url_desc")
	case "llm":
		return language.translate("i18n:ui_plugin_privacy_llm_desc")
	case "cap:clipboard_write", "cap:screenshot", "cap:os_permission", "cap:window", "cap:plugin_tools", "cap:open_url", "cap:wallpaper", "cap:alarm", "cap:audio", "cap:filesystem_read", "cap:filesystem_write", "cap:open_folder":
		return language.translate("i18n:ui_plugin_privacy_capability_" + strings.TrimPrefix(access, "cap:") + "_desc")
	default:
		return ""
	}
}

func pluginPrivacyTitle(language *languageCatalog, access string) string {
	switch access {
	case "requireActiveWindowName":
		return language.translate("i18n:ui_plugin_privacy_window_name")
	case "requireActiveWindowPid":
		return language.translate("i18n:ui_plugin_privacy_window_pid")
	case "requireActiveWindowId":
		return language.translate("i18n:ui_plugin_privacy_window_id")
	case "requireActiveWindowIcon":
		return language.translate("i18n:ui_plugin_privacy_window_icon")
	case "requireActiveWindowIsOpenSaveDialog":
		return language.translate("i18n:ui_plugin_privacy_open_save_dialog")
	case "requireActiveWindowIsOpenSaveDialogSelectFolder":
		return language.translate("i18n:ui_plugin_privacy_open_save_dialog_select_folder")
	case "requireActiveBrowserUrl":
		return language.translate("i18n:ui_plugin_privacy_browser_url")
	case "llm":
		return language.translate("i18n:ui_plugin_privacy_llm")
	case "cap:clipboard_write", "cap:screenshot", "cap:os_permission", "cap:window", "cap:plugin_tools", "cap:open_url", "cap:wallpaper", "cap:alarm", "cap:audio", "cap:filesystem_read", "cap:filesystem_write", "cap:open_folder":
		return language.translate("i18n:ui_plugin_privacy_capability_" + strings.TrimPrefix(access, "cap:"))
	default:
		return access
	}
}

func (c *pluginSettingsController) pluginStoreDetailProps(snapshot settingsSnapshot, plugin pluginSettingsPlugin, width, imageScale float32) *launcherview.PluginStoreDetailProps {
	plugins := snapshot.plugins
	websiteLabel := ""
	websiteChipLabel := ""
	var onWebsite func()
	var externalIcon *woxui.Image
	var websiteIcon *woxui.Image
	if strings.TrimSpace(plugin.Website) != "" {
		var iconName string
		websiteLabel, iconName = c.pluginWebsiteLabelAndIcon(plugin)
		websiteChipLabel = websiteLabel
		onWebsite = c.openSelectedPluginWebsite
		iconTint := snapshot.palette.Text
		externalIcon = c.imageForTint(settingControlIconSource(iconName), &iconTint, physicalImageSize(13, imageScale))
		websiteIcon = externalIcon
		websiteURL, _ := url.Parse(strings.TrimSpace(plugin.Website))
		if websiteURL != nil && (strings.EqualFold(websiteURL.Hostname(), "github.com") || strings.EqualFold(websiteURL.Hostname(), "gist.github.com") || strings.EqualFold(websiteURL.Hostname(), "www.github.com")) {
			websiteChipLabel = "GitHub"
			websiteIcon = c.imageForTint(pluginMetadataIconSource("github"), &iconTint, physicalImageSize(14, imageScale))
		}
	}
	runtimeLabel := pluginRuntimeLabel(plugin.Runtime)
	var runtimeIcon *woxui.Image
	var onRuntimeHover func(bool, woxui.Rect)
	if plugin.IsSystem {
		runtimeLabel = c.language.translate("i18n:ui_plugin_privacy_builtin")
		runtimeIcon = c.systemPluginIcon(imageScale)
		onRuntimeHover = c.onSystemPluginHover
	} else if runtimeLabel != "" {
		if source := pluginMetadataIconSource(strings.ToLower(plugin.Runtime)); source.ImageData != "" {
			runtimeIcon = c.imageForSurface(source, 256, settingsPalette().Background)
		}
		onRuntimeHover = func(inside bool, anchor woxui.Rect) {
			c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_filter_runtime")+": "+runtimeLabel, anchor)
		}
	}
	contentWidth := max(float32(0), width-2*woxcomponent.SettingsCatalogDetailInset)
	metadata := c.pluginPrivacyMetadataProps(snapshot, plugin, imageScale)
	props := &launcherview.PluginStoreDetailProps{
		Name: plugin.Name, Version: plugin.Version, Author: plugin.Author, Description: plugin.Description, Runtime: runtimeLabel, Statistics: c.pluginHeaderStatistics(snapshot, plugin, imageScale),
		WebsiteLabel: websiteLabel, WebsiteChipLabel: websiteChipLabel,
		Icon: c.imageForSurface(plugin.Icon, 256, settingsPalette().Background), ExternalIcon: externalIcon, RuntimeIcon: runtimeIcon, WebsiteIcon: websiteIcon,
		OnRuntimeHover: onRuntimeHover,
		FallbackColor:  resultColors[plugins.PluginSelected%len(resultColors)], Management: c.pluginManagementActions(snapshot, plugin),
		SandboxedLabel: func() string {
			if strings.EqualFold(plugin.Runtime, "wasm") {
				return c.language.translate("i18n:ui_plugin_sandboxed")
			}
			return ""
		}(),
		SandboxedIcon: func() *woxui.Image {
			if strings.EqualFold(plugin.Runtime, "wasm") {
				return c.imageForSurface(fromCoreImage(icons.Get(icons.PluginSandboxed)), physicalImageSize(16, imageScale), settingsPalette().Background)
			}
			return nil
		}(),
		OnSandboxedHover: func() func(bool, woxui.Rect) {
			if strings.EqualFold(plugin.Runtime, "wasm") {
				return func(inside bool, anchor woxui.Rect) {
					c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_sandboxed_tooltip"), anchor)
				}
			}
			return nil
		}(),
		WidgetsIcon: func() *woxui.Image {
			if len(plugin.Widgets) > 0 {
				return c.imageForSurface(fromCoreImage(icons.Get(icons.SysWidgets)), physicalImageSize(16, imageScale), settingsPalette().Background)
			}
			return nil
		}(),
		OnWidgetsHover: func() func(bool, woxui.Rect) {
			if len(plugin.Widgets) > 0 {
				return func(inside bool, anchor woxui.Rect) {
					c.setSettingChoiceTooltip(inside, c.language.translate("i18n:ui_plugin_widgets_badge_tooltip"), anchor)
				}
			}
			return nil
		}(),
		ScrollID: "plugin-detail-" + plugin.ID, Metadata: &metadata,
		Keywords: c.pluginKeywordsFormProps(snapshot, plugin, contentWidth, imageScale, true),
		Commands: c.pluginCommandsFormProps(snapshot, plugin, contentWidth, imageScale, true, false, nil),
		Error:    plugins.PluginOperationError, OnWebsite: onWebsite,
	}
	c.applyPluginScreenshot(props, plugin.ScreenshotURLs, width, plugins.PluginsStore)
	if plugins.PluginsStore && plugins.PluginOperation == "" && plugin.IsInstalled && plugin.ID != "" && plugins.InstallGuideID == plugin.ID {
		props.InstallGuide = c.pluginInstallGuide(plugin)
		// Installation can finish while the user is reading below the screenshot.
		props.ScrollID = "plugin-install-guide-" + plugin.ID
	}
	if len(plugin.Widgets) > 0 {
		tipKey := "i18n:ui_plugin_widgets_tip"
		if plugins.PluginsStore && !plugin.IsInstalled {
			tipKey = "i18n:ui_plugin_widgets_install_tip"
		}
		props.Widgets = &launcherview.PluginFormProps{
			SectionLabel: c.language.translate("i18n:ui_widget_title"),
			Rows:         []woxwidget.Widget{launcherview.PluginWidgetList(plugin.Widgets, c.language.translate(tipKey), contentWidth, snapshot.palette)},
		}
	}
	if metadata.Notice != nil {
		props.UnsandboxedLabel = c.language.translate("i18n:ui_plugin_privacy_unsandboxed")
	}
	if plugin.IsInstalled && plugin.IsDisable {
		props.DisabledLabel = c.language.translate("i18n:ui_plugin_filter_disabled")
	}
	return props
}

// pluginInstallGuide uses the refreshed plugin's configured routes, including any
// customized keyword retained from an earlier installation.
func (c *pluginSettingsController) pluginInstallGuide(plugin pluginSettingsPlugin) *launcherview.PluginInstallGuideProps {
	tr := c.language.translate
	guide := &launcherview.PluginInstallGuideProps{
		Title: tr("i18n:ui_plugin_install_success"), CloseLabel: tr("i18n:ui_close"),
		ActionLabel: tr("i18n:ui_plugin_native_settings_open"),
		OnAction:    func() { c.openPluginSettings(plugin.ID) },
		OnClose: func() {
			c.installGuideID = ""
			c.settings.invalidateSettingsWindow()
		},
	}
	if plugin.IsDisable || plugin.Setting.Disabled || pluginSuspendedOffline(plugin) {
		return guide
	}
	keyword := primaryPluginTriggerKeyword(plugin.TriggerKeywords)
	switch {
	case keyword != "":
		guide.Keyword = keyword
		guide.Space = tr("i18n:ui_plugin_install_space")
		guide.Hint = tr("i18n:ui_plugin_install_keyword_hint")
		guide.HotkeyLabel = tr("i18n:ui_plugin_set_hotkey")
		guide.OnHotkey = func() {
			c.selectSettingTab("hotkey")
			c.openQueryHotkey(queryHotkeyPrefill{Name: plugin.Name, Query: pluginKeywordQueryText(keyword)})
		}
	case slices.Contains(plugin.TriggerKeywords, "*"):
		if reason := pluginGlobalTriggerInactiveReason(c.language, plugin, plugin.Setting.Settings); reason != "" {
			guide.Hint = reason
			return guide
		}
		keyword = "*"
		guide.Hint = tr("i18n:ui_plugin_install_global_hint")
	case len(plugin.Widgets) > 0:
		guide.Hint = tr("i18n:ui_plugin_widgets_tip")
		guide.ActionLabel = tr("i18n:ui_widget_manage")
		guide.OnAction = c.openWidgetManager
		return guide
	default:
		return guide
	}
	guide.ActionLabel = tr("i18n:ui_plugin_install_try")
	guide.OnAction = func() { c.runPluginKeywordQueryTest(plugin.ID, keyword) }
	return guide
}

// applyPluginScreenshot keeps unavailable previews out of the installed settings form.
// A missing declaration is distinct from a published screenshot that cannot be loaded.
func (c *pluginSettingsController) applyPluginScreenshot(props *launcherview.PluginStoreDetailProps, urls []string, width float32, store bool) {
	var url string
	for _, candidate := range urls {
		if url = strings.TrimSpace(candidate); url != "" {
			break
		}
	}
	if url == "" {
		if store {
			props.ScreenshotPlaceholder = c.language.translate("i18n:ui_plugin_no_screenshots")
		}
		return
	}
	if network.IsOffline() {
		if store {
			props.ScreenshotPlaceholder = c.language.translate("i18n:ui_plugin_offline_paused")
		}
		return
	}

	source := woxImage{ImageType: "url", ImageData: url}
	// Keep the high-resolution decode independent of the aspect ratio used for layout.
	requestSize := int(min(float32(2048), max(float32(512), width*2)))
	background := settingsPalette().Background
	props.Screenshot = c.imageForSurface(source, requestSize, background)
	if props.Screenshot != nil {
		props.OnScreenshot = func() { c.openPreviewImage(source) }
		return
	}
	if c.imageErrorForSurface == nil || c.imageErrorForSurface(source, requestSize, background) == "" {
		props.ScreenshotLoading = true
	} else if store {
		props.ScreenshotPlaceholder = c.language.translate("i18n:ui_preview_image_load_failed")
	}
}

func (c *pluginSettingsController) pluginFilterPanelProps(snapshot settingsSnapshot) *launcherview.CatalogFilterPanelProps {
	plugins := snapshot.plugins
	if !plugins.PluginFilterOpen {
		return nil
	}
	fields := c.pluginFilterFields(plugins.PluginFilters, plugins.PluginsStore)
	return catalogFilterPanelProps(c.settings.settingsNativeWindow(), launcherview.CatalogFilterPanelProps{
		Fields: fields, ResetLabel: c.language.translate("i18n:ui_plugin_filter_reset"), ResetEnabled: plugins.PluginFilters.applied(plugins.PluginsStore),
		Theme: snapshot.palette, OnOpen: c.openPluginFilterChoice, OnReset: c.resetPluginFilters, OnDismiss: c.closePluginFilterPanel,
	})
}

// pluginFilterFields builds the exclusive dropdown rows for the current catalog.
func (c *pluginSettingsController) pluginFilterFields(filters pluginFilterState, store bool) []launcherview.CatalogFilterField {
	fields := make([]launcherview.CatalogFilterField, 0, 5)
	if store {
		fields = append(fields, launcherview.CatalogFilterField{
			ID: "sort", Label: c.language.translate("i18n:ui_plugin_store_sort"), Value: c.pluginFilterChoiceLabel("sort", string(filters.storeSort)),
		}, launcherview.CatalogFilterField{
			ID: "install", Label: c.language.translate("i18n:ui_plugin_filter_install_status"), Value: c.pluginFilterChoiceLabel("install", filters.installStatus),
		})
	} else {
		fields = append(fields,
			launcherview.CatalogFilterField{ID: "enabled", Label: c.language.translate("i18n:ui_plugin_filter_enabled_status"), Value: c.pluginFilterChoiceLabel("enabled", filters.enabledStatus)},
			launcherview.CatalogFilterField{ID: "upgrade", Label: c.language.translate("i18n:ui_plugin_filter_upgrade_status"), Value: c.pluginFilterChoiceLabel("upgrade", filters.upgradeStatus)},
		)
	}
	fields = append(fields,
		launcherview.CatalogFilterField{ID: "type", Label: c.language.translate("i18n:ui_plugin_filter_plugin_type"), Value: c.pluginFilterChoiceLabel("type", filters.pluginType)},
		launcherview.CatalogFilterField{ID: "runtime", Label: c.language.translate("i18n:ui_plugin_filter_runtime"), Value: c.pluginFilterChoiceLabel("runtime", filters.runtime)},
		launcherview.CatalogFilterField{ID: "widgets", Label: c.language.translate("i18n:ui_plugin_filter_widgets"), Value: c.pluginFilterChoiceLabel("widgets", filters.widgets)},
	)
	return fields
}

// pluginFilterChoiceItem adapts one catalog filter dropdown to the shared settings picker.
func (c *pluginSettingsController) pluginFilterChoiceItem(id string) settingItem {
	filters := c.Filters()
	var value string
	var title string
	switch id {
	case "enabled":
		title, value = c.language.translate("i18n:ui_plugin_filter_enabled_status"), filters.enabledStatus
	case "upgrade":
		title, value = c.language.translate("i18n:ui_plugin_filter_upgrade_status"), filters.upgradeStatus
	case "type":
		title, value = c.language.translate("i18n:ui_plugin_filter_plugin_type"), filters.pluginType
	case "runtime":
		title, value = c.language.translate("i18n:ui_plugin_filter_runtime"), filters.runtime
	case "widgets":
		title, value = c.language.translate("i18n:ui_plugin_filter_widgets"), filters.widgets
	case "sort":
		title, value = c.language.translate("i18n:ui_plugin_store_sort"), string(filters.storeSort)
	case "install":
		title, value = c.language.translate("i18n:ui_plugin_filter_install_status"), filters.installStatus
	default:
		return settingItem{}
	}
	if pluginFilterIsAll(value) {
		value = pluginFilterAll
	}
	return settingItem{key: "plugin-filter-" + id, title: title, value: value, choices: c.pluginFilterChoices(id)}
}

// pluginFilterChoiceLabel returns the visible value for one exclusive filter dropdown.
func (c *pluginSettingsController) pluginFilterChoiceLabel(id, value string) string {
	if pluginFilterIsAll(value) {
		value = pluginFilterAll
	}
	for _, choice := range c.pluginFilterChoices(id) {
		if choice.value == value {
			return choice.label
		}
	}
	return c.language.translate("i18n:ui_all")
}

// pluginFilterChoices lists the exclusive options for one catalog filter dropdown.
func (c *pluginSettingsController) pluginFilterChoices(id string) []settingChoice {
	all := settingChoice{value: pluginFilterAll, label: c.language.translate("i18n:ui_all")}
	switch id {
	case "sort":
		return []settingChoice{{value: pluginFilterAll, label: c.language.translate("i18n:ui_plugin_store_sort_downloads")}, {value: string(woxplugin.StorePluginSortName), label: c.language.translate("i18n:ui_plugin_store_sort_default")}, {value: string(woxplugin.StorePluginSortStars), label: c.language.translate("i18n:ui_plugin_store_sort_stars")}, {value: string(woxplugin.StorePluginSortUpdated), label: c.language.translate("i18n:ui_plugin_store_sort_updated")}}
	case "enabled":
		return []settingChoice{all, {value: pluginFilterEnabled, label: c.language.translate("i18n:ui_plugin_filter_enabled")}, {value: pluginFilterDisabled, label: c.language.translate("i18n:ui_plugin_filter_disabled")}}
	case "upgrade":
		return []settingChoice{all, {value: pluginFilterUpgradable, label: c.language.translate("i18n:ui_plugin_filter_upgradable")}, {value: pluginFilterNotUpgradable, label: c.language.translate("i18n:ui_plugin_filter_not_upgradable")}}
	case "type":
		return []settingChoice{all, {value: pluginFilterSystem, label: c.language.translate("i18n:ui_plugin_filter_system")}, {value: pluginFilterThirdParty, label: c.language.translate("i18n:ui_plugin_filter_third_party")}}
	case "install":
		return []settingChoice{all, {value: pluginFilterInstalled, label: c.language.translate("i18n:ui_plugin_filter_installed")}, {value: pluginFilterUninstalled, label: c.language.translate("i18n:ui_not_installed")}}
	case "widgets":
		return []settingChoice{all, {value: pluginFilterHasWidgets, label: c.language.translate("i18n:ui_plugin_filter_has_widgets")}, {value: pluginFilterNoWidgets, label: c.language.translate("i18n:ui_plugin_filter_no_widgets")}}
	case "runtime":
		choices := []settingChoice{
			all,
			{value: pluginFilterRuntimeWasm, label: c.language.translate("i18n:ui_runtime_name_wasm")},
			{value: pluginFilterRuntimeNodeJS, label: c.language.translate("i18n:ui_runtime_name_nodejs")},
			{value: pluginFilterRuntimePython, label: c.language.translate("i18n:ui_runtime_name_python")},
			{value: pluginFilterRuntimeScript, label: c.language.translate("i18n:ui_runtime_name_script")},
		}
		for _, runtime := range thirdPartyRuntimeFilterValues() {
			choices = append(choices, settingChoice{value: runtime, label: c.localizedRuntimeDisplayName(runtime)})
		}
		// Use the complete installed catalog, independent of search and the
		// enabled/disabled filter. Hosts alone do not imply an import.
		if !c.PluginsStore() {
			start := len(choices)
			seen := make(map[string]bool)
			for i := range c.plugins {
				source := c.plugins[i].source
				if source.ID == "" || seen[source.ID] {
					continue
				}
				seen[source.ID] = true
				choices = append(choices, settingChoice{value: pluginFilterSourcePrefix + source.ID, label: source.Name})
			}
			slices.SortFunc(choices[start:], func(a, b settingChoice) int { return strings.Compare(a.label, b.label) })
		}
		return choices
	default:
		return nil
	}
}

// pluginRuntimeLabel normalizes host runtimes for the detail chip. Wox and Flow
// prefixes keep the two plugin families distinct. Go is omitted because it is
// the native plugin host and the tag adds no useful distinction.
func pluginRuntimeLabel(runtime string) string {
	switch strings.ToLower(strings.TrimSpace(runtime)) {
	case "nodejs":
		return "Wox Node.js"
	case "python":
		return "Wox Python"
	case "script":
		return "Wox Script"
	case "wasm":
		return "Wox WASM"
	case "flowjsonrpc":
		return "Flow JSON-RPC"
	case "flowdotnet":
		return "Flow .NET"
	case "go":
		return ""
	default:
		if source := woxplugin.CompatibilitySourceForRuntime(runtime); source.Name != "" {
			return source.Name
		}
		return runtime
	}
}

// pluginManagementActions shares install, upgrade, and uninstall actions between plugin details.
func (c *pluginSettingsController) pluginManagementActions(snapshot settingsSnapshot, plugin pluginSettingsPlugin) []launcherview.PluginAction {
	plugins := snapshot.plugins
	busy := plugins.PluginOperation != ""
	if !plugin.IsInstalled {
		label := "i18n:ui_plugin_install"
		if plugins.PluginOperation == "install:"+plugin.ID {
			label = "i18n:ui_plugin_installing"
		}
		return []launcherview.PluginAction{{
			ID: "plugin-install", Label: c.language.translate(label), Width: 104,
			Enabled: !busy, Primary: true, OnTap: func() { c.runPluginOperation("install") },
		}}
	}
	actions := make([]launcherview.PluginAction, 0, 3)
	if plugin.IsUpgradable {
		actions = append(actions, launcherview.PluginAction{ID: "plugin-upgrade", Label: pluginOperationButtonLabel(plugins, "upgrade", plugin.ID, c.language.translate("i18n:ui_update")), Width: 104, Enabled: !busy, Primary: true, OnTap: func() { c.runPluginOperation("upgrade") }})
	}
	if !plugin.IsSystem {
		label := c.language.translate("i18n:ui_plugin_uninstall")
		if plugins.PluginUninstallArmed == plugin.ID {
			label = c.language.translate("i18n:ui_cloud_sync_confirm") + " " + label
		}
		actions = append(actions, launcherview.PluginAction{ID: "plugin-uninstall", Label: pluginOperationButtonLabel(plugins, "uninstall", plugin.ID, label), Width: 124, Enabled: !busy, OnTap: func() { c.runPluginOperation("uninstall") }})
	}
	if plugin.IsDisable {
		actions = append(actions, launcherview.PluginAction{ID: "plugin-enable", Label: pluginOperationButtonLabel(plugins, "enable", plugin.ID, c.language.translate("i18n:ui_plugin_enable")), Width: 96, Enabled: !busy, OnTap: func() { c.runPluginOperation("enable") }})
	} else {
		actions = append(actions, launcherview.PluginAction{ID: "plugin-disable", Label: pluginOperationButtonLabel(plugins, "disable", plugin.ID, c.language.translate("i18n:ui_plugin_disable")), Width: 96, Enabled: !busy, OnTap: func() { c.runPluginOperation("disable") }})
	}
	if !plugin.IsSystem && strings.TrimSpace(plugin.PluginDirectory) != "" {
		label := c.language.translate("i18n:ui_plugin_open_directory")
		width := float32(132)
		if woxplugin.IsSingleFilePluginDirectory(plugin.PluginDirectory) {
			label = c.language.translate("i18n:ui_plugin_locate_file")
			width = 160
		}
		actions = append(actions, launcherview.PluginAction{
			ID: "plugin-directory", Label: label, Width: width, Enabled: !busy, OnTap: c.openSelectedPluginDirectory,
		})
	}
	if network.IsOffline() && !plugin.IsSystem {
		suspended := pluginSuspendedOffline(plugin)
		for index := range actions {
			id := actions[index].ID
			if id == "plugin-upgrade" || (suspended && (id == "plugin-enable" || id == "plugin-disable")) {
				actions[index].Enabled = false
				actions[index].Label = c.language.translate("i18n:ui_plugin_offline_paused")
				actions[index].OnTap = nil
			}
		}
	}

	return actions
}

// pluginMetadataActions exposes the browser action without platform-specific widgets.
func (c *pluginSettingsController) pluginMetadataActions(snapshot settingsSnapshot, plugin pluginSettingsPlugin, imageScale float32) []launcherview.PluginAction {
	actions := make([]launcherview.PluginAction, 0, 1)
	if strings.TrimSpace(plugin.Website) != "" {
		iconTint := snapshot.palette.Text
		label, iconName := c.pluginWebsiteLabelAndIcon(plugin)
		actions = append(actions, launcherview.PluginAction{
			ID: "plugin-website", Label: label, Icon: c.imageForTint(settingControlIconSource(iconName), &iconTint, physicalImageSize(14, imageScale)),
			Width: 88, Enabled: true, OnTap: c.openSelectedPluginWebsite,
		})
	}
	return actions
}

func (c *pluginSettingsController) pluginWebsiteLabelAndIcon(plugin pluginSettingsPlugin) (label, iconName string) {
	if _, ok := plugin.guidePath(); ok {
		return c.language.translate("i18n:ui_about_docs"), "documentation"
	}
	return c.language.translate("i18n:ui_plugin_website"), "external"
}

func pluginOperationButtonLabel(plugins pluginSettingsSnapshot, kind, pluginID, idle string) string {
	if plugins.PluginOperation == kind+":"+pluginID {
		return idle + "…"
	}
	return idle
}
