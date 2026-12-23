package ai

import (
	"context"
	"errors"
	"testing"
	"wox/common"
	"wox/network"
	"wox/setting"
)

func TestCLIBaseProviderOfflineAndIsProviderAllowedOffline(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	ctx := context.Background()
	cli := &CLIBaseProvider{config: setting.AIProvider{Name: common.ProviderName("claude-cli")}, binary: "sh"}
	if _, err := cli.Models(ctx); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("CLI Models offline err = %v, want network.ErrOffline", err)
	}
	if _, err := cli.ChatStream(ctx, common.Model{Name: "test-model"}, nil, common.EmptyChatOptions); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("CLI ChatStream offline err = %v, want network.ErrOffline", err)
	}

	cases := []struct {
		name     string
		provider setting.AIProvider
		want     bool
	}{
		{"ollama default", setting.AIProvider{Name: common.ProviderName("ollama")}, true},
		{"lmstudio default", setting.AIProvider{Name: common.ProviderNameLMStudio}, true},
		{"custom loopback", setting.AIProvider{Name: common.ProviderName("openai"), Host: "http://127.0.0.1:8080/v1"}, true},
		{"openai default", setting.AIProvider{Name: common.ProviderName("openai")}, false},
		{"deepseek default", setting.AIProvider{Name: common.ProviderName("deepseek")}, false},
		{"claude cli", setting.AIProvider{Name: common.ProviderName("claude-cli")}, false},
	}
	for _, tc := range cases {
		if got := IsProviderAllowedOffline(ctx, tc.provider); got != tc.want {
			t.Errorf("%s: IsProviderAllowedOffline = %v, want %v", tc.name, got, tc.want)
		}
	}
}
