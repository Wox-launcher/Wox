package chat

import (
	"context"
	"encoding/json"
	"errors"
	"wox/ai"
	"wox/common"
)

// Reserve room for output and estimation error. Unknown windows keep the
// original thresholds. Apply the margin after both input constraints.
func compactionBudget(model common.ModelCapabilities) (trigger, recent int) {
	window := model.ContextLimit
	if window <= 0 && model.InputLimit <= 0 {
		return aiChatCompactionTriggerEstimatedTokens, aiChatCompactionRecentTargetTokens
	}
	reserve := min(8192, window/4)
	if model.OutputLimit > 0 {
		reserve = min(reserve, model.OutputLimit)
	}
	input := window - reserve
	if model.InputLimit > 0 && (input <= 0 || model.InputLimit < input) {
		input = model.InputLimit
	}
	trigger = max(1, input-input/5)
	return trigger, max(1, trigger/2)
}

// Tool definitions consume context even on turns that never invoke a tool.
func estimateToolTokens(tools []common.Tool) int {
	total := 0
	for _, tool := range tools {
		var schema any = tool.InputSchema
		if tool.InputSchema == nil {
			schema = tool.Parameters
		}
		raw, _ := json.Marshal(schema)
		total += 12 + estimateTextTokens(tool.Name) + estimateTextTokens(tool.Description) + estimateTextTokens(string(raw))
	}
	return total
}

// CompactChat creates a checkpoint without sending a new user message. Recheck
// storage after the provider call so a concurrent turn or deletion always wins.
func (r *AIChatPlugin) CompactChat(ctx context.Context, id string, model common.Model) (common.AIChatData, error) {
	failed := errors.New(r.api.GetTranslation(ctx, "i18n:plugin_ai_chat_compact_failed"))
	chat, ok := r.GetChat(ctx, id)
	if !ok || chat.IsStreaming {
		return common.AIChatData{}, failed
	}
	previousCount := len(chat.CompactionEntries)
	chat.Model = model
	ctx, err := r.projectRequestContext(ctx, &chat)
	if err != nil {
		return common.AIChatData{}, err
	}
	ctx = r.prepareProjectResources(ctx)
	info := ai.ModelDetails(model)
	tools := r.chatTools(ctx, chat, info.ModelCapabilities)
	r.maybeAppendCompactionEntry(ctx, &chat, info.ModelCapabilities, estimateToolTokens(tools), true)
	if len(chat.CompactionEntries) == previousCount || ctx.Err() != nil {
		return common.AIChatData{}, failed
	}
	r.projectMu.Lock()
	defer r.projectMu.Unlock()
	stored, exists := r.loadChat(ctx, id)
	if _, busy := r.activeChatCancels.Load(id); busy || !exists || stored.UpdatedAt != chat.UpdatedAt || len(stored.Conversations) != len(chat.Conversations) || len(stored.CompactionEntries) != previousCount {
		return common.AIChatData{}, failed
	}
	stored.CompactionEntries = chat.CompactionEntries
	stored.ContextTokens = chat.CompactionEntries[previousCount].EstimatedTokensAfter
	r.saveChatLocked(ctx, stored)
	return stored, nil
}

// A text-only turn must not advertise discovery tools in the prompt either.
func (r *AIChatPlugin) chatTools(ctx context.Context, chat common.AIChatData, info common.ModelCapabilities) []common.Tool {
	if info.Tools == common.Unsupported {
		return nil
	}
	return r.initialToolsForRuntime(ctx, mentionIDs(chat.Conversations, common.AIMentionKindPlugin))
}
