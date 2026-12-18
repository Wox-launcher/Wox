package ai

import (
	"context"
	"wox/common"
	"wox/common/icons"
	"wox/setting"
)

func init() {
	providerFactories[common.ProviderNameRapidMLX] = NewRapidMLXProvider
}

// RapidMLXProvider uses Rapid-MLX's OpenAI-compatible API.
type RapidMLXProvider struct {
	*OpenAIBaseProvider
}

const rapidMLXDefaultHost = "http://localhost:8000/v1"

func (p *RapidMLXProvider) GetIcon() common.WoxImage {
	return icons.Get(icons.BrandRapidMLX)
}

func (p *RapidMLXProvider) GetDefaultHost() string {
	return rapidMLXDefaultHost
}

// NewRapidMLXProvider connects to the local server unless a host is specified.
func NewRapidMLXProvider(_ context.Context, config setting.AIProvider) Provider {
	if config.Host == "" {
		config.Host = rapidMLXDefaultHost
	}
	return &RapidMLXProvider{OpenAIBaseProvider: NewOpenAIBaseProvider(config)}
}
