package launcher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wox/common"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

const chatHistorySidebarWidth = float32(240)

// buildChatPreview prepares chat view props while retaining lifecycle and actions in the controller.
func (a *App) buildChatPreview(result queryResult, preview queryPreview, palette uiPalette, width, height, imageScale float32, showHeader bool) woxwidget.Widget {
	snapshot, err := a.chat.chatPreviewSnapshotFor(result, preview)
	if err != nil {
		return previewview.PreviewError(fmt.Sprintf("Invalid chat preview: %v", err), width, height, palette.componentTheme())
	}
	return a.buildChatPreviewFromSnapshot(snapshot, palette, width, height, imageScale, showHeader, true)
}

// buildChatPreviewFromSnapshot mounts one conversation snapshot into the shared chat panes.
func (a *App) buildChatPreviewFromSnapshot(snapshot *chatPreviewSnapshot, palette uiPalette, width, height, imageScale float32, showHeader, showOpenWindow bool) woxwidget.Widget {
	// Each host mounts its own editor and IME target while sharing committed chat data.
	window, onKey := a.window, a.chat.onChatPreviewKey
	if !showOpenWindow {
		window, onKey = a.chatWindow.chatNativeWindow(), a.chat.onDedicatedChatKey
	}
	headerHeight := float32(0)
	if showHeader {
		headerHeight = 52
	}
	var question *previewview.ChatQuestionProps
	if snapshot.question != nil {
		props := a.chatQuestionProps(snapshot, palette, window, onKey)
		question = &props
	}
	var history *previewview.ChatCatalogProps
	if chatHistoryVisible(snapshot.panel, snapshot.sidebarOpen) {
		catalogWidth := min(chatHistorySidebarWidth, width/2)
		// The controller's scroll viewport must exclude the floating panel's outer margin.
		historyHeight := max(float32(0), height-previewview.ChatScaledSize(a.chatDensityScale(), previewview.ChatHistoryFloatingInset)-previewview.ChatHistoryFloatingBottomInset)
		props := a.chatHistoryCatalogProps(snapshot, palette, catalogWidth, historyHeight)
		props.Height = height
		a.configureChatHistorySearch(&props, snapshot, !showOpenWindow, window)
		history = &props
	}
	panel := snapshot.panel
	var header *previewview.ChatHeaderProps
	if showHeader {
		props := a.chatHeaderProps(snapshot, palette, width, headerHeight, true, showOpenWindow)
		header = &props
	}
	body := previewview.ChatConversation(previewview.ChatConversationProps{
		Question: question,
		PrepareMessages: func(width, height float32) previewview.ChatMessagesProps {
			return a.chatMessagesProps(window, snapshot, palette, width, height, imageScale)
		},
		PrepareCatalog: func(width, available float32) *previewview.ChatCatalogProps {
			if !chatOverlayPanel(panel) {
				return nil
			}
			props := a.chatCatalogProps(snapshot, palette, width, available)
			return &props
		},
		ChatPreviewProps: previewview.ChatPreviewProps{
			Width: width, Height: height, Key: snapshot.key, Panel: panel,
			Header:  header,
			Input:   a.chatInputProps(snapshot, palette, 0, 0, window, onKey),
			History: history, OnDismiss: func() { a.chat.toggleChatPanel(panel) },
		}})
	return a.chatProjectOverlay(snapshot, palette, width, height, window, body)
}

// configureChatHistorySearch keeps focus requests scoped to the host showing the sidebar.
func (a *App) configureChatHistorySearch(props *previewview.ChatCatalogProps, snapshot *chatPreviewSnapshot, dedicated bool, window *woxui.Window) {
	props.Search.Window = window
	props.Search.Focused = snapshot.historyFocus && snapshot.historyFocusDedicated == dedicated
	searchKey := props.Search.OnKey
	props.Search.OnKey = func(event woxui.KeyEvent) bool {
		if searchKey(event) {
			return true
		}
		if event.Down && !event.Composing && event.Modifiers == 0 && event.Key == woxui.KeyEscape {
			host := a.host
			if dedicated {
				host = a.chatWindow.chatHost
			}
			if host != nil {
				host.RequestFocus(woxwidget.Key("chat-input-" + snapshot.key))
			}
			return true
		}
		return false
	}
	props.Search.OnFocusChange = func(focused bool) {
		if !focused {
			if state := a.chat.chatPreview; state != nil && state.historyFocus && state.historyFocusDedicated == dedicated {
				state.historyFocus = false
				a.invalidateChatSurfaces()
			}
		}
	}
	clear := props.OnSearchClear
	props.OnSearchClear = func() {
		clear()
		a.chat.focusHistorySearch(dedicated)
	}
}

// chatHeaderProps resolves the current title and available controller actions.
func (a *App) chatHeaderProps(snapshot *chatPreviewSnapshot, palette uiPalette, width, height float32, showExit, showOpenWindow bool) previewview.ChatHeaderProps {
	title := strings.TrimSpace(snapshot.chat.Title)
	if title == "" {
		title = a.language.translate("i18n:ui_ai_chat_new_chat")
	}
	if strings.TrimSpace(title) == "" || title == "i18n:ui_ai_chat_new_chat" {
		title = "New chat"
	}
	hasDebug := len(bytes.TrimSpace(snapshot.chat.DebugTrace)) > 0 && !bytes.Equal(bytes.TrimSpace(snapshot.chat.DebugTrace), []byte("null"))
	exitLabel := a.language.translate("i18n:ui_close")
	if strings.TrimSpace(exitLabel) == "" || exitLabel == "i18n:ui_close" {
		exitLabel = "Close"
	}
	exitLabel += " (Esc)"
	openWindowLabel := a.language.translate("i18n:ui_ai_chat_open_window")
	if strings.TrimSpace(openWindowLabel) == "" || openWindowLabel == "i18n:ui_ai_chat_open_window" {
		openWindowLabel = "Open in dedicated window"
	}
	openWindowLabel += " (" + strings.Join(formatHotkeyLabels(chatOpenWindowHotkey()), "+") + ")"
	historyLabel := a.language.translate("i18n:ui_action_toggle_sidebar")
	// The sidebar toggle advertises the same Ctrl/Cmd+B shortcut Flutter binds to preview fullscreen.
	historyTooltip := historyLabel + " (" + strings.Join(formatHotkeyLabels(primaryHotkey("b")), "+") + ")"
	return previewview.ChatHeaderProps{
		Width: width, Height: height, DensityScale: a.chatDensityScale(), Key: snapshot.key, Title: title,
		ShowDebug:        hasDebug,
		DebugCopiedLabel: a.language.translate("i18n:toolbar_copied"),
		ShowExit:         showExit && launcherChromeHidden(a.show, a.chat.chatFullscreen), ExitLabel: exitLabel,
		ShowOpenWindow: showOpenWindow, OpenWindowLabel: openWindowLabel,
		HistoryLabel: historyLabel, HistoryTooltip: historyTooltip, SidebarOpen: chatHistoryVisible(snapshot.panel, snapshot.sidebarOpen), Theme: palette.componentTheme(),
		OnHistory: func() { a.chat.toggleChatPanel("history") }, OnHistoryHover: a.previews.setPreviewTooltip, OnDebug: func() bool {
			value := formatChatDebugTrace(snapshot.chat.DebugTrace)
			return a.chat.copyChatText(value)
		},
		OnExit: a.closePreviewWindow, OnOpenWindow: a.requestOpenDedicatedChatWindow, OnDrag: func() {
			if err := a.window.StartDragging(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "start chat preview window drag failed: "+diagnostic.ErrorKind(err))
			}
		}, OnExitHover: a.previews.setPreviewTooltip, OnOpenWindowHover: a.previews.setPreviewTooltip,
	}
}

