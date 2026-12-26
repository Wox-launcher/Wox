package launcher

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

const (
	actionRowHeight = launcherview.ActionRowHeight
)

type actionPanelSource uint8

const (
	actionPanelSourceResult actionPanelSource = iota
	actionPanelSourceToolbar
	actionPanelSourceLocal
	actionPanelSourceWidget
)

// actionPanelPurpose is which list the shared panel is showing. It is not the
// per-entry execution source (actionPanelSource).
type actionPanelPurpose uint8

const (
	actionPanelPurposeResult actionPanelPurpose = iota
	actionPanelPurposeAbout
	actionPanelPurposeToolbar
	actionPanelPurposeWidget
)

const (
	localActionRequirementConfigureID = requirementFormID + "-configure"
	localActionRequirementSaveID      = requirementFormID + "-save"
	localActionConflictEditID         = triggerConflictFormID + "-edit"
	localActionConflictSaveID         = triggerConflictFormID + "-save"
	localActionWebViewReloadID        = "webview-reload"
	localActionWebViewGoBackID        = "webview-go-back"
	localActionWebViewGoForwardID     = "webview-go-forward"
	localActionWebViewOpenInBrowserID = "webview-open-in-browser"
	localActionWebViewHidePageID      = "webview-hide-page"
	localActionWebViewClosePageID     = "webview-close-page"
	localActionWebViewOpenDevToolsID  = "webview-open-dev-tools"
)

// actionPanelEntry keeps the unified picker presentation tied to its original execution target.
type actionPanelEntry struct {
	Key                  string
	ID                   string
	Name                 string
	ToolbarTitle         string
	SearchAliases        []string
	Icon                 woxImage
	Hotkey               string
	PanelHotkeys         []string
	Tail                 string
	TailIcon             woxImage
	IsDefault            bool
	Disabled             bool
	ShowInToolbar        bool
	Source               actionPanelSource
	ResultIndex          int
	ActionIndex          int
	WidgetInstanceID     string
	WidgetActionID       string
	WidgetCommand        widgetCommand
	ToolbarMessageID     string
	ToolbarMessageAction toolbarMessageAction
	IsInjectedAction     bool
	IsSystemAction       bool
	IsGroupHeader        bool
	Inline               bool
}

// A panel row can represent several item shortcuts. Keep the footer and closed-panel routing on Hotkey.
func (entry actionPanelEntry) panelHotkey() string {
	if len(entry.PanelHotkeys) > 0 {
		return entry.PanelHotkeys[0]
	}
	return entry.Hotkey
}

func actionPanelBaseHeightForPalette(palette uiPalette) float32 {
	return launcherview.ActionPanelBaseHeight(palette.actionPadding)
}

// webViewLocalActionPanelEntries exposes preview-owned browser commands without adding them to plugin results.
func webViewLocalActionPanelEntries(results []queryResult, selected int, goos string, hidePage bool) []actionPanelEntry {
	if (goos != "darwin" && goos != "windows") || selected < 0 || selected >= len(results) || results[selected].IsGroup || results[selected].Preview.PreviewType != "webview" {
		return nil
	}
	entries := []actionPanelEntry{
		{
			Key: "local:webview:reload", ID: localActionWebViewReloadID, Name: "i18n:ui_action_webview_refresh",
			Icon: fromCoreImage(icons.Get(icons.ActionUpdate)), Hotkey: primaryHotkey("r"), Source: actionPanelSourceLocal,
		},
		{
			Key: "local:webview:go-back", ID: localActionWebViewGoBackID, Name: "i18n:ui_action_webview_go_back",
			Icon: fromCoreImage(icons.Get(icons.ActionMoveLeft)), Hotkey: primaryHotkey("["), Source: actionPanelSourceLocal,
		},
		{
			Key: "local:webview:go-forward", ID: localActionWebViewGoForwardID, Name: "i18n:ui_action_webview_go_forward",
			Icon: fromCoreImage(icons.Get(icons.ActionMoveRight)), Hotkey: primaryHotkey("]"), Source: actionPanelSourceLocal,
		},
		{
			Key: "local:webview:open-in-browser", ID: localActionWebViewOpenInBrowserID, Name: "i18n:ui_action_webview_open_in_browser",
			Icon: fromCoreImage(icons.Get(icons.ActionOpen)), Hotkey: primaryHotkey("o"), Source: actionPanelSourceLocal,
		},
	}
	if hidePage {
		entries = append(entries, actionPanelEntry{
			Key: "local:webview:hide-page", ID: localActionWebViewHidePageID, Name: "i18n:ui_action_webview_hide_page",
			Icon: fromCoreImage(icons.Get(icons.ActionHide)), Hotkey: primaryHotkey("h"), Source: actionPanelSourceLocal,
		})
	}
	return append(entries,
		actionPanelEntry{
			Key: "local:webview:close-page", ID: localActionWebViewClosePageID, Name: "i18n:ui_action_webview_close_page",
			Icon: fromCoreImage(icons.Get(icons.ActionTerminate)), Hotkey: primaryHotkey("w"), Source: actionPanelSourceLocal,
		},
		actionPanelEntry{
			Key: "local:webview:open-dev-tools", ID: localActionWebViewOpenDevToolsID, Name: "i18n:ui_action_webview_open_inspector",
			Icon: fromCoreImage(icons.Get(icons.ActionCode)), Source: actionPanelSourceLocal,
		},
	)
}

// toolbarActionEntries selects the shortcut chips shown on the launcher footer.
func toolbarActionEntries(entries []actionPanelEntry, toolbarMessageVisible bool) []actionPanelEntry {
	sources := []actionPanelSource{actionPanelSourceLocal, actionPanelSourceResult, actionPanelSourceWidget}
	if toolbarMessageVisible {
		sources = []actionPanelSource{actionPanelSourceResult, actionPanelSourceWidget, actionPanelSourceLocal, actionPanelSourceToolbar}
	}
	return toolbarActionEntriesBySources(entries, sources)
}

