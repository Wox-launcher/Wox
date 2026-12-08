package migration

import (
	"context"
	"encoding/json"
	"strings"
	"wox/common"
	"wox/database"

	"gorm.io/gorm"
)

func init() { Register(&shellQueryVariableMigration{}) }

type shellQueryVariableMigration struct{}

func (*shellQueryVariableMigration) ID() string { return "20261201_shell_query_variable" }

func (*shellQueryVariableMigration) Description() string {
	return "Rename the saved Shell command input placeholder to {wox:query}."
}

// Up changes only script fields and records syncable updates in the migration transaction.
func (*shellQueryVariableMigration) Up(_ context.Context, tx *gorm.DB) error {
	return migrateShellCommandRows(tx, func(entry map[string]json.RawMessage) bool {
		changed := false
		for key, raw := range entry {
			var script string
			if strings.EqualFold(key, "Command") && json.Unmarshal(raw, &script) == nil && strings.Contains(script, "{query}") {
				entry[key], _ = json.Marshal(strings.ReplaceAll(script, "{query}", "{wox:query}"))
				changed = true
			}
		}
		return changed
	})
}

// migrateShellCommandRows preserves unrelated JSON fields and syncs changed rows in the runner transaction.
func migrateShellCommandRows(tx *gorm.DB, transform func(map[string]json.RawMessage) bool) error {
	var rows []database.PluginSetting
	if err := tx.Where("plugin_id = ? AND (key = ? OR key LIKE ?)", common.ShellPluginID, "shellCommands", "shellCommands@%").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		var commands []map[string]json.RawMessage
		if json.Unmarshal([]byte(row.Value), &commands) != nil {
			continue
		}
		changed := false
		for _, entry := range commands {
			if entry != nil && transform(entry) {
				changed = true
			}
		}
		if !changed {
			continue
		}
		data, err := json.Marshal(commands)
		if err != nil {
			return err
		}
		row.Value = string(data)
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if !row.IsLocal {
			if err := appendPluginSettingUpsertOplog(tx, row.PluginID, row.Key, row.Value); err != nil {
				return err
			}
		}
	}
	return nil
}
