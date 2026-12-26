package settingadapter

import (
	"encoding/json"
	"testing"
	"time"
	"wox/cloudsync"
	"wox/common/widget"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
)

// A device without the originating plugin may edit the rest of the layout
// without publishing local data or dropping the unavailable instance.
func TestHomepageWidgetSyncRoundTrip(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := t.Context()
	db := database.GetDB()
	live := setting.GetSettingManager().GetWoxSetting(ctx)
	fresh := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	home, desk, excluded := live.HomepageWidgetLayout, live.DesktopWidgetLayout, live.CloudSyncDisabledPlugins
	live.HomepageWidgetLayout, live.DesktopWidgetLayout, live.CloudSyncDisabledPlugins = fresh.HomepageWidgetLayout, fresh.DesktopWidgetLayout, fresh.CloudSyncDisabledPlugins
	t.Cleanup(func() {
		live.HomepageWidgetLayout, live.DesktopWidgetLayout, live.CloudSyncDisabledPlugins = home, desk, excluded
	})
	applier := NewLocalSettingApplier()
	key := live.HomepageWidgetLayout.Key()
	const raw = `{"Enabled":true,"RowBreaks":[1],"Instances":[{"Id":"a","PluginId":"absent","WidgetId":"weather","Width":12,"Settings":{"city":"Shanghai"},"AutoPage":"10s","Background":true,"Snapshot":{"Title":"foreign"},"UpdatedAt":"2026-01-02T00:00:00Z"},{"Id":"b","PluginId":"excluded","WidgetId":"meter","Width":12,"Settings":{"ticker":"private"}}]}`
	desktop := widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{{Instance: widget.Instance{Id: "desktop", PluginId: "absent", WidgetId: "weather"}, Locked: true}}}
	require.NoError(t, live.DesktopWidgetLayout.Set(desktop))
	require.NoError(t, live.CloudSyncDisabledPlugins.SetLocal([]string{"EXCLUDED"}))
	require.NoError(t, applier.ApplyWoxSetting(ctx, key, cloudsync.OpUpsert, raw))
	layout := live.HomepageWidgetLayout.Get()
	require.Len(t, layout.Instances, 2)
	require.Equal(t, []int{1}, layout.RowBreaks)
	require.Nil(t, layout.Instances[0].Snapshot)
	require.True(t, layout.Instances[0].UpdatedAt.IsZero())
	require.Equal(t, widget.AutoPage10s, layout.Instances[0].AutoPage)
	require.True(t, layout.Instances[0].Background)
	require.Empty(t, layout.Instances[1].Settings)
	require.Equal(t, "Shanghai", layout.Instances[0].Settings["city"])
	var rows []database.Oplog
	require.NoError(t, db.Find(&rows).Error)
	require.Empty(t, rows)
	layout.Instances[0].Snapshot = &widget.Snapshot{Title: "local response"}
	layout.Instances[0].UpdatedAt = time.Now()
	layout.Instances[0].Settings["deviceOnly"] = "local-only"
	layout.Instances[1].Settings = map[string]string{"ticker": "private"}
	require.NoError(t, live.HomepageWidgetLayout.Set(layout))
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.NotContains(t, rows[0].Value, "Snapshot")
	require.NotContains(t, rows[0].Value, "UpdatedAt")
	prepared, _, err := PrepareUploads(ctx, rows)
	require.NoError(t, err)
	require.Len(t, prepared, 1)
	snapshot, err := NewLocalSnapshotter().collectLocalSnapshotOplogs(ctx)
	require.NoError(t, err)
	found := false
	for _, entry := range snapshot {
		require.NotEqual(t, live.DesktopWidgetLayout.Key(), entry.Key)
		if entry.Key == key {
			found = true
			require.JSONEq(t, prepared[0].Value, entry.Value)
		}
	}
	require.True(t, found)
	require.Contains(t, prepared[0].Value, "Shanghai")
	for _, v := range []string{"local-only", "private", "Snapshot", "UpdatedAt", "SyncedSettingKeys"} {
		require.NotContains(t, prepared[0].Value, v)
	}
	require.NoError(t, applier.ApplyWoxSetting(ctx, key, cloudsync.OpUpsert, prepared[0].Value))
	got := live.HomepageWidgetLayout.Get()
	require.Equal(t, "local response", got.Instances[0].Snapshot.Title)
	require.Equal(t, "private", got.Instances[1].Settings["ticker"])
	require.Equal(t, "local-only", got.Instances[0].Settings["deviceOnly"])
	for _, bad := range []string{`{}`, `null`, `{"Enabled":true,"Instances":[{"Id":"x","PluginId":"p","WidgetId":"w","Width":2}]}`} {
		require.Error(t, applier.ApplyWoxSetting(ctx, key, cloudsync.OpUpsert, bad))
		require.Equal(t, got, live.HomepageWidgetLayout.Get())
	}
	require.NoError(t, applier.ApplyWoxSetting(ctx, live.DesktopWidgetLayout.Key(), cloudsync.OpDelete, ""))
	require.NoError(t, applier.ApplyWoxSetting(ctx, key, cloudsync.OpDelete, ""))
	require.Equal(t, widget.Layout{Enabled: true}, live.HomepageWidgetLayout.Get())
	require.Equal(t, desktop, live.DesktopWidgetLayout.Get())
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

// Stored and remote layouts share the same structural limits.
func TestHomepageWidgetRejectsInvalidRows(t *testing.T) {
	a := widget.Instance{Id: "a", PluginId: "p", WidgetId: "w", Width: 12}
	b := a
	b.Id = "b"
	for _, layout := range []widget.Layout{
		{Instances: []widget.Instance{a, b}},
		{Instances: []widget.Instance{a, a}, RowBreaks: []int{1}},
		{Instances: []widget.Instance{a, b}, RowBreaks: []int{2}},
	} {
		data, err := json.Marshal(layout)
		require.NoError(t, err)
		_, err = widget.DecodeHomepageConfig(string(data))
		require.Error(t, err)
	}
}