// toolbarActionEntriesBySources keeps shortcut chips from the requested sources in that order.
func toolbarActionEntriesBySources(entries []actionPanelEntry, sources []actionPanelSource) []actionPanelEntry {
	ordered := make([]actionPanelEntry, 0, len(entries))
	for _, source := range sources {
		for _, entry := range entries {
			if entry.Source == source && (entry.ShowInToolbar || toolbarPinnedAction(entry)) {
				if title := strings.TrimSpace(entry.ToolbarTitle); title != "" {
					entry.Name = title
				}
				ordered = append(ordered, entry)
			}
		}
	}
	return ordered
}

// toolbarPinnedAction keeps default Enter on the footer while a status message is visible.
func toolbarPinnedAction(entry actionPanelEntry) bool {
	return entry.IsDefault || isBareEnterHotkey(entry.Hotkey)
}

func isBareEnterHotkey(hotkey string) bool {
	key := normalizeToolbarHotkey(hotkey)
	return key == "enter" || key == "return"
}

// The footer shortcut and the panel both resolve actions against the current selection.
func (a *actionPanelController) currentActionPanelEntries() []actionPanelEntry {
	if a.actionPanelPurpose == actionPanelPurposeAbout {
		return aboutMenuEntries(a.runningVersion())
	}
	if a.actionPanelPurpose == actionPanelPurposeToolbar {
		return a.toolbarActionPanelEntries()
	}
	_, entries := a.selectionActionPanelEntries()
	return entries
}

// launcherActionEntries gives the toolbar, action panel and default activation the
// same command without changing the plugin's original settings action or its index.
func (a *App) launcherActionEntries(results []queryResult, selected int, message *toolbarMessage) []actionPanelEntry {
	entries := unifiedActionPanelEntriesWithHide(results, selected, message, a.webView.canHideWebViewPage())
	kind := a.selectedQueryForm(results, selected)
	if kind == "" {
		return entries
	}
	for i := range entries {
		entry := &entries[i]
		if entry.Source == actionPanelSourceResult {
			entry.IsDefault = false
			entry.ShowInToolbar = false
			if isBareEnterHotkey(entry.Hotkey) {
				entry.Hotkey = ""
			}
		}
	}
	primary := a.queryFormPrimaryAction(kind)
	primary.Key = "local:" + primary.ID
	primary.Source, primary.IsDefault = actionPanelSourceLocal, true
	return slices.Insert(entries, 0, primary)
}

// Enter edits from the query, then submits single-line fields. Multiline controls keep Enter.
func (a *App) queryFormPrimaryAction(kind plugin.WoxPreviewType) actionPanelEntry {
	primary := actionPanelEntry{Hotkey: "enter"}
	var saving bool
	if kind == plugin.WoxPreviewTypeQueryRequirementSettings {
		form := a.requirements.requirementForm
		if !form.active && !form.saving {
			primary.ID, primary.Name = localActionRequirementConfigureID, form.title
			primary.Icon = fromCoreImage(icons.Get(icons.ActionEdit))
			return primary
		}
		primary.ID, saving = localActionRequirementSaveID, form.saving
		if !form.singleLineFieldFocused() {
			primary.Hotkey = primaryHotkey("enter")
		}
	} else {
		form := a.conflicts.triggerConflict
		if !form.active && !form.saving {
			primary.ID, primary.Name = localActionConflictEditID, "i18n:plugin_manager_trigger_keyword_conflict_edit_keywords"
			primary.Icon = fromCoreImage(icons.Get(icons.ActionEdit))
			return primary
		}
		primary.ID, saving = localActionConflictSaveID, form.saving
		primary.Disabled = !form.validation.canSave()
	}
	primary.Name = "i18n:plugin_query_requirement_settings_save"
	primary.Icon = fromCoreImage(icons.Get(icons.ActionSave))
	if saving {
		primary.Name, primary.Hotkey, primary.Disabled = "i18n:ui_saving", "", true
	}
	return primary
}

// resultActionPanelEntries is the right-hand Action Panel list, independent of About Menu.
func (a *App) resultActionPanelEntries() []actionPanelEntry {
	entries := a.launcherActionEntries(a.resultList.results, a.resultList.selected, a.toolbar.toolbarMsg)
	entries = slices.DeleteFunc(entries, func(entry actionPanelEntry) bool { return entry.Source == actionPanelSourceToolbar })
	if a.toolbar.effectiveToolbarMessage() != nil && a.toolbar.messageTruncated {
		for index := range entries {
			if toolbarPanelShortcutMatches(entries[index].Hotkey) {
				entries[index].Hotkey = ""
			}
		}
	}
	return entries
}

// toolbarPanelShortcutMatches recognizes aliases such as ctrl and control.
func toolbarPanelShortcutMatches(value string) bool {
	candidate, ok := woxui.ParseHotkey(value)
	if !ok {
		return false
	}
	reserved, ok := woxui.ParseHotkey(primaryHotkey("t"))
	return ok && candidate == reserved
}

// toolbarActionPanelEntries keeps message operations separate from result actions.
func (a *App) toolbarActionPanelEntries() []actionPanelEntry {
	message := a.toolbar.effectiveToolbarMessage()
	if message == nil || (len(message.Actions) == 0 && !a.toolbar.messageTruncated && !(a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar)) {
		return nil
	}
	entries := unifiedActionPanelEntries(nil, -1, message)
	entries = append(entries, actionPanelEntry{Key: "toolbar:copy-message", ID: "toolbar-copy-message", Name: "i18n:ui_ai_chat_copy_message", Icon: fromCoreImage(icons.Get(icons.ActionCopy)), Source: actionPanelSourceLocal})
	showFull := a.toolbar.messageTruncated
	if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
		showFull = a.actions.toolbarPanelHasFullMessage
	}
	if showFull {
		entries = append(entries, actionPanelEntry{Key: "toolbar:show-message", ID: "toolbar-show-message", Name: "i18n:ui_toolbar_show_full_message", Icon: fromCoreImage(icons.Get(icons.ActionOpen)), Source: actionPanelSourceLocal})
	}
	return entries
}

