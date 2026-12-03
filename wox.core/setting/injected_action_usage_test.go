package setting

import (
	"sync"
	"testing"

	"wox/database"

	"github.com/stretchr/testify/require"
)

// Concurrent invocations must persist both scopes without creating a Cloud Sync entry.
func TestInjectedActionUsageStaysLocal(t *testing.T) {
	db := openSettingSyncDB(t)
	store := NewWoxSettingStore(db)
	settings := NewWoxSetting(store)
	var group sync.WaitGroup
	for _, source := range []string{"folder", "folder", "clipboard"} {
		group.Go(func() { settings.RecordInjectedActionUsage(t.Context(), source, "notes", "save") })
	}
	group.Wait()
	reloaded := NewWoxSetting(store)
	require.EqualValues(t, 2, reloaded.InjectedActionUsageFor("folder", "notes", "save").UseCount)
	require.EqualValues(t, 1, reloaded.InjectedActionUsageFor("clipboard", "notes", "save").UseCount)
	global := reloaded.InjectedActionUsageFor("", "notes", "save")
	require.EqualValues(t, 3, global.UseCount)
	require.Positive(t, global.LastUsed)
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("key = ?", settings.InjectedActionUsages.Key()).Count(&count).Error)
	require.Zero(t, count)
}
