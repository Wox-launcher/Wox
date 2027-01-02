package setting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"wox/cloudsync"
	"wox/common/widget"
	"wox/database"
	"wox/util"

	"gorm.io/gorm"
)

// SettingStore defines the abstract interface for reading and writing settings
// This is the base interface that both WoxSettingStore and PluginSettingStore adapters implement
type SettingStore interface {
	Get(key string, target interface{}) error
	Set(key string, value interface{}) error
	Delete(key string) error
}

// SyncableStore defines the interface for setting stores that support syncable operations
// Any setting store implementing this interface will invoke SetWithSync/DeleteWithSync methods (instead of Set/Delete)
// when setting/deleting values
type SyncableStore interface {
	SetWithSync(key string, value interface{}, syncable bool) error
	DeleteWithSync(key string, syncable bool) error
}

type WoxSettingStore struct {
	db *gorm.DB
}

func NewWoxSettingStore(db *gorm.DB) *WoxSettingStore {
	return &WoxSettingStore{
		db: db,
	}
}

func (s *WoxSettingStore) Get(key string, target interface{}) error {
	var setting database.WoxSetting
	if err := s.db.Where("key = ?", key).First(&setting).Error; err != nil {
		return err
	}

	return deserializeValue(setting.Value, target)
}

var widgetLayoutBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// A refresh writes the entire layout even when only one timestamp changed.
// Bind bytes directly to avoid copying the JSON to a string and back in SQLite.
func (s *WoxSettingStore) saveWidgetLayout(key string, value any) error {
	buf := widgetLayoutBuffers.Get().(*bytes.Buffer)
	buf.Reset()
	if err := json.NewEncoder(buf).Encode(value); err != nil {
		return fmt.Errorf("failed to serialize value: %w", err)
	}
	// Match json.Marshal's compact output and the existing TEXT storage class.
	data := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	// A named parameter keeps GORM from expanding the byte slice inside CAST.
	const upsert = `INSERT INTO wox_settings (key, value) VALUES (@key, CAST(@layout AS TEXT))
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`
	err := s.db.Exec(upsert, map[string]any{"key": key, "layout": data}).Error
	// Avoid pooling unusually large layouts with embedded images.
	if buf.Cap() <= 128<<10 {
		widgetLayoutBuffers.Put(buf)
	}
	return err
}

func (s *WoxSettingStore) Set(key string, value interface{}) error {
	switch value.(type) {
	case widget.Layout, widget.DesktopLayout:
		return s.saveWidgetLayout(key, value)
	}
	strValue, err := SerializeValue(value)
	if err != nil {
		return fmt.Errorf("failed to serialize value: %w", err)
	}

	return s.db.Save(&database.WoxSetting{Key: key, Value: PortableSettingIcons("", key, strValue)}).Error
}

func (s *WoxSettingStore) Delete(key string) error {
	return s.db.Delete(&database.WoxSetting{Key: key}).Error
}

func (s *WoxSettingStore) SetWithSync(key string, value interface{}, syncable bool) error {
	// The setting row and its oplog commit together. SettingValue.Set publishes
	// memory only after this returns nil, so a committed row with a failed oplog
	// stayed invisible to in-process readers such as Query History.
	return cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			return s.db.Transaction(func(tx *gorm.DB) error {
				return NewWoxSettingStore(tx).writeSyncEntry(key, value, syncable)
			})
		})
	})
}

// writeSyncEntry writes one value and its sync records in the caller's transaction.
func (s *WoxSettingStore) writeSyncEntry(key string, value any, syncable bool) error {
	if err := s.Set(key, value); err != nil {
		return err
	}
	if !syncable {
		return nil
	}
	if err := s.logOplog(key, value, cloudsync.OpUpsert); err != nil {
		return err
	}
	return s.enqueueSharedHotkeyChange(key, value)
}

func (s *WoxSettingStore) DeleteWithSync(key string, syncable bool) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			return s.db.Transaction(func(tx *gorm.DB) error {
				txStore := &WoxSettingStore{db: tx}
				result := txStore.db.Delete(&database.WoxSetting{Key: key})
				if result.Error != nil {
					return result.Error
				}
				if !syncable || result.RowsAffected == 0 {
					return nil
				}
				return txStore.logOplog(key, nil, cloudsync.OpDelete)
			})
		})
	})
}

