package launcher

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"wox/ai"
	"wox/common"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

func TestChatDataContractRoundTrip(t *testing.T) {
	source := chatData{
		ID: "chat-1", Title: "Architecture", Model: aiModel{Name: "gpt", Provider: "openai", ProviderAlias: "work"},
		Conversations: []chatConversation{{
			ID: "message-1", Role: "user", Text: "hello",
			Images:    []woxImage{{ImageType: "emoji", ImageData: "👋"}},
			SkillRefs: []chatSkillRef{{ID: "skill-1", Name: "Review", Path: "/tmp/review", Source: "local"}},
			Mentions:  []chatMentionRef{{Kind: "plugin", ID: "notes", Name: "Notes"}},
		}},
	}
	contractChat, err := chatDataToContract(source)
	if err != nil {
		t.Fatalf("chatDataToContract returned error: %v", err)
	}
	if contractChat.Id != "chat-1" || contractChat.Model != (common.Model{Name: "gpt", Provider: "openai", ProviderAlias: "work"}) {
		t.Fatalf("contract chat = %+v", contractChat)
	}
	roundTrip, err := chatDataFromContract(contractChat)
	if err != nil {
		t.Fatalf("chatDataFromContract returned error: %v", err)
	}
	if roundTrip.ID != source.ID || len(roundTrip.Conversations) != 1 || roundTrip.Conversations[0].Text != "hello" || len(roundTrip.Conversations[0].Images) != 1 {
		t.Fatalf("round trip chat = %+v", roundTrip)
	}
}

func TestChatRenderItemsCollapseCompletedReasoningRound(t *testing.T) {
	conversations := []chatConversation{
		{ID: "user-1", Role: "user", Text: "hello", Timestamp: 1_000},
		{ID: "assistant-1", Role: "assistant", Text: "answer", Reasoning: "process", Timestamp: 2_400},
	}

	collapsed := chatRenderItems(conversations, false, nil)
	if len(collapsed) != 3 || collapsed[1].kind != "round" || collapsed[1].roundExpanded || !collapsed[2].hideReasoning || !collapsed[2].showMeta {
		t.Fatalf("collapsed render items = %+v", collapsed)
	}
	if collapsed[1].roundStart != 1_000 || collapsed[1].roundEnd != 2_400 {
		t.Fatalf("round span = %d-%d, want user-to-assistant timestamps", collapsed[1].roundStart, collapsed[1].roundEnd)
	}
	lang := &languageCatalog{translations: map[string]string{"ui_ai_chat_duration_seconds": "%ss", "ui_ai_chat_duration_minutes": "%dm"}}
	if duration := formatChatRoundDuration(lang, collapsed[1].roundStart, collapsed[1].roundEnd); duration != "1s" {
		t.Fatalf("single-assistant round duration = %q, want 1s", duration)
	}
	expanded := chatRenderItems(conversations, false, map[string]bool{collapsed[1].roundID: true})
	if len(expanded) != 4 || !expanded[1].roundExpanded || expanded[2].conversation.Reasoning != "process" || expanded[2].conversation.Text != "" {
		t.Fatalf("expanded render items = %+v", expanded)
	}
	streaming := chatRenderItems(conversations, true, nil)
	if len(streaming) != 2 || streaming[1].kind == "round" || streaming[1].hideReasoning {
		t.Fatalf("streaming render items = %+v", streaming)
	}
	if duration := formatChatRoundDuration(lang, 1_000, 62_400); duration != "1m 1s" {
		t.Fatalf("duration = %q", duration)
	}
}

func TestChatRenderItemsGroupsConsecutiveToolCalls(t *testing.T) {
	tools := []chatConversation{
		{ID: "tool-1", Role: "tool", ToolCallInfo: chatToolCallInfo{Name: "web_search", Status: "succeeded"}},
		{ID: "tool-2", Role: "tool", ToolCallInfo: chatToolCallInfo{Name: "web_fetch", Status: "running"}},
	}

	items := chatRenderItems(tools, true, nil)
	if len(items) != 1 || items[0].kind != "tool-activity" || len(items[0].tools) != 2 || items[0].roundExpanded {
		t.Fatalf("tool activity = %+v", items)
	}
	expanded := chatRenderItems(tools, true, map[string]bool{items[0].roundID: true})
	if !expanded[0].roundExpanded {
		t.Fatal("tool activity did not retain its disclosure state")
	}
	if status := chatToolActivityStatus(tools); status != "running" {
		t.Fatalf("tool activity status = %q, want running", status)
	}
	tools[0].ToolCallInfo.Status = "failed"
	if status := chatToolActivityStatus(tools); status != "running" {
		t.Fatalf("a past failure hid the active tool: %s", status)
	}
	tools[1].ToolCallInfo.Status = "succeeded"
	if status := chatToolActivityStatus(tools); status != "failed" {
		t.Fatalf("failed tool activity status = %q", status)
	}
}

