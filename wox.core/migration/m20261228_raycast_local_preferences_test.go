package migration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestRaycastLocalPreferences retains normal settings and drops obsolete sync operations without changing the values.
func TestRaycastLocalPreferences(t *testing.T) {
	db := openQuickJumpMigrationDB(t)
	root := t.TempDir()
	const id = "raycast.example.sample"
	dir := filepath.Join(root, id)
	require.NoError(t, os.Mkdir(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"sample","title":"Sample","author":"example","preferences":[{"name":"secret","type":"password"},{"name":"normal","type":"textfield"}],"commands":[{"name":"show","mode":"view","preferences":[{"name":"location","type":"directory"}]}]}`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "show.js"), nil, 0600))
	store := setting.NewPluginSettingStore(db, id)
	for _, key := range []string{"preference:secret", "command:show:location@darwin", "preference:normal", "preference:unknown"} {
		require.NoError(t, store.SetWithSync(key, "sample value", true))
	}
	for range 2 {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return localizeRaycastPreferences(context.Background(), tx, root) }))
	}
	var rows []database.PluginSetting
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 4)
	for _, row := range rows {
		local := row.Key == "preference:secret" || row.Key == "command:show:location@darwin"
		require.Equal(t, local, row.IsLocal)
		require.Equal(t, "sample value", row.Value)
		var op database.Oplog
		require.NoError(t, db.Where("key = ?", row.Key).First(&op).Error)
		require.Equal(t, local, op.CloudSyncDiscarded)
	}
}