// chatCatalogPanelHeight gives catalogs room without permanently shrinking the message pane.
func chatCatalogPanelHeight(snapshot *chatPreviewSnapshot, available float32) float32 {
	if snapshot == nil || snapshot.panel == "" || snapshot.question != nil {
		return 0
	}
	if snapshot.panel == chatProjectPanel {
		items := chatProjectPaletteItems(snapshot.projects.Projects, snapshot.chat.ProjectID, snapshot.panelQuery, "", snapshot.usePinYin)
		return previewview.ChatPickerHeight(chatCommandContentHeight(items), 1, available)
	}
	if snapshot.panel == chatMentionPanel {
		items := chatMentionPaletteItems(snapshot.mentions, snapshot.panelQuery, snapshot.usePinYin, snapshot.panelFilter)
		contentHeight := chatCommandContentHeight(items)
		if snapshot.panelFilter != chatMentionKindFiles {
			contentHeight += chatMentionStatusHeight(items, snapshot.pluginMentionsLoading, snapshot.pluginMentionsError)
		}
		return previewview.ChatPickerHeight(contentHeight, 1, available)
	}
	if chatOptionsPanel(snapshot.panel) || snapshot.panel == "models" || snapshot.panel == "skills" || snapshot.panel == chatCommandPanel {
		items := chatSnapshotCommandItems(snapshot)
		filter := chatCommandFilter(snapshot.panel, snapshot.panelFilter)
		loadingHeight := chatCommandPaletteLoadingHeight(items, filter, snapshot.modelsLoading, snapshot.skillsLoading)
		return previewview.ChatPickerHeight(chatCommandContentHeight(items)+loadingHeight, 1, available)
	}
	return min(float32(270), max(float32(150), available*0.44))
}

func chatSnapshotCommandItems(snapshot *chatPreviewSnapshot) []chatCommandPaletteItem {
	if chatOptionsPanel(snapshot.panel) {
		return snapshot.optionItems
	}
	filter := chatCommandFilter(snapshot.panel, snapshot.panelFilter)
	if snapshot.panel != chatCommandPanel {
		return chatCommandPaletteItems(snapshot.models, snapshot.skills, snapshot.chat.Model, snapshot.panelQuery, filter, snapshot.preferences)
	}
	return chatSlashPaletteItems(snapshot.models, snapshot.skills, snapshot.chat.Model, snapshot.projects, snapshot.chat.ProjectID, snapshot.projectNoneLabel, snapshot.panelQuery, filter, snapshot.preferences)
}

// chatCatalogProps prepares history, model, and skill rows without constructing widgets.
func (a *App) chatCatalogProps(snapshot *chatPreviewSnapshot, palette uiPalette, width, height float32) previewview.ChatCatalogProps {
	if snapshot.panel == chatProjectPanel {
		return a.chatProjectPickerProps(snapshot, palette, width, height)
	}
	if snapshot.panel == "history" {
		return a.chatHistoryCatalogProps(snapshot, palette, width, height)
	}
	if snapshot.panel == chatMentionPanel {
		return a.chatMentionCatalogProps(snapshot, palette, width, height)
	}
	grouped := snapshot.panel == chatCommandPanel
	scale := a.chatDensityScale()
	filter := chatCommandFilter(snapshot.panel, snapshot.panelFilter)
	commands := chatSnapshotCommandItems(snapshot)
	loadingHeight := chatCommandPaletteLoadingHeight(commands, filter, snapshot.modelsLoading, snapshot.skillsLoading, scale)
	baseContentHeight := chatCommandContentHeight(commands, scale) + loadingHeight
	height = previewview.ChatPickerHeight(baseContentHeight, scale, height)
	viewportHeight := max(float32(0), height-previewview.ChatPickerChromeHeight(scale))
	count := len(commands)
	label := ""
	if snapshot.panel == chatReasoningPanel {
		label = a.language.translate("i18n:plugin_ai_command_thinking_mode")
		if !chatHasThinkingSwitch(snapshot.chat.Model, snapshot.modelDetails) {
			label = a.language.translate("i18n:plugin_ai_command_reasoning_effort")
		}
	} else if snapshot.panel == chatContextPanel {
		label = a.language.translate("i18n:plugin_ai_chat_context")
	} else if snapshot.panel == "models" {
		label = a.language.translate("i18n:ui_ai_chat_select_model_title")
	} else if snapshot.panel == "skills" {
		label = a.language.translate("i18n:ui_ai_skills")
	} else if grouped {
		label = ""
	}
	showModelLoading := chatCommandPaletteShowsGroup(filter, "models") && chatCommandPaletteShowsLoading(commands, "models", snapshot.modelsLoading)
	showSkillLoading := chatCommandPaletteShowsGroup(filter, "skills") && chatCommandPaletteShowsLoading(commands, "skills", snapshot.skillsLoading)
	contentHeight := chatCommandContentHeight(commands, scale)
	contentHeight += loadingHeight
	contentHeight = max(viewportHeight, contentHeight)
	maxOffset := max(float32(0), contentHeight-viewportHeight)
	offset := min(max(float32(0), snapshot.panelScroll), maxOffset)
	if count > 0 && snapshot.panelViewport <= 0 {
		selected := min(max(0, snapshot.panelSelected), count-1)
		rowTop := chatCommandItemOffset(commands, selected, scale)
		if showModelLoading {
			rowTop += previewview.ChatScaledSize(scale, chatCatalogGroupHeaderHeight) + previewview.ChatScaledSize(scale, chatCatalogRowHeight) + previewview.ChatScaledSize(scale, previewview.ChatPickerSectionGap)
		}
		rowBottom := rowTop + previewview.ChatScaledSize(scale, chatCommandItemHeight(commands[selected]))
		if rowTop < offset {
			offset = rowTop
		} else if rowBottom > offset+viewportHeight {
			offset = rowBottom - viewportHeight
		}
	}
	if state := a.chat.chatPreview; state != nil {
		state.panelDensityScale = scale
		state.panelLoadingHeight = loadingHeight
		state.panelLeadingHeight = 0
		if showModelLoading {
			state.panelLeadingHeight = previewview.ChatScaledSize(scale, chatCatalogGroupHeaderHeight) + previewview.ChatScaledSize(scale, chatCatalogRowHeight)
			if count > 0 {
				state.panelLeadingHeight += previewview.ChatScaledSize(scale, previewview.ChatPickerSectionGap)
			}
		}
	}
	a.chat.setChatPanelViewport(viewportHeight)

	items := make([]previewview.ChatCatalogItemProps, 0, count+2)
	if showModelLoading {
		items = append(items, a.chatCatalogLoadingItem(snapshot, "models", true))
	}
	for index, command := range commands {
		sectionLabel := a.language.translate("i18n:ui_ai_skills")
		groupLabel := sectionLabel
		var groupIcon *woxui.Image
		var itemIcon *woxui.Image
		var projectWarning *previewview.ChatProjectWarning
		var features previewview.ChatModelFeatures
		if command.group == chatReasoningPanel {
			sectionLabel = ""
			if command.effortHeader {
				sectionLabel = a.language.translate("i18n:plugin_ai_command_reasoning_effort")
			}
		} else if command.group == chatContextPanel {
			used, limit := chatContextUsage(snapshot)
			sectionLabel = fmt.Sprintf("≈ %d / %d tokens (%d%%)", used, limit, used*100/max(1, limit))
		} else if command.group == "models" {
			details := snapshot.preferences.models[snapshot.models[command.sourceIndex]]
			features = chatModelFeatures(&a.language, details, snapshot.chat.ContextTokens)
			sectionLabel = ""
			if !command.providerOnly {
				sectionLabel = a.language.translate("i18n:ui_ai_chat_models")
			}
			groupLabel = command.subtitle
			if groupLabel == "" {
				groupLabel = a.language.translate("i18n:ui_ai_chat_select_model_title")
			}
			if a.aiSettings != nil {
				for _, provider := range a.aiSettings.ProviderCatalog() {
					if provider.Name == snapshot.models[command.sourceIndex].Provider {
						groupIcon = a.imageForSurface(provider.Icon, 64, palette.background)
						break
					}
				}
			}
		} else if command.group == chatProjectPanel {
			if command.sourceIndex >= 0 {
				projectWarning = a.chatProjectWarning(snapshot, palette, snapshot.projects.Projects[command.sourceIndex].Id)
			}
			sectionLabel = a.language.translate("i18n:plugin_ai_chat_project_section")
			groupLabel = sectionLabel
			itemIcon = a.imageForSurface(fromCoreImage(icons.Get(icons.ControlFolderOpen)), 64, palette.background)
		}
		items = append(items, previewview.ChatCatalogItemProps{
			SelectID: fmt.Sprintf("chat-%s-row-%s-%d", command.group, snapshot.key, index), GroupLabel: groupLabel, GroupIcon: groupIcon,
			SectionLabel: sectionLabel, ModeChoice: command.modeChoice,
			Features: features, ProjectWarning: projectWarning, OnTooltip: a.previews.setPreviewTooltip,
			Picker: true, RowHeight: chatCommandItemHeight(command), Kind: command.group, Title: command.title, Subtitle: command.subtitle, Selected: index == snapshot.panelSelected, Current: command.current, Icon: itemIcon,
			OnSelect: func() {
				if chatOptionsPanel(command.group) {
					a.chat.chooseChatOption(command)
					if state := a.chat.chatPreview; state != nil && state.panel == chatReasoningPanel {
						return
					}
				} else if command.group == "models" {
					a.chat.selectChatModel(command.sourceIndex)
				} else if command.group == chatProjectPanel {
					id := ""
					if command.sourceIndex >= 0 {
						id = snapshot.projects.Projects[command.sourceIndex].Id
					}
					a.chat.chooseChatProject(id)
				} else {
					a.chat.insertChatSkill(command.sourceIndex)
				}
				a.focusChatCatalogComposer(snapshot.key)
			},
		})
	}
	if showSkillLoading {
		items = append(items, a.chatCatalogLoadingItem(snapshot, "skills", true))
	}
	emptyMessage := a.language.translate("i18n:ui_no_data")
	if filter == "models" {
		if snapshot.modelsLoading {
			emptyMessage = a.language.translate("i18n:ui_ai_chat_loading_models")
		} else if snapshot.modelsError != "" {
			emptyMessage = snapshot.modelsError
		}
	} else if filter == "skills" {
		if snapshot.skillsLoading {
			emptyMessage = a.language.translate("i18n:ui_ai_chat_loading_skills")
		} else if snapshot.skillsError != "" {
			emptyMessage = snapshot.skillsError
		}
	} else if grouped {
		emptyMessage = a.language.translate("i18n:ui_no_data")
		if snapshot.modelsLoading || snapshot.skillsLoading {
			emptyMessage = a.language.translate("i18n:ui_ai_chat_loading_models")
		} else if snapshot.modelsError != "" && snapshot.skillsError != "" {
			emptyMessage = snapshot.modelsError + "; " + snapshot.skillsError
		} else if snapshot.modelsError != "" {
			emptyMessage = snapshot.modelsError
		} else if snapshot.skillsError != "" {
			emptyMessage = snapshot.skillsError
		}
	}
	props := previewview.ChatCatalogProps{
		Width: width, Height: height, DensityScale: scale, Key: snapshot.key, Label: label, Items: items, EmptyMessage: emptyMessage,
		Picker: true, Scroll: offset, ContentHeight: contentHeight, Theme: palette.componentTheme(),
		OnScroll: a.chat.scrollChatPanel,
	}
	for i := range props.Items {
		if props.Items[i].Placeholder {
			props.Items[i].RowHeight = chatCatalogRowHeight
			props.Items[i].SectionLabel = props.Items[i].GroupLabel
			props.Items[i].GroupLabel = ""
			if props.Items[i].Kind == "models" {
				props.Items[i].SectionLabel = a.language.translate("i18n:ui_ai_chat_models")
			}
		}
	}
	if chatOptionsPanel(snapshot.panel) {
		props.OnOptionKey = a.chat.chatOptionKey
		return props
	}
	if grouped {
		props.Filters = a.chatCatalogFilters(snapshot)
	} else {
		props.Search = &woxcomponent.TextFieldProps{
			ID: "chat-model-search-" + snapshot.key, Value: snapshot.panelQuery,
			Hint: a.language.translate("i18n:ui_ai_chat_search_models"), Theme: props.Theme.Controls,
			Window: a.chat.chatTextInputWindow(), Focused: true, OnChanged: a.chat.setChatCatalogQuery,
			OnKey: func(event woxui.KeyEvent) bool {
				return previewview.ChatCatalogKey(event, a.chat.moveChatPanelSelection, a.chat.activateChatPanelSelection, a.chat.closeChatPanel)
			},
		}
	}
	return props
}