func (s *WoxSettingStore) logOplog(key string, value interface{}, op string) error {
	strValue, err := SerializeValue(value)
	if err != nil {
		return fmt.Errorf("failed to serialize value for oplog: %w", err)
	}
	if op == cloudsync.OpUpsert && key == "HomepageWidgetLayout" {
		strValue, err = widget.HomepageConfigJSON(strValue, nil)
		if err != nil {
			return err
		}
	}
	if op == cloudsync.OpUpsert && key == "AIProviders" {
		strValue, err = SanitizeSyncedAIProvidersJSON(strValue)
		if err != nil {
			return fmt.Errorf("failed to sanitize synced AIProviders for oplog: %w", err)
		}
	}

	oplog := database.Oplog{
		EntityType: cloudsync.EntityWoxSetting,
		EntityID:   key,
		Operation:  op,
		Key:        key,
		Value:      PortableSettingIcons("", key, strValue),
	}

	return writeCloudSyncOplog(s.db, oplog)
}

// PluginSettingStore defines the interface for plugin settings
type PluginSettingStore struct {
	db       *gorm.DB
	pluginId string
}

// PluginSettingChange is one write in an atomic settings and oplog batch.
type PluginSettingChange struct {
	Key      string
	Value    interface{}
	Delete   bool
	Syncable bool
}

// ApplyWithSync commits related settings together without re-entering the sync lock.
func (s *PluginSettingStore) ApplyWithSync(changes []PluginSettingChange) error {
	return s.UpdateWithSync(func(*PluginSettingStore) ([]PluginSettingChange, error) { return changes, nil })
}

// UpdateWithSync reads and changes related settings under one sync lock and transaction.
// The callback may be retried and must only read the supplied store; do not re-enter sync writes.
func (s *PluginSettingStore) UpdateWithSync(update func(*PluginSettingStore) ([]PluginSettingChange, error)) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			return s.db.Transaction(func(tx *gorm.DB) error {
				store := NewPluginSettingStore(tx, s.pluginId)
				changes, err := update(store)
				if err != nil {
					return err
				}
				for _, change := range changes {
					if change.Delete {
						var existing database.PluginSetting
						err := tx.Where("plugin_id = ? AND key = ?", s.pluginId, change.Key).First(&existing).Error
						if !change.Syncable {
							if discardErr := store.discardPendingOplogs(change.Key); discardErr != nil {
								return discardErr
							}
						}
						if errors.Is(err, gorm.ErrRecordNotFound) {
							continue
						}
						if err != nil {
							return err
						}
						if err := store.Delete(change.Key); err != nil {
							return err
						}
						if change.Syncable && !existing.IsLocal {
							if err := store.logOplog(change.Key, nil, cloudsync.OpDelete); err != nil {
								return err
							}
						}
					} else {
						if err := store.set(change.Key, change.Value, !change.Syncable); err != nil {
							return err
						}
						if change.Syncable {
							if err := store.logOplog(change.Key, change.Value, cloudsync.OpUpsert); err != nil {
								return err
							}
						} else if err := store.discardPendingOplogs(change.Key); err != nil {
							return err
						}
					}
				}
				return nil
			})
		})
	})
}

func NewPluginSettingStore(db *gorm.DB, pluginId string) *PluginSettingStore {
	return &PluginSettingStore{
		db:       db,
		pluginId: pluginId,
	}
}

func (s *PluginSettingStore) Get(key string, target interface{}) error {
	var setting database.PluginSetting
	if err := s.db.Where("plugin_id = ? AND key = ?", s.pluginId, key).First(&setting).Error; err != nil {
		return err
	}

	return deserializeValue(setting.Value, target)
}

