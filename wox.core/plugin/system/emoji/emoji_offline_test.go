package emoji

import (
	"context"
	"testing"
	"wox/common"
	"wox/database"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/util"
)

func TestEmojiAIMatchOfflineRespectsProviderHost(t *testing.T) {
	t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
	t.Setenv(util.TestUserDataDirEnv, t.TempDir())
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	if err := database.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	ctx := context.Background()
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	previousProviders := woxSetting.AIProviders.Get()
	t.Cleanup(func() { _ = woxSetting.AIProviders.Set(previousProviders) })
	if err := woxSetting.AIProviders.Set([]setting.AIProvider{
		{Name: common.ProviderName("openai"), Alias: "remote"},
		{Name: common.ProviderName("ollama"), Alias: "local"},
	}); err != nil {
		t.Fatal(err)
	}

	remote := &EmojiPlugin{api: &stubAPI{settings: map[string]string{
		"aiMatchEnabled": "true",
		"aiModel":        `{"Name":"gpt-4o","Provider":"openai","ProviderAlias":"remote"}`,
	}}}
	var remoteResults []plugin.QueryResult
	remote.maybeStartAIMatch(ctx, plugin.Query{Id: "q1"}, "happy", map[string]bool{}, &remoteResults)
	if len(remoteResults) != 0 {
		t.Fatalf("offline remote AI match added %d placeholder results, want 0", len(remoteResults))
	}

	local := &EmojiPlugin{api: &stubAPI{settings: map[string]string{
		"aiMatchEnabled": "true",
		"aiModel":        `{"Name":"llama3","Provider":"ollama","ProviderAlias":"local"}`,
	}}}
	var localResults []plugin.QueryResult
	local.maybeStartAIMatch(ctx, plugin.Query{Id: "q2"}, "happy", map[string]bool{}, &localResults)
	if len(localResults) != 1 {
		t.Fatalf("offline local AI match added %d placeholder results, want 1", len(localResults))
	}
}
