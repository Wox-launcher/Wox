package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"wox/ai"
	"wox/common"
	"wox/ui/contract"
	chatview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/util"
)

const (
	chatReasoningPanel = "reasoning"
	chatContextPanel   = "context"
)

func chatOptionsPanel(panel string) bool {
	return panel == chatReasoningPanel || panel == chatContextPanel
}

func (m aiModel) identity() common.Model {
	return common.Model{Name: m.Name, Provider: common.ProviderName(m.Provider), ProviderAlias: m.ProviderAlias}
}

// A fresh snapshot keeps retained picker rows stable while an update arrives.
func (c *aiSettingsController) refreshModelCapabilities() {
	if c.ModelsLoading() {
		c.capabilitiesChanged = true
	}
	if len(c.modelInfo) == 0 {
		return
	}
	updated := make(map[aiModel]contract.AIModel, len(c.modelInfo))
	for model, info := range c.modelInfo {
		if !model.identity().Provider.IsInstalledCLI() {
			info = model.cachedDetails()
		}
		updated[model] = info
	}
	c.modelInfo = updated
}

// Saved chats can be opened before /models finishes or when the account is offline.
func (m aiModel) cachedDetails() contract.AIModel {
	info := ai.ModelDetails(m.identity())
	return contract.AIModel{Name: m.Name, Provider: m.Provider, ProviderAlias: m.ProviderAlias, ModelCapabilities: info.ModelCapabilities, ReasoningEfforts: info.ReasoningEfforts, DefaultReasoningEffort: info.DefaultReasoningEffort}
}

func (a *chatController) chatModelInfo(model aiModel) contract.AIModel {
	if a.aiSettings != nil && a.aiSettings() != nil {
		if details, ok := a.aiSettings().modelInfo[model]; ok {
			return details
		}
	}
	return model.cachedDetails()
}

// Unknown provider levels keep their original spelling and wire value.
func chatEffortLabel(lang *languageCatalog, level string) string {
	switch level {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return lang.translate("i18n:plugin_ai_chat_effort_" + level)
	default:
		return level
	}
}

func chatHasThinkingSwitch(model aiModel, info contract.AIModel) bool {
	return common.ProviderName(model.Provider).SupportsThinkingMode() && info.ThinkingToggle != common.Unsupported
}

// Only models with a separate switch need both values in the composer.
func chatReasoningLabel(lang *languageCatalog, chat chatData, info contract.AIModel) string {
	effort := chatEffortLabel(lang, chat.ReasoningEffort)
	if chatHasThinkingSwitch(chat.Model, info) {
		switch chat.ThinkingMode {
		case common.ChatThinkingModeNonThinking:
			return lang.translate("i18n:plugin_ai_chat_thinking_off")
		case common.ChatThinkingModeThinking:
			on := lang.translate("i18n:plugin_ai_chat_thinking_on")
			if effort != "" {
				return on + " · " + effort
			}
			return on
		}
	} else if len(info.ReasoningEfforts) == 0 && effort == "" {
		return ""
	}
	if effort != "" {
		return effort
	}
	return lang.translate("i18n:plugin_ai_chat_auto")
}

