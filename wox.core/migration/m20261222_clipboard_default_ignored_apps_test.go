package migration

import (
	"context"
	"encoding/json"
	"testing"
	"wox/common"
	"wox/database"
	"wox/util/clipboard"

	"gorm.io/gorm"
)

func TestClipboardDefaultIgnoredAppsMigration(t *testing.T) {
	sampleDefaults := []clipboard.DefaultIgnoredApp{
		{Name: "Passwords", Identity: "com.apple.Passwords", Path: "/System/Applications/Passwords.app"},
		{Name: "Keychain Access", Identity: "com.apple.keychainaccess", Path: "/System/Library/CoreServices/Applications/Keychain Access.app"},
	}
	key := ignoredApplicationsDarwinKey()

	t.Run("no defaults", func(t *testing.T) {
		db := openQuickJumpMigrationDB(t)
		if err := db.Create(&database.PluginSetting{PluginID: clipboardPluginID, Key: key, Value: "[]"}).Error; err != nil {
			t.Fatal(err)
		}
		m := &clipboardDefaultIgnoredAppsMigration{
			resolveDefaults: func() []clipboard.DefaultIgnoredApp { return nil },
		}
		needed, err := m.IsNeeded(context.Background(), db)
		if err != nil || needed {
			t.Fatalf("IsNeeded = %v, %v; want false", needed, err)
		}
	})

	t.Run("no stored row", func(t *testing.T) {
		db := openQuickJumpMigrationDB(t)
		m := &clipboardDefaultIgnoredAppsMigration{
			resolveDefaults: func() []clipboard.DefaultIgnoredApp { return sampleDefaults },
		}
		needed, err := m.IsNeeded(context.Background(), db)
		if err != nil || needed {
			t.Fatalf("IsNeeded = %v, %v; want false", needed, err)
		}
	})

	t.Run("empty synced list populated once", func(t *testing.T) {
		db := openQuickJumpMigrationDB(t)
		if err := db.Create(&database.PluginSetting{PluginID: clipboardPluginID, Key: key, Value: "[]", IsLocal: false}).Error; err != nil {
			t.Fatal(err)
		}
		m := &clipboardDefaultIgnoredAppsMigration{
			resolveDefaults: func() []clipboard.DefaultIgnoredApp { return sampleDefaults },
		}
		needed, err := m.IsNeeded(context.Background(), db)
		if err != nil || !needed {
			t.Fatalf("IsNeeded = %v, %v; want true", needed, err)
		}
		for range 2 {
			if err := db.Transaction(func(tx *gorm.DB) error { return m.Up(context.Background(), tx) }); err != nil {
				t.Fatal(err)
			}
		}
		var updated database.PluginSetting
		if err := db.Where("plugin_id = ? AND key = ?", clipboardPluginID, key).First(&updated).Error; err != nil {
			t.Fatal(err)
		}
		if updated.IsLocal {
			t.Fatal("expected synced row to remain non-local")
		}
		var rows []migrationIgnoredClipboardAppRow
		if err := json.Unmarshal([]byte(updated.Value), &rows); err != nil {
			t.Fatalf("unmarshal updated value: %v", err)
		}
		if len(rows) != 2 || rows[0].App.Identity != "com.apple.Passwords" || rows[1].App.Identity != "com.apple.keychainaccess" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
		if rows[0].App.Icon.ImageType != common.WoxImageTypeFileIcon || rows[0].App.Icon.ImageData != sampleDefaults[0].Path {
			t.Fatalf("unexpected icon: %+v", rows[0].App.Icon)
		}
		var ops []database.Oplog
		if err := db.Find(&ops).Error; err != nil || len(ops) != 1 {
			t.Fatalf("oplogs = %v, %v; want 1", ops, err)
		}
	})

	t.Run("empty local list preserves locality", func(t *testing.T) {
		db := openQuickJumpMigrationDB(t)
		if err := db.Create(&database.PluginSetting{PluginID: clipboardPluginID, Key: key, Value: "[]", IsLocal: true}).Error; err != nil {
			t.Fatal(err)
		}
		m := &clipboardDefaultIgnoredAppsMigration{
			resolveDefaults: func() []clipboard.DefaultIgnoredApp { return sampleDefaults },
		}
		needed, err := m.IsNeeded(context.Background(), db)
		if err != nil || !needed {
			t.Fatalf("IsNeeded = %v, %v; want true", needed, err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error { return m.Up(context.Background(), tx) }); err != nil {
			t.Fatal(err)
		}
		var updated database.PluginSetting
		if err := db.Where("plugin_id = ? AND key = ?", clipboardPluginID, key).First(&updated).Error; err != nil {
			t.Fatal(err)
		}
		if !updated.IsLocal {
			t.Fatal("expected local row to remain local")
		}
		var ops []database.Oplog
		if err := db.Find(&ops).Error; err != nil || len(ops) != 0 {
			t.Fatalf("oplogs = %v, %v; want 0", ops, err)
		}
	})

	t.Run("non-empty custom list preserved", func(t *testing.T) {
		custom := `[{"App":{"Name":"Custom","Identity":"com.example.Custom","Path":"/Applications/Custom.app"}}]`
		db := openQuickJumpMigrationDB(t)
		if err := db.Create(&database.PluginSetting{PluginID: clipboardPluginID, Key: key, Value: custom}).Error; err != nil {
			t.Fatal(err)
		}
		m := &clipboardDefaultIgnoredAppsMigration{
			resolveDefaults: func() []clipboard.DefaultIgnoredApp { return sampleDefaults },
		}
		needed, err := m.IsNeeded(context.Background(), db)
		if err != nil || needed {
			t.Fatalf("IsNeeded = %v, %v; want false", needed, err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error { return m.Up(context.Background(), tx) }); err != nil {
			t.Fatal(err)
		}
		var current database.PluginSetting
		if err := db.Where("plugin_id = ? AND key = ?", clipboardPluginID, key).First(&current).Error; err != nil {
			t.Fatal(err)
		}
		if current.Value != custom {
			t.Fatalf("custom value changed to %q", current.Value)
		}
	})
}