// chatCatalogFilters gives both token pickers the same category callbacks and focus behavior.
func (a *App) chatCatalogFilters(snapshot *chatPreviewSnapshot) []previewview.ChatCatalogFilter {
	var filters []previewview.ChatCatalogFilter
	for _, category := range chatCatalogCategories(snapshot.panel) {
		filters = append(filters, previewview.ChatCatalogFilter{
			ID: "chat-filter-" + category.id + "-" + snapshot.key, Label: a.language.translate("i18n:" + category.key),
			Selected: snapshot.panelFilter == category.id, OnSelect: func() {
				a.chat.setChatCatalogFilter(category.id)
				a.focusChatCatalogComposer(snapshot.key)
			},
		})
	}
	return filters
}

// focusChatCatalogComposer returns typing to the presenting host after a pointer selection.
func (a *App) focusChatCatalogComposer(key string) {
	host := a.host
	if a.chat.chatTextInputWindow() != a.window {
		host = a.chatWindow.chatHost
	}
	if host != nil {
		host.RequestFocus(woxwidget.Key("chat-input-" + key))
	}
}

func (a *App) chatMentionCatalogProps(snapshot *chatPreviewSnapshot, palette uiPalette, width, height float32) previewview.ChatCatalogProps {
	scale := a.chatDensityScale()
	commands := chatMentionPaletteItems(snapshot.mentions, snapshot.panelQuery, snapshot.usePinYin, snapshot.panelFilter)
	statusHeight := chatMentionStatusHeight(commands, snapshot.pluginMentionsLoading, snapshot.pluginMentionsError, scale)
	if snapshot.panelFilter == chatMentionKindFiles {
		statusHeight = 0
	}
	contentHeight := chatCommandContentHeight(commands, scale) + statusHeight
	height = previewview.ChatPickerHeight(contentHeight, scale, height)
	if state := a.chat.chatPreview; state != nil {
		state.panelLoadingHeight, state.panelLeadingHeight = statusHeight, 0
		state.panelDensityScale = scale
	}
	viewportHeight := max(float32(0), height-previewview.ChatPickerChromeHeight(scale))
	maxOffset := max(float32(0), contentHeight-viewportHeight)
	offset := min(max(float32(0), snapshot.panelScroll), maxOffset)
	if len(commands) > 0 && snapshot.panelViewport <= 0 {
		selected := min(max(0, snapshot.panelSelected), len(commands)-1)
		rowTop := chatCommandItemOffset(commands, selected, scale)
		rowBottom := rowTop + previewview.ChatScaledSize(scale, chatCatalogRowHeight)
		if rowTop < offset {
			offset = rowTop
		} else if rowBottom > offset+viewportHeight {
			offset = rowBottom - viewportHeight
		}
	}
	a.chat.setChatPanelViewport(viewportHeight)
	rows := make([]previewview.ChatCatalogItemProps, 0, len(commands)+1)
	for index, command := range commands {
		item := command
		mention := snapshot.mentions[item.sourceIndex]
		rows = append(rows, previewview.ChatCatalogItemProps{
			SelectID:   fmt.Sprintf("chat-mention-row-%s-%s-%d", item.group, snapshot.key, index),
			GroupLabel: a.chatMentionGroupLabel(item.group), Kind: item.group, Title: item.title, Selected: index == snapshot.panelSelected,
			SectionLabel: a.chatMentionGroupLabel(item.group), Picker: true, RowHeight: chatCatalogRowHeight,
			Icon:     a.imageForSurface(mention.Icon, 256, palette.background),
			OnSelect: func() { a.chat.insertChatMention(item) },
		})
	}
	if statusHeight > 0 {
		status := a.chatCatalogLoadingItem(snapshot, chatMentionKindPlugin, true)
		status.Picker, status.RowHeight, status.SectionLabel = true, chatCatalogRowHeight, a.chatMentionGroupLabel(chatMentionKindPlugin)
		if !snapshot.pluginMentionsLoading {
			status.SelectID = "chat-plugins-error-" + snapshot.key
			status.Title = snapshot.pluginMentionsError
		}
		rows = append(rows, status)
	}
	emptyMessage := a.language.translate("i18n:ui_no_data")
	return previewview.ChatCatalogProps{
		Width: width, Height: height, DensityScale: a.chatDensityScale(), Key: snapshot.key, Items: rows, EmptyMessage: emptyMessage,
		Picker: true, Filters: a.chatCatalogFilters(snapshot),
		Scroll: offset, ContentHeight: contentHeight, Theme: palette.componentTheme(),
		OnScroll: a.chat.scrollChatPanel,
	}
}

