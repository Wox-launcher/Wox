package migration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"gorm.io/gorm"
)

func init() { Register(&mruToHomepageMigration{}) }

type mruToHomepageMigration struct{}

func (*mruToHomepageMigration) ID() string { return "20261208_mru_to_homepage" }

func (*mruToHomepageMigration) Description() string {
	return "Migrate legacy mru_records table and StartPage=mru setting to homepage."
}

// Up copies legacy mru_records rows into homepage_records, drops mru_records,
// and rewrites StartPage="mru" to "homepage" with Cloud Sync oplog tracking.
func (*mruToHomepageMigration) Up(ctx context.Context, tx *gorm.DB) error {
	if tx.Migrator().HasTable("mru_records") {
		if err := tx.WithContext(ctx).AutoMigrate(&database.HomepageRecord{}); err != nil {
			return fmt.Errorf("auto migrate homepage_records: %w", err)
		}
		srcCols, err := tableColumnSet(ctx, tx, "mru_records")
		if err != nil {
			return err
		}
		dstCols, err := orderedTableColumns(ctx, tx, "homepage_records")
		if err != nil {
			return err
		}
		sharedCols := make([]string, 0, len(dstCols))
		hasHash := false
		for _, col := range dstCols {
			if !srcCols[col] {
				continue
			}
			if col == "hash" {
				hasHash = true
			}
			sharedCols = append(sharedCols, quoteSQLiteIdent(col))
		}
		if hasHash && len(sharedCols) > 0 {
			colList := strings.Join(sharedCols, ", ")
			query := fmt.Sprintf("INSERT OR IGNORE INTO homepage_records (%s) SELECT %s FROM mru_records", colList, colList)
			if err := tx.WithContext(ctx).Exec(query).Error; err != nil {
				return fmt.Errorf("copy mru_records to homepage_records: %w", err)
			}
		}
		if err := tx.Migrator().DropTable("mru_records"); err != nil {
			return fmt.Errorf("drop legacy mru_records table: %w", err)
		}
	}

	store := setting.NewWoxSettingStore(tx)
	var startPage string
	err := store.Get("StartPage", &startPage)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && strings.EqualFold(strings.TrimSpace(startPage), "mru") {
		if err := store.SetWithSync("StartPage", setting.StartPageHomepage, true); err != nil {
			return err
		}
	}

	if err := migrateBuiltinHomepageHashes(ctx, tx); err != nil {
		return err
	}
	return migrateBuiltinResultBindingHashes(ctx, tx, store)
}

