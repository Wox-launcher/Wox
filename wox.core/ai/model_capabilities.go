package ai

import (
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
	"wox/common"
	"wox/setting"
	"wox/util"
)

// Live metadata is scoped to the configured account. In-flight model queries
// retain their old generation and cannot populate a replacement account's cache.
type liveCatalog struct {
	providers []modelProvider
	models    *util.HashMap[common.Model, ModelInfo]
}

type modelProvider struct {
	setting.AIProvider
	probeID [32]byte
}

var liveModels atomic.Pointer[liveCatalog]

func init() { SetModelProviders(nil) }

// SetModelProviders keeps just the endpoint identity required by offline lookups.
func SetModelProviders(providers []setting.AIProvider) {
	live := &liveCatalog{models: util.NewHashMap[common.Model, ModelInfo]()}
	for _, p := range providers {
		live.providers = append(live.providers, modelProvider{
			AIProvider: setting.AIProvider{Name: p.Name, Host: p.Host, Alias: p.Alias, APIFormat: p.APIFormat},
			probeID:    providerProbeID(p),
		})
	}
	liveModels.Store(live)
	select {
	case catalog.wake <- struct{}{}:
	default:
	}
}

// modelConfiguration deliberately keeps an unknown alias off first-party defaults.
func (live *liveCatalog) modelConfiguration(model common.Model) setting.AIProvider {
	if configs := live.providers; configs != nil {
		for _, config := range configs {
			if config.Name == model.Provider && config.Alias == model.ProviderAlias {
				p := config.AIProvider
				if p.Name == "openai" && p.APIFormat == common.AIProtocolAuto {
					p.APIFormat = selectOpenAIFormat(p, config.probeID, model.Name)
				}
				return p
			}
		}
		return setting.AIProvider{Name: model.Provider, Host: "unconfigured"}
	}
	return setting.AIProvider{Name: model.Provider}
}

// ModelDetails resolves a saved chat without requiring the picker to be open.
func ModelDetails(model common.Model) ModelInfo {
	live := liveModels.Load()
	info, _ := live.models.Load(model)
	info.Model = model
	return resolveModel(live.modelConfiguration(model), info)
}

// resolveModel projects provider facts onto the transport Wox actually uses.
// Only adapters with a verified encoder may offer an effort selector.
func resolveModel(config setting.AIProvider, info ModelInfo) ModelInfo {
	id := catalogID(config)
	format := openAIFormat(config, info.Name)
	if shard, ok := catalog.shards.Load(id); ok {
		if entry, ok := shard.Models[info.Name]; ok {
			live := info.ModelCapabilities
			info.ModelCapabilities = entry.ModelCapabilities
			if info.Chat == common.Supported && ((format == common.AIProtocolResponses && !entry.Responses) || (format == common.AIProtocolChatCompletions && !entry.ChatCompletions)) {
				info.Chat = common.Unsupported
			}
			if live.Images != common.UnknownCapability {
				info.Images = live.Images
			}
			if live.Tools != common.UnknownCapability {
				info.Tools = live.Tools
			}
			if live.ContextLimit > 0 {
				info.ContextLimit = live.ContextLimit
			}
			if info.ReasoningEfforts == nil && (id == "openai" || id == "deepseek" || id == "google") {
				info.ReasoningEfforts = entry.Efforts
				info.DefaultReasoningEffort = entry.DefaultEffort
			}
		}
	}
	if info.Provider.IsInstalledCLI() {
		info.Images = common.Unsupported
	}
	if !info.Provider.SupportsThinkingMode() {
		info.ThinkingToggle = common.Unsupported
	}
	if len(info.ReasoningEfforts) > 0 {
		info.Reasoning = common.Supported
	}
	if info.DefaultReasoningEffort != "" && !slices.Contains(info.ReasoningEfforts, info.DefaultReasoningEffort) {
		info.DefaultReasoningEffort = ""
	}
	// The catalog reports model-wide tools even for the legacy endpoint. Only
	// enforce this documented restriction when explicitly using that endpoint.
	if id == "openai" && format == common.AIProtocolChatCompletions {
		switch info.Name {
		case "gpt-6.3-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra", "gpt-6-astra", "gpt-6.1-sol":
			info.Tools = common.Unsupported
		}
	}
	return info
}

// routerCapabilities reads live gateway metadata only on the OpenRouter adapter.
func (m openAIModelObject) routerCapabilities() common.ModelCapabilities {
	var result common.ModelCapabilities
	var architecture struct {
		Input []string `json:"input_modalities"`
	}
	if json.Unmarshal(m.Architecture, &architecture) == nil && len(architecture.Input) > 0 {
		result.Images = common.Supports(slices.ContainsFunc(architecture.Input, func(v string) bool { return v == "image" || strings.HasPrefix(v, "image/") }))
	}
	var params []string
	if json.Unmarshal(m.SupportedParameters, &params) == nil && params != nil {
		result.Tools = common.Supports(slices.Contains(params, "tools"))
	}
	_ = json.Unmarshal(m.ContextLength, &result.ContextLimit)
	return result
}

// ChatCompatibility checks only messages that must be replayed, including required plugin tools.
func ChatCompatibility(chat common.AIChatData) string {
	info := ModelDetails(chat.Model)
	messages := chat.Conversations
	if n := len(chat.CompactionEntries); n > 0 {
		id := chat.CompactionEntries[n-1].FirstKeptConversationId
		if i := slices.IndexFunc(messages, func(m common.Conversation) bool { return id != "" && m.Id == id }); i >= 0 {
			messages = messages[i:]
		}
	}
	for _, message := range messages {
		if info.Images == common.Unsupported && (len(message.Images) > 0 || slices.ContainsFunc(message.Attachments, func(a common.AIChatAttachment) bool { return a.Kind == common.AIChatAttachmentImage })) {
			return "plugin_ai_chat_no_images"
		}
		if info.Tools == common.Unsupported && (message.Role == common.ConversationRoleTool || slices.ContainsFunc(message.Mentions, func(m common.AIMentionRef) bool { return m.Kind == common.AIMentionKindPlugin })) {
			return "plugin_ai_chat_no_tools"
		}
	}
	return ""
}