// toggleToolbarPanel opens the message's own action list.
func (a *App) toggleToolbarPanel() {
	if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
		a.actions.hideActionPanel()
		return
	}
	if message := a.toolbar.effectiveToolbarMessage(); message == nil || (len(message.Actions) == 0 && !a.toolbar.messageTruncated) {
		return
	}
	a.actions.toolbarPanelHasFullMessage = a.toolbar.messageTruncated
	a.actions.openActionPanel(actionPanelPurposeToolbar)
}

// unifiedActionPanelEntries mirrors Flutter's local-and-toolbar-before-plugin ordering and hotkey conflict handling.
func unifiedActionPanelEntries(results []queryResult, selected int, message *toolbarMessage) []actionPanelEntry {
	return unifiedActionPanelEntriesWithHide(results, selected, message, false)
}

// unifiedActionPanelEntriesWithHide builds the picker and optionally includes Hide Webpage.
func unifiedActionPanelEntriesWithHide(results []queryResult, selected int, message *toolbarMessage, hidePage bool) []actionPanelEntry {
	localEntries := webViewLocalActionPanelEntries(results, selected, runtime.GOOS, hidePage)
	toolbarCount := 0
	if message != nil {
		toolbarCount = len(message.Actions)
	}
	resultCount := 0
	if selected >= 0 && selected < len(results) && !results[selected].IsGroup {
		resultCount = len(results[selected].Actions)
	}
	entries := make([]actionPanelEntry, 0, len(localEntries)+toolbarCount+resultCount)
	entries = append(entries, localEntries...)
	reservedHotkeys := make(map[string]struct{}, len(localEntries)+toolbarCount)
	for _, action := range localEntries {
		reservedHotkeys[normalizeToolbarHotkey(action.Hotkey)] = struct{}{}
	}
	if message != nil {
		for index, action := range message.Actions {
			hotkey := action.Hotkey
			if len(message.Actions) > 0 && toolbarPanelShortcutMatches(hotkey) {
				hotkey = ""
			}
			entries = append(entries, actionPanelEntry{
				Key: fmt.Sprintf("toolbar:%s:%s:%d", message.ID, action.ID, index), ID: fmt.Sprintf("toolbar-%s-%d", action.ID, index),
				Name: action.Name, Icon: action.Icon, Hotkey: hotkey, IsDefault: action.IsDefault, Source: actionPanelSourceToolbar,
				// Keep system recovery actions with their status message.
				ShowInToolbar: !message.System || action.ShowInToolbar, ToolbarMessageID: message.ID, ToolbarMessageAction: action,
			})
			if hotkey := normalizeToolbarHotkey(action.Hotkey); hotkey != "" {
				reservedHotkeys[hotkey] = struct{}{}
			}
		}
	}
	if selected < 0 || selected >= len(results) || results[selected].IsGroup {
		return entries
	}
	result := results[selected]
	var pluginActions, injectedActions, systemActions []int
	for index, action := range result.Actions {
		if action.IsSystemAction {
			systemActions = append(systemActions, index)
		} else if action.IsInjectedAction {
			injectedActions = append(injectedActions, index)
		} else {
			pluginActions = append(pluginActions, index)
		}
	}
	appendResultAction := func(index int) {
		action := result.Actions[index]
		hotkey := action.Hotkey
		if _, conflicted := reservedHotkeys[normalizeToolbarHotkey(hotkey)]; (conflicted && strings.TrimSpace(hotkey) != "") || (toolbarCount > 0 && toolbarPanelShortcutMatches(hotkey)) {
			hotkey = ""
		}
		entries = append(entries, actionPanelEntry{
			Key: fmt.Sprintf("result:%s:%s:%d", result.ID, action.ID, index), ID: fmt.Sprintf("result-%s-%d", action.ID, index),
			Name: action.Name, SearchAliases: action.SearchAliases, Icon: action.Icon, Tail: action.Tail, TailIcon: action.TailIcon, Hotkey: hotkey, IsDefault: action.IsDefault, Source: actionPanelSourceResult,
			ResultIndex: selected, ActionIndex: index, IsInjectedAction: action.IsInjectedAction, IsSystemAction: action.IsSystemAction, ShowInToolbar: action.ShowInToolbar,
		})
	}
	for _, index := range pluginActions {
		appendResultAction(index)
	}
	for _, index := range injectedActions {
		appendResultAction(index)
	}
	for _, index := range systemActions {
		appendResultAction(index)
	}
	return entries
}

// actionPanelDisplayItems keeps plugin and local/toolbar actions above system actions
// and separates their sources only when browsing without a search filter.
func actionPanelDisplayItems(entries []actionPanelEntry, indices []int, searching bool, makeItem func(int, actionPanelEntry) launcherview.ActionItem) []launcherview.ActionItem {
	hasNative, hasPrimary, hasSystem := false, false, false
	groups := actionPanelGroupIndices(entries)
	for _, index := range indices {
		if index < 0 || index >= len(entries) {
			continue
		}
		if entries[index].IsGroupHeader {
			continue
		}
		if entries[index].IsSystemAction {
			hasSystem = true
		} else {
			hasPrimary = true
			if !entries[index].IsInjectedAction {
				hasNative = true
			}
		}
	}
	items := make([]launcherview.ActionItem, 0, len(indices)+2)
	insertedPluginDivider := false
	insertedDivider := false
	lastHeader := -1
	for _, index := range indices {
		if index < 0 || index >= len(entries) {
			continue
		}
		entry := entries[index]
		if entry.IsGroupHeader {
			continue
		}
		if headerIndex := groups[index]; headerIndex >= 0 && headerIndex != lastHeader {
			items = append(items, actionPanelGroupHeaderItem(entries[headerIndex], headerIndex, makeItem))
			lastHeader = headerIndex
		}
		if !searching && hasNative && entry.IsInjectedAction && !insertedPluginDivider {
			items = append(items, launcherview.ActionItem{Kind: launcherview.ActionItemKindSeparator})
			insertedPluginDivider = true
		}
		if !searching && hasPrimary && hasSystem && entry.IsSystemAction && !insertedDivider {
			items = append(items, launcherview.ActionItem{Kind: launcherview.ActionItemKindSeparator})
			insertedDivider = true
		}
		item := launcherview.ActionItem{Index: index, ID: entry.ID}
		if makeItem != nil {
			item = makeItem(index, entry)
		}
		if entry.Inline && !searching {
			item.Kind = launcherview.ActionItemKindInline
		}
		items = append(items, item)
	}
	return items
}