func TestChatToolOriginLabel(t *testing.T) {
	if got := chatToolOriginLabel(chatToolCallInfo{Name: "search", Source: "mcp", Server: "ddg-search"}); got != "ddg-search/search" {
		t.Fatalf("mcp origin = %q", got)
	}
	if got := chatToolOriginLabel(chatToolCallInfo{Name: "web_search", Source: "builtin"}); got != "builtin/web_search" {
		t.Fatalf("builtin origin = %q", got)
	}
	if got := chatToolOriginLabel(chatToolCallInfo{Name: "search"}); got != "search" {
		t.Fatalf("unknown origin = %q", got)
	}
}

func TestChatToolCallFromContractFillsOriginFromRegistry(t *testing.T) {
	ai.GetToolRegistry().Register(common.Tool{
		Name:         "origin_contract_search",
		Source:       common.ToolSourceMCP,
		ServerConfig: &common.AIChatMCPServerConfig{Name: "ddg-search"},
	})
	t.Cleanup(func() {
		ai.GetToolRegistry().Unregister("origin_contract_search")
	})

	got := chatToolCallFromContract(common.ToolCallInfo{Id: "call-1", Name: "origin_contract_search"})
	if got.Source != string(common.ToolSourceMCP) || got.Server != "ddg-search" {
		t.Fatalf("contract origin = %+v", got)
	}

	persisted := chatToolCallFromContract(common.ToolCallInfo{
		Id: "call-2", Name: "search", Source: common.ToolSourceBuiltin,
	})
	if persisted.Source != string(common.ToolSourceBuiltin) || persisted.Server != "" {
		t.Fatalf("persisted origin should not be overwritten = %+v", persisted)
	}
}

func TestFormatChatQuoteMessageKeepsReferenceAboveFollowUp(t *testing.T) {
	got := common.ChatMessageText("What does this mean?", []common.AIChatAttachment{{Kind: common.AIChatAttachmentQuote, Text: "line 1\nline 2"}})
	want := "Quoted reference:\n> line 1\n> line 2\n\nWhat does this mean?"
	if got != want {
		t.Fatalf("quote message = %q, want %q", got, want)
	}
}

func TestChatPreviewDataDecodesInitialAttachments(t *testing.T) {
	var data chatPreviewData
	if err := json.Unmarshal([]byte(`{"ActiveChat":{"Id":"chat-1"},"InitialAttachments":[{"ID":"quote-1","Kind":"quote","Text":"selected text"}]}`), &data); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if data.ActiveChat.ID != "chat-1" || len(data.InitialAttachments) != 1 || data.InitialAttachments[0].Text != "selected text" {
		t.Fatalf("preview data = %+v", data)
	}
}

func TestChatAttachmentsRoundTripAndRestoreForEditing(t *testing.T) {
	attachments := []common.AIChatAttachment{{ID: "quote-1", Kind: common.AIChatAttachmentQuote, Text: "literal {skill:Example}\nline 2"}, {ID: "quote-2", Kind: common.AIChatAttachmentQuote, Text: "second quote"}}
	source := chatData{ID: "chat", Conversations: []chatConversation{{ID: "message", Role: "user", Text: "Explain", Attachments: attachments}}}
	contract, err := chatDataToContract(source)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := chatDataFromContract(contract)
	if err != nil {
		t.Fatal(err)
	}
	for _, restored := range []chatData{decoded, fromCoreChatData(contract), cloneChatData(source)} {
		if !reflect.DeepEqual(restored.Conversations[0].Attachments, attachments) {
			t.Fatalf("lost attachments: %+v", restored)
		}
	}
	app := bindTestApp(&App{chat: chatController{chatPreview: &chatPreviewState{chat: decoded, editor: woxui.NewTextEditor("")}}})
	app.chat.editChatConversation("message")
	if app.chat.chatPreview.editor.State().Text != "Explain" || !reflect.DeepEqual(app.chat.chatPreview.attachments, attachments) {
		t.Fatal("editing failed to restore separate instructions and attachments")
	}
	if unresolvedChatSkillTag(app.chat.chatPreview.editor.State().Text, nil) != "" {
		t.Fatal("quoted skill tag entered the editor")
	}
	app.chat.dismissChatAttachment("quote-1")
	if len(app.chat.chatPreview.attachments) != 1 || app.chat.chatPreview.attachments[0].ID != "quote-2" {
		t.Fatal("dismiss should remove only the selected attachment")
	}
	if !reflect.DeepEqual(contract.Conversations[0].Attachments, attachments) {
		t.Fatal("draft mutation changed history")
	}
	if got := chatConversationClipboardText(source.Conversations[0]); got != common.ChatMessageText("Explain", attachments) {
		t.Fatalf("copy text = %q", got)
	}
}

