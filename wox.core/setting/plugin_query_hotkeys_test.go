package setting

import (
	"testing"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// A failed second oplog must also roll back the plugin keyword, its oplog and the in-memory caches.
func TestSetTriggerKeywordsAndHotkeysAtomic(t *testing.T) {
	db := openSettingSyncDB(t)
	store := NewPluginSettingStore(db, "test-keyword")
	p := NewPluginSetting(store, nil)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	original := []QueryHotkey{{Query: "example ", Hotkey: "ctrl+alt+o", Disabled: true}}
	updated := []QueryHotkey{{Query: "updated ", Hotkey: "ctrl+alt+o", Disabled: true}}
	require.NoError(t, p.TriggerKeywords.Set([]string{"example"}))
	require.NoError(t, settings.QueryHotkeys.Set(original))
	require.NoError(t, db.Exec("CREATE TRIGGER reject_shortcut BEFORE INSERT ON oplogs WHEN NEW.key LIKE 'QueryHotkeys@%' BEGIN SELECT RAISE(ABORT,'oplog rejected'); END").Error)
	require.Error(t, p.SetTriggerKeywordsAndHotkeys([]string{"updated"}, settings.QueryHotkeys, updated))
	check := func(keyword string, items []QueryHotkey, count int64) {
		require.Equal(t, []string{keyword}, p.TriggerKeywords.Get())
		require.Equal(t, items, settings.QueryHotkeys.Get())
		require.Equal(t, []string{keyword}, NewPluginSetting(store, nil).TriggerKeywords.Get())
		require.Equal(t, items, NewWoxSetting(NewWoxSettingStore(db)).QueryHotkeys.Get())
		var total int64
		require.NoError(t, db.Model(&database.Oplog{}).Where("key in ?", []string{settings.QueryHotkeys.Key(), p.TriggerKeywords.Key()}).Count(&total).Error)
		require.Equal(t, count, total)
	}
	check("example", original, 2)
	require.NoError(t, db.Exec("DROP TRIGGER reject_shortcut").Error)
	require.NoError(t, p.SetTriggerKeywordsAndHotkeys([]string{"updated"}, settings.QueryHotkeys, updated))
	check("updated", updated, 4)
}
