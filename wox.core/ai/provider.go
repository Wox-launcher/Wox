package ai

import (
	"context"
	"errors"
	"wox/common"
	"wox/setting"
)

var ChatStreamNoContentErr = errors.New("chat stream no content")

// ErrChatIterationLimit marks a provider's terminal turn limit.
var ErrChatIterationLimit = errors.New("chat iteration limit reached")

var providerFactories = map[common.ProviderName]func(ctx context.Context, providerSetting setting.AIProvider) Provider{}

// ModelInfo carries live catalog metadata separately from the persisted model identity.
type ModelInfo struct {
	common.Model
	common.ModelCapabilities
	ReasoningEfforts       []string
	DefaultReasoningEffort string
}

type Provider interface {
	GetIcon() common.WoxImage
	GetDefaultHost() string
	ChatStream(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions) (ChatStream, error)
	Models(ctx context.Context) ([]ModelInfo, error)
	Ping(ctx context.Context) error
}

type ChatStream interface {
	// when chat stream data type is tool call, the data is json string of common.ToolCallInfo
	Receive(ctx context.Context) (common.ChatStreamData, error)
}

func NewProvider(ctx context.Context, providerSetting setting.AIProvider) (Provider, error) {
	if factory, ok := providerFactories[providerSetting.Name]; ok {
		return factory(ctx, providerSetting), nil
	}

	return nil, errors.New("unknown model provider")
}

func GetAllProviders() []common.AIProviderInfo {
	providers := []common.AIProviderInfo{}
	for name, factory := range providerFactories {
		provider := factory(context.Background(), setting.AIProvider{Name: name})
		providers = append(providers, common.AIProviderInfo{
			Name:        name,
			Icon:        provider.GetIcon(),
			DefaultHost: provider.GetDefaultHost(),
		})
	}
	return providers
}
