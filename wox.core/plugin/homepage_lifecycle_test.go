package plugin

import (
	"context"
	"strconv"
	"testing"
	"time"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type homepageLifecycleTestUI struct {
	presentationTestUI
	beforeRestore func()
}

func (ui *homepageLifecycleTestUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	ui.beforeRestore()
	return common.ActiveWindowSnapshot{}
}

// Seed more saved results than the largest choice to exercise the limit on real homepage queries.
func TestQueryHomepageMaxResultCount(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	db := database.GetDB()
	manager := newManager()
	manager.AttachUI(&activeWindowSnapshotTestUI{})
	inst := newInitTestInstance(&inProcessQueryResultRestorerPlugin{})
	inst.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(db, inst.Metadata.Id), nil)
	manager.lifecycle.appendPluginInstance(inst)

	settingManager := setting.GetSettingManager()
	settings := settingManager.GetWoxSetting(ctx)
	previous := settings.HomepageMaxResultCount
	settings.HomepageMaxResultCount = setting.NewWoxSetting(setting.NewWoxSettingStore(db)).HomepageMaxResultCount
	t.Cleanup(func() { settings.HomepageMaxResultCount = previous })
	for i := range 16 {
		id := strconv.Itoa(i)
		require.NoError(t, settingManager.AddHomepageItem(ctx, setting.HomepageItem{Hash: id, PluginID: inst.Metadata.Id, Title: id, IdentityKey: id}))
	}

	require.Len(t, manager.QueryHomepage(ctx, "main", "default"), 8)
	for _, tc := range []struct{ saved, shown int }{{1, 1}, {10, 10}, {15, 10}} {
		require.NoError(t, settings.HomepageMaxResultCount.Set(tc.saved))
		settings.HomepageMaxResultCount.Invalidate()
		require.Len(t, manager.QueryHomepage(ctx, "main", strconv.Itoa(tc.saved)), tc.shown)
	}
}

// TestQueryHomepageLeavesPluginContext exercises the actual homepage entry point:
// restoring homepage results must release the previous plugin before any restore work.
func TestQueryHomepageLeavesPluginContext(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := newPresentationTestManager()
	ui := &homepageLifecycleTestUI{}
	manager.AttachUI(ui)
	ctx := util.WithSessionContext(context.Background(), "launcher")
	instance := newInitTestInstance(&fakeLifecyclePlugin{})
	instance.Metadata.Id = common.FileSearchPluginID
	left := make(chan struct{}, 2)
	instance.LeavePluginQueryCallbacks = []func(context.Context){func(context.Context) { left <- struct{}{} }}
	manager.lifecycle.appendPluginInstance(instance)
	fileQuery := Query{Id: "file-query", SessionId: "launcher", Type: QueryTypeInput, TriggerKeyword: "f"}
	manager.HandleQueryLifecycle(ctx, fileQuery, instance)
	count := ToolbarMsg{Id: "file-search-status", Title: "2,313,890 files", HideIcon: true}
	manager.ShowToolbarMsg(ctx, instance, count)
	require.Len(t, ui.shown, 1)

	ui.beforeRestore = func() {
		require.False(t, manager.presentation.isPluginActiveInSession("launcher", instance.Metadata.Id))
		require.Zero(t, manager.presentation.pluginToolbarMsgIds.Len())
		require.Equal(t, []string{count.Id}, ui.cleared)
	}
	// A hidden list must still leave the previous plugin, without collecting
	// restore context or waking a provider.
	// This package opens a fresh database per fixture while the setting manager
	// is process-wide. Bind this preference to the lifetime of this test's DB.
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	prev := settings.ShowHomepageResults
	results := setting.NewWoxSetting(setting.NewWoxSettingStore(database.GetDB())).ShowHomepageResults
	settings.ShowHomepageResults = results
	t.Cleanup(func() { settings.ShowHomepageResults = prev })
	require.NoError(t, results.Set(false))
	checkContext := ui.beforeRestore
	ui.beforeRestore = func() { t.Fatal("hidden homepage results requested restore context") }
	manager.BeginSessionQuery("launcher", "home-query")
	require.Empty(t, manager.QueryHomepage(ctx, "launcher", "home-query"))
	select {
	case <-left:
	case <-time.After(time.Second):
		t.Fatal("homepage did not fire the plugin leave callback")
	}
	// A background status update arriving after returning home must be ignored.
	manager.ShowToolbarMsg(ctx, instance, count)
	require.Len(t, ui.shown, 1)
	require.NoError(t, results.Set(true))
	ui.beforeRestore = checkContext
	manager.BeginSessionQuery("launcher", "home-refresh")
	manager.QueryHomepage(ctx, "launcher", "home-refresh")
	require.Equal(t, []string{count.Id}, ui.cleared)

	fileQuery.Id = "file-query-again"
	manager.BeginSessionQuery("launcher", fileQuery.Id)
	manager.HandleQueryLifecycle(ctx, fileQuery, instance)
	manager.ShowToolbarMsg(ctx, instance, count)
	require.Len(t, ui.shown, 2)
	manager.BeginSessionQuery("launcher", "global-query")
	manager.HandleQueryLifecycle(ctx, Query{Id: "global-query", SessionId: "launcher", Type: QueryTypeInput}, nil)
	require.Equal(t, []string{count.Id, count.Id}, ui.cleared)
	select {
	case <-left:
	case <-time.After(time.Second):
		t.Fatal("global query did not fire the plugin leave callback")
	}
}