func (a *App) chatMentionGroupLabel(kind string) string {
	switch kind {
	case chatMentionKindPlugin:
		return a.language.translate("i18n:ui_ai_chat_mention_plugins")
	case chatMentionKindFiles:
		return a.language.translate("i18n:ui_ai_chat_mention_files")
	default:
		return kind
	}
}

// chatCatalogLoadingItem keeps a Models or Skills group visible while its catalog is still loading.
func (a *App) chatCatalogLoadingItem(snapshot *chatPreviewSnapshot, group string, grouped bool) previewview.ChatCatalogItemProps {
	title := a.language.translate("i18n:ui_ai_chat_loading_models")
	groupLabel := ""
	if group == "skills" {
		title = a.language.translate("i18n:ui_ai_chat_loading_skills")
		if grouped {
			groupLabel = a.language.translate("i18n:ui_ai_skills")
		}
	} else if group == chatMentionKindPlugin {
		title = a.language.translate("i18n:ui_ai_chat_loading_plugins")
		if grouped {
			groupLabel = a.language.translate("i18n:ui_ai_chat_mention_plugins")
		}
	} else if grouped {
		groupLabel = a.language.translate("i18n:ui_ai_chat_select_model_title")
	}
	return previewview.ChatCatalogItemProps{
		SelectID: fmt.Sprintf("chat-%s-loading-%s", group, snapshot.key), GroupLabel: groupLabel,
		Kind: group, Title: title, Placeholder: true,
	}
}

// chatHistoryCatalogProps groups visible conversations using Flutter's local-day boundaries.
func (a *App) chatHistoryCatalogProps(snapshot *chatPreviewSnapshot, palette uiPalette, width, height float32) previewview.ChatCatalogProps {
	return a.chatProjectHistoryProps(snapshot, palette, width, height)
}

// formatChatDebugTrace formats the protocol payload for copying without changing its fields.
func formatChatDebugTrace(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "No debug trace is available."
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, trimmed, "", "  "); err != nil {
		return string(trimmed)
	}
	return formatted.String()
}

// chatRenderItem separates controller conversations from the visible round disclosure state.
type chatRenderItem struct {
	kind          string
	conversation  chatConversation
	tools         []chatConversation
	showMeta      bool
	hideReasoning bool
	roundID       string
	roundStart    int64
	roundEnd      int64
	failedTools   int
	roundExpanded bool
}

// chatRenderItems groups assistant and tool messages into the same completed rounds as Flutter.
func chatRenderItems(conversations []chatConversation, streaming bool, expandedRounds map[string]bool) []chatRenderItem {
	items := make([]chatRenderItem, 0, len(conversations))
	round := make([]chatConversation, 0)
	var lastUserTimestamp int64
	appendVisible := func(messages []chatConversation, showLastMeta bool) {
		for index := 0; index < len(messages); {
			if messages[index].Role != "tool" {
				items = append(items, chatRenderItem{conversation: messages[index], showMeta: showLastMeta && index == len(messages)-1})
				index++
				continue
			}
			end := index + 1
			for end < len(messages) && messages[end].Role == "tool" {
				end++
			}
			tools := append([]chatConversation(nil), messages[index:end]...)
			activityID := "tool-activity:" + tools[0].ID
			items = append(items, chatRenderItem{kind: "tool-activity", roundID: activityID, tools: tools, roundExpanded: expandedRounds[activityID]})
			index = end
		}
	}
	closeRound := func(complete bool) {
		if len(round) == 0 {
			return
		}
		finalIndex := -1
		if round[len(round)-1].Role == "assistant" {
			finalIndex = len(round) - 1
		}
		intermediate := append([]chatConversation(nil), round...)
		if finalIndex >= 0 {
			intermediate = intermediate[:finalIndex]
			if reasoning := strings.TrimSpace(round[finalIndex].Reasoning); reasoning != "" {
				reasoningMessage := round[finalIndex]
				reasoningMessage.Text = ""
				reasoningMessage.Images = nil
				intermediate = append(intermediate, reasoningMessage)
			}
		}
		canCollapse := complete && finalIndex >= 0 && len(intermediate) > 0
		if canCollapse {
			firstID := round[0].ID
			lastID := round[finalIndex].ID
			roundID := "round:" + firstID + ":" + lastID
			// A typical reply is one assistant message, so first==last timestamp.
			// Measure from the user turn that started this round instead.
			start := lastUserTimestamp
			if start <= 0 {
				for _, message := range round {
					if message.Timestamp > 0 {
						start = message.Timestamp
						break
					}
				}
			}
			expanded := expandedRounds[roundID]
			failed := 0
			for _, message := range intermediate {
				if message.Role == "tool" && message.ToolCallInfo.Status == "failed" {
					failed++
				}
			}
			items = append(items, chatRenderItem{kind: "round", roundID: roundID, roundStart: start, roundEnd: round[finalIndex].Timestamp, failedTools: failed, roundExpanded: expanded})
			if expanded {
				appendVisible(intermediate, false)
			}
			items = append(items, chatRenderItem{conversation: round[finalIndex], showMeta: true, hideReasoning: true})
			round = round[:0]
			return
		}
		appendVisible(round, finalIndex >= 0)
		round = round[:0]
	}

	for _, conversation := range conversations {
		if conversation.Role == "system" {
			continue
		}
		if conversation.Role == "user" {
			closeRound(true)
			lastUserTimestamp = conversation.Timestamp
			items = append(items, chatRenderItem{conversation: conversation, showMeta: true})
			continue
		}
		round = append(round, conversation)
	}
	closeRound(!streaming)
	return items
}

// formatChatRoundDuration uses whole seconds for completed rounds and longer calls.
func formatChatRoundDuration(lang *languageCatalog, start, end int64) string {
	if start <= 0 || end < start {
		return ""
	}
	seconds := (end - start + 500) / 1000
	var units []string
	if seconds >= 60 {
		units = append(units, fmt.Sprintf(lang.translate("i18n:ui_ai_chat_duration_minutes"), seconds/60))
	}
	if seconds < 60 || seconds%60 != 0 {
		units = append(units, fmt.Sprintf(lang.translate("i18n:ui_ai_chat_duration_seconds"), strconv.FormatInt(seconds%60, 10)))
	}
	return strings.Join(units, " ")
}

// chatToolDuration preserves subsecond timings without showing a Unix timestamp as elapsed time.
func chatToolDuration(lang *languageCatalog, start, end int64) string {
	if start <= 0 || end < start {
		return ""
	}
	ms := end - start
	if ms < 1000 {
		return fmt.Sprintf(lang.translate("i18n:ui_ai_chat_duration_milliseconds"), ms)
	}
	tenths := (ms + 50) / 100
	if tenths >= 60*10 {
		return formatChatRoundDuration(lang, start, end)
	}
	seconds := strconv.FormatFloat(float64(tenths)/10, 'f', -1, 64)
	return fmt.Sprintf(lang.translate("i18n:ui_ai_chat_duration_seconds"), seconds)
}

// chatWaitingForResponse checks only the current turn, including empty assistant placeholders.
func chatWaitingForResponse(conversations []chatConversation, streaming bool) bool {
	if !streaming {
		return false
	}
	for i := len(conversations) - 1; i >= 0; i-- {
		message := conversations[i]
		switch message.Role {
		case "user":
			return true
		case "tool":
			return false
		case "assistant":
			if strings.TrimSpace(message.Text) != "" || strings.TrimSpace(message.Reasoning) != "" || len(message.Images) > 0 || message.ToolCallInfo.Name != "" {
				return false
			}
		}
	}
	return false
}