// actionPanelGroupIndices associates each action with its preceding section header.
func actionPanelGroupIndices(entries []actionPanelEntry) []int {
	groups := make([]int, len(entries))
	header := -1
	for index, entry := range entries {
		if entry.IsGroupHeader {
			header = index
		}
		groups[index] = header
	}
	return groups
}

// actionPanelGroupHeaderItem is chrome only: it is never selected or executed.
func actionPanelGroupHeaderItem(entry actionPanelEntry, index int, makeItem func(int, actionPanelEntry) launcherview.ActionItem) launcherview.ActionItem {
	item := launcherview.ActionItem{Kind: launcherview.ActionItemKindGroupHeader, ID: entry.ID, Index: -1}
	if makeItem != nil {
		item.Label = makeItem(index, entry).Label
	}
	return item
}

// actionPanelIcons tints only monochrome verb SVGs (and local white masks) so
// they follow the row label. Brand and plugin SVGs stay as authored; a source-in
// tint would flatten their filled shapes into a solid blob.
func (a *App) actionPanelIcons(action actionPanelEntry, palette uiPalette, iconSize int) (*woxui.Image, *woxui.Image) {
	baseKey := imageKey(action.Icon)
	resolve := func(tint *woxui.Color) *woxui.Image {
		return a.imageStore.imageForTintAppearanceWithBaseKey(action.Icon, baseKey, tint, iconSize, iconSize, a.appearance.palette.isDark(), nil, false)
	}
	if action.Source == actionPanelSourceLocal || a.imageStore.cachedSVGUsesThemeIconColor(action.Icon, baseKey) {
		return resolve(&palette.actionText), resolve(&palette.actionSelectedText)
	}
	icon := resolve(nil)
	return icon, icon
}

// actionPanelVisibleListHeight sizes the scroll list from filtered entries, including a visible group divider.
func actionPanelVisibleListHeight(entries []actionPanelEntry, indices []int) float32 {
	return launcherview.ActionPanelListHeight(actionPanelDisplayItems(entries, indices, false, nil))
}

// actionPanelUnfilteredIndices reserves window height for the full action list
// so typing in the filter cannot shrink the launcher and move the search box.
func actionPanelUnfilteredIndices(entries []actionPanelEntry) []int {
	indices := make([]int, 0, len(entries))
	for index, entry := range entries {
		if entry.IsGroupHeader || entry.Disabled {
			continue
		}
		indices = append(indices, index)
	}
	return indices
}

// actionPanelFloatingPlacement pins the search box to the toolbar so a shorter
// filtered list, or a group divider appearing, cannot move the filter field.
func actionPanelFloatingPlacement(left, windowHeight, queryHeight, toolbarHeight, panelWidth, panelHeight, bottomOffset float32) (launcherview.LauncherFloatingView, woxui.Rect) {
	return launcherview.LauncherFloatingView{
		Left: left, Bottom: toolbarHeight + bottomOffset, AnchorBottom: true,
	}, woxui.Rect{
		X: left, Y: max(queryHeight+launcherview.ActionPanelTopGap, windowHeight-toolbarHeight-panelHeight-bottomOffset),
		Width: panelWidth, Height: panelHeight,
	}
}

// buildActionPanel resolves action labels and icons before delegating to the pure panel view.
func (a *App) buildActionPanel(snapshot viewSnapshot, windowWidth, windowHeight, queryHeight, toolbarHeight, imageScale float32) (woxwidget.Widget, float32, float32) {
	if len(snapshot.actionEntries) == 0 {
		return nil, 0, 0
	}
	items := actionPanelDisplayItems(snapshot.actionEntries, snapshot.actionIndices, snapshot.actionFilter != "", func(index int, action actionPanelEntry) launcherview.ActionItem {
		iconSize := float32(launcherview.ActionIconSize)
		var paintedIconSize float32
		if snapshot.actionPanelPurpose == actionPanelPurposeAbout && action.Inline {
			iconSize = launcherview.ActionBrandIconSize
			paintedIconSize = iconSize
		}
		icon, selectedIcon := a.actionPanelIcons(action, snapshot.palette, physicalImageSize(int(snapshot.densityMetrics.scaled(iconSize)), imageScale))
		item := launcherview.ActionItem{
			Kind: launcherview.ActionItemKindAction, Index: index, ID: action.ID, Label: a.language.translate(action.Name), Icon: icon, SelectedIcon: selectedIcon, IconSize: paintedIconSize,
			Tail: a.language.translate(action.Tail), TailIcon: a.imageForSize(action.TailIcon, physicalImageSize(int(snapshot.densityMetrics.scaled(launcherview.ActionTailIconSize)), imageScale)),
			HotkeyLabels: formatHotkeyLabels(action.panelHotkey()),
		}
		return item
	})
	filterHint := "i18n:ui_action_panel_search"
	if snapshot.actionPanelPurpose == actionPanelPurposeAbout {
		filterHint = "i18n:ui_about_menu_search"
	}
	return launcherview.ActionsBoundary(launcherview.ActionsProps{
		ResultsRevision: snapshot.resultsRevision, ToolbarRevision: snapshot.toolbarRevision,
		Window: a.window, WindowWidth: windowWidth, WindowHeight: windowHeight, QueryHeight: queryHeight, ToolbarHeight: toolbarHeight, DensityScale: snapshot.densityMetrics.scale,
		Theme: snapshot.palette.componentTheme(), ActionHeader: snapshot.palette.actionHeader,
		ActionQueryText: snapshot.palette.actionQueryText,
		ResultTail:      snapshot.palette.resultTail, SelectedTail: snapshot.palette.selectedTail,
		ActionQueryRadius: snapshot.palette.actionQueryRadius,
		ActionPadding:     snapshot.palette.actionPadding,
		BottomOffset:      launcherview.ActionPanelBottomOffset(snapshot.palette.appPadding.Bottom),
		HeaderLabel:       actionPanelHeaderLabel(snapshot, a.language.translate("i18n:ui_actions"), a.language.translate("i18n:ui_about")), NoMatchesLabel: a.language.translate("i18n:ui_no_matches"),
		Items: items, Selected: snapshot.actionSelected, Filter: snapshot.actionFilter, FilterHint: a.language.translate(filterHint),
		OnSelect: a.actions.selectAction, OnActivate: a.actions.activateSelectedAction,
		OnFilterChanged: a.actions.setActionFilterValue, OnFilterKey: a.actions.onActionKey,
	})
}