// ListByPrefix returns raw plugin setting values whose keys share prefix.
func (s *PluginSettingStore) ListByPrefix(prefix string) (map[string]string, error) {
	var settings []database.PluginSetting
	query := s.db.Where("plugin_id = ?", s.pluginId)
	if prefix != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)
		query = query.Where(`key LIKE ? ESCAPE '\'`, escaped+"%")
	}
	if err := query.Find(&settings).Error; err != nil {
		return nil, err
	}

	values := make(map[string]string, len(settings))
	for _, item := range settings {
		values[item.Key] = item.Value
	}
	return values, nil
}

func (s *PluginSettingStore) Set(key string, value interface{}) error {
	return s.set(key, value, false)
}

func (s *PluginSettingStore) set(key string, value interface{}, isLocal bool) error {
	strValue, err := SerializeValue(value)
	if err != nil {
		return fmt.Errorf("failed to serialize plugin setting value: %w", err)
	}

	return s.db.Save(&database.PluginSetting{PluginID: s.pluginId, Key: key, Value: PortableSettingIcons(s.pluginId, key, strValue), IsLocal: isLocal}).Error
}

func (s *PluginSettingStore) Delete(key string) error {
	return s.db.Delete(&database.PluginSetting{PluginID: s.pluginId, Key: key}).Error
}

func (s *PluginSettingStore) DeleteAll() error {
	return cloudsync.WithLocalSyncMutation(func() error {
		var settings []database.PluginSetting
		if err := s.db.Where("plugin_id = ?", s.pluginId).Find(&settings).Error; err != nil {
			return err
		}

		if err := s.db.Where("plugin_id = ?", s.pluginId).Delete(&database.PluginSetting{}).Error; err != nil {
			return err
		}

		for _, setting := range settings {
			if setting.IsLocal {
				continue
			}
			if err := s.logOplog(setting.Key, nil, cloudsync.OpDelete); err != nil {
				return err
			}
		}

		return nil
	})
}

// PluginSettingSyncEntry represents one plugin setting write inside a transactional batch.
type PluginSettingSyncEntry struct {
	Key      string
	Value    interface{}
	Syncable bool
}

func (s *PluginSettingStore) SetWithSync(key string, value interface{}, syncable bool) error {
	return s.SetManyWithSync([]PluginSettingSyncEntry{{
		Key:      key,
		Value:    value,
		Syncable: syncable,
	}})
}

// PluginSettingRestoreChange reports a setting written during a transactional backup restore.
type PluginSettingRestoreChange struct {
	Key     string
	Value   string
	Changed bool
}

// writeSyncEntry persists one plugin setting and updates its sync oplog within an active transaction.
func (s *PluginSettingStore) writeSyncEntry(entry PluginSettingSyncEntry) error {
	if err := s.set(entry.Key, entry.Value, !entry.Syncable); err != nil {
		return err
	}
	if !entry.Syncable {
		return s.discardPendingOplogs(entry.Key)
	}
	return s.logOplog(entry.Key, entry.Value, cloudsync.OpUpsert)
}

// SetManyWithSync writes multiple plugin settings and their oplogs in a single atomic transaction.
func (s *PluginSettingStore) SetManyWithSync(entries []PluginSettingSyncEntry) error {
	if len(entries) == 0 {
		return nil
	}
	return cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			return s.db.Transaction(func(tx *gorm.DB) error {
				txStore := &PluginSettingStore{db: tx, pluginId: s.pluginId}
				for _, entry := range entries {
					if err := txStore.writeSyncEntry(entry); err != nil {
						return err
					}
				}
				return nil
			})
		})
	})
}