// optionItems is shared by pointer and keyboard selection in both chat hosts.
func (a *chatController) optionItems() []chatCommandPaletteItem {
	state := a.chatPreview
	chat := state.chat
	info := a.chatModelInfo(chat.Model)
	tr := a.language.translate
	if state.panel == chatContextPanel {
		title := tr("i18n:plugin_ai_chat_compact")
		turns := 0
		for _, msg := range activeChatMessages(chat) {
			if msg.Role == "user" {
				turns++
			}
		}
		canCompact := !state.compacting && !state.sending && !chat.IsStreaming && turns > 1
		if !canCompact {
			title = tr("i18n:plugin_ai_chat_compact_unavailable")
		}
		return []chatCommandPaletteItem{{group: chatContextPanel, title: title, compact: canCompact}}
	}
	var items []chatCommandPaletteItem
	toggle := chatHasThinkingSwitch(chat.Model, info)
	if toggle {
		mode := chat.ThinkingMode
		if mode == common.ChatThinkingModeProviderDefault {
			mode = ""
		}
		items = append(items,
			chatCommandPaletteItem{group: chatReasoningPanel, modeChoice: true, title: tr("i18n:plugin_ai_chat_auto"), current: mode == ""},
			chatCommandPaletteItem{group: chatReasoningPanel, modeChoice: true, title: tr("i18n:plugin_ai_chat_thinking_off"), current: mode == common.ChatThinkingModeNonThinking, reasoning: common.ChatReasoning{ThinkingMode: common.ChatThinkingModeNonThinking}},
			chatCommandPaletteItem{group: chatReasoningPanel, modeChoice: true, title: tr("i18n:plugin_ai_chat_thinking_on"), current: mode == common.ChatThinkingModeThinking, reasoning: common.ChatReasoning{ThinkingMode: common.ChatThinkingModeThinking, ReasoningEffort: chat.ReasoningEffort}},
		)
		if mode == common.ChatThinkingModeNonThinking || len(info.ReasoningEfforts) == 0 {
			return items
		}
	}
	// The provider's default level applies only to effort. Resetting the level
	// leaves an explicit On intact, and an automatic mode sends no override.
	label := tr("i18n:plugin_ai_command_thinking_mode_provider_default")
	if info.DefaultReasoningEffort != "" {
		label += " (" + chatEffortLabel(a.language, info.DefaultReasoningEffort) + ")"
	}
	defaultEffort := common.ChatReasoning{}
	if toggle && chat.ThinkingMode == common.ChatThinkingModeThinking {
		defaultEffort.ThinkingMode = common.ChatThinkingModeThinking
	}
	items = append(items, chatCommandPaletteItem{group: chatReasoningPanel, title: label, reasoning: defaultEffort, effortHeader: toggle, current: chat.ReasoningEffort == ""})
	for _, level := range info.ReasoningEfforts {
		choice := common.ChatReasoning{ReasoningEffort: level}
		if toggle {
			choice.ThinkingMode = common.ChatThinkingModeThinking
		}
		items = append(items, chatCommandPaletteItem{group: chatReasoningPanel, title: chatEffortLabel(a.language, level), reasoning: choice, current: level == chat.ReasoningEffort})
	}
	return items
}

// Left/right move between mode buttons. Vertical navigation treats them as
// one row while Tab still visits each option in reading order.
func (a *chatController) chatOptionKey(event woxui.KeyEvent) bool {
	state := a.chatPreview
	if state == nil || !chatOptionsPanel(state.panel) || !event.Down || event.Composing {
		return false
	}
	if event.Key == woxui.KeySpace {
		event.Key = woxui.KeyEnter
	}
	if state.panel == chatReasoningPanel && (event.Key == woxui.KeyArrowLeft || event.Key == woxui.KeyArrowRight || event.Key == woxui.KeyArrowUp || event.Key == woxui.KeyArrowDown) {
		items := a.optionItems()
		selected := state.panelSelected
		if selected < 0 || selected >= len(items) {
			return false
		}
		current := items[selected]
		switch event.Key {
		case woxui.KeyArrowLeft, woxui.KeyArrowRight:
			next := selected + 1
			if event.Key == woxui.KeyArrowLeft {
				next = selected - 1
			}
			if current.modeChoice && next >= 0 && next < len(items) && items[next].modeChoice {
				a.moveChatPanelSelection(next - selected)
			}
			return true
		case woxui.KeyArrowUp:
			if current.modeChoice {
				return true
			}
			if current.effortHeader {
				index := slices.IndexFunc(items, func(o chatCommandPaletteItem) bool { return o.modeChoice && o.current })
				if index >= 0 {
					a.moveChatPanelSelection(index - selected)
					return true
				}
			}
		case woxui.KeyArrowDown:
			if current.modeChoice {
				if index := slices.IndexFunc(items, func(o chatCommandPaletteItem) bool { return o.effortHeader }); index >= 0 {
					a.moveChatPanelSelection(index - selected)
				}
				return true
			}
		}
	}
	return chatview.ChatCatalogKey(event, a.moveChatPanelSelection, a.activateChatPanelSelection, a.closeChatPanel)
}