func actionPanelHeaderLabel(snapshot viewSnapshot, actionsLabel, aboutLabel string) string {
	if snapshot.actionPanelPurpose == actionPanelPurposeToolbar && snapshot.aboutMenuError != "" {
		return snapshot.aboutMenuError
	}
	if snapshot.actionPanelPurpose == actionPanelPurposeAbout {
		if snapshot.aboutMenuError != "" {
			return snapshot.aboutMenuError
		}
		return aboutLabel
	}
	return actionsLabel
}

func (a *actionPanelController) onActionKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	if a.toolbarPanelAvailable != nil && a.toolbarPanelAvailable() && hotkeyMatches(primaryHotkey("t"), event) {
		if !event.Repeat {
			a.toggleToolbarPanel()
		}
		return true
	}
	if hotkeyMatches(aboutMenuHotkey(), event) {
		if event.Repeat {
			return true
		}
		a.toggleAboutMenu()
		return true
	}
	if hotkeyMatches(a.actionPanelHotkey(), event) {
		if event.Repeat {
			return true
		}
		a.toggleActionPanel()
		return true
	}
	open := a.actionPanel
	if !open {
		return false
	}
	if a.navigationBindings != nil {
		switch navigationDirection(a.navigationBindings(), event) {
		case woxui.KeyArrowUp:
			a.moveActionSelection(-1)
			return true
		case woxui.KeyArrowDown:
			a.moveActionSelection(1)
			return true
		}
	}
	if event.Key == woxui.KeyTab {
		return true
	}
	if event.Modifiers == 0 {
		switch event.Key {
		case woxui.KeyEscape:
			a.hideActionPanel()
			return true
		case woxui.KeyArrowUp:
			a.moveActionSelection(-1)
			return true
		case woxui.KeyArrowDown:
			a.moveActionSelection(1)
			return true
		case woxui.KeyArrowLeft, woxui.KeyArrowRight:
			if a.actionPanelPurpose == actionPanelPurposeAbout {
				return a.moveAboutCommunitySelection(event.Key)
			}
		case woxui.KeyEnter:
			a.activateSelectedAction()
			return true
		}
	}
	if event.Modifiers == woxui.KeyModifierControl {
		switch event.Key {
		case woxui.Key("n"):
			a.moveActionSelection(1)
			return true
		case woxui.Key("p"):
			a.moveActionSelection(-1)
			return true
		}
	}

	if !a.actionPanel || a.actionFilter == nil {
		return false
	}
	entries := a.currentActionPanelEntries()
	indices := filteredActionIndices(entries, a.actionFilter.State().Text, a.language.translationSnapshot(), a.usePinYin())
	matches := func(hotkey string) bool { return hotkeyMatches(hotkey, event) }
	for _, index := range indices {
		if matches(entries[index].Hotkey) || slices.ContainsFunc(entries[index].PanelHotkeys, matches) {
			a.actionSelected = index
			a.actionSelectionKey = entries[index].Key
			a.activateSelectedAction()
			return true
		}
	}
	return false
}

// onResultActionHotkey executes a visible action without opening the action panel.
func (a *actionPanelController) onResultActionHotkey(event woxui.KeyEvent) bool {
	if a.actionPanel {
		return false
	}
	if event.Modifiers == 0 {
		switch event.Key {
		case woxui.KeyEscape, woxui.KeyEnter, woxui.KeyArrowUp, woxui.KeyArrowDown, woxui.KeyArrowLeft, woxui.KeyArrowRight, woxui.KeyTab, woxui.KeyHome, woxui.KeyEnd:
			return false
		}
	}
	entry, matched := actionPanelEntryForHotkey(a.currentActionPanelEntries(), event)
	if !matched {
		return false
	}
	a.activateActionPanelEntry(entry)
	return true
}

// actionPanelEntryForHotkey resolves launcher-wide actions in their displayed priority order.
func actionPanelEntryForHotkey(entries []actionPanelEntry, event woxui.KeyEvent) (actionPanelEntry, bool) {
	for _, entry := range entries {
		if hotkeyMatches(entry.Hotkey, event) {
			return entry, true
		}
	}
	return actionPanelEntry{}, false
}

func (a *actionPanelController) toggleActionPanel() {
	purpose, entries := a.selectionActionPanelEntries()
	if a.actionPanel && a.actionPanelPurpose == purpose {
		a.hideActionPanel()
		return
	}
	if len(entries) > 0 {
		a.openActionPanel(purpose)
	}
}

// openActionPanel switches the shared panel to one purpose and clears retained filter state.
func (a *actionPanelController) openActionPanel(purpose actionPanelPurpose) {
	a.beforeOpen()
	if purpose == actionPanelPurposeResult && a.restoreSelectedDeferredResult != nil {
		a.restoreSelectedDeferredResult()
	}
	a.actionPanel = true
	a.actionPanelPurpose = purpose
	if purpose != actionPanelPurposeToolbar {
		a.toolbarPanelHasFullMessage = false
	}
	a.aboutMenuError = ""
	a.actionSelected = -1
	a.actionSelectionKey = ""
	a.actionFilter = woxui.NewTextEditor("")
	a.normalizeActionSelectionLocked()
	if a.onPanelVisibilityChanged != nil {
		a.onPanelVisibilityChanged(true)
	}
	if a.window() != nil {
		_ = a.applyWindowBounds()
		_ = a.window().Invalidate()
	}
}

