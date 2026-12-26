package migration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/cloudsync"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// Existing undeclared external plugins stay on-demand unless they use "*" (manifest or user override)
// or belong to the audited store background/long-running set; existing policies remain untouched.
func TestPluginProcessPolicyMigrationTargetsBackgroundPlugins(t *testing.T) {
	previous := legacyBackgroundStorePluginIDs
	legacyBackgroundStorePluginIDs = map[string]struct{}{
		"aaaaaaaa-0000-4000-8aaa-000000000004": {},
		"aaaaaaaa-0000-4000-8aaa-000000000005": {},
		"aaaaaaaa-0000-4000-8aaa-000000000006": {},
	}
	t.Cleanup(func() { legacyBackgroundStorePluginIDs = previous })

	db := openQuickJumpMigrationDB(t)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.PluginSetting{}, &database.HomepageRecord{}))
	pluginDir, singleFileDir := t.TempDir(), t.TempDir()
	writePlugin := func(dir, body string) {
		require.NoError(t, os.MkdirAll(filepath.Join(pluginDir, dir), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(pluginDir, dir, "plugin.json"), []byte(body), 0o600))
	}
	writePlugin("ordinary-node@1", `{"Id":"ordinary-node","Name":"Node","Runtime":"NODEJS","TriggerKeywords":["n"]}`)
	writePlugin("ordinary-py@1", `{"Id":"ordinary-py","Name":"Py","Runtime":"python","TriggerKeywords":["p"]}`)
	writePlugin("mru-active@1", `{"Id":"mru-active","Name":"MRU Active","Runtime":"NODEJS","TriggerKeywords":["ma"]}`)
	writePlugin("mru-low-count@1", `{"Id":"mru-low-count","Name":"MRU Low","Runtime":"NODEJS","TriggerKeywords":["ml"]}`)
	writePlugin("mru-wasm@1", `{"Id":"mru-wasm","Name":"MRU WASM","Runtime":"WASM","TriggerKeywords":["mw"]}`)
	writePlugin("wildcard@1", `{"Id":"wildcard-plugin","Name":"Wild","Runtime":"NODEJS","TriggerKeywords":["*"]}`)
	writePlugin("user-wildcard@1", `{"Id":"user-wildcard","Name":"UserWild","Runtime":"NODEJS","TriggerKeywords":["uw"]}`)
	writePlugin("relaydemo@1", `{"Id":"AAAAAAAA-0000-4000-8AAA-000000000004","Name":"Relaydemo","Runtime":"NODEJS","TriggerKeywords":["ls"]}`)
	writePlugin("declared@1", `{"Id":"declared-wildcard","Name":"D","Runtime":"NODEJS","TriggerKeywords":["*"],"Lifecycle":{"Mode":"on_demand"}}`)
	writePlugin("go@1", `{"Id":"go-plugin","Name":"Go","Runtime":"GO","TriggerKeywords":["*"]}`)
	writePlugin("kept@1", `{"Id":"kept","Name":"K","Runtime":"NODEJS","TriggerKeywords":["*"]}`)
	// Already migrated locally to WASM (standalone or alongside an older Node.js directory of the same ID).
	writePlugin("local-wasm@1", `{"Id":"aaaaaaaa-0000-4000-8aaa-000000000005","Name":"Sound","Version":"2.0.0","Runtime":"WASM","TriggerKeywords":["*"]}`)
	writePlugin("sound-old@1", `{"Id":"aaaaaaaa-0000-4000-8aaa-000000000005","Name":"Sound","Version":"1.0.0","Runtime":"NODEJS","TriggerKeywords":["sound"]}`)
	writePlugin("dup-old@1", `{"Id":"dup-plugin","Name":"Dup","Version":"1.0.0","Runtime":"NODEJS","TriggerKeywords":["*"]}`)
	writePlugin("dup-new@1", `{"Id":"dup-plugin","Name":"Dup","Version":"2.0.0","Runtime":"NODEJS","TriggerKeywords":["*"],"Lifecycle":{"Mode":"on_demand"}}`)

	// Single-file plugin in the audited store list and an ordinary single-file plugin.
	require.NoError(t, os.WriteFile(filepath.Join(singleFileDir, "lock.py"), []byte("# {\"Id\":\"aaaaaaaa-0000-4000-8aaa-000000000006\",\"Name\":\"Lock\",\"Version\":\"1.0.0\",\"MinWoxVersion\":\"2.4.2\",\"Description\":\"d\",\"Author\":\"a\",\"Icon\":\"emoji:x\",\"Runtime\":\"python\",\"TriggerKeywords\":[\"lock\"]}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(singleFileDir, "single.js"), []byte("// {\"Id\":\"single-js\",\"Name\":\"Single\",\"Version\":\"1.0.0\",\"MinWoxVersion\":\"2.4.2\",\"Description\":\"d\",\"Author\":\"a\",\"Icon\":\"emoji:x\",\"Runtime\":\"nodejs\",\"TriggerKeywords\":[\"s\"]}\n"), 0o600))

	require.NoError(t, db.Create(&database.PluginSetting{PluginID: "user-wildcard", Key: "TriggerKeywords", Value: `["uw","*"]`}).Error)
	prefix := cloudsync.PluginBackgroundSettingPrefix
	require.NoError(t, db.Create(&database.WoxSetting{Key: prefix + "kept", Value: "false"}).Error)
	require.NoError(t, db.Create(&database.HomepageRecord{Hash: "h1", PluginID: "mru-active", Title: "Active", UseCount: 3, LastUsed: 100}).Error)
	require.NoError(t, db.Create(&database.HomepageRecord{Hash: "h2", PluginID: "mru-low-count", Title: "Low", UseCount: 2, LastUsed: 100}).Error)
	require.NoError(t, db.Create(&database.HomepageRecord{Hash: "h3", PluginID: "mru-wasm", Title: "Wasm", UseCount: 5, LastUsed: 100}).Error)

	for range 2 {
		require.NoError(t, migrateLegacyBackgroundPlugins(context.Background(), db, pluginDir, singleFileDir))
	}

	var rows []database.WoxSetting
	require.NoError(t, db.Where("key LIKE ?", prefix+"%").Find(&rows).Error)
	got := map[string]string{}
	for _, row := range rows {
		got[row.Key] = row.Value
	}
	require.Equal(t, map[string]string{
		prefix + "kept":                                 "false",
		prefix + "wildcard-plugin":                      "true",
		prefix + "user-wildcard":                        "true",
		prefix + "mru-active":                           "true",
		prefix + "aaaaaaaa-0000-4000-8aaa-000000000004": "true",
		prefix + "aaaaaaaa-0000-4000-8aaa-000000000006": "true",
	}, got)
}