// chatMessagesProps prepares semantic messages and leaves their widget composition to the view.
func (a *App) chatMessagesProps(window *woxui.Window, snapshot *chatPreviewSnapshot, palette uiPalette, width, height, imageScale float32) previewview.ChatMessagesProps {
	// LazyList needs every row's height, but unchanged historical Markdown must not
	// rebuild a widget tree just to supply that height on each streamed frame.
	if a.chat.chatMarkdown.chatID != snapshot.chat.ID {
		a.chat.chatMarkdown = chatMarkdownCache{chatID: snapshot.chat.ID}
	}
	innerWidth := max(float32(0), width-4)
	innerHeight := max(float32(0), height-14)
	emptyMessage := a.language.translate("i18n:ui_ai_chat_empty_prompt")
	if strings.TrimSpace(emptyMessage) == "" || emptyMessage == "i18n:ui_ai_chat_empty_prompt" {
		emptyMessage = "What do you want to ask Wox today?"
	}
	if snapshot.loading {
		emptyMessage = a.language.translate("i18n:ui_ai_chat_loading")
	}
	scale := a.chatDensityScale()
	emptySize := previewview.ChatScaledSize(scale, 22)
	emptyMetrics, _ := window.MeasureText(emptyMessage, woxui.TextStyle{Size: emptySize, Weight: woxui.FontWeightSemibold})
	props := previewview.ChatMessagesProps{
		Width: width, Height: height, DensityScale: scale, Key: snapshot.key, EmptyMessage: emptyMessage,
		EmptyTextStyle: woxui.TextStyle{Size: emptySize, Weight: woxui.FontWeightSemibold}, EmptyLineHeight: previewview.ChatScaledSize(scale, 36),
		EmptyTextWidth: emptyMetrics.Size.Width, EmptyTextHeight: emptyMetrics.Size.Height,
		ContentHeight: innerHeight, Scroll: snapshot.scroll, Theme: palette.componentTheme(), OnScroll: a.chat.scrollChatPreview,
	}
	if len(snapshot.chat.Conversations) == 0 {
		if props.EmptyTextWidth > width && width > 0 {
			layout := woxwidget.LayoutTextBlock(window, emptyMessage, props.EmptyTextStyle, width, 0, props.EmptyLineHeight)
			props.EmptyTextWidth, props.EmptyTextHeight, props.EmptyTextLayout = width, layout.Size.Height, &layout
		}
		return props
	}
	waiting := chatWaitingForResponse(snapshot.chat.Conversations, snapshot.chat.IsStreaming || snapshot.sending)
	renderItems := chatRenderItems(snapshot.chat.Conversations, snapshot.chat.IsStreaming || snapshot.sending, snapshot.expandedRounds)
	props.Messages = make([]previewview.ChatMessageProps, 0, len(renderItems)+1)
	lastUser := -1
	for i := len(renderItems) - 1; i >= 0; i-- {
		if renderItems[i].conversation.Role == "user" {
			lastUser = i
			break
		}
	}
	for index, item := range renderItems {
		if waiting && index > lastUser && item.kind == "" && item.conversation.Role == "assistant" && strings.TrimSpace(item.conversation.Text) == "" && strings.TrimSpace(item.conversation.Reasoning) == "" && len(item.conversation.Images) == 0 {
			continue
		}
		if item.kind == "round" {
			roundID := item.roundID
			props.Messages = append(props.Messages, a.chatRoundProps(item, palette.componentTheme(), func() { a.chat.toggleChatDisclosure(roundID) }))
			continue
		}
		if item.kind == "tool-activity" {
			props.Messages = append(props.Messages, a.chatToolActivityProps(window, item, snapshot.expandedRounds, palette, innerWidth))
			continue
		}
		props.Messages = append(props.Messages, a.chatMessageProps(window, snapshot.key, index, item.conversation, palette, width, item.showMeta, item.hideReasoning, imageScale))
	}
	if waiting {
		props.Messages = append(props.Messages, previewview.ChatMessageProps{Key: "waiting-" + snapshot.chat.ID, Kind: "waiting", DensityScale: scale, Text: a.language.translate("i18n:ui_ai_chat_waiting_response"), Theme: palette.componentTheme()})
	}
	props.ContentHeight, props.ExtentRevision = previewview.ChatMessagesScrollMetrics(props.Messages, innerHeight)
	maxOffset := max(float32(0), props.ContentHeight-innerHeight)
	a.chat.clampChatPreviewScroll(maxOffset)
	return props
}

// chatToolSummary names only the current work and reports the outcomes of earlier calls separately.
func (a *App) chatToolSummary(tools []chatConversation, status string) (string, string) {
	tr := a.language.translate
	actions := make([]string, 0, len(tools))
	seen := make(map[string]bool)
	leading := "tool"
	completed, failed := 0, 0
	waiting := false
	for _, conversation := range tools {
		tool := conversation.ToolCallInfo
		switch tool.Status {
		case "failed":
			failed++
		case "succeeded":
			completed++
		}
		if tool.Status != status && !(status == "pending" && tool.Status == "") {
			continue
		}
		action := a.chatToolActionLabel(tool)
		if !seen[action] {
			seen[action] = true
			actions = append(actions, action)
		}
		if tool.Source != "" && tool.Source != string(common.ToolSourceBuiltin) {
			continue
		}
		switch tool.Name {
		case "ask_user":
			waiting = status == "running"
			leading = "question"
		case "web_search", "web_search_exa":
			leading = "search"
		case "web_fetch", "web_fetch_exa", "read", "read_skill":
			leading = "document"
		case "load_tools":
			leading = "extension"
		}
	}
	summary := []string{a.chatToolActivityStatusLabel(status), strings.Join(actions, tr("i18n:ui_ai_chat_tool_activity_action_separator"))}
	if waiting {
		summary = []string{tr("i18n:ui_ai_chat_waiting_answer")}
		leading = "question"
	}
	if status == "succeeded" && len(tools) > 1 {
		summary = append(summary, fmt.Sprintf(tr("i18n:ui_ai_chat_tool_activity_count_many"), strconv.Itoa(len(tools))))
	} else if completed > 0 && status != "succeeded" {
		summary = append(summary, fmt.Sprintf(tr("i18n:ui_ai_chat_tools_completed"), completed))
	}
	if failed > 0 && (status != "failed" || failed > 1) {
		summary = append(summary, fmt.Sprintf(tr("i18n:ui_ai_chat_tools_failed"), failed))
	}
	return strings.Join(summary, " · "), leading
}

// chatToolActivityProps prepares the grouped tool summary and nested detail rows.
func (a *App) chatToolActivityProps(window *woxui.Window, item chatRenderItem, expanded map[string]bool, palette uiPalette, width float32) previewview.ChatMessageProps {
	status := chatToolActivityStatus(item.tools)
	statusColor := chatToolStatusColor(status, palette.componentTheme())
	summary, leading := a.chatToolSummary(item.tools, status)
	scale := a.chatDensityScale()
	summaryWidth := float32(0)
	if metrics, err := window.MeasureText(summary, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11), Weight: woxui.FontWeightSemibold}); err == nil {
		summaryWidth = metrics.Size.Width
	}
	activityID := item.roundID
	props := previewview.ChatMessageProps{
		Key: activityID, DensityScale: scale, Kind: "tool-activity", RoundExpanded: item.roundExpanded,
		ToolSummary: summary, ToolSummaryWidth: summaryWidth, ToolLeading: leading, ToolStatus: status, ToolStatusColor: statusColor,
		Theme: palette.componentTheme(), OnToggleRound: func() { a.chat.toggleChatDisclosure(activityID) },
	}
	// Collapsed groups only display the summary. Preparing hidden responses can
	// overflow the text-layout cache and remeasure every tool on each scroll frame.
	if !props.RoundExpanded {
		return props
	}
	props.Tools = make([]previewview.ChatToolCallProps, 0, len(item.tools))
	for index, conversation := range item.tools {
		props.Tools = append(props.Tools, a.chatToolCallProps(window, activityID, index, conversation, expanded, palette, width-24))
	}
	return props
}

