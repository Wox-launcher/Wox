package migration

import (
	"context"
	"encoding/json"
	"testing"
	"wox/common"
	"wox/database"

	"gorm.io/gorm"
)

func TestShellQueryVariableMigration(t *testing.T) {
	db := openQuickJumpMigrationDB(t)
	const original = `[{"Alias":"{query}","Command":"printf '{query} {query}'","Extra":9007199254740993},null]`
	for _, row := range []database.PluginSetting{
		{PluginID: common.ShellPluginID, Key: "shellCommands", Value: original},
		{PluginID: common.ShellPluginID, Key: "shellCommands@Windows", Value: original, IsLocal: true},
		{PluginID: common.ShellPluginID, Key: "shellCommands@Macos", Value: "invalid"},
		{PluginID: common.ShellPluginID, Key: "other", Value: original},
		{PluginID: "other", Key: "shellCommands", Value: original},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := db.Transaction(func(tx *gorm.DB) error {
			return (&shellQueryVariableMigration{}).Up(context.Background(), tx)
		}); err != nil {
			t.Fatal(err)
		}
	}
	var rows []database.PluginSetting
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		switch {
		case row.Key == "shellCommands@Macos":
			if row.Value != "invalid" {
				t.Fatal("malformed setting changed")
			}
		case row.PluginID != common.ShellPluginID || row.Key == "other":
			if row.Value != original {
				t.Fatal("unrelated setting changed")
			}
		default:
			var entries []map[string]json.RawMessage
			if err := json.Unmarshal([]byte(row.Value), &entries); err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 || entries[1] != nil || string(entries[0]["Command"]) != `"printf '{wox:query} {wox:query}'"` || string(entries[0]["Alias"]) != `"{query}"` || string(entries[0]["Extra"]) != "9007199254740993" {
				t.Fatalf("unexpected settings after migration: %s", row.Value)
			}
			if row.IsLocal != (row.Key == "shellCommands@Windows") {
				t.Fatal("local-only flag changed")
			}
		}
	}
	var ops []database.Oplog
	if err := db.Find(&ops).Error; err != nil || len(ops) != 1 || ops[0].Key != "shellCommands" {
		t.Fatalf("unexpected synchronization operations: %+v, %v", ops, err)
	}
}