// openResultActionPanel selects the pointer target before opening its actions.
func (a *App) openResultActionPanel(index int) {
	a.selectResult(index)
	if !a.actions.actionPanel {
		a.actions.toggleActionPanel()
	}
}

// hideActionPanel clears filter state and returns keyboard ownership to the query editor.
func (a *actionPanelController) hideActionPanel() bool {
	changed := a.resetActionPanelLocked()
	if !changed {
		return false
	}
	a.dismissAboutMenuTooltip()
	if a.window() != nil {
		_ = a.applyWindowBounds()
		_ = a.window().Invalidate()
	}
	a.restoreQueryTextInput()
	return true
}

func (a *actionPanelController) resetActionPanelLocked() bool {
	if !a.actionPanel {
		return false
	}
	a.clearActionPanelStateLocked()
	return true
}

// clearActionPanelStateLocked drops both the open flag and the panel purpose.
func (a *actionPanelController) clearActionPanelStateLocked() {
	wasOpen := a.actionPanel
	a.actionPanel = false
	a.actionPanelPurpose = actionPanelPurposeResult
	a.toolbarPanelHasFullMessage = false
	a.aboutMenuError = ""
	a.actionSelected = 0
	a.actionSelectionKey = ""
	a.actionFilter = nil
	if wasOpen && a.onPanelVisibilityChanged != nil {
		a.onPanelVisibilityChanged(false)
	}
}

// shouldSyncActionPanelWithResults limits result reconciliation to the result panel.
func (a *actionPanelController) shouldSyncActionPanelWithResults() bool {
	return a.actionPanel && a.actionPanelPurpose == actionPanelPurposeResult
}

func (a *actionPanelController) moveActionSelection(delta int) {
	if !a.actionPanel || a.actionFilter == nil {
		return
	}
	entries := a.currentActionPanelEntries()
	indices := filteredActionIndices(entries, a.actionFilter.State().Text, a.language.translationSnapshot(), a.usePinYin())
	a.moveWithinActions(entries, indices, delta)
}

// Both the full menu and a horizontal row wrap in their displayed order.
func (a *actionPanelController) moveWithinActions(entries []actionPanelEntry, indices []int, delta int) {
	if len(indices) == 0 {
		return
	}
	position := max(0, slices.Index(indices, a.actionSelected))
	position = (position + delta + len(indices)) % len(indices)
	a.actionSelected = indices[position]
	a.actionSelectionKey = entries[a.actionSelected].Key
	a.invalidateActionPanel()
}

func (a *actionPanelController) onActionTextInput(_ woxui.TextInputEvent) bool {
	open := a.actionPanel
	return open
}

func (a *actionPanelController) setActionFilterValue(value string) {
	if a.actionPanel && a.actionFilter != nil {
		actionFilterChanged := a.actionFilter.State().Text != value
		a.actionFilter.SetText(value, false)
		if actionFilterChanged {
			hadSelection := a.actionSelected >= 0
			a.selectFirstFilteredActionLocked()
			// The footer gains or loses Select only when the filter crosses zero matches.
			if hadSelection != (a.actionSelected >= 0) && !a.host().InvalidateKey(launcherview.LauncherToolbarActionsKey) {
				a.host().InvalidateKey(launcherview.LauncherToolbarShieldID)
			}
		}
	}
	// Window height is based on unfiltered actions; only the floating panel changes size.
	a.invalidateActionPanel()
}

// invalidateActionPanel covers both panel sizes when filtering changes its height.
func (a *actionPanelController) invalidateActionPanel() {
	if a.host() != nil && a.host().InvalidateKey("action-panel-surface") {
		return
	}
	if a.window() != nil {
		_ = a.window().Invalidate()
	}
}

// normalizeActionSelectionLocked preserves the same unified action across live result and toolbar refreshes.
func (a *actionPanelController) normalizeActionSelectionLocked() {
	if !a.actionPanel || a.actionFilter == nil {
		return
	}
	entries := a.currentActionPanelEntries()
	indices := filteredActionIndices(entries, a.actionFilter.State().Text, a.language.translationSnapshot(), a.usePinYin())
	if len(indices) == 0 {
		a.actionSelected = -1
		a.actionSelectionKey = ""
		return
	}
	if a.actionSelectionKey != "" {
		for _, index := range indices {
			if entries[index].Key == a.actionSelectionKey {
				a.actionSelected = index
				return
			}
		}
	}
	for _, index := range indices {
		if entries[index].IsDefault {
			a.actionSelected = index
			a.actionSelectionKey = entries[index].Key
			return
		}
	}
	a.actionSelected = indices[0]
	a.actionSelectionKey = entries[a.actionSelected].Key
}

func (a *actionPanelController) selectFirstFilteredActionLocked() {
	entries := a.currentActionPanelEntries()
	indices := filteredActionIndices(entries, a.actionFilter.State().Text, a.language.translationSnapshot(), a.usePinYin())
	if len(indices) == 0 {
		a.actionSelected = -1
		a.actionSelectionKey = ""
		return
	}
	a.actionSelected = indices[0]
	a.actionSelectionKey = entries[a.actionSelected].Key
}

