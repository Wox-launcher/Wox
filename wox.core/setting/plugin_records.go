package setting

import (
	"errors"
	"fmt"

	"wox/database"
	"wox/util"

	"gorm.io/gorm"
)

// StoredPluginSetting is one persisted row, independent of metadata defaults.
type StoredPluginSetting struct {
	Key     string
	Value   string
	IsLocal bool
}

// prefixUpperBound returns the exclusive lexicographic upper bound for a binary prefix scan.
func prefixUpperBound(prefix string) (string, bool) {
	b := []byte(prefix)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xff {
			b[i]++
			return string(b[:i+1]), true
		}
	}
	return "", false
}

// ListRecords uses an exclusive key cursor so deleting a previous page cannot skip later keys.
func (p *PluginSetting) ListRecords(prefix, after string, limit int) ([]StoredPluginSetting, error) {
	rows := []StoredPluginSetting{}
	query := p.store.db.Model(&database.PluginSetting{}).Where("plugin_id = ? AND key > ?", p.store.pluginId, after)
	if prefix != "" {
		if upper, ok := prefixUpperBound(prefix); ok {
			query = query.Where("key >= ? AND key < ?", prefix, upper)
		} else {
			query = query.Where("key >= ? AND substr(key,1,length(?)) = ?", prefix, prefix, prefix)
		}
	}
	err := query.Select("key, value, is_local").Order("key ASC").Limit(limit).Scan(&rows).Error
	return rows, err
}

// PluginSettingEdit addresses the same logical key and platform as SetSetting.
// ExpectedValue compares persisted bytes; ExpectMissing distinguishes absence from an empty value.
type PluginSettingEdit struct {
	Key              string
	Value            string
	Delete           bool
	PlatformSpecific bool
	IsLocal          bool
	ExpectedValue    *string
	ExpectMissing    bool
}

// ApplyRecords checks preconditions inside the write transaction, including on SQLite retries.
func (p *PluginSetting) ApplyRecords(edits []PluginSettingEdit) (changed []PluginSettingEdit, conflict string, err error) {
	err = p.store.UpdateWithSync(func(store *PluginSettingStore) ([]PluginSettingChange, error) {
		changed = nil
		conflict = ""
		changes := make([]PluginSettingChange, 0, len(edits))
		seen := make(map[string]bool)
		for _, edit := range edits {
			if edit.Key == "" || (edit.ExpectMissing && edit.ExpectedValue != nil) {
				return nil, errors.New("invalid setting key or precondition")
			}
			key := edit.Key
			platformKey := key + "@" + util.GetCurrentPlatform()
			if seen[key] || seen[platformKey] {
				return nil, fmt.Errorf("overlapping setting edits for %q", key)
			}
			seen[key], seen[platformKey] = true, true
			overrideRemoved := false
			if edit.PlatformSpecific {
				key = platformKey
			} else {
				var override string
				readErr := store.Get(platformKey, &override)
				if readErr != nil && !errors.Is(readErr, gorm.ErrRecordNotFound) {
					return nil, readErr
				}
				if readErr == nil {
					overrideRemoved = edit.Delete || override != edit.Value
					changes = append(changes, PluginSettingChange{Key: platformKey, Delete: true, Syncable: !edit.IsLocal})
				}
			}
			var previous string
			err := store.Get(key, &previous)
			missing := errors.Is(err, gorm.ErrRecordNotFound)
			if err != nil && !missing {
				return nil, err
			}
			if (edit.ExpectMissing && !missing) || (edit.ExpectedValue != nil && (missing || previous != *edit.ExpectedValue)) {
				conflict = key
				return nil, errors.New("setting precondition failed")
			}
			changes = append(changes, PluginSettingChange{Key: key, Value: edit.Value, Delete: edit.Delete, Syncable: !edit.IsLocal})
			if overrideRemoved || (edit.Delete && !missing) || (!edit.Delete && (missing || previous != edit.Value)) {
				changed = append(changed, edit)
			}
		}
		return changes, nil
	})
	return
}

// ValueAfterDelete returns the fallback that a hotkey binding will see after removal.
func (p *PluginSetting) ValueAfterDelete(key string, platformSpecific bool) string {
	if platformSpecific {
		value, _ := p.Get(key)
		return value
	}
	return p.defaultSettingsInMetadata[key]
}
