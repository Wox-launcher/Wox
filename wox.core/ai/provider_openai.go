package ai

import (
	"context"
	"wox/common"
	"wox/setting"
)

func init() {
	providerFactories["openai"] = NewOpenAIClient
}

type OpenAIProvider struct {
	*OpenAIBaseProvider
}

const openAIDefaultHost = "https://api.openai.com/v1"

func (p *OpenAIProvider) GetIcon() common.WoxImage {
	return openAIIcon()
}

func (p *OpenAIProvider) GetDefaultHost() string {
	return openAIDefaultHost
}

func NewOpenAIClient(ctx context.Context, connectContext setting.AIProvider) Provider {
	if connectContext.Host == "" {
		connectContext.Host = openAIDefaultHost
	}

	return &OpenAIProvider{
		OpenAIBaseProvider: NewOpenAIBaseProviderWithOptions(connectContext, OpenAIBaseProviderOptions{
			ChatRequestExtraBody: func(_ context.Context, _ common.Model, _ []common.Conversation, opts common.ChatOptions) map[string]any {
				if opts.ReasoningEffort != "" && catalogID(connectContext) == "openai" {
					return map[string]any{"reasoning_effort": opts.ReasoningEffort}
				}
				return nil
			},
		}),
	}
}