func TestNewChatClearsDraftAttachments(t *testing.T) {
	app := bindTestApp(&App{chat: chatController{chatPreview: &chatPreviewState{chat: chatData{Model: aiModel{Name: "model"}}, editor: woxui.NewTextEditor("old question"), attachments: []common.AIChatAttachment{{ID: "old", Kind: common.AIChatAttachmentQuote, Text: "old reference"}}}}})
	app.chat.startNewChat()
	if len(app.chat.chatPreview.attachments) != 0 || app.chat.chatPreview.editor.State().Text != "" {
		t.Fatal("new chat retained the previous draft")
	}
}

func TestNewChatLeavesActiveResponseRunning(t *testing.T) {
	app := bindTestApp(&App{
		chat: chatController{
			chatPreview: &chatPreviewState{
				chat:    chatData{ID: "streaming", Model: aiModel{Name: "model"}, IsStreaming: true, Conversations: []chatConversation{{ID: "u", Role: "user", Text: "hi"}}},
				editor:  woxui.NewTextEditor("draft"),
				sending: true,
				chats:   []chatData{{ID: "streaming", Title: "streaming", IsStreaming: true, IsSummary: true}},
			},
		},
	})
	app.chat.startNewChat()
	if app.chat.chatPreview.error != "" {
		t.Fatalf("new chat error = %q, want empty", app.chat.chatPreview.error)
	}
	if app.chat.chatPreview.chat.ID == "streaming" || app.chat.chatPreview.sending || app.chat.chatPreview.chat.IsStreaming {
		t.Fatal("new draft should not inherit the previous stream")
	}
	if len(app.chat.chatPreview.chats) == 0 || app.chat.chatPreview.chats[0].ID != "streaming" || !app.chat.chatPreview.chats[0].IsStreaming {
		t.Fatal("previous conversation must keep streaming in history")
	}
}

func TestSelectChatHistoryLeavesActiveResponseRunning(t *testing.T) {
	other := common.AIChatData{Id: "other", Title: "Other", Conversations: []common.Conversation{{Id: "u", Role: common.ConversationRoleUser, Text: "old"}}}
	app := bindTestApp(&App{
		lifecycleCtx: context.Background(),
		services:     chatHistoryTestServices{chat: other},
		chat: chatController{
			chatPreview: &chatPreviewState{
				chat:    chatData{ID: "streaming", Model: aiModel{Name: "model"}, IsStreaming: true, Conversations: []chatConversation{{ID: "u", Role: "user", Text: "hi"}}},
				editor:  woxui.NewTextEditor(""),
				sending: true,
				chats: []chatData{
					{ID: "streaming", Title: "streaming", IsStreaming: true, IsSummary: true},
					{ID: "other", Title: "Other", IsSummary: true},
				},
			},
		},
	})
	app.chat.selectChatHistory("other")
	if app.chat.chatPreview.error != "" {
		t.Fatalf("switch error = %q, want empty", app.chat.chatPreview.error)
	}
	if app.chat.chatPreview.chat.ID != "other" || app.chat.chatPreview.sending {
		t.Fatal("switch should show the selected chat without stopping the previous stream")
	}
	if !app.chat.chatPreview.chats[0].IsStreaming || app.chat.chatPreview.chats[0].ID != "streaming" {
		t.Fatal("background stream summary was cleared")
	}
	if app.chat.chatPreview.panel != "history" || app.chat.chatPreview.panelSelected != 1 {
		t.Fatalf("history panel = %q selected %d, want stay open on the chosen row", app.chat.chatPreview.panel, app.chat.chatPreview.panelSelected)
	}
}

