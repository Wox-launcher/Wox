package chat

import (
	"context"
	"strings"
	"testing"
	"wox/ai"
	"wox/common"
	"wox/setting"
)

type checkpointAPI struct {
	emptyChatAPI
	fail bool
}

// A deterministic summary keeps tests independent of network and configured accounts.
func (a checkpointAPI) AIChatStream(ctx context.Context, model common.Model, messages []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error {
	if a.fail {
		callback(common.ChatStreamData{Status: common.ChatStreamStatusError, Data: "provider error"})
	} else {
		callback(common.ChatStreamData{Status: common.ChatStreamStatusFinished, Data: "short summary"})
	}
	return nil
}

// TestChatCompactionBudget covers unknown, constrained, and large context windows.
func TestChatCompactionBudget(t *testing.T) {
	for _, tc := range []struct {
		limits  common.ModelCapabilities
		trigger int
	}{
		{common.ModelCapabilities{}, 24000},
		{common.ModelCapabilities{ContextLimit: 32768, InputLimit: 28000, OutputLimit: 4096}, 22400},
		{common.ModelCapabilities{ContextLimit: 8192}, 4916},
		{common.ModelCapabilities{InputLimit: 10000}, 8000},
		{common.ModelCapabilities{ContextLimit: 1000000}, 793447},
	} {
		trigger, recent := compactionBudget(tc.limits)
		if trigger != tc.trigger || recent != trigger/2 {
			t.Errorf("budget %+v = %d/%d", tc.limits, trigger, recent)
		}
	}
	if estimateTextTokens("四个汉字") < 3 {
		t.Fatal("CJK tokens underestimated")
	}
	if estimateToolTokens([]common.Tool{{Name: "tool", InputSchema: map[string]any{"description": strings.Repeat("data", 100)}}}) < 100 {
		t.Fatal("missing tool schema")
	}
}

// TestChatManualCheckpointPreservesHistory verifies errors and summaries never replace the original messages.
func TestChatManualCheckpointPreservesHistory(t *testing.T) {
	// Pin the text-only combination explicitly. Auto now enables tools on Responses.
	ai.SetModelProviders([]setting.AIProvider{{Name: "openai", APIFormat: common.AIProtocolChatCompletions}})
	t.Cleanup(func() { ai.SetModelProviders(nil) })
	r := newChatStorageTestPlugin(t)
	model := common.Model{Name: "gpt-6.3-astra", Provider: "openai"}
	saved := common.AIChatData{Id: "compact", Model: model, ChatReasoning: common.ChatReasoning{ReasoningEffort: "high"}, Conversations: []common.Conversation{
		{Id: "q1", Role: common.ConversationRoleUser, Text: strings.Repeat("question", 200)},
		{Id: "a1", Role: common.ConversationRoleAssistant, Text: "answer"},
		{Id: "q2", Role: common.ConversationRoleUser, Text: "latest"},
	}}
	r.api = checkpointAPI{fail: true}
	r.saveChat(t.Context(), saved)
	if _, err := r.CompactChat(t.Context(), saved.Id, model); err == nil {
		t.Fatal("error was stored as summary")
	}
	r.api = checkpointAPI{}
	chat, err := r.CompactChat(t.Context(), saved.Id, model)
	if err != nil {
		t.Fatal(err)
	}
	if len(chat.CompactionEntries) != 1 || chat.CompactionEntries[0].FirstKeptConversationId != "q2" || chat.CompactionEntries[0].Summary != "short summary" || chat.ContextTokens <= 0 {
		t.Fatalf("checkpoint %+v", chat.CompactionEntries)
	}
	got, ok := r.GetChat(t.Context(), chat.Id)
	if !ok || len(got.Conversations) != 3 || got.Conversations[0].Text != saved.Conversations[0].Text || got.ReasoningEffort != "high" {
		t.Fatal("history was rewritten")
	}
	runtime := r.buildRuntimeRequestContext(t.Context(), &got)
	if len(runtime.Tools) > 0 || runtime.Conversations[len(runtime.Conversations)-1].Id != "q2" {
		t.Fatal("invalid text-only request")
	}
}
