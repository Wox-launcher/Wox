package migration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
)

// The migration only queues review: every plugin stays on-demand and existing policies are untouched.
func TestPluginProcessPolicyMigrationQueuesUndeclaredExternalPlugins(t *testing.T) {
	db := openQuickJumpMigrationDB(t)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	pluginDir, scriptDir := t.TempDir(), t.TempDir()
	writePlugin := func(dir, body string) {
		require.NoError(t, os.MkdirAll(filepath.Join(pluginDir, dir), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(pluginDir, dir, "plugin.json"), []byte(body), 0o600))
	}
	writePlugin("node@1", `{"Id":"Node-Plugin","Name":"Node","Runtime":"NODEJS"}`)
	writePlugin("py@1", `{"Id":"py-plugin","Name":"Py","Runtime":"python"}`)
	writePlugin("declared@1", `{"Id":"declared","Name":"D","Runtime":"NODEJS","Lifecycle":{"Mode":"on_demand"}}`)
	writePlugin("go@1", `{"Id":"go-plugin","Name":"Go","Runtime":"GO"}`)
	writePlugin("kept@1", `{"Id":"kept","Name":"K","Runtime":"NODEJS"}`)
	require.NoError(t, os.WriteFile(filepath.Join(scriptDir, "single.js"), []byte("// {\"Id\":\"single-js\",\"Name\":\"Single\",\"Version\":\"1.0.0\",\"MinWoxVersion\":\"2.0.0\",\"Description\":\"d\",\"Author\":\"a\",\"Icon\":\"emoji:x\",\"Runtime\":\"nodejs\",\"TriggerKeywords\":[\"s\"]}\n"), 0o600))
	require.NoError(t, db.Create(&database.WoxSetting{Key: setting.PluginProcessPolicyPrefix + "kept", Value: `{"Background":true}`}).Error)

	for range 2 {
		require.NoError(t, markPluginProcessReview(context.Background(), db, pluginDir, scriptDir))
	}

	var rows []database.WoxSetting
	require.NoError(t, db.Where("key LIKE ?", setting.PluginProcessPolicyPrefix+"%").Find(&rows).Error)
	got := map[string]string{}
	for _, row := range rows {
		got[row.Key] = row.Value
	}
	review := `{"Background":false,"Scheduled":false,"ReviewPending":true}`
	require.JSONEq(t, review, got[setting.PluginProcessPolicyPrefix+"node-plugin"])
	require.JSONEq(t, review, got[setting.PluginProcessPolicyPrefix+"py-plugin"])
	require.Equal(t, `{"Background":true}`, got[setting.PluginProcessPolicyPrefix+"kept"])
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"declared")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"go-plugin")
	require.JSONEq(t, review, got[setting.PluginProcessPolicyPrefix+"single-js"])
	require.Len(t, got, 4)
}
