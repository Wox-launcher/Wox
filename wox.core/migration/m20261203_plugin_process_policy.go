package migration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func init() { Register(&pluginProcessPolicyMigration{}) }

type pluginProcessPolicyMigration struct{}

func (*pluginProcessPolicyMigration) ID() string { return "20261203_plugin_process_policy" }
func (*pluginProcessPolicyMigration) Description() string {
	return "Queue installed Node.js and Python plugins without lifecycle metadata for the one-time background review."
}

// Up only marks plugins for review. Their Background grant stays false, so every
// plugin is on-demand until the user opts in from the upgrade prompt or Settings.
func (*pluginProcessPolicyMigration) Up(ctx context.Context, tx *gorm.DB) error {
	return markPluginProcessReview(ctx, tx, util.GetLocation().GetPluginDirectory(), util.GetLocation().GetUserScriptPluginsDirectory())
}

// markPluginProcessReview takes directories as parameters so tests can use fixtures.
func markPluginProcessReview(ctx context.Context, tx *gorm.DB, pluginDirectory, scriptDirectory string) error {
	value, err := json.Marshal(plugin.ProcessPolicy{ReviewPending: true})
	if err != nil {
		return err
	}
	for _, id := range undeclaredExternalPluginIDs(ctx, pluginDirectory, scriptDirectory) {
		row := database.WoxSetting{Key: setting.PluginProcessPolicyPrefix + id, Value: string(value)}
		// An existing policy is user data and must survive reruns.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func isExternalProcessRuntime(runtime string) bool {
	return strings.EqualFold(runtime, string(plugin.PLUGIN_RUNTIME_NODEJS)) || strings.EqualFold(runtime, string(plugin.PLUGIN_RUNTIME_PYTHON))
}

// undeclaredExternalPluginIDs lists lower-cased IDs of installed external plugins with no Lifecycle declaration.
func undeclaredExternalPluginIDs(ctx context.Context, pluginDirectory, scriptDirectory string) []string {
	seen := map[string]bool{}
	var ids []string
	add := func(metadata plugin.Metadata) {
		id := strings.ToLower(strings.TrimSpace(metadata.Id))
		if id == "" || metadata.Lifecycle != nil || !isExternalProcessRuntime(metadata.Runtime) || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if entries, err := os.ReadDir(pluginDirectory); err == nil {
		for _, entry := range entries {
			raw, err := os.ReadFile(filepath.Join(pluginDirectory, entry.Name(), "plugin.json"))
			if err != nil {
				continue
			}
			var metadata plugin.Metadata
			if json.Unmarshal(raw, &metadata) == nil {
				add(metadata)
			}
		}
	}
	if entries, err := os.ReadDir(scriptDirectory); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if metadata, err := plugin.ParseSingleFilePluginMetadata(ctx, filepath.Join(scriptDirectory, entry.Name())); err == nil {
				add(metadata)
			}
		}
	}
	return ids
}
