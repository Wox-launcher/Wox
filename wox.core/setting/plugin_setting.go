package setting

import (
	"errors"
	"wox/database"

	"gorm.io/gorm"
)

const (
	pluginDisabledKey        = "Disabled"
	pluginTriggerKeywordsKey = "TriggerKeywords"
)

type PluginSetting struct {
	AllowActionInjection *PluginSettingValue[bool]
	// Is this plugin disabled by user
	Disabled *PluginSettingValue[bool]

	// User defined keywords, will be used to trigger this plugin. User may not set custom trigger keywords, which will cause this property to be null
	//
	// So don't use this property directly, use Instance.TriggerKeywords instead
	TriggerKeywords *PluginSettingValue[[]string]

	store                     *PluginSettingStore
	defaultSettingsInMetadata map[string]string
}

func NewPluginSetting(store *PluginSettingStore, defaultSettingsInMetadata map[string]string) *PluginSetting {
	return &PluginSetting{
		store:                     store,
		defaultSettingsInMetadata: defaultSettingsInMetadata,
		AllowActionInjection:      NewPluginSettingValue(store, "AllowActionInjection", true),
		Disabled:                  NewPluginSettingValue(store, pluginDisabledKey, false),
		TriggerKeywords:           NewPluginSettingValue(store, pluginTriggerKeywordsKey, []string{}),
	}
}

// ReadPluginRoutingSettings reads persisted routing for a plugin without a live settings instance.
func ReadPluginRoutingSettings(pluginID string) (bool, []string, error) {
	store := NewPluginSettingStore(database.GetDB(), pluginID)
	var disabled bool
	if err := store.Get(pluginDisabledKey, &disabled); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil, err
	}
	var triggerKeywords []string
	if err := store.Get(pluginTriggerKeywordsKey, &triggerKeywords); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil, err
	}
	return disabled, triggerKeywords, nil
}

// Try to get the value of the setting. If the setting is not found, return the default value in metadata if exist, otherwise return empty string
func (p *PluginSetting) Get(key string) (string, bool) {
	var val string
	err := p.store.Get(key, &val)
	if err != nil {
		if val, ok := p.defaultSettingsInMetadata[key]; ok {
			return val, true
		}

		return "", false
	}

	return val, true
}

// GetStored reads only user-persisted values from the backing store without falling back to plugin metadata defaults.
func (p *PluginSetting) GetStored(key string) (string, bool) {
	var val string
	if err := p.store.Get(key, &val); err != nil {
		return "", false
	}
	return val, true
}

func (p *PluginSetting) Set(key string, value string) error {
	if syncStore, ok := any(p.store).(SyncableStore); ok {
		return syncStore.SetWithSync(key, value, true)
	}
	return p.store.Set(key, value)
}

// SetLocal persists a plugin setting without adding it to Cloud Sync.
func (p *PluginSetting) SetLocal(key string, value string) error {
	if syncStore, ok := any(p.store).(SyncableStore); ok {
		return syncStore.SetWithSync(key, value, false)
	}
	return p.store.Set(key, value)
}

func (p *PluginSetting) Delete(key string) error {
	if syncStore, ok := any(p.store).(SyncableStore); ok {
		return syncStore.DeleteWithSync(key, true)
	}
	return p.store.Delete(key)
}

// DeleteLocal removes a plugin setting without adding a delete to Cloud Sync.
func (p *PluginSetting) DeleteLocal(key string) error {
	if syncStore, ok := any(p.store).(SyncableStore); ok {
		return syncStore.DeleteWithSync(key, false)
	}
	return p.store.Delete(key)
}
