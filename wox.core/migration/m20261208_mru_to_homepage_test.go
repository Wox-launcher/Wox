package migration

import (
	"encoding/json"
	"testing"
	"time"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMRUToHomepageMigrationCopiesRowsAndMigratesStartPage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}, &database.HomepageRecord{}))

	// Create a legacy mru_records table without newer columns to verify column intersection handling.
	require.NoError(t, db.Exec(`
		CREATE TABLE mru_records (
			hash TEXT PRIMARY KEY,
			plugin_id TEXT NOT NULL,
			title TEXT NOT NULL,
			sub_title TEXT,
			icon TEXT,
			context_data TEXT,
			last_used INTEGER NOT NULL,
			use_count INTEGER DEFAULT 1,
			created_at DATETIME,
			updated_at DATETIME
		)
	`).Error)
	now := time.Now().UTC()
	require.NoError(t, db.Exec(`
		INSERT INTO mru_records (hash, plugin_id, title, sub_title, icon, context_data, last_used, use_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?), (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		"h1", "sys", "Open Settings", "Wox", `{"ImageType":"emoji","ImageData":"⚙️"}`, `{"id":"settings"}`, 1000, 5, now, now,
		"h2", "app", "Notes", "Existing collision", `{}`, `{}`, 900, 4, now, now,
	).Error)

	// Pre-populate h2 in homepage_records to confirm INSERT OR IGNORE keeps existing row.
	require.NoError(t, db.Create(&database.HomepageRecord{
		Hash:     "h2",
		PluginID: "app",
		Title:    "Notes Kept",
		UseCount: 9,
		LastUsed: 2000,
	}).Error)

	store := setting.NewWoxSettingStore(db)
	require.NoError(t, store.Set("StartPage", "mru"))
	require.NoError(t, store.Set("AppWidth", 800))

	// Run twice to verify idempotency.
	for range 2 {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return (&mruToHomepageMigration{}).Up(t.Context(), tx)
		}))
	}

	require.False(t, db.Migrator().HasTable("mru_records"))

	var h1, h2 database.HomepageRecord
	require.NoError(t, db.Where("hash = ?", "h1").First(&h1).Error)
	require.Equal(t, "Open Settings", h1.Title)
	require.Equal(t, 5, h1.UseCount)

	require.NoError(t, db.Where("hash = ?", "h2").First(&h2).Error)
	require.Equal(t, "Notes Kept", h2.Title)
	require.Equal(t, 9, h2.UseCount)

	woxSetting := setting.NewWoxSetting(store)
	require.Equal(t, setting.StartPageHomepage, woxSetting.StartPage.Get())
	require.Equal(t, 800, woxSetting.AppWidth.Get())

	var oplogCount int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("key = ?", "StartPage").Count(&oplogCount).Error)
	require.Equal(t, int64(1), oplogCount)
}

func TestMRUToHomepageMigrationPreservesBlankStartPage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))

	store := setting.NewWoxSettingStore(db)
	require.NoError(t, store.Set("StartPage", setting.StartPageBlank))

	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return (&mruToHomepageMigration{}).Up(t.Context(), tx)
	}))

	require.Equal(t, setting.StartPageBlank, setting.NewWoxSetting(store).StartPage.Get())
	var oplogCount int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&oplogCount).Error)
	require.Zero(t, oplogCount)
}

func TestMRUToHomepageMigrationRewritesBuiltinHashesAndResultBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}, &database.HomepageRecord{}))

	require.NoError(t, db.Exec(`
		CREATE TABLE mru_records (
			hash TEXT PRIMARY KEY,
			plugin_id TEXT NOT NULL,
			title TEXT NOT NULL,
			sub_title TEXT,
			icon TEXT,
			context_data TEXT,
			last_used INTEGER NOT NULL,
			use_count INTEGER DEFAULT 1,
			created_at DATETIME,
			updated_at DATETIME
		)
	`).Error)
	now := time.Now().UTC()

	insertMRU := func(hash, pluginID, title, subTitle, contextData string, lastUsed int64, useCount int) {
		require.NoError(t, db.Exec(`
			INSERT INTO mru_records (hash, plugin_id, title, sub_title, icon, context_data, last_used, use_count, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, hash, pluginID, title, subTitle, `{}`, contextData, lastUsed, useCount, now, now).Error)
	}

	// Colliding legacy hashes for the same Calculator result should merge use_count and keep max last_used.
	insertMRU("calc-old-1", common.CalculatorPluginID, "4", "", `{"query":"2+2"}`, 1000, 3)
	insertMRU("calc-old-2", common.CalculatorPluginID, "4", "", `{"query":"2+2"}`, 1500, 2)
	insertMRU("conv-old", common.ConverterPluginID, "10 USD to EUR", "", `{"query":"10 usd in eur"}`, 1200, 4)
	insertMRU("url-old", common.URLPluginID, "https://example.com", "", `{"url":"https://example.com/"}`, 1300, 1)
	insertMRU("bm-old", common.BrowserBookmarkPluginID, "Docs", "example.com", `{"url":"https://docs.example.com"}`, 1400, 2)
	insertMRU("sys-settings-old", common.SysPluginID, "Wox Settings", "", `{"pluginSettingsId":"clip-plugin"}`, 1600, 6)
	insertMRU("sys-vol-old", common.SysPluginID, "Set Volume 50", "", `{"commandId":"set-volume","volume":"50"}`, 1700, 1)
	insertMRU("ind-old", common.IndicatorPluginID, "Trigger clip", "", `{"pluginId":"clip","triggerKeyword":"cb","command":"clear"}`, 1800, 3)
	insertMRU("ws-old", common.WebSearchPluginID, "Search Go", "", `{"keyword":"g","values":"{\"q\":\"wox\"}"}`, 1900, 5)

	// Legacy ResultBindings@windows entries using old hashes (including two colliding entries carrying Alias vs Hotkey).
	store := setting.NewWoxSettingStore(db)
	bindings := []setting.ResultBinding{
		{
			Hash:        "rb-calc-1",
			PluginID:    common.CalculatorPluginID,
			Title:       "4",
			ContextData: common.ContextData{"query": "2+2"},
			Alias:       "four",
		},
		{
			Hash:        "rb-calc-2",
			PluginID:    common.CalculatorPluginID,
			Title:       "4",
			ContextData: common.ContextData{"query": "2+2"},
			Hotkey:      "ctrl+alt+4",
		},
		{
			Hash:        "rb-sys-settings",
			PluginID:    common.SysPluginID,
			Title:       "Wox Settings",
			ContextData: common.ContextData{"pluginSettingsId": "clip-plugin"},
			Alias:       "clipset",
		},
	}
	require.NoError(t, store.SetWithSync("ResultBindings@windows", bindings, true))

	// Run migration twice to ensure idempotency.
	for range 2 {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return (&mruToHomepageMigration{}).Up(t.Context(), tx)
		}))
	}

	calcHash := string(setting.NewResultHashFromParts(common.CalculatorPluginID, "4", "", "calculator:2+2"))
	convHash := string(setting.NewResultHashFromParts(common.ConverterPluginID, "10 USD to EUR", "", "10 usd in eur"))
	urlHash := string(setting.NewResultHashFromParts(common.URLPluginID, "https://example.com", "", util.NormalizeUrl("https://example.com/")))
	bmHash := string(setting.NewResultHashFromParts(common.BrowserBookmarkPluginID, "Docs", "example.com", "https://docs.example.com"))
	sysSetHash := string(setting.NewResultHashFromParts(common.SysPluginID, "Wox Settings", "", "plugin-settings:clip-plugin"))
	sysVolHash := string(setting.NewResultHashFromParts(common.SysPluginID, "Set Volume 50", "", "set-volume:50"))
	indHash := string(setting.NewResultHashFromParts(common.IndicatorPluginID, "Trigger clip", "", "clip:cb:clear"))
	wsHash := string(setting.NewResultHashFromParts(common.WebSearchPluginID, "Search Go", "", "g\x1fq=wox"))

	var calcRec, convRec, urlRec, bmRec, sysSetRec, sysVolRec, indRec, wsRec database.HomepageRecord
	require.NoError(t, db.Where("hash = ?", calcHash).First(&calcRec).Error)
	require.Equal(t, "calculator:2+2", calcRec.IdentityKey)
	require.Equal(t, 5, calcRec.UseCount)
	require.Equal(t, int64(1500), calcRec.LastUsed)

	require.NoError(t, db.Where("hash = ?", convHash).First(&convRec).Error)
	require.Equal(t, "10 usd in eur", convRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", urlHash).First(&urlRec).Error)
	require.Equal(t, util.NormalizeUrl("https://example.com/"), urlRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", bmHash).First(&bmRec).Error)
	require.Equal(t, "https://docs.example.com", bmRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", sysSetHash).First(&sysSetRec).Error)
	require.Equal(t, "plugin-settings:clip-plugin", sysSetRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", sysVolHash).First(&sysVolRec).Error)
	require.Equal(t, "set-volume:50", sysVolRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", indHash).First(&indRec).Error)
	require.Equal(t, "clip:cb:clear", indRec.IdentityKey)
	require.NoError(t, db.Where("hash = ?", wsHash).First(&wsRec).Error)
	require.Equal(t, "g\x1fq=wox", wsRec.IdentityKey)

	var migratedJSON string
	require.NoError(t, store.Get("ResultBindings@windows", &migratedJSON))
	var migrated []setting.ResultBinding
	require.NoError(t, json.Unmarshal([]byte(migratedJSON), &migrated))
	require.Len(t, migrated, 2)
	require.Equal(t, calcHash, migrated[0].Hash)
	require.Equal(t, "calculator:2+2", migrated[0].IdentityKey)
	require.Equal(t, "four", migrated[0].Alias)
	require.Equal(t, "ctrl+alt+4", migrated[0].Hotkey)
	require.Equal(t, sysSetHash, migrated[1].Hash)
	require.Equal(t, "plugin-settings:clip-plugin", migrated[1].IdentityKey)
	require.Equal(t, "clipset", migrated[1].Alias)

	var oplogCount int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("key = ?", "ResultBindings@windows").Count(&oplogCount).Error)
	require.GreaterOrEqual(t, oplogCount, int64(2))
}