func TestSelectChatHistoryKeepsSidebarOpen(t *testing.T) {
	current := chatData{ID: "current", Title: "Current", Conversations: []chatConversation{{ID: "u", Role: "user", Text: "hi"}}}
	app := bindTestApp(&App{
		chat: chatController{
			chatPreview: &chatPreviewState{
				chat: current, editor: woxui.NewTextEditor(""), panel: "history", panelSelected: 0,
				chats: []chatData{current, {ID: "other", Title: "Other", IsSummary: true}},
			},
		},
	})
	app.chat.selectChatHistory("current")
	if app.chat.chatPreview.panel != "history" || app.chat.chatPreview.panelSelected != 0 {
		t.Fatalf("reselecting the current chat closed the sidebar: panel=%q selected=%d", app.chat.chatPreview.panel, app.chat.chatPreview.panelSelected)
	}

	app.chat.startNewChat()
	if app.chat.chatPreview.panel != "history" {
		t.Fatalf("new chat from the sidebar closed it: panel=%q", app.chat.chatPreview.panel)
	}
}

func TestApplyChatResponseUpdatesBackgroundStreamOnly(t *testing.T) {
	app := bindTestApp(&App{
		chat: chatController{
			chatPreview: &chatPreviewState{
				chat:  chatData{ID: "current", Title: "current"},
				chats: []chatData{{ID: "background", Title: "bg", IsStreaming: true, IsSummary: true}},
			},
		},
	})
	app.chat.applyChatResponse(chatData{
		ID: "background", Title: "updated", IsStreaming: true,
		Conversations: []chatConversation{{ID: "a", Role: "assistant", Text: "hello"}},
	})
	if app.chat.chatPreview.chat.ID != "current" || app.chat.chatPreview.chat.Title != "current" {
		t.Fatal("background snapshot replaced the visible chat")
	}
	if app.chat.chatPreview.chats[0].ID != "background" || app.chat.chatPreview.chats[0].Title != "updated" || !app.chat.chatPreview.chats[0].IsStreaming {
		t.Fatal("background stream summary was not mirrored")
	}
}

type chatHistoryTestServices struct {
	contract.Services
	chat common.AIChatData
}

func TestSelectedModelSurvivesStreamingSnapshotsUntilNextSend(t *testing.T) {
	oldModel := aiModel{Name: "old", Provider: "openai"}
	nextModel := aiModel{Name: "next", Provider: "openai"}
	aiSettings := newAISettingsController(CommonDeps{Translate: func(s string) string { return s }})
	aiSettings.SetModels([]aiModel{nextModel})
	persisted := make(chan common.Model, 1)
	app := bindTestApp(&App{
		lifecycleCtx: context.Background(),
		aiSettings:   aiSettings,
		services:     chatModelTestServices{persisted: persisted},
		chat:         chatController{chatPreview: &chatPreviewState{active: true, chat: chatData{ID: "chat", Model: oldModel, IsStreaming: true}}},
	})
	app.chat.selectChatModel(0)
	select {
	case <-persisted:
	case <-time.After(5 * time.Second):
		t.Fatal("selected model was not persisted")
	}
	for _, streaming := range []bool{true, false} {
		app.chat.applyChatResponse(chatData{ID: "chat", Model: oldModel, IsStreaming: streaming})
		if app.chat.chatPreview.chat.Model != nextModel {
			t.Fatal("a server snapshot replaced the model selected for the next send")
		}
	}
	_, _, request := beginChatRequestLocked(app.chat.chatPreview)
	if request.Model != nextModel || app.chat.chatPreview.nextModel != nil {
		t.Fatal("next request did not consume the selected model")
	}
}

type chatModelTestServices struct {
	contract.Services
	persisted chan common.Model
}

func (s chatModelTestServices) SetDefaultChatModel(_ context.Context, _ string, model common.Model) error {
	s.persisted <- model
	return nil
}

func (s chatHistoryTestServices) ChatByID(context.Context, string, string) (common.AIChatData, error) {
	return s.chat, nil
}