// A pending choice survives snapshots from the in-flight turn until the next send.
func (a *chatController) chooseChatOption(item chatCommandPaletteItem) {
	state := a.chatPreview
	if state == nil || state.panel != item.group {
		return
	}
	if item.group == chatReasoningPanel {
		state.chat.ChatReasoning = item.reasoning
		model := state.chat.Model
		state.nextModel = &model
		state.nextReasoning = item.reasoning
		// Enabling thinking is the first half of the interaction. Let the user
		// pick an effort without reopening the panel or losing an existing level.
		if item.modeChoice && item.reasoning.ThinkingMode == common.ChatThinkingModeThinking {
			options := a.optionItems()
			if index := slices.IndexFunc(options, func(o chatCommandPaletteItem) bool { return !o.modeChoice && o.current }); index >= 0 {
				state.panelSelected = index
				ensureChatCommandSelectionVisibleLocked(state, options)
				a.invalidateChatSurfaces()
				return
			}
		}
	}
	a.closeChatPanel()
	if item.compact {
		a.compactChat()
	}
}

// Compact only the saved conversation, leaving the current draft and attachments untouched.
func (a *chatController) compactChat() {
	state := a.chatPreview
	service, ok := a.services.(interface {
		CompactChat(context.Context, string, string, common.Model) (common.AIChatData, error)
	})
	if !ok || state == nil || state.compacting || state.chat.IsStreaming || state.sending {
		return
	}
	id, model := state.chat.ID, state.chat.Model.identity()
	state.compacting = true
	state.error = ""
	a.invalidateChatSurfaces()
	util.Go(a.lifecycleCtx, "compact chat history", func() {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 2*time.Minute)
		defer cancel()
		updated, err := service.CompactChat(ctx, a.sessionID, id, model)
		_ = a.runOnUI("apply chat checkpoint", func() {
			if current := a.chatPreview; current != state || state.chat.ID != id {
				return
			}
			state.compacting = false
			if err != nil {
				state.error = err.Error()
			} else {
				state.chat.CompactionEntries = fromCoreChatData(updated).CompactionEntries
				state.chat.ContextTokens = updated.ContextTokens
			}
			a.invalidateChatSurfaces()
		})
	})
}

// chatDraftProblem runs before committing the message, so failures never clear the editor.
func (a *chatController) chatDraftProblem(mentions []chatMentionRef) string {
	state := a.chatPreview
	info := a.chatModelInfo(state.chat.Model)
	if info.Images != common.Unsupported && info.Tools != common.Unsupported {
		return ""
	}
	if info.Tools == common.Unsupported && len(mentions) > 0 {
		return "plugin_ai_chat_no_tools"
	}
	image := func(v common.AIChatAttachment) bool { return v.Kind == common.AIChatAttachmentImage }
	if info.Images == common.Unsupported && slices.ContainsFunc(state.attachments, image) {
		return "plugin_ai_chat_no_images"
	}
	for _, msg := range activeChatMessages(state.chat) {
		if info.Images == common.Unsupported && (len(msg.Images) > 0 || slices.ContainsFunc(msg.Attachments, image)) {
			return "plugin_ai_chat_no_images"
		}
		if info.Tools == common.Unsupported && (msg.Role == "tool" || len(msg.Mentions) > 0) {
			return "plugin_ai_chat_no_tools"
		}
	}
	return ""
}

// Only recent messages are replayed after a summary checkpoint.
func activeChatMessages(chat chatData) []chatConversation {
	if entries := chat.CompactionEntries; len(entries) > 0 {
		var last struct{ FirstKeptConversationId string }
		if json.Unmarshal(entries[len(entries)-1], &last) == nil && last.FirstKeptConversationId != "" {
			for i, msg := range chat.Conversations {
				if msg.ID == last.FirstKeptConversationId {
					return chat.Conversations[i:]
				}
			}
		}
	}
	return chat.Conversations
}

// chatContextUsage combines the last runtime estimate with the current draft.
func chatContextUsage(snapshot *chatPreviewSnapshot) (int, int) {
	used := snapshot.chat.ContextTokens
	if used == 0 {
		for _, msg := range activeChatMessages(snapshot.chat) {
			used += 8 + (len(msg.Text)+len(msg.Reasoning)+len(msg.ToolCallInfo.Response)+3)/4 + 1024*len(msg.Images)
			for _, v := range msg.Attachments {
				if v.Kind == common.AIChatAttachmentImage {
					used += 1024
				}
			}
		}
	}
	used += (len(common.ChatMessageText(snapshot.editing.Text, snapshot.attachments)) + 3) / 4
	for _, v := range snapshot.attachments {
		if v.Kind == common.AIChatAttachmentImage {
			used += 1024
		}
	}
	limit := snapshot.modelDetails.ContextLimit
	if limit <= 0 {
		limit = snapshot.modelDetails.InputLimit
	}
	return used, limit
}

