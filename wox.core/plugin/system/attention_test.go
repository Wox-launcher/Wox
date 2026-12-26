package system

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/plugin"
	"wox/plugin/plugintest"
	"wox/util"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type attentionActionTestAPI struct {
	plugintest.StubAPI

	changedQuery string
}

func (a *attentionActionTestAPI) ChangeQuery(ctx context.Context, query common.PlainQuery) {
	a.changedQuery = query.QueryText
}

func (a *attentionActionTestAPI) GetTranslation(ctx context.Context, key string) string {
	return key
}

func newSystemAttentionTestManager(t *testing.T) *plugin.AttentionManager {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&database.AttentionItem{}); err != nil {
		t.Fatalf("migrate attention item: %v", err)
	}

	return plugin.NewAttentionManager(db)
}

// TestAttentionSettingsActionIsDefault verifies the persisted action reaches the inbox as its primary action.
func TestAttentionSettingsActionIsDefault(t *testing.T) {
	ctx := context.Background()
	manager := newSystemAttentionTestManager(t)
	item, err := manager.Push(ctx, plugin.AttentionPluginSource{PluginID: "file-search"}, plugin.PushAttentionRequest{
		Key: "update", Title: "Update available",
		Action: &plugin.AttentionAction{Type: plugin.AttentionActionTypeOpenPluginSettings},
	})
	if err != nil {
		t.Fatal(err)
	}
	actions := (&AttentionPlugin{manager: manager}).buildItemActions(ctx, item)
	if len(actions) != 2 || actions[0].Id != attentionOpenActionID || !actions[0].IsDefault || actions[1].IsDefault {
		t.Fatalf("settings action must precede mark-read as the default: %+v", actions)
	}
	if actions[0].Icon != icons.Get(icons.ActionSettings) || actions[1].Icon != icons.Get(icons.ActionCorrect) {
		t.Fatal("settings and mark-read must use their respective action glyphs")
	}
}

func TestAttentionActionMarksItemRead(t *testing.T) {
	// Fuzzy matching reads process-wide pinyin settings. Isolate them from the other plugin tests.
	if os.Getenv("WOX_ATTENTION_SEARCH_CHILD") == "" {
		t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
		t.Setenv(util.TestUserDataDirEnv, t.TempDir())
		t.Setenv("WOX_ATTENTION_SEARCH_CHILD", "1")
		if out, err := exec.Command(os.Args[0], "-test.run=^TestAttentionActionMarksItemRead$").CombinedOutput(); err != nil {
			t.Fatalf("attention search: %v\n%s", err, out)
		}
		return
	}
	ctx := context.Background()
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	if err := database.Init(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := database.GetDB().DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	manager := newSystemAttentionTestManager(t)
	api := &attentionActionTestAPI{}
	attentionPlugin := &AttentionPlugin{api: api, manager: manager}
	query := plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "attention"}
	empty := attentionPlugin.Query(ctx, query)
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_attention_no_items" {
		t.Fatalf("empty attention list = %+v", empty)
	}
	query.Search = "zzzzzzz"
	if miss := attentionPlugin.Query(ctx, query); len(miss.Results) != 0 || miss.EmptyState != nil {
		t.Fatalf("search in an empty list should use the default no-match message: %+v", miss)
	}

	_, err = manager.Push(ctx, plugin.AttentionPluginSource{
		PluginID:    "tracker",
		DefaultIcon: common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`),
	}, plugin.PushAttentionRequest{
		Key:         "notifications",
		Title:       "3 unread notifications",
		Description: "Review pending Tracker notifications",
		Action: &plugin.AttentionAction{
			Type:  plugin.AttentionActionTypeChangeQuery,
			Query: "tr notifications",
		},
	})
	if err != nil {
		t.Fatalf("push item: %v", err)
	}

	if miss := attentionPlugin.Query(ctx, query); len(miss.Results) != 0 || miss.EmptyState != nil {
		t.Fatalf("search miss hid existing attention items: %+v", miss)
	}
	query.Search = "notifications"
	response := attentionPlugin.Query(ctx, query)
	if len(response.Results) != 1 || response.EmptyState != nil {
		t.Fatalf("expected one attention result, got %d", len(response.Results))
	}
	if len(response.Results[0].Actions) == 0 {
		t.Fatalf("expected attention result action")
	}
	if response.Results[0].Actions[0].Id != attentionOpenActionID || response.Results[0].Actions[1].Id != attentionMarkReadActionID {
		t.Fatalf("attention action ids = %q, %q", response.Results[0].Actions[0].Id, response.Results[0].Actions[1].Id)
	}

	response.Results[0].Actions[0].Action(ctx, plugin.ActionContext{})

	items, err := manager.List(ctx)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if len(items.Unread) != 0 || len(items.Read) != 1 {
		t.Fatalf("expected action to mark item read, got unread=%d read=%d", len(items.Unread), len(items.Read))
	}
	if api.changedQuery != "tr notifications" {
		t.Fatalf("expected action to change query, got %q", api.changedQuery)
	}
}

func TestAttentionActionMarksItemUnread(t *testing.T) {
	ctx := context.Background()
	manager := newSystemAttentionTestManager(t)

	item, err := manager.Push(ctx, plugin.AttentionPluginSource{
		PluginID:    "tracker",
		DefaultIcon: common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`),
	}, plugin.PushAttentionRequest{
		Key:   "notifications",
		Title: "1 unread notification",
		Action: &plugin.AttentionAction{
			Type:  plugin.AttentionActionTypeChangeQuery,
			Query: "tr notifications",
		},
	})
	if err != nil {
		t.Fatalf("push item: %v", err)
	}
	if err := manager.MarkRead(ctx, item.IdentityKey); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	attentionPlugin := &AttentionPlugin{api: &attentionActionTestAPI{}, manager: manager}
	response := attentionPlugin.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput})
	if len(response.Results) != 1 {
		t.Fatalf("expected one attention result, got %d", len(response.Results))
	}
	if len(response.Results[0].Actions) < 2 || response.Results[0].Actions[1].Id != attentionMarkUnreadActionID {
		t.Fatalf("read item actions = %#v, want mark unread", response.Results[0].Actions)
	}
	actions := response.Results[0].Actions
	if actions[0].Icon != icons.Get(icons.ActionOpen) || actions[1].Icon != icons.Get(icons.ActionMarkUnread) {
		t.Fatal("query and mark-unread must use their respective action glyphs")
	}

	response.Results[0].Actions[1].Action(ctx, plugin.ActionContext{})

	items, err := manager.List(ctx)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if len(items.Unread) != 1 || len(items.Read) != 0 {
		t.Fatalf("expected action to mark item unread, got unread=%d read=%d", len(items.Unread), len(items.Read))
	}
}
