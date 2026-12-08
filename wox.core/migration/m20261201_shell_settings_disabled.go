package migration

import (
	"context"
	"encoding/json"
	"strings"

	"gorm.io/gorm"
)

func init() { Register(&shellCommandDisabledMigration{}) }

type shellCommandDisabledMigration struct{}

func (*shellCommandDisabledMigration) ID() string { return "20261201_shell_settings_disabled" }

func (*shellCommandDisabledMigration) Description() string {
	return "Replace Shell preset Enabled flags with Disabled while preserving existing command visibility."
}

// Up preserves the old unchecked default for existing rows. Newly created rows use Disabled=false.
func (*shellCommandDisabledMigration) Up(_ context.Context, tx *gorm.DB) error {
	return migrateShellCommandRows(tx, func(entry map[string]json.RawMessage) bool {
		var enabled bool
		enabledKey, disabledKey := "", ""
		for key := range entry {
			switch {
			case strings.EqualFold(key, "Enabled"):
				enabledKey = key
			case strings.EqualFold(key, "Disabled"):
				disabledKey = key
			}
		}
		if disabledKey == "Disabled" && enabledKey == "" {
			return false
		}
		if disabledKey != "" {
			entry["Disabled"] = entry[disabledKey]
			if disabledKey != "Disabled" {
				delete(entry, disabledKey)
			}
		} else {
			if enabledKey != "" && json.Unmarshal(entry[enabledKey], &enabled) != nil {
				return false
			}
			entry["Disabled"], _ = json.Marshal(!enabled)
		}
		if enabledKey != "" {
			delete(entry, enabledKey)
		}
		return true
	})
}
