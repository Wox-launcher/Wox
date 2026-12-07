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

// Existing undeclared external plugins stay on-demand unless they use "*" (manifest or user override)
// or belong to the audited store background/long-running set; existing policies remain untouched.
func TestPluginProcessPolicyMigrationTargetsBackgroundPlugins(t *testing.T) {
	db := openQuickJumpMigrationDB(t)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.PluginSetting{}, &database.MRURecord{}))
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
	writePlugin("localsend@1", `{"Id":"407FDBBA-BDAB-4BC1-AA09-B46E811155A6","Name":"LocalSend","Runtime":"NODEJS","TriggerKeywords":["ls"]}`)
	writePlugin("declared@1", `{"Id":"declared-wildcard","Name":"D","Runtime":"NODEJS","TriggerKeywords":["*"],"Lifecycle":{"Mode":"on_demand"}}`)
	writePlugin("go@1", `{"Id":"go-plugin","Name":"Go","Runtime":"GO","TriggerKeywords":["*"]}`)
	writePlugin("kept@1", `{"Id":"kept","Name":"K","Runtime":"NODEJS","TriggerKeywords":["*"]}`)
	// Already migrated locally to WASM (standalone or alongside an older Node.js directory of the same ID).
	writePlugin("local-wasm@1", `{"Id":"2bc0acfb-88c9-49d1-9acf-7d93ab315a53","Name":"Radio","Version":"2.0.0","Runtime":"WASM","TriggerKeywords":["*"]}`)
	writePlugin("radio-old@1", `{"Id":"2bc0acfb-88c9-49d1-9acf-7d93ab315a53","Name":"Radio","Version":"1.0.0","Runtime":"NODEJS","TriggerKeywords":["radio"]}`)
	writePlugin("dup-old@1", `{"Id":"dup-plugin","Name":"Dup","Version":"1.0.0","Runtime":"NODEJS","TriggerKeywords":["*"]}`)
	writePlugin("dup-new@1", `{"Id":"dup-plugin","Name":"Dup","Version":"2.0.0","Runtime":"NODEJS","TriggerKeywords":["*"],"Lifecycle":{"Mode":"on_demand"}}`)

	// Single-file plugin in the audited store list (Lock Keyboard) and an ordinary single-file plugin.
	require.NoError(t, os.WriteFile(filepath.Join(singleFileDir, "lock.py"), []byte("# {\"Id\":\"b7e2c4a1-8f3d-4e91-9c6a-2d5b1a0e8f47\",\"Name\":\"Lock\",\"Version\":\"1.0.0\",\"MinWoxVersion\":\"2.4.2\",\"Description\":\"d\",\"Author\":\"a\",\"Icon\":\"emoji:x\",\"Runtime\":\"python\",\"TriggerKeywords\":[\"lock\"]}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(singleFileDir, "single.js"), []byte("// {\"Id\":\"single-js\",\"Name\":\"Single\",\"Version\":\"1.0.0\",\"MinWoxVersion\":\"2.4.2\",\"Description\":\"d\",\"Author\":\"a\",\"Icon\":\"emoji:x\",\"Runtime\":\"nodejs\",\"TriggerKeywords\":[\"s\"]}\n"), 0o600))

	require.NoError(t, db.Create(&database.PluginSetting{PluginID: "user-wildcard", Key: "TriggerKeywords", Value: `["uw","*"]`}).Error)
	require.NoError(t, db.Create(&database.WoxSetting{Key: setting.PluginProcessPolicyPrefix + "kept", Value: `{"Background":false}`}).Error)
	require.NoError(t, db.Create(&database.MRURecord{Hash: "h1", PluginID: "mru-active", Title: "Active", UseCount: 3, LastUsed: 100}).Error)
	require.NoError(t, db.Create(&database.MRURecord{Hash: "h2", PluginID: "mru-low-count", Title: "Low", UseCount: 2, LastUsed: 100}).Error)
	require.NoError(t, db.Create(&database.MRURecord{Hash: "h3", PluginID: "mru-wasm", Title: "Wasm", UseCount: 5, LastUsed: 100}).Error)

	for range 2 {
		require.NoError(t, migrateLegacyBackgroundPlugins(context.Background(), db, pluginDir, singleFileDir))
	}

	var rows []database.WoxSetting
	require.NoError(t, db.Where("key LIKE ?", setting.PluginProcessPolicyPrefix+"%").Find(&rows).Error)
	got := map[string]string{}
	for _, row := range rows {
		got[row.Key] = row.Value
	}
	bg := `{"Background":true,"Scheduled":false,"ReviewPending":false}`
	require.JSONEq(t, bg, got[setting.PluginProcessPolicyPrefix+"wildcard-plugin"])
	require.JSONEq(t, bg, got[setting.PluginProcessPolicyPrefix+"user-wildcard"])
	require.JSONEq(t, bg, got[setting.PluginProcessPolicyPrefix+"mru-active"])
	require.JSONEq(t, bg, got[setting.PluginProcessPolicyPrefix+"407fdbba-bdab-4bc1-aa09-b46e811155a6"])
	require.JSONEq(t, bg, got[setting.PluginProcessPolicyPrefix+"b7e2c4a1-8f3d-4e91-9c6a-2d5b1a0e8f47"])
	require.Equal(t, `{"Background":false}`, got[setting.PluginProcessPolicyPrefix+"kept"])
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"ordinary-node")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"ordinary-py")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"mru-low-count")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"mru-wasm")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"single-js")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"declared-wildcard")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"go-plugin")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"2bc0acfb-88c9-49d1-9acf-7d93ab315a53")
	require.NotContains(t, got, setting.PluginProcessPolicyPrefix+"dup-plugin")
	require.Len(t, got, 6)
}