// chatToolCallProps measures one tool badge and its expandable details.
func (a *App) chatToolCallProps(window *woxui.Window, activityID string, index int, conversation chatConversation, expanded map[string]bool, palette uiPalette, width float32) previewview.ChatToolCallProps {
	tool := conversation.ToolCallInfo
	status := tool.Status
	if status == "" {
		status = "pending"
	}
	start := tool.StartTimestamp
	if start <= 0 {
		start = conversation.Timestamp
	}
	end := tool.EndTimestamp
	if status == "streaming" || status == "pending" || status == "running" {
		end = time.Now().UnixMilli()
	} else if end <= 0 {
		end = start
	}
	duration := chatToolDuration(&a.language, start, end)
	scale := a.chatDensityScale()
	durationWidth := float32(0)
	if metrics, err := window.MeasureText(duration, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11)}); err == nil {
		durationWidth = metrics.Size.Width
	}
	name := a.chatToolActionLabel(tool)
	nameWidth := float32(0)
	if metrics, err := window.MeasureText(name, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11), Weight: woxui.FontWeightSemibold}); err == nil {
		nameWidth = metrics.Size.Width
	}
	callID := conversation.ID
	if callID == "" {
		callID = fmt.Sprintf("%s:%d", activityID, index)
	}
	props := previewview.ChatToolCallProps{
		Key: callID, DensityScale: scale, Name: name, NameWidth: nameWidth, Duration: duration, DurationWidth: durationWidth,
		Status: status, StatusColor: chatToolStatusColor(status, palette.componentTheme()), Expanded: expanded[callID],
		OnToggle: func() { a.chat.toggleChatDisclosure(callID) },
	}
	if !props.Expanded {
		return props
	}
	params := tool.Delta
	if status != "streaming" {
		if encoded, err := json.Marshal(tool.Arguments); err == nil {
			params = string(encoded)
		}
	}
	details := [][2]string{
		{a.language.translate("i18n:ui_ai_chat_tool_detail_id"), tool.ID},
	}
	if source := a.chatToolSourceLabel(tool.Source); source != "" {
		details = append(details, [2]string{a.language.translate("i18n:ui_ai_chat_tool_detail_source"), source})
	}
	if strings.TrimSpace(tool.Server) != "" {
		details = append(details, [2]string{a.language.translate("i18n:ui_ai_chat_tool_detail_server"), tool.Server})
	}
	details = append(details,
		[2]string{a.language.translate("i18n:ui_ai_chat_tool_detail_name"), tool.Name},
		[2]string{a.language.translate("i18n:ui_ai_chat_tool_detail_params"), params},
	)
	if tool.Response != "" {
		details = append(details, [2]string{a.language.translate("i18n:ui_ai_chat_tool_detail_response"), tool.Response})
	}
	detailTextWidth := max(float32(40), width-52)
	props.Details = make([]previewview.ChatToolDetailProps, 0, len(details))
	props.DetailsHeight = 16
	for detailIndex, detail := range details {
		layout := a.previews.previewTextLayout(window, fmt.Sprintf("chat-tool-detail\x00%s\x00%d", callID, detailIndex), detail[1], woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11)}, detailTextWidth, previewview.ChatScaledSize(scale, 16))
		props.Details = append(props.Details, previewview.ChatToolDetailProps{Label: detail[0], Value: detail[1], Layout: layout})
		props.DetailsHeight += layout.Size.Height + 40
	}
	return props
}

// chatToolActivityStatus keeps in-flight work visible even if an earlier call failed.
func chatToolActivityStatus(tools []chatConversation) string {
	status := "succeeded"
	for _, conversation := range tools {
		switch conversation.ToolCallInfo.Status {
		case "running":
			return "running"
		case "streaming":
			status = "streaming"
		case "pending", "":
			if status != "streaming" {
				status = "pending"
			}
		case "failed":
			if status == "succeeded" {
				status = "failed"
			}
		}
	}
	return status
}

// chatToolStatusColor uses the active theme's status palette.
func chatToolStatusColor(status string, theme woxcomponent.Theme) woxui.Color {
	switch status {
	case "streaming", "running":
		return theme.Controls.Accent
	case "succeeded":
		return theme.Controls.Success
	case "failed":
		return theme.ErrorText
	default:
		return theme.ResultSubtitle
	}
}

// chatToolActionLabel localizes the known tool activity verbs.
func (a *App) chatToolActionLabel(tool chatToolCallInfo) string {
	if tool.Source != "" && tool.Source != string(common.ToolSourceBuiltin) && tool.Name != "" {
		return chatToolOriginLabel(tool)
	}
	switch tool.Name {
	case "web_search_exa", "web_search":
		return a.language.translate("i18n:ui_ai_chat_tool_action_web_search")
	case "web_fetch_exa", "web_fetch":
		return a.language.translate("i18n:ui_ai_chat_tool_action_web_fetch")
	case "read_skill", "load_tools", "ask_user", "read", "write", "edit", "bash", "list_script_plugins":
		return a.language.translate("i18n:ui_ai_chat_tool_action_" + tool.Name)
	case "":
		return a.language.translate("i18n:ui_ai_chat_tools")
	default:
		return tool.Name
	}
}

func (a *App) chatToolSourceLabel(source string) string {
	switch source {
	case string(common.ToolSourceBuiltin):
		return a.language.translate("i18n:ui_ai_chat_tool_source_builtin")
	case string(common.ToolSourceMCP):
		return a.language.translate("i18n:ui_ai_chat_tool_source_mcp")
	default:
		return source
	}
}

// chatToolOriginLabel qualifies a chat tool name with builtin or MCP server identity.
func chatToolOriginLabel(tool chatToolCallInfo) string {
	return common.FormatToolOrigin(common.ToolSource(tool.Source), tool.Server, tool.Name)
}

func (a *App) chatToolActivityStatusLabel(status string) string {
	return a.language.translate("i18n:ui_ai_chat_tool_activity_status_" + status)
}

// chatMessageProps resolves text layouts, images, and controller actions for one conversation.
func (a *App) chatMessageProps(window *woxui.Window, key string, index int, conversation chatConversation, palette uiPalette, width float32, showMeta, hideReasoning bool, imageScale float32) previewview.ChatMessageProps {
	scale := a.chatDensityScale()
	innerWidth := previewview.ChatMessageTextWidth(width, conversation.Role)
	props := previewview.ChatMessageProps{
		Key: fmt.Sprintf("%s-%d", key, index), DensityScale: scale, Role: conversation.Role, ShowMeta: showMeta, Theme: palette.componentTheme(),
		CopyLabel: a.language.translate("i18n:ui_ai_chat_copy_message"), CopiedLabel: a.language.translate("i18n:ui_ai_chat_message_copied"),
		EditLabel: a.language.translate("i18n:ui_ai_chat_edit_message"), RetryLabel: a.language.translate("i18n:ui_ai_chat_regenerate_response"),
		OnTooltip: a.previews.setPreviewTooltip,
	}
	if conversation.Timestamp > 0 {
		props.Timestamp = time.UnixMilli(conversation.Timestamp).Local().Format("15:04")
		if metrics, err := window.MeasureText(props.Timestamp, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11)}); err == nil {
			props.TimestampWidth = metrics.Size.Width
		}
	}
	if conversation.Role == "tool" || conversation.ToolCallInfo.Name != "" {
		props.ToolText = formatChatToolCall(conversation)
		props.ToolLayout = a.previews.previewTextLayout(window, fmt.Sprintf("chat-tool\x00%s\x00%d", key, index), props.ToolText, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, 11)}, innerWidth, previewview.ChatScaledSize(scale, 17))
	} else {
		if reasoning := strings.TrimSpace(conversation.Reasoning); reasoning != "" && !hideReasoning {
			props.Reasoning = reasoning
		}
		props.Text = strings.TrimSpace(conversation.Text)
	}
	if conversation.Role == "user" && props.Text != "" {
		props.RichRuns, _ = chatTokenChipDecorations(props.Text, a.chat.chatMentionCatalog(), window, chatMessageChipTheme(props.Theme, conversation.Role), func(mention chatMention) *woxui.Image {
			return a.imageForSurface(mention.Icon, 256, palette.background)
		})
	}
	if len(props.RichRuns) == 0 && (len(conversation.SkillRefs) > 0 || len(conversation.Mentions) > 0) {
		names := make([]string, 0, len(conversation.SkillRefs)+len(conversation.Mentions))
		for _, skill := range conversation.SkillRefs {
			if skill.Name != "" {
				names = append(names, "#"+skill.Name)
			}
		}
		for _, mention := range conversation.Mentions {
			if mention.Name != "" {
				names = append(names, chatMentionChipLabel(mention.Name))
			}
		}
		props.Skills = strings.Join(names, "  ")
	}
	props.Attachments = a.chatAttachmentProps(conversation.Attachments, a.language.translate("i18n:ui_ai_chat_quote_label"))
	for i := range props.Attachments {
		attachment := &props.Attachments[i]
		if attachment.Kind != common.AIChatAttachmentQuote {
			continue
		}
		attachment.Layout = a.previews.previewTextLayout(window, fmt.Sprintf("chat-attachment\x00%s\x00%d\x00%d", key, index, i), attachment.Text, woxui.TextStyle{Size: previewview.ChatScaledSize(scale, woxcomponent.SettingsHelpFontSize)}, max(float32(0), innerWidth-32), previewview.ChatScaledSize(scale, 18))
	}
	if len(conversation.Images) > 0 {
		props.Images = make([]*woxui.Image, 0, min(3, len(conversation.Images)))
		for _, source := range conversation.Images[:min(3, len(conversation.Images))] {
			props.Images = append(props.Images, a.imageFor(source))
		}
	}
	if copyText := chatConversationClipboardText(conversation); copyText != "" {
		props.OnCopy = func() bool { return a.chat.copyChatText(copyText) }
	}
	if conversation.ID != "" {
		conversationID := conversation.ID
		switch conversation.Role {
		case "user":
			props.OnEdit = func() { a.chat.editChatConversation(conversationID) }
		case "assistant":
			props.OnRetry = func() { a.chat.regenerateChatConversation(conversationID) }
		}
	}
	return a.prepareChatMessage(props, window, width, imageScale)
}