// Capability labels belong to their own hover targets. Retain a combined
// description for search and assistive technology, including the old search terms.
func chatModelFeatures(lang *languageCatalog, m contract.AIModel, used int) chatview.ChatModelFeatures {
	var features chatview.ChatModelFeatures
	var warnings, labels []string
	if m.Chat == common.Unsupported {
		warnings = append(warnings, lang.translate("i18n:plugin_ai_chat_not_chat"))
	}
	if m.Deprecated {
		warnings = append(warnings, lang.translate("i18n:plugin_ai_chat_deprecated"))
	}
	if m.ContextLimit > 0 && used >= m.ContextLimit {
		warnings = append(warnings, lang.translate("i18n:plugin_ai_chat_limited_context"))
	}
	if len(warnings) > 0 {
		features.Warning = strings.Join(warnings, " · ")
		labels = append(labels, features.Warning)
	}
	if m.Reasoning == common.Supported || len(m.ReasoningEfforts) > 0 {
		features.Reasoning = lang.translate("i18n:plugin_ai_chat_reasoning")
		labels = append(labels, features.Reasoning)
	}
	if m.Images == common.Supported {
		features.Images = lang.translate("i18n:plugin_ai_chat_image_input")
		labels = append(labels, lang.translate("i18n:plugin_ai_command_vision"))
	}
	if m.Tools == common.Supported {
		features.Tools = lang.translate("i18n:plugin_ai_chat_tool_calling")
		labels = append(labels, lang.translate("i18n:ui_ai_chat_tools"))
	}
	if m.ContextLimit > 0 {
		features.Window = chatWindowLabel(m.ContextLimit)
		features.WindowTooltip = fmt.Sprintf(lang.translate("i18n:plugin_ai_chat_context_window"), m.ContextLimit)
		labels = append(labels, features.Window)
	}
	features.Description = strings.Join(labels, " · ")
	return features
}

// Keep the same searchable value as the picker's context column.
func chatWindowLabel(n int) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.3gM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.3gK", float64(n)/1000)
	case n > 0:
		return fmt.Sprint(n)
	default:
		return ""
	}
}

// Keep source indices stable while ranking compatible models ahead of unknown
// and explicitly incompatible options. A search still uses the user's match score.
type chatModelPreferences struct {
	pinyin        bool
	language      *languageCatalog
	models        map[aiModel]contract.AIModel
	images, tools bool
	tokens        int
}

func chatPreferences(lang *languageCatalog, models map[aiModel]contract.AIModel, chat chatData, text string, attachments []common.AIChatAttachment, pinyin bool) chatModelPreferences {
	image := func(v common.AIChatAttachment) bool { return v.Kind == common.AIChatAttachmentImage }
	pref := chatModelPreferences{language: lang, models: models, pinyin: pinyin, tokens: chat.ContextTokens, images: slices.ContainsFunc(attachments, image), tools: chatMentionTagsPresent(text)}
	for _, msg := range activeChatMessages(chat) {
		pref.images = pref.images || len(msg.Images) > 0 || slices.ContainsFunc(msg.Attachments, image)
		pref.tools = pref.tools || len(msg.Mentions) > 0 || msg.Role == "tool"
	}
	return pref
}

// Unknown metadata never removes a user-configured model from the picker.
func (p chatModelPreferences) score(m contract.AIModel) int {
	if m.Chat == common.Unsupported || p.images && m.Images == common.Unsupported || p.tools && m.Tools == common.Unsupported {
		return 3
	}
	if m.Deprecated || m.ContextLimit > 0 && p.tokens >= m.ContextLimit {
		return 2
	}
	if p.images && m.Images == common.UnknownCapability || p.tools && m.Tools == common.UnknownCapability {
		return 1
	}
	return 0
}