// RestoreManyWithSync atomically checks is_local inside the transaction, skips local-only keys,
// writes remaining plugin settings + oplogs, and returns the committed changes.
func (s *PluginSettingStore) RestoreManyWithSync(entries []PluginSettingSyncEntry) ([]PluginSettingRestoreChange, int, error) {
	if len(entries) == 0 {
		return nil, 0, nil
	}
	var applied []PluginSettingRestoreChange
	var skippedLocal int
	err := cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			applied = make([]PluginSettingRestoreChange, 0, len(entries))
			skippedLocal = 0
			return s.db.Transaction(func(tx *gorm.DB) error {
				var existingRows []database.PluginSetting
				if err := tx.Select("key", "value", "is_local").Where("plugin_id = ?", s.pluginId).Find(&existingRows).Error; err != nil {
					return err
				}
				existingByKey := make(map[string]database.PluginSetting, len(existingRows))
				for _, row := range existingRows {
					existingByKey[row.Key] = row
				}

				txStore := &PluginSettingStore{db: tx, pluginId: s.pluginId}
				for _, entry := range entries {
					existing, ok := existingByKey[entry.Key]
					if ok && existing.IsLocal {
						skippedLocal++
						continue
					}
					if err := txStore.writeSyncEntry(entry); err != nil {
						return err
					}
					rawValue := fmt.Sprint(entry.Value)
					applied = append(applied, PluginSettingRestoreChange{
						Key:     entry.Key,
						Value:   rawValue,
						Changed: !ok || existing.Value != rawValue,
					})
				}
				return nil
			})
		})
	})
	if err != nil {
		return nil, 0, err
	}
	return applied, skippedLocal, nil
}

func (s *PluginSettingStore) DeleteWithSync(key string, syncable bool) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		return retrySQLiteWrite(func() error {
			return s.db.Transaction(func(tx *gorm.DB) error {
				txStore := &PluginSettingStore{db: tx, pluginId: s.pluginId}
				wasLocal := false
				if syncable {
					var existing database.PluginSetting
					findErr := txStore.db.Select("is_local").Where("plugin_id = ? AND key = ?", s.pluginId, key).First(&existing).Error
					if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
						return findErr
					}
					wasLocal = findErr == nil && existing.IsLocal
				}

				result := txStore.db.Delete(&database.PluginSetting{PluginID: s.pluginId, Key: key})
				if result.Error != nil {
					return result.Error
				}
				if !syncable || wasLocal || result.RowsAffected == 0 {
					return nil
				}
				return txStore.logOplog(key, nil, cloudsync.OpDelete)
			})
		})
	})
}

// discardPendingOplogs prevents a value switched to local-only from being uploaded by an older queued write.
func (s *PluginSettingStore) discardPendingOplogs(key string) error {
	return s.db.Model(&database.Oplog{}).
		Where("entity_type = ? AND entity_id = ? AND key = ? AND synced_to_cloud = ? AND cloud_sync_discarded = ?",
			cloudsync.EntityPluginSetting, s.pluginId, key, false, false).
		Update("cloud_sync_discarded", true).Error
}

func (s *PluginSettingStore) logOplog(key string, value interface{}, op string) error {
	strValue, err := SerializeValue(value)
	if err != nil {
		return fmt.Errorf("failed to serialize plugin setting value for oplog: %w", err)
	}

	oplog := database.Oplog{
		EntityType: cloudsync.EntityPluginSetting,
		EntityID:   s.pluginId,
		Operation:  op,
		Key:        key,
		Value:      PortableSettingIcons(s.pluginId, key, strValue),
	}

	return writeCloudSyncOplog(s.db, oplog)
}

const sqliteWriteAttempts = 3

// retrySQLiteWrite repeats a short transaction after SQLite reports that another
// connection holds the write lock. Busy waits already happen inside the driver.
func retrySQLiteWrite(operation func() error) error {
	var err error
	for attempt := 0; attempt < sqliteWriteAttempts; attempt++ {
		err = operation()
		if err == nil || !isSQLiteLockError(err) || attempt == sqliteWriteAttempts-1 {
			return err
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
	return err
}

func isSQLiteLockError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "database is locked") ||
		strings.Contains(text, "database table is locked") ||
		strings.Contains(text, "sqlite_busy") ||
		strings.Contains(text, "sqlite_locked")
}

// writeCloudSyncOplog persists a local sync row according to the built-in CloudSync timing policy.
func writeCloudSyncOplog(db *gorm.DB, oplog database.Oplog) error {
	now := util.GetSystemTimestamp()
	oplog.Timestamp = now

	if oplog.Operation == cloudsync.OpDelete {
		if err := writeImmediateDeleteCloudSyncOplog(db, oplog); err != nil {
			return err
		}
		return nil
	}

	policy := cloudsync.ResolveOplogSyncPolicy(oplog.EntityType, oplog.EntityID, oplog.Key, oplog.Operation)
	if policy.Delay <= 0 {
		if err := db.Create(&oplog).Error; err != nil {
			return err
		}
		return nil
	}

	return upsertDeferredCloudSyncOplog(db, oplog, now+policy.Delay.Milliseconds(), now)
}