func migrateBuiltinHomepageHashes(ctx context.Context, tx *gorm.DB) error {
	if !tx.Migrator().HasTable(&database.HomepageRecord{}) {
		return nil
	}
	var records []database.HomepageRecord
	if err := tx.WithContext(ctx).Find(&records).Error; err != nil {
		return fmt.Errorf("load homepage records for hash migration: %w", err)
	}
	for _, rec := range records {
		identityKey := deriveLegacyBuiltinIdentityKey(rec.PluginID, common.UnmarshalContextData(rec.ContextData))
		if identityKey == "" {
			continue
		}
		newHash := string(setting.NewResultHashFromParts(rec.PluginID, rec.Title, rec.SubTitle, identityKey))
		if newHash == "" || (newHash == rec.Hash && rec.IdentityKey == identityKey) {
			continue
		}
		if newHash == rec.Hash {
			if err := tx.WithContext(ctx).Model(&database.HomepageRecord{}).Where("hash = ?", rec.Hash).Update("identity_key", identityKey).Error; err != nil {
				return err
			}
			continue
		}
		var existing database.HomepageRecord
		err := tx.WithContext(ctx).Where("hash = ?", newHash).First(&existing).Error
		if err == nil {
			lastUsed := existing.LastUsed
			if rec.LastUsed > lastUsed {
				lastUsed = rec.LastUsed
			}
			if err := tx.WithContext(ctx).Model(&database.HomepageRecord{}).Where("hash = ?", newHash).Updates(map[string]any{
				"identity_key": identityKey,
				"use_count":    existing.UseCount + rec.UseCount,
				"last_used":    lastUsed,
			}).Error; err != nil {
				return err
			}
			if err := tx.WithContext(ctx).Where("hash = ?", rec.Hash).Delete(&database.HomepageRecord{}).Error; err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		migrated := rec
		migrated.Hash = newHash
		migrated.IdentityKey = identityKey
		if err := tx.WithContext(ctx).Create(&migrated).Error; err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Where("hash = ?", rec.Hash).Delete(&database.HomepageRecord{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateBuiltinResultBindingHashes(ctx context.Context, tx *gorm.DB, store *setting.WoxSettingStore) error {
	if !tx.Migrator().HasTable(&database.WoxSetting{}) {
		return nil
	}
	var rows []database.WoxSetting
	if err := tx.WithContext(ctx).Where("key = ? OR key LIKE ?", "ResultBindings", "ResultBindings@%").Find(&rows).Error; err != nil {
		return fmt.Errorf("load result binding settings: %w", err)
	}
	for _, row := range rows {
		var bindings []setting.ResultBinding
		if err := json.Unmarshal([]byte(row.Value), &bindings); err != nil || len(bindings) == 0 {
			continue
		}
		changed := false
		migrated := make([]setting.ResultBinding, 0, len(bindings))
		idxByHash := make(map[string]int, len(bindings))
		for _, binding := range bindings {
			identityKey := deriveLegacyBuiltinIdentityKey(binding.PluginID, binding.ContextData)
			if identityKey != "" {
				newHash := string(setting.NewResultHashFromParts(binding.PluginID, binding.Title, binding.SubTitle, identityKey))
				if newHash != "" && (newHash != binding.Hash || binding.IdentityKey != identityKey) {
					binding.Hash = newHash
					binding.IdentityKey = identityKey
					changed = true
				}
			}
			if existingIdx, seen := idxByHash[binding.Hash]; seen {
				changed = true
				if migrated[existingIdx].Alias == "" && binding.Alias != "" {
					migrated[existingIdx].Alias = binding.Alias
				}
				if migrated[existingIdx].Hotkey == "" && binding.Hotkey != "" {
					migrated[existingIdx].Hotkey = binding.Hotkey
				}
				if migrated[existingIdx].IdentityKey == "" && binding.IdentityKey != "" {
					migrated[existingIdx].IdentityKey = binding.IdentityKey
				}
				if len(migrated[existingIdx].ContextData) == 0 && len(binding.ContextData) > 0 {
					migrated[existingIdx].ContextData = binding.ContextData
				}
				continue
			}
			idxByHash[binding.Hash] = len(migrated)
			migrated = append(migrated, binding)
		}
		if changed {
			if err := store.SetWithSync(row.Key, migrated, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// deriveLegacyBuiltinIdentityKey computes the canonical IdentityKey from legacy persisted ContextData
// for built-in plugins whose identity rule changed from rawQuery or title+subTitle.
func deriveLegacyBuiltinIdentityKey(pluginID string, contextData common.ContextData) string {
	switch pluginID {
	case common.CalculatorPluginID:
		if q := strings.TrimSpace(contextData["query"]); q != "" {
			return "calculator:" + q
		}
	case common.ConverterPluginID:
		return strings.TrimSpace(contextData["query"])
	case common.URLPluginID:
		if u := strings.TrimSpace(contextData["url"]); u != "" {
			return util.NormalizeUrl(u)
		}
	case common.BrowserBookmarkPluginID:
		return strings.TrimSpace(contextData["url"])
	case common.SysPluginID:
		if pid := strings.TrimSpace(contextData["pluginSettingsId"]); pid != "" {
			return "plugin-settings:" + pid
		}
		if id := strings.TrimSpace(contextData["commandId"]); id != "" {
			if id == "set-volume" {
				if vol := strings.TrimSpace(contextData["volume"]); vol != "" {
					return id + ":" + vol
				}
			}
			return id
		}
	case common.IndicatorPluginID:
		pid := strings.TrimSpace(contextData["pluginId"])
		kw := strings.TrimSpace(contextData["triggerKeyword"])
		if pid != "" && kw != "" {
			if cmd := strings.TrimSpace(contextData["command"]); cmd != "" {
				return pid + ":" + kw + ":" + cmd
			}
			return pid + ":" + kw
		}
	case common.WebSearchPluginID:
		kw := strings.TrimSpace(contextData["keyword"])
		if kw == "" {
			return ""
		}
		var values map[string]string
		if raw := strings.TrimSpace(contextData["values"]); raw != "" {
			if err := json.Unmarshal([]byte(raw), &values); err != nil {
				return ""
			}
		}
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var b strings.Builder
		b.WriteString(kw)
		for _, k := range keys {
			b.WriteString("\x1f")
			b.WriteString(k)
			b.WriteString("=")
			b.WriteString(values[k])
		}
		return b.String()
	}
	return ""
}

func tableColumnSet(ctx context.Context, tx *gorm.DB, table string) (map[string]bool, error) {
	cols, err := orderedTableColumns(ctx, tx, table)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(cols))
	for _, col := range cols {
		set[col] = true
	}
	return set, nil
}

func orderedTableColumns(ctx context.Context, tx *gorm.DB, table string) ([]string, error) {
	rows, err := tx.WithContext(ctx).Raw("PRAGMA table_info(" + quoteSQLiteIdent(table) + ")").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []string
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func quoteSQLiteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
