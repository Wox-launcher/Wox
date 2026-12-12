package migration

import (
	"context"
	"encoding/json"
	"testing"
	"wox/common"
	"wox/database"

	"gorm.io/gorm"
)

func TestShellCommandDisabledMigration(t *testing.T) {
	db := openQuickJumpMigrationDB(t)
	const original = `[{"Enabled":true,"Extra":9007199254740993},{"enabled":false},{"Alias":"old unchecked"},{"Disabled":true,"Enabled":true},null]`
	for _, row := range []database.PluginSetting{
		{PluginID: common.ShellPluginID, Key: "shellCommands", Value: original},
		{PluginID: common.ShellPluginID, Key: "shellCommands@Macos", Value: original, IsLocal: true},
		{PluginID: common.ShellPluginID, Key: "other", Value: original},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := db.Transaction(func(tx *gorm.DB) error {
			return (&shellCommandDisabledMigration{}).Up(context.Background(), tx)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var rows []database.PluginSetting
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Key == "other" {
			if row.Value != original {
				t.Fatal("unrelated setting changed")
			}
			continue
		}
		var entries []map[string]json.RawMessage
		if err := json.Unmarshal([]byte(row.Value), &entries); err != nil {
			t.Fatal(err)
		}
		if len(entries) != 5 || entries[4] != nil || string(entries[0]["Extra"]) != "9007199254740993" {
			t.Fatalf("unrelated data changed: %s", row.Value)
		}
		for i, want := range []string{"false", "true", "true", "true"} {
			if string(entries[i]["Disabled"]) != want || entries[i]["Enabled"] != nil || entries[i]["enabled"] != nil {
				t.Fatalf("unexpected flags for row %d: %s", i, row.Value)
			}
		}
	}
	var ops []database.Oplog
	if err := db.Find(&ops).Error; err != nil || len(ops) != 1 || ops[0].Key != "shellCommands" {
		t.Fatalf("unexpected sync records: %+v, %v", ops, err)
	}
}