// upsertDeferredCloudSyncOplog coalesces high-churn settings into one pending latest-wins row.
func upsertDeferredCloudSyncOplog(db *gorm.DB, oplog database.Oplog, syncAfter int64, now int64) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var existing []database.Oplog
		if err := tx.Where(
			"synced_to_cloud = ? AND cloud_sync_discarded = ? AND entity_type = ? AND entity_id = ? AND operation = ? AND key = ?",
			false,
			false,
			oplog.EntityType,
			oplog.EntityID,
			oplog.Operation,
			oplog.Key,
		).Order("id asc").Find(&existing).Error; err != nil {
			return err
		}
		if len(existing) == 0 {
			oplog.SyncAfter = syncAfter
			return tx.Create(&oplog).Error
		}

		keepID := existing[0].ID
		if len(existing) > 1 {
			supersededIDs := make([]uint, 0, len(existing)-1)
			for _, row := range existing[1:] {
				supersededIDs = append(supersededIDs, row.ID)
			}
			if err := tx.Model(&database.Oplog{}).Where("id IN ?", supersededIDs).Update("synced_to_cloud", true).Error; err != nil {
				return err
			}
		}

		// Keep one pending row per delayed setting identity so rate limits or offline time do not replay stale intermediate values.
		return tx.Model(&database.Oplog{}).Where("id = ?", keepID).Updates(map[string]interface{}{
			"value":                        oplog.Value,
			"timestamp":                    now,
			"sync_after":                   syncAfter,
			"cloud_sync_push_failed_count": 0,
			"cloud_sync_last_push_error":   "",
		}).Error
	})
}

// writeImmediateDeleteCloudSyncOplog prevents an older delayed upsert from resurrecting a deleted setting remotely.
func writeImmediateDeleteCloudSyncOplog(db *gorm.DB, oplog database.Oplog) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&database.Oplog{}).Where(
			"synced_to_cloud = ? AND cloud_sync_discarded = ? AND entity_type = ? AND entity_id = ? AND operation = ? AND key = ?",
			false,
			false,
			oplog.EntityType,
			oplog.EntityID,
			cloudsync.OpUpsert,
			oplog.Key,
		).Update("synced_to_cloud", true).Error; err != nil {
			return err
		}
		return tx.Create(&oplog).Error
	})
}

func SerializeValue(value interface{}) (string, error) {
	if value == nil {
		return "", nil
	}

	// Use reflection to check if it's a string-based type
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.String {
		return rv.String(), nil
	}

	switch v := value.(type) {
	case string:
		return v, nil
	case int:
		return strconv.Itoa(v), nil
	case bool:
		return strconv.FormatBool(v), nil
	default:
		// For complex types, marshal to JSON
		bytes, err := json.Marshal(v)
		return string(bytes), err
	}
}

func deserializeValue(strValue string, target interface{}) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Ptr {
		return fmt.Errorf("target must be a pointer")
	}

	elem := rv.Elem()
	switch elem.Kind() {
	case reflect.String:
		elem.SetString(strValue)
		return nil
	case reflect.Int:
		i, err := strconv.Atoi(strValue)
		if err != nil {
			return fmt.Errorf("failed to parse int: %w", err)
		}
		elem.SetInt(int64(i))
		return nil
	case reflect.Bool:
		b, err := strconv.ParseBool(strValue)
		if err != nil {
			return fmt.Errorf("failed to parse bool: %w", err)
		}
		elem.SetBool(b)
		return nil
	default:
		// For complex types, unmarshal from JSON
		if elem.Type().Kind() == reflect.String {
			// Custom string-based types (like LangCode)
			elem.Set(reflect.ValueOf(strValue).Convert(elem.Type()))
			return nil
		}

		// Try JSON unmarshaling for complex types
		return json.Unmarshal([]byte(strValue), target)
	}
}