// chatConversationClipboardText keeps platform clipboard behavior independent from chat rendering.
func chatConversationClipboardText(conversation chatConversation) string {
	if conversation.Role == "tool" || conversation.ToolCallInfo.Name != "" {
		return strings.TrimSpace(formatChatToolCall(conversation))
	}
	return common.ChatMessageText(conversation.Text, conversation.Attachments)
}

// formatChatToolCall keeps tool name, state, arguments, and response visible in the first vertical slice.
func formatChatToolCall(conversation chatConversation) string {
	tool := conversation.ToolCallInfo
	name := chatToolOriginLabel(tool)
	if name == "" {
		name = "Tool"
	}
	status := tool.Status
	if status == "" {
		status = "pending"
	}
	lines := []string{fmt.Sprintf("%s · %s", name, status)}
	if len(tool.Arguments) > 0 {
		if raw, err := json.Marshal(tool.Arguments); err == nil {
			lines = append(lines, string(raw))
		}
	}
	response := strings.TrimSpace(tool.Response)
	if response == "" {
		response = strings.TrimSpace(conversation.Text)
	}
	if response == "" {
		response = strings.TrimSpace(tool.Delta)
	}
	if response != "" {
		lines = append(lines, response)
	}
	return strings.Join(lines, "\n")
}

// chatInputProps prepares the controlled editor and toolbar actions.
func (a *App) chatInputProps(snapshot *chatPreviewSnapshot, palette uiPalette, width, height float32, window *woxui.Window, onKey func(woxui.KeyEvent) bool) previewview.ChatInputProps {
	hintKey := "i18n:ui_ai_chat_input_hint"
	if len(snapshot.attachments) > 0 {
		hintKey = "i18n:plugin_ai_chat_input_hint_with_attachments"
		if snapshot.attachments[0].Kind == common.AIChatAttachmentQuote {
			hintKey = "i18n:ui_ai_chat_input_hint_with_quote"
		}
	}
	hint := a.language.translate(hintKey)
	model := strings.TrimSpace(snapshot.chat.Model.Name)
	if model == "" {
		model = a.language.translate("i18n:ui_ai_chat_select_model")
	}
	if strings.TrimSpace(model) == "" || model == "i18n:ui_ai_chat_select_model" {
		model = "Select model"
	}
	streaming := snapshot.chat.IsStreaming || snapshot.sending
	status := ""
	statusColor := palette.resultSubtitle
	if snapshot.error != "" {
		status = snapshot.error
		statusColor = palette.componentTheme().ErrorText
	} else if snapshot.compacting {
		status = a.language.translate("i18n:plugin_ai_chat_compacting")
	} else if snapshot.importing {
		status = a.language.translate("i18n:ui_ai_chat_importing_attachments")
		if strings.TrimSpace(status) == "" || status == "i18n:ui_ai_chat_importing_attachments" {
			status = "Adding attachments…"
		}
	} else if snapshot.loading && len(snapshot.chat.Conversations) > 0 {
		status = a.language.translate("i18n:ui_ai_chat_loading")
	}
	quoteLabel := a.language.translate("i18n:ui_ai_chat_quote_label")
	if strings.TrimSpace(quoteLabel) == "" || quoteLabel == "i18n:ui_ai_chat_quote_label" {
		quoteLabel = "Quote"
	}
	quoteDismiss := a.language.translate("i18n:plugin_ai_chat_attachment_dismiss")
	if strings.TrimSpace(quoteDismiss) == "" || quoteDismiss == "i18n:plugin_ai_chat_attachment_dismiss" {
		quoteDismiss = "Remove attachment"
	}
	attachLabel := a.language.translate("i18n:ui_ai_chat_attach_file")
	if strings.TrimSpace(attachLabel) == "" || attachLabel == "i18n:ui_ai_chat_attach_file" {
		attachLabel = "Attach file"
	}
	theme := palette.componentTheme()
	richRuns, atomicTokens := chatTokenChipDecorations(snapshot.editing.Text, snapshot.mentions, window, theme.Controls, func(mention chatMention) *woxui.Image {
		return a.imageForSurface(mention.Icon, 256, palette.background)
	})
	var projectIcon *woxui.Image
	projectID := snapshot.chat.ProjectID
	warning := a.chatProjectWarning(snapshot, palette, projectID)
	if warning != nil && snapshot.projects.DirectoryPromptID == projectID && status == "" && !streaming && !snapshot.loading {
		warning.ConfigureLabel = a.language.translate("i18n:plugin_ai_chat_project_needs_directories")
		warning.OnConfigure = func() { a.chat.editChatProject(projectID) }
		if !snapshot.chat.IsSummary && len(snapshot.chat.Conversations) == 0 {
			warning.WithoutLabel = a.language.translate("i18n:plugin_ai_chat_project_without")
			warning.OnWithout = a.chat.continueChatWithoutProject
		}
	}
	if len(snapshot.projects.Projects) > 0 {
		projectIcon = a.imageForSurface(fromCoreImage(icons.Get(icons.ControlFolderOpen)), 64, palette.background)
	}
	usageLabel := ""
	progress := 0
	if used, limit := chatContextUsage(snapshot); limit > 0 {
		progress = int(float64(used) * 100 / float64(limit))
		usageLabel = fmt.Sprintf("%s ≈ %d / %d tokens (%d%%)", a.language.translate("i18n:plugin_ai_chat_context"), used, limit, progress)
	}
	return previewview.ChatInputProps{
		ReasoningLabel: chatReasoningLabel(&a.language, snapshot.chat, snapshot.modelDetails),
		OnReasoning:    func() { a.chat.toggleChatPanel(chatReasoningPanel) },
		ContextLabel:   usageLabel, ContextPercent: progress, OnTooltip: a.previews.setPreviewTooltip,
		OnContext: func() { a.chat.toggleChatPanel(chatContextPanel) }, Width: width, Height: height, DensityScale: a.chatDensityScale(), Key: snapshot.key, Editing: snapshot.editing,
		Focused: snapshot.active && snapshot.projects.Editor == nil && snapshot.projects.DeleteID == "" && snapshot.question == nil && snapshot.panel != "models" && snapshot.panel != "skills" && snapshot.panel != chatProjectPanel && !chatOptionsPanel(snapshot.panel), Hint: hint, Window: window,
		ProjectVisible: len(snapshot.projects.Projects) > 0, ProjectLabel: a.chatProjectLabel(snapshot), ProjectIcon: projectIcon, OnProjects: a.chat.openChatProjects, ProjectBusy: snapshot.projects.Busy, ProjectWarning: warning,
		Model: model, Status: status, StatusColor: statusColor, SendLabel: a.language.translate("i18n:ui_ai_chat_send"), StopLabel: a.language.translate("i18n:ui_ai_chat_stop"), OnStop: a.chat.stopChatMessage, Sending: streaming, Disabled: snapshot.loading, Importing: snapshot.importing || snapshot.compacting, Theme: theme,
		Attachments: a.chatAttachmentProps(snapshot.attachments, quoteLabel), QuoteDismissLabel: quoteDismiss,
		RichRuns: richRuns, AtomicTokens: atomicTokens,
		OnFocus: a.chat.focusChatInput, OnChanged: a.chat.setChatText, OnKey: onKey, OnPaste: a.chat.pasteChatComposer,
		OnAttach: a.chat.attachChatComposerFile, AttachLabel: attachLabel,
		OnModels: func() { a.chat.toggleChatPanel("models") }, OnSend: a.chat.sendChatMessage, OnDismissAttachment: a.chat.dismissChatAttachment,
	}
}