// filteredActionIndices keeps source order for an empty filter. A nonempty query
// ranks by fuzzy score so a prefix such as Uninstall beats a scattered hit like
// Run as Administrator for "uninsta". Plugin actions stay above system actions
// so the group divider still lands between the two sets.
func filteredActionIndices(actions []actionPanelEntry, query string, translations map[string]string, usePinYin bool) []int {
	query = strings.TrimSpace(query)
	if query == "" {
		return actionPanelUnfilteredIndices(actions)
	}
	type rankedAction struct {
		index  int
		score  int64
		system bool
	}
	matches := make([]rankedAction, 0, len(actions))
	for index, action := range actions {
		if action.IsGroupHeader || action.Disabled {
			continue
		}
		score, matched := actionFilterMatchScore(action, query, translations, usePinYin)
		if matched {
			matches = append(matches, rankedAction{index: index, score: score, system: action.IsSystemAction})
		}
	}
	groups := actionPanelGroupIndices(actions)
	sort.SliceStable(matches, func(left, right int) bool {
		if leftGroup, rightGroup := groups[matches[left].index], groups[matches[right].index]; leftGroup != rightGroup {
			return leftGroup < rightGroup
		}
		if matches[left].system != matches[right].system {
			return !matches[left].system
		}
		if matches[left].score != matches[right].score {
			return matches[left].score > matches[right].score
		}
		return matches[left].index < matches[right].index
	})
	indices := make([]int, len(matches))
	for index, match := range matches {
		indices[index] = match.index
	}
	return indices
}

// Plugin results can supply English aliases; built-in panel entries still carry their translation keys.
func actionFilterMatchScore(action actionPanelEntry, query string, translations map[string]string, usePinYin bool) (int64, bool) {
	best := int64(0)
	matched := false
	consider := func(text string) {
		if text == "" {
			return
		}
		ok, score := util.IsStringMatchScore(text, query, usePinYin)
		if ok && (!matched || score > best) {
			matched = true
			best = score
		}
	}
	label := translateFrom(translations, action.Name)
	consider(label)
	if strings.HasPrefix(action.Name, "i18n:") {
		english := i18n.GetI18nManager().TranslateWoxEnUs(context.Background(), action.Name)
		if english != label && english != action.Name {
			consider(english)
		}
	}
	for _, alias := range action.SearchAliases {
		consider(alias)
	}
	return best, matched
}

func (a *actionPanelController) selectAction(index int) {
	entries := a.currentActionPanelEntries()
	if a.actionPanel && index >= 0 && index < len(entries) {
		a.actionSelected = index
		a.actionSelectionKey = entries[index].Key
	}
	a.invalidateActionPanel()
}

func (a *actionPanelController) activateSelectedAction() {
	entries := a.currentActionPanelEntries()
	selected := a.actionSelected
	if selected < 0 || selected >= len(entries) {
		return
	}
	entry := entries[selected]
	a.activateActionPanelEntry(entry)
}

func (a *App) activateActionPanelEntry(entry actionPanelEntry) {
	if entry.Disabled {
		return
	}
	if entry.Source == actionPanelSourceWidget {
		a.activateWidgetCardAction(entry)
		return
	}
	if entry.Source == actionPanelSourceLocal {
		a.activateLocalActionPanelEntry(entry)
		return
	}
	if entry.Source == actionPanelSourceToolbar {
		a.toolbar.activateToolbarActionForMessage(entry.ToolbarMessageID, entry.ToolbarMessageAction.ID)
		return
	}
	a.activateAction(entry.ResultIndex, entry.ActionIndex)
}

// activateLocalActionPanelEntry dispatches preview-owned actions without crossing the plugin action API.
func (a *App) activateLocalActionPanelEntry(entry actionPanelEntry) {
	if entry.ID == localActionRequirementConfigureID {
		a.actions.hideActionPanel()
		a.requirements.focusFirstRequirementField()
		return
	}
	if entry.ID == localActionRequirementSaveID {
		a.actions.hideActionPanel()
		a.requirements.submitRequirementForm()
		return
	}
	if entry.ID == localActionConflictEditID {
		a.actions.hideActionPanel()
		a.conflicts.focusFirstConflictField()
		return
	}
	if entry.ID == localActionConflictSaveID {
		a.actions.hideActionPanel()
		a.conflicts.submitTriggerConflictPreview()
		return
	}
	if entry.ID == "toolbar-show-message" {
		a.showFullToolbarMessage()
		return
	}
	if entry.ID == "toolbar-copy-message" {
		a.copyToolbarMessage()
		return
	}
	if a.activateAboutMenuEntry(entry) {
		return
	}
	if entry.ID == localActionWebViewClosePageID {
		a.webView.closeWebViewPage()
		return
	}
	if entry.ID == localActionWebViewHidePageID {
		a.webView.hideWebViewPage()
		return
	}
	if a.window == nil {
		return
	}
	var err error
	switch entry.ID {
	case localActionWebViewReloadID:
		err = a.window.WebViewReload()
	case localActionWebViewGoBackID:
		err = a.window.WebViewGoBack()
	case localActionWebViewGoForwardID:
		err = a.window.WebViewGoForward()
	case localActionWebViewOpenInBrowserID:
		a.webView.openWebViewInSystemBrowser()
		return
	case localActionWebViewOpenDevToolsID:
		err = a.window.WebViewOpenDevTools()
	default:
		return
	}
	if err != nil {
		util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("execute local action %s: %v", entry.ID, err))
	}
	a.actions.hideActionPanel()
}

// activateResultActionByID resolves preview-owned controls against the latest result snapshot.
func (a *App) activateResultActionByID(queryID, resultID, actionID string) {
	resultIndex := -1
	actionIndex := -1
	for index, result := range a.resultList.results {
		if result.QueryID != queryID || result.ID != resultID {
			continue
		}
		resultIndex = index
		for candidate, action := range result.Actions {
			if action.ID == actionID {
				actionIndex = candidate
				break
			}
		}
		break
	}
	if resultIndex >= 0 && actionIndex >= 0 {
		a.activateAction(resultIndex, actionIndex)
	}
}

