package setting

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"wox/common/widget"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// Repeated payloads must advance the persisted freshness timestamp while
// preserving the exact JSON and SQLite storage class used by existing readers.
func TestWidgetLayoutLocalPersistence(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	c := widget.Instance{Id: "test-card", PluginId: "sample", WidgetId: "rows", Background: true, UpdatedAt: time.Unix(100, 0).UTC()}
	check := func(key string, value any) {
		t.Helper()
		want, err := json.Marshal(value)
		require.NoError(t, err)
		var kind, got string
		require.NoError(t, db.Raw("SELECT typeof(value), value FROM wox_settings WHERE key=?", key).Row().Scan(&kind, &got))
		require.Equal(t, "text", kind)
		require.Equal(t, string(want), got)
	}
	const titleWithEscapes = "<A> & B 界\n"
	for _, title := range []string{titleWithEscapes, titleWithEscapes, strings.Repeat("x", 150<<10), "short"} {
		c.Snapshot = &widget.Snapshot{InstanceId: c.Id, Title: title, Items: []widget.Item{}}
		c.UpdatedAt = c.UpdatedAt.Add(time.Minute)
		home := widget.Layout{Enabled: true, Instances: []widget.Instance{c}}
		desk := widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{{Instance: c, AutoRefresh: true}}}
		require.NoError(t, settings.HomepageWidgetLayout.SetLocal(home))
		require.NoError(t, settings.DesktopWidgetLayout.SetLocal(desk))
		check(settings.HomepageWidgetLayout.Key(), home)
		check(settings.DesktopWidgetLayout.Key(), desk)
	}
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&count).Error)
	require.Zero(t, count)
}

// Neither a failed encoding nor a rejected sync transaction may publish new state.
func TestWidgetLayoutWriteFailures(t *testing.T) {
	db := openSettingSyncDB(t)
	store := NewWoxSettingStore(db)
	value := NewWoxSetting(store).HomepageWidgetLayout
	initial := widget.Layout{Enabled: true, Instances: []widget.Instance{{Id: "old"}}}
	require.NoError(t, value.SetLocal(initial))
	invalid := widget.Layout{Instances: []widget.Instance{{Id: "invalid", Snapshot: &widget.Snapshot{Chart: &widget.Chart{Props: json.RawMessage("bad")}}}}}
	require.Error(t, value.SetLocal(invalid))
	require.Equal(t, initial, value.Get())
	require.NoError(t, db.Exec(`CREATE TRIGGER reject_widget_sync BEFORE INSERT ON oplogs BEGIN SELECT RAISE(ABORT, 'oplog rejected'); END`).Error)
	require.Error(t, value.Set(widget.Layout{Enabled: false}))
	require.Equal(t, initial, value.Get())
	require.Equal(t, initial, NewWoxSetting(store).HomepageWidgetLayout.Get())
}
