package setting

import (
	"wox/cloudsync"

	"gorm.io/gorm"
)

// SetTriggerKeywordsAndHotkeys commits both sides of an explicit rename and their oplogs.
// The registration callback belongs outside this transaction because SQLite can retry it.
func (p *PluginSetting) SetTriggerKeywordsAndHotkeys(keywords []string, hotkeys *PlatformValue[[]QueryHotkey], next []QueryHotkey) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		triggers := p.TriggerKeywords
		triggers.mu.Lock()
		defer triggers.mu.Unlock()
		hotkeys.mu.Lock()
		defer hotkeys.mu.Unlock()
		err := retrySQLiteWrite(func() error {
			return p.store.db.Transaction(func(tx *gorm.DB) error {
				pluginStore := NewPluginSettingStore(tx, p.store.pluginId)
				if err := pluginStore.writeSyncEntry(PluginSettingSyncEntry{Key: triggers.Key(), Value: keywords, Syncable: triggers.IsSyncable()}); err != nil {
					return err
				}
				return NewWoxSettingStore(tx).writeSyncEntry(hotkeys.Key(), next, hotkeys.IsSyncable())
			})
		})
		if err != nil {
			return err
		}
		triggers.value, triggers.isLoaded = keywords, true
		hotkeys.value, hotkeys.isLoaded = next, true
		return nil
	})
}