func TestChatWaitingForResponse(t *testing.T) {
	user := chatConversation{Role: "user", Text: "hello"}
	cases := []struct {
		name      string
		messages  []chatConversation
		streaming bool
		want      bool
	}{
		{"sent", []chatConversation{user}, true, true},
		{"empty assistant", []chatConversation{user, {Role: "assistant", Text: "  "}}, true, true},
		{"first token", []chatConversation{user, {Role: "assistant", Text: "Hello"}}, true, false},
		{"reasoning", []chatConversation{user, {Role: "assistant", Reasoning: "Thinking"}}, true, false},
		{"tool", []chatConversation{user, {Role: "tool"}}, true, false},
		{"stopped or failed", []chatConversation{user}, false, false},
		{"previous reply", []chatConversation{user, {Role: "assistant", Text: "old"}, user}, true, true},
		{"no user", nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := chatWaitingForResponse(tc.messages, tc.streaming); got != tc.want {
				t.Fatalf("waiting = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestDeletedActiveChatStaysOutOfHistory covers the transition to a new draft.
func TestDeletedActiveChatStaysOutOfHistory(t *testing.T) {
	state := &chatPreviewState{
		chat:   chatData{ID: "deleted", ProjectID: "project", Model: aiModel{Name: "model"}, Conversations: []chatConversation{{Role: "user", Text: "hello"}}},
		chats:  []chatData{{ID: "deleted", IsSummary: true}, {ID: "other", IsSummary: true}},
		editor: woxui.NewTextEditor("draft"),
	}
	app := bindTestApp(&App{chat: chatController{chatPreview: state}})
	app.chat.applyDeletedChat("deleted")
	if len(state.chats) != 1 || state.chats[0].ID != "other" {
		t.Fatalf("history after delete = %+v", state.chats)
	}
	if state.chat.ID == "" || state.chat.ID == "deleted" || state.chat.ProjectID != "project" || state.chat.Model.Name != "model" || len(state.chat.Conversations) != 0 {
		t.Fatalf("new draft = %+v", state.chat)
	}
	app.chat.startNewChat()
	if len(state.chats) != 1 || state.chats[0].ID != "other" {
		t.Fatalf("empty draft appeared in history: %+v", state.chats)
	}
}

// chatQuestionTestServices records the wire answer separately from the option's display title.
type chatQuestionTestServices struct {
	chatHistoryTestServices
	answers chan string
}

func (s chatQuestionTestServices) AnswerAIQuestion(_ context.Context, _, _, answer string) error {
	s.answers <- answer
	return nil
}

func TestChatQuestionKeysPreserveDraftAndIgnoreEmptyAnswers(t *testing.T) {
	for _, want := range []string{"stable-value", "custom answer", "keyboard answer", "User cancelled"} {
		t.Run(want, func(t *testing.T) {
			app := newChatAttachmentTestApp(t)
			answers := make(chan string, 1)
			app.chat.services = chatQuestionTestServices{answers: answers}
			state := app.chat.chatPreview
			state.question = &aiQuestion{QuestionID: "q1", Question: "Choose", Options: []aiQuestionOption{{Title: "Choice", Value: "stable-value"}, {Title: "Other"}}}
			state.questionEditor = woxui.NewTextEditor("  ")
			host := widget.NewHost(app.buildChatWindow)
			host.AttachServices(&chatEditorHostServices{})
			defer host.Dispose()
			frame := func() {
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 640, Height: 480}, PixelSize: woxui.PixelSize{Width: 1280, Height: 960}, Scale: 2, WindowFocused: true})
			}
			frame()
			click := func(id string) {
				t.Helper()
				for _, node := range host.Snapshot().Tree.Nodes {
					if node.AutomationID == id {
						b := node.Bounds
						for _, kind := range []woxui.PointerEventKind{woxui.PointerDown, woxui.PointerUp} {
							host.Pointer(woxui.PointerEvent{Kind: kind, Position: woxui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}, Button: woxui.PointerButtonPrimary})
						}
						return
					}
				}
				t.Fatalf("missing control %s", id)
			}
			press := func(key woxui.Key) {
				t.Helper()
				if !app.dispatchWindowKey(woxui.KeyEvent{Key: key, Down: true}, host, common.AIChatPluginID, nil, app.chat.onDedicatedChatKey) {
					t.Fatalf("key %v unhandled", key)
				}
			}
			if want == "custom answer" {
				click("chat-question-q1-1")
			} else {
				press(woxui.KeyArrowDown)
			}
			frame()
			frame()
			press(woxui.KeyEnter)
			if state.question == nil || state.questionSelected != 1 {
				t.Fatal("blank custom answer closed the question")
			}
			switch want {
			case "stable-value":
				press(woxui.KeyArrowUp)
				frame()
				press(woxui.KeyEnter)
			case "custom answer", "keyboard answer":
				if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: want}) {
					t.Fatalf("answer field did not receive typing, focused %s", host.FocusedKey())
				}
				frame()
				if want == "custom answer" {
					click("chat-question-submit")
				} else {
					press(woxui.KeyEnter)
				}
			default:
				press(woxui.KeyEscape)
			}
			select {
			case got := <-answers:
				if got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("answer did not reach the tool")
			}
			if state.question != nil || state.editor.State().Text != "keep this draft" || len(state.attachments) != 1 {
				t.Fatal("question changed draft or left a stale panel")
			}
			state.editor.SetText("  ", false)
			frame()
			press(woxui.KeyEnter)
			if state.error != "" || state.sending || state.chat.IsStreaming {
				t.Fatal("blank Enter should leave the composer idle")
			}
		})
	}
}

