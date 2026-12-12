package launcher

import (
	"strings"
	"testing"
	"wox/common"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// Exercise the picker, next-turn protection, and history wire format together.
func TestChatReasoningNextTurn(t *testing.T) {
	catalog := newAISettingsController(CommonDeps{})
	model := aiModel{Provider: "deepseek", Name: "work"}
	other := aiModel{Provider: "openai", Name: "other"}
	catalog.SetModels([]aiModel{model, other})
	catalog.modelInfo = map[aiModel]contract.AIModel{model: {ReasoningEfforts: []string{"low", "future"}}, other: {ModelCapabilities: common.ModelCapabilities{Images: common.Unsupported}}}
	state := &chatPreviewState{key: "test", chat: chatData{ID: "conversation", Model: model, IsStreaming: true}, editor: woxui.NewTextEditor("draft"), panel: chatReasoningPanel}
	app := bindTestApp(&App{aiSettings: catalog, chat: chatController{chatPreview: state}})
	items := app.chat.optionItems()
	if len(items) != 6 || items[5].title != "future" {
		t.Fatal(items)
	}
	app.chat.chooseChatOption(items[5])
	app.chat.applyChatResponse(chatData{ID: "conversation", Model: model})
	if state.chat.ReasoningEffort != "future" || state.chat.ThinkingMode != common.ChatThinkingModeThinking {
		t.Fatalf("selection lost: %+v", state.chat)
	}
	saved, err := chatDataToContract(state.chat)
	if err != nil || fromCoreChatData(saved).ReasoningEffort != "future" {
		t.Fatal(err, saved)
	}
	app.chat.selectChatModel(1)
	if state.chat.ChatReasoning != (common.ChatReasoning{}) {
		t.Fatal("model inherited an unrelated effort")
	}
	state.attachments = []common.AIChatAttachment{{Kind: common.AIChatAttachmentImage}}
	if app.chat.chatDraftProblem(nil) == "" || state.editor.State().Text != "draft" || len(state.attachments) != 1 {
		t.Fatal("image validation lost the draft")
	}
}

// A known compatible model should rank ahead of unknown and incompatible rows without changing source indices.
func TestChatCapabilityOrderingAndBudget(t *testing.T) {
	models := []aiModel{{Name: "text"}, {Name: "unknown"}, {Name: "vision"}}
	info := map[aiModel]contract.AIModel{
		models[0]: {ModelCapabilities: common.ModelCapabilities{Images: common.Unsupported}},
		models[2]: {ModelCapabilities: common.ModelCapabilities{Images: common.Supported, ContextLimit: 32768, DisplayName: "Photo Model"}},
	}
	pref := chatPreferences(&languageCatalog{}, info, chatData{}, "", []common.AIChatAttachment{{Kind: common.AIChatAttachmentImage}}, false)
	rows := chatCommandPaletteItems(models, nil, models[0], "", "models", pref)
	if len(rows) != 3 || rows[0].sourceIndex != 2 || rows[1].sourceIndex != 1 || !rows[2].current {
		t.Fatal(rows)
	}
	matches := chatCommandPaletteItems(models, nil, models[0], "photo", "models", pref)
	if len(matches) != 1 || matches[0].sourceIndex != 2 {
		t.Fatal(matches)
	}
	snap := chatPreviewSnapshot{chat: chatData{ContextTokens: 1100}, modelDetails: info[models[2]]}
	snap.editing.Text = strings.Repeat("x", 40)
	if used, limit := chatContextUsage(&snap); used != 1110 || limit != 32768 {
		t.Fatal(used, limit)
	}
}

// Mixed models have a second heading. A level-only provider needs a single list.
func TestChatReasoningMenuLabelsAndScroll(t *testing.T) {
	for _, provider := range []string{"deepseek", "openai"} {
		model := aiModel{Provider: provider, Name: "model"}
		catalog := newAISettingsController(CommonDeps{})
		catalog.modelInfo = map[aiModel]contract.AIModel{model: {ReasoningEfforts: []string{"low", "high", "future"}, DefaultReasoningEffort: "high"}}
		state := &chatPreviewState{key: "test", chat: chatData{Model: model}, editor: woxui.NewTextEditor(""), panel: chatReasoningPanel}
		app := bindTestApp(&App{aiSettings: catalog, chat: chatController{chatPreview: state}})
		app.language.translations = map[string]string{"plugin_ai_chat_effort_low": "低", "plugin_ai_chat_effort_high": "高", "plugin_ai_command_thinking_mode_provider_default": "默认"}
		items := app.chat.optionItems()
		first := len(items) - 4
		if items[first].title != "默认 (高)" || items[first+1].title != "低" || items[first+1].reasoning.ReasoningEffort != "low" || items[first+3].title != "future" {
			t.Fatal(items)
		}
		wantHeader, modes := float32(0), float32(0)
		if provider == "deepseek" {
			wantHeader, modes = 28, 32
			if !items[0].current || !items[first].current || strings.Contains(items[0].title, "高") {
				t.Fatal("default effort leaked into the mode selector")
			}
			for i := 0; i < first; i++ {
				if chatCommandItemOffset(items, i) != 0 {
					t.Fatal("mode buttons must share a row")
				}
			}
		}
		if top := chatCommandItemOffset(items, first); top != modes+wantHeader || chatCommandContentHeight(items) != modes+4*32+wantHeader {
			t.Fatalf("wrong group heading height for %s: %g", provider, top)
		}
		state.panelSelected = first
		state.panelViewport = 64
		state.panelScroll = chatCommandItemOffset(items, first)
		ensureChatCommandSelectionVisibleLocked(state, items)
		if state.panelScroll != modes {
			t.Fatal("keyboard hid the effort heading")
		}
	}
}

// A model with both capabilities must allow switching on, changing levels
// and clearing only the level without closing the menu between the two choices.
func TestChatThinkingAndEffortSelection(t *testing.T) {
	model := aiModel{Provider: "deepseek", Name: "flash"}
	catalog := newAISettingsController(CommonDeps{})
	catalog.modelInfo = map[aiModel]contract.AIModel{model: {ReasoningEfforts: []string{"low", "high"}, DefaultReasoningEffort: "high"}}
	state := &chatPreviewState{key: "test", chat: chatData{Model: model}, editor: woxui.NewTextEditor(""), panel: chatReasoningPanel, panelViewport: 240}
	app := bindTestApp(&App{aiSettings: catalog, chat: chatController{chatPreview: state}})
	app.language.translations = map[string]string{"plugin_ai_chat_thinking_on": "On", "plugin_ai_chat_effort_low": "Low"}
	key := func(k woxui.Key) {
		t.Helper()
		if !app.chat.chatOptionKey(woxui.KeyEvent{Down: true, Key: k}) {
			t.Fatal(k)
		}
	}
	key(woxui.KeyArrowRight)
	key(woxui.KeyArrowRight)
	key(woxui.KeyEnter)
	if state.panel != chatReasoningPanel || state.panelSelected != 3 || state.chat.ThinkingMode != common.ChatThinkingModeThinking {
		t.Fatal("turning thinking on must reveal efforts")
	}
	key(woxui.KeyArrowDown)
	key(woxui.KeyEnter)
	if state.panel != "" || state.chat.ReasoningEffort != "low" || chatReasoningLabel(&app.language, state.chat, catalog.modelInfo[model]) != "On · Low" {
		t.Fatal("effort missing")
	}
	state.panel = chatReasoningPanel
	items := app.chat.optionItems()
	if !items[2].current || !items[4].current || items[3].current {
		t.Fatal("mode and effort should both be marked")
	}
	app.chat.chooseChatOption(items[2])
	if state.chat.ReasoningEffort != "low" {
		t.Fatal("turning thinking on again lost effort")
	}
	app.chat.chooseChatOption(app.chat.optionItems()[3])
	if state.chat.ReasoningEffort != "" || state.chat.ThinkingMode != common.ChatThinkingModeThinking {
		t.Fatal("default effort reset the switch")
	}
	state.panel = chatReasoningPanel
	app.chat.chooseChatOption(app.chat.optionItems()[5])
	if state.chat.ReasoningEffort != "high" {
		t.Fatal("high not applied")
	}
	state.panel = chatReasoningPanel
	app.chat.chooseChatOption(app.chat.optionItems()[1])
	state.panel = chatReasoningPanel
	if state.chat.ReasoningEffort != "" || state.chat.ThinkingMode != common.ChatThinkingModeNonThinking || len(app.chat.optionItems()) != 3 {
		t.Fatal("off kept an effort")
	}
	app.chat.chooseChatOption(app.chat.optionItems()[0])
	if state.chat.ChatReasoning != (common.ChatReasoning{}) {
		t.Fatal("auto must omit both parameters")
	}
}

// Providers that expose only one control must never acquire a second request parameter.
func TestChatSingleReasoningControl(t *testing.T) {
	for _, provider := range []string{"openai", "siliconflow"} {
		model := aiModel{Provider: provider, Name: "single"}
		info := contract.AIModel{}
		if provider == "openai" {
			info.ReasoningEfforts = []string{"low", "high"}
		}
		catalog := newAISettingsController(CommonDeps{})
		catalog.modelInfo = map[aiModel]contract.AIModel{model: info}
		state := &chatPreviewState{key: "test", chat: chatData{Model: model}, editor: woxui.NewTextEditor("draft"), panel: chatReasoningPanel}
		app := bindTestApp(&App{aiSettings: catalog, chat: chatController{chatPreview: state}})
		options := app.chat.optionItems()
		if len(options) != 3 {
			t.Fatalf("unexpected choices for %s: %+v", provider, options)
		}
		for _, item := range options {
			if item.modeChoice != (provider == "siliconflow") || item.effortHeader {
				t.Fatalf("mixed control for %s: %+v", provider, item)
			}
		}
		app.chat.chooseChatOption(options[2])
		want := common.ChatReasoning{ReasoningEffort: "high"}
		if provider == "siliconflow" {
			want = common.ChatReasoning{ThinkingMode: common.ChatThinkingModeThinking}
		}
		if state.panel != "" || state.chat.ChatReasoning != want {
			t.Fatalf("unexpected selection for %s: %+v", provider, state.chat.ChatReasoning)
		}
	}
}