// chatQuestionProps keeps localized labels separate from the values sent back to the tool.
func (a *App) chatQuestionProps(snapshot *chatPreviewSnapshot, palette uiPalette, window *woxui.Window, onKey func(woxui.KeyEvent) bool) previewview.ChatQuestionProps {
	question := snapshot.question
	tr := a.language.translate
	props := previewview.ChatQuestionProps{
		Key: question.QuestionID, Question: question.Question, Theme: palette.componentTheme(), Window: window, DensityScale: a.chatDensityScale(),
		RecommendedLabel: tr("i18n:ui_ai_question_recommended"), AnswerHint: tr("i18n:ui_ai_question_answer_hint"),
		CancelLabel: tr("i18n:ui_cancel"), SubmitLabel: tr("i18n:ui_ai_question_submit"),
		OnCancel: func() { a.chat.submitAIQuestionAnswer("User cancelled") }, OnSubmit: a.chat.submitSelectedAIQuestionAnswer, OnKey: onKey,
	}
	for index, option := range question.Options {
		props.Options = append(props.Options, previewview.ChatQuestionOptionProps{
			ID: fmt.Sprintf("chat-question-%s-%d", question.QuestionID, index), Title: option.Title, Subtitle: option.SubTitle,
			Recommended: option.Recommended, Selected: index == snapshot.questionSelected, OnSelect: func() { a.chat.selectAIQuestionOption(index) },
		})
	}
	if len(question.Options) == 0 || snapshot.questionSelected == len(question.Options)-1 {
		props.Input = &previewview.ChatQuestionInputProps{
			Editing: snapshot.questionEditing, Focused: snapshot.active, OnFocus: a.chat.focusAIQuestionInput, OnChanged: a.chat.setAIQuestionText,
		}
	}
	return props
}

// chatAttachmentProps keeps attachment identity while translating presentation labels.
func (a *App) chatAttachmentProps(attachments []common.AIChatAttachment, quoteLabel string) []previewview.ChatAttachmentProps {
	props := make([]previewview.ChatAttachmentProps, 0, len(attachments))
	for _, attachment := range attachments {
		label := attachment.Name
		if attachment.Kind == common.AIChatAttachmentQuote {
			label = quoteLabel
		}
		item := previewview.ChatAttachmentProps{ID: attachment.ID, Kind: attachment.Kind, Label: label, Text: attachment.Text}
		switch attachment.Kind {
		case common.AIChatAttachmentFile:
			item.TypeLabel = a.language.translate("i18n:ui_file_preview_type_file")
			if ext := filepath.Ext(label); len(ext) > 1 && len(ext) <= 10 && ext != label {
				item.TypeLabel = strings.ToUpper(ext[1:])
				item.DisplayName = strings.TrimSuffix(label, ext)
			}
			item.Text = attachment.URL
			item.Image = a.imageFor(fromCoreImage(icons.Get(icons.PluginFile)))
		case common.AIChatAttachmentFolder:
			item.TypeLabel = a.language.translate("i18n:ui_file_preview_type_folder")
			item.Text = attachment.URL
			item.Image = a.imageFor(fromCoreImage(icons.Get(icons.PluginFolder)))
		case common.AIChatAttachmentImage:
			item.Text = a.language.translate("i18n:plugin_ai_chat_image_label")
			if path := common.ChatAttachmentPath(attachment); path != "" {
				item.Image = a.imageFor(fromCoreImage(common.NewWoxImageAbsolutePath(path)))
			}
		}
		props = append(props, item)
	}
	return props
}

// chatRoundProps keeps completed-turn labels and disclosure controls identical in all chat hosts.
func (a *App) chatRoundProps(item chatRenderItem, theme woxcomponent.Theme, toggle func()) previewview.ChatMessageProps {
	tr := a.language.translate
	label := tr("i18n:ui_ai_chat_round_show_process")
	if item.roundExpanded {
		label = tr("i18n:ui_ai_chat_round_hide_process")
	}
	if duration := formatChatRoundDuration(&a.language, item.roundStart, item.roundEnd); duration != "" {
		label = fmt.Sprintf(tr("i18n:ui_ai_chat_round_worked_duration"), duration)
	}
	props := previewview.ChatMessageProps{Key: item.roundID, DensityScale: a.chatDensityScale(), Kind: "round", RoundLabel: label, RoundExpanded: item.roundExpanded, Theme: theme, OnToggleRound: toggle}
	if item.failedTools > 0 {
		props.RoundLabel += " · " + fmt.Sprintf(tr("i18n:ui_ai_chat_tools_failed"), item.failedTools)
		props.ToolStatus = "failed"
	}
	return props
}

func chatMessageChipTheme(theme woxcomponent.Theme, role string) woxcomponent.ControlTheme {
	chip := theme.Controls
	if role == "user" && theme.SelectedTitle.A > 0 {
		chip.Text = theme.SelectedTitle
		chip.TextSecondary = theme.SelectedTitle
	}
	return chip
}

func chatTokenChipDecorations(text string, mentions []chatMention, window *woxui.Window, chipTheme woxcomponent.ControlTheme, iconFor func(chatMention) *woxui.Image) ([]woxcomponent.TextFieldRichRun, []woxcomponent.TextFieldTokenRange) {
	skillTags := chatSkillTagRanges(text)
	mentionTags := chatMentionTagRanges(text)
	if len(skillTags) == 0 && len(mentionTags) == 0 {
		return nil, nil
	}
	runs := make([]woxcomponent.TextFieldRichRun, 0, len(skillTags)+len(mentionTags))
	tokens := make([]woxcomponent.TextFieldTokenRange, 0, len(skillTags)+len(mentionTags))
	for _, tag := range skillTags {
		runs = append(runs, woxcomponent.NewTokenChipRun(tag.start, tag.end, tag.name, window, chipTheme))
		tokens = append(tokens, woxcomponent.TextFieldTokenRange{Start: tag.start, End: tag.end})
	}
	for _, tag := range mentionTags {
		label := chatMentionChipLabel(tag.name)
		var icon *woxui.Image
		if mention, ok := lookupChatMention(tag.kind, tag.name, mentions); ok {
			label = chatMentionChipLabel(mention.Name)
			if iconFor != nil {
				icon = iconFor(mention)
			}
		}
		runs = append(runs, woxcomponent.NewTokenChipRunWithIcon(tag.start, tag.end, label, icon, window, chipTheme))
		tokens = append(tokens, woxcomponent.TextFieldTokenRange{Start: tag.start, End: tag.end})
	}
	return runs, tokens
}

// prepareChatMessage applies the same rich reply rendering and geometry to every chat host.
// chatDensityScale is the interface-size multiplier shared by chat text and its line boxes.
func (a *App) chatDensityScale() float32 {
	if a == nil {
		return 1
	}
	return a.appearance.densityMetrics.normalized().scale
}

func (a *App) prepareChatMessage(props previewview.ChatMessageProps, window *woxui.Window, width, imageScale float32) previewview.ChatMessageProps {
	props.Window = window
	if props.DensityScale <= 0 {
		props.DensityScale = a.chatDensityScale()
	}
	if props.Role == "assistant" && props.Text != "" {
		innerWidth := previewview.ChatMessageTextWidth(width, props.Role)
		markdown := a.previews.markdownPropsWithDocument("chat-markdown-"+props.Key, woxcomponent.MarkdownDocument{}, "", uiPalette{}, innerWidth, imageScale)
		markdown.Theme, markdown.Window, markdown.FontSize = props.Theme.Controls, window, previewview.ChatMessageFontSize(props.DensityScale)
		markdown.InlineTrailing = props.TextTrailing
		font := ""
		if a.generalSettings != nil {
			font = a.generalSettings.Data().AppFontFamily
		}
		markdown, props.TextLayout.Size = a.chat.chatMarkdown.measure(props.Key, props.Text, chatMarkdownLayoutKey{
			width: innerWidth, scale: imageScale, fontSize: markdown.FontSize, font: font, images: a.imageStore.imagesRevision.Load(), window: window, trailing: props.TextTrailing != nil,
		}, markdown)
		props.Markdown = &markdown
	}
	// Bind cached layouts to the presenting host; the hidden launcher may have
	// already released its native text measurer while another window stays open.
	return previewview.MeasureChatMessage(props, window, width, func(key, text string, style woxui.TextStyle, width, lineHeight float32) woxwidget.TextBlockLayout {
		return a.previews.previewTextLayout(window, key, text, style, width, lineHeight)
	})
}