func TestChatStopResolvesOnlyOriginalQuestion(t *testing.T) {
	for _, replaced := range []bool{false, true} {
		app := newChatAttachmentTestApp(t)
		state := app.chat.chatPreview
		state.chat.IsStreaming = true
		state.question = &aiQuestion{QuestionID: "pending"}
		state.questionEditor = woxui.NewTextEditor("pending")
		service := blockingStopChatServices{started: make(chan struct{}), release: make(chan struct{})}
		app.chat.services = service
		done := make(chan struct{})
		app.chat.runOnUI = func(_ string, fn func()) error { fn(); close(done); return nil }
		app.chat.stopChatMessage()
		<-service.started
		if replaced {
			state.question = &aiQuestion{QuestionID: "replacement"}
		}
		close(service.release)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("stop did not return")
		}
		if (state.question != nil) != replaced || (state.questionEditor != nil) != replaced || state.editor.State().Text != "keep this draft" {
			t.Fatal("stop affected the wrong editor")
		}
	}
}

func TestChatToolSummarySeparatesActiveAndCompletedCalls(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{
		"ui_ai_chat_tool_activity_status_running": "Running", "ui_ai_chat_tool_action_web_fetch": "Fetch page",
		"ui_ai_chat_tools_completed": "%d completed", "ui_ai_chat_tools_failed": "%d failed",
		"ui_ai_chat_duration_seconds": "%s s", "ui_ai_chat_duration_milliseconds": "%d ms",
		"ui_ai_chat_round_worked_duration": "Took %s", "ui_ai_chat_waiting_answer": "Waiting for your answer",
	}
	tools := []chatConversation{
		{Role: "tool", ID: "search", ToolCallInfo: chatToolCallInfo{Source: "builtin", Name: "web_search", Status: "succeeded"}},
		{Role: "tool", ID: "fetch", ToolCallInfo: chatToolCallInfo{Source: "builtin", Name: "web_fetch", Status: "running"}},
	}
	summary, leading := app.chatToolSummary(tools, chatToolActivityStatus(tools))
	if leading != "document" || summary != "Running · Fetch page · 1 completed" {
		t.Fatalf("summary=%q, leading=%s", summary, leading)
	}
	tools[1].ToolCallInfo.Name = "ask_user"
	summary, leading = app.chatToolSummary(tools, chatToolActivityStatus(tools))
	if summary != "Waiting for your answer · 1 completed" || leading != "question" {
		t.Fatalf("question status=%q", summary)
	}
	if name := app.chatToolActionLabel(chatToolCallInfo{Name: "web_fetch", Source: "mcp", Server: "remote"}); name != "remote/web_fetch" {
		t.Fatalf("MCP tool lost its origin: %q", name)
	}
	tools[1].ToolCallInfo.Status = "failed"
	messages := append([]chatConversation{{Role: "user", Timestamp: 1000}}, tools...)
	messages = append(messages, chatConversation{ID: "result", Role: "assistant", Text: "answer", Timestamp: 19000})
	round := chatRenderItems(messages, false, nil)[1]
	props := app.chatRoundProps(round, defaultPalette().componentTheme(), nil)
	if props.RoundLabel != "Took 18 s · 1 failed" || props.ToolStatus != "failed" {
		t.Fatalf("collapsed failure = %q", props.RoundLabel)
	}
	for ms, want := range map[int64]string{150: "150 ms", 1000: "1 s", 3650: "3.7 s"} {
		if got := chatToolDuration(&app.language, 1000, 1000+ms); got != want {
			t.Fatalf("duration %d = %q", ms, got)
		}
	}
	if chatToolDuration(&app.language, 0, time.Now().UnixMilli()) != "" {
		t.Fatal("missing tool start produced a bogus duration")
	}
}