func (a *App) activateAction(resultIndex, actionIndex int) {
	if resultIndex < 0 || resultIndex >= len(a.resultList.results) || actionIndex < 0 || actionIndex >= len(a.resultList.results[resultIndex].Actions) || a.resultList.results[resultIndex].IsGroup {
		return
	}
	result := a.resultList.results[resultIndex]
	action := result.Actions[actionIndex]
	if action.ID == interactive.FocusActionID && result.Preview.PreviewType == plugin.WoxPreviewTypeShell {
		a.actions.hideActionPanel()
		a.openShellPreview(result)
		return
	}
	if action.ID == enterChatModeActionID {
		a.actions.hideActionPanel()
		a.chat.enterChatMode()
		return
	}
	if action.ID == openWebViewPreviewActionID {
		a.actions.hideActionPanel()
		a.webView.enterWebViewPreviewMode(resultIndex, action.ContextData)
		return
	}
	showEpoch := a.showEpoch
	if action.RestoreDefault {
		util.Go(a.lifecycleCtx, "restore selected result action", func() {
			restored, id, err := a.services.ResolveDefaultAction(a.lifecycleCtx, a.sessionID, result.QueryID, result.ID)
			if err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, err.Error())
				return
			}
			_ = a.runOnUI("dispatch restored result", func() {
				if resultIndex >= len(a.resultList.results) || a.resultList.results[resultIndex].ID != result.ID || a.resultList.results[resultIndex].QueryID != result.QueryID {
					return
				}
				row := fromCoreQueryResult(restored)
				row.QueryID = result.QueryID
				for _, candidate := range row.Actions {
					if candidate.ID == id {
						a.dispatchResultAction(row, candidate, showEpoch)
						return
					}
				}
			})
		})
		return
	}
	a.dispatchResultAction(result, action, showEpoch)
}

// restoreSelectedDeferredResult wakes a sleeping MRU plugin when the user opens its Action Panel,
// replacing the static placeholder row with live actions and preview.
func (a *App) restoreSelectedDeferredResult() {
	if a.services == nil || a.resultList.selected < 0 || a.resultList.selected >= len(a.resultList.results) {
		return
	}
	result := a.resultList.results[a.resultList.selected]
	if result.IsGroup || !slices.ContainsFunc(result.Actions, func(action resultAction) bool { return action.RestoreDefault }) {
		return
	}
	ctx := a.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	util.Go(ctx, "restore action panel result", func() {
		restored, _, err := a.services.ResolveDefaultAction(ctx, a.sessionID, result.QueryID, result.ID)
		if err != nil {
			util.GetLogger().Warn(ctx, err.Error())
			return
		}
		_ = a.runOnUI("apply restored action panel result", func() {
			targetIndex := -1
			for index := range a.resultList.results {
				candidate := a.resultList.results[index]
				if candidate.ID == result.ID && candidate.QueryID == result.QueryID && slices.ContainsFunc(candidate.Actions, func(action resultAction) bool { return action.RestoreDefault }) {
					targetIndex = index
					break
				}
			}
			if targetIndex < 0 {
				return
			}
			row := fromCoreQueryResult(restored)
			row.QueryID = result.QueryID
			a.resultList.resultRevision++
			row.Revision = a.resultList.resultRevision
			a.resultList.results[targetIndex] = row
			a.resultList.resultsSectionRevision++
			a.previews.reconcileSelectedPreview()
			if a.actions.shouldSyncActionPanelWithResults() {
				a.actions.normalizeActionSelectionLocked()
			}
			_ = a.applyWindowBounds()
			if a.window != nil {
				_ = a.window.Invalidate()
			}
		})
	})
}

// dispatchResultAction honors the resolved action's form and window visibility policy.
func (a *App) dispatchResultAction(result queryResult, action resultAction, showEpoch woxui.FocusEpoch) {
	if action.Type == "form" {
		a.forms.openFormAction(result, action)
		return
	}
	if action.Type == "local" {
		util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("Go UI local action %q is not implemented yet", action.ID))
		return
	}
	util.Go(a.lifecycleCtx, "execute result action", func() {
		if err := a.services.ExecuteAction(context.Background(), a.sessionID, result.QueryID, result.ID, action.ID); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "execute result action failed: "+diagnostic.ErrorKind(err))
			return
		}
		if err := a.runOnUI("finish result action", func() {
			// An async action can finish after the launcher has been hidden and reopened.
			// Only dismiss the panel and window that initiated the action.
			if a.showEpoch != showEpoch {
				return
			}
			a.actions.hideActionPanel()
			if !action.PreventHideAfterAction {
				if err := a.hideWindow(true); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "hide launcher after action failed: "+diagnostic.ErrorKind(err))
				}
			}
		}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "dispatch result action completion failed: "+diagnostic.ErrorKind(err))
		}
	})
}

// onQueryFocusChanged mirrors Flutter's query-focus notification after panel focus returns.
func (a *App) onQueryFocusChanged(focused bool) {
	if !focused {
		return
	}
	if state := a.chat.chatPreview; state != nil {
		state.active = false
	}
	formVisible := a.forms.form != nil
	if formVisible {
		return
	}
	a.actions.hideActionPanel()
	a.querySession.queryFocusNotifiedInActiveWindow = true
	a.notifyQueryBoxFocus()
}

// notifyQueryBoxFocusOnWindowActivation covers reactivation when Host retains logical query focus.
func (a *App) notifyQueryBoxFocusOnWindowActivation() {
	if !a.visible || a.querySession.queryFocusNotifiedInActiveWindow || a.host == nil || !a.queryCanFocus() || !a.host.HasFocus(launcherview.LauncherQueryInputKey) {
		return
	}
	a.querySession.queryFocusNotifiedInActiveWindow = true
	switchedBeforeFocusAt := a.querySession.switchedInputMethodBeforeFocusAt
	a.querySession.switchedInputMethodBeforeFocusAt = time.Time{}
	if !switchedBeforeFocusAt.IsZero() && time.Since(switchedBeforeFocusAt) < 2*time.Second {
		return
	}
	a.notifyQueryBoxFocus()
}

// notifyQueryBoxFocus sends the core lifecycle event that applies the input-method setting.
func (a *App) notifyQueryBoxFocus() {
	util.Go(a.lifecycleCtx, "notify query box focus", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.services.QueryBoxFocused(ctx, a.sessionID); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "notify query box focus failed: "+diagnostic.ErrorKind(err))
		}
	})
}
