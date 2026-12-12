package plugin

import (
	"context"
	"os"

	"wox/setting"
	"wox/util"
)

type ListSettingsOption struct {
	Prefix string
	Cursor string
	Limit  int
}
type ListSettingsResult struct {
	Success    bool
	Items      []setting.StoredPluginSetting
	NextCursor string
	ErrMsg     string
}

type SetSettingsOption struct {
	Items []setting.PluginSettingEdit
}
type SetSettingsResult struct {
	Success     bool
	ConflictKey string
	ErrMsg      string
}

type GetDataFolderOption struct{}
type GetDataFolderResult struct {
	Success bool
	Path    string
	ErrMsg  string
}

// GetDataFolder keeps durable assets separate from the replaceable plugin installation and cache.
func (a *APIImpl) GetDataFolder(_ context.Context, _ GetDataFolderOption) GetDataFolderResult {
	if a.pluginInstance.IsSandboxed() {
		return GetDataFolderResult{ErrMsg: "filesystem access is disabled in sandboxed runtime"}
	}
	dir, err := util.GetLocation().GetPluginDataDirectory(a.pluginInstance.Metadata.Id)
	if err == nil {
		err = os.MkdirAll(dir, 0700)
	}
	if err != nil {
		return GetDataFolderResult{ErrMsg: err.Error()}
	}
	return GetDataFolderResult{Success: true, Path: dir}
}

// ListSettings pages physical rows so plugin-owned records need no separately synchronized index.
func (a *APIImpl) ListSettings(_ context.Context, option ListSettingsOption) ListSettingsResult {
	if option.Limit == 0 {
		option.Limit = 100
	}
	if option.Limit < 1 || option.Limit > 1000 {
		return ListSettingsResult{ErrMsg: "limit must be between 1 and 1000"}
	}
	items, err := a.pluginInstance.Setting.ListRecords(option.Prefix, option.Cursor, option.Limit+1)
	if err != nil {
		return ListSettingsResult{ErrMsg: err.Error()}
	}
	result := ListSettingsResult{Success: true, Items: items}
	if len(items) > option.Limit {
		result.Items = items[:option.Limit]
		result.NextCursor = items[option.Limit-1].Key
	}
	return result
}

// SetSettings validates the combined global bindings before committing the entire batch.
func (a *APIImpl) SetSettings(ctx context.Context, option SetSettingsOption) SetSettingsResult {
	if a.pluginInstance.IsSandboxed() && !isTrustedSettingWrite(ctx) {
		for _, edit := range option.Items {
			if a.pluginInstance.Metadata.isDirPathSettingKey(edit.Key) {
				return SetSettingsResult{ErrMsg: "permission denied: directory path settings can only be modified by the user in Settings"}
			}
		}
	}

	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	var overrides map[string]string
	if a.hotkeys != nil && a.hotkeys.enabled {
		overrides = map[string]string{}
		for _, edit := range option.Items {
			if a.isGlobalHotkeySetting(edit.Key) {
				value := edit.Value
				if edit.Delete {
					value = a.pluginInstance.Setting.ValueAfterDelete(edit.Key, edit.PlatformSpecific)
				}
				overrides[edit.Key] = value
			}
		}
	}
	var changed []setting.PluginSettingEdit
	var result SetSettingsResult
	persist := func() error {
		var err error
		changed, result.ConflictKey, err = a.pluginInstance.Setting.ApplyRecords(option.Items)
		return err
	}
	var err error
	if len(overrides) > 0 {
		err = a.applyHotkeys(ctx, overrides, persist)
	} else {
		err = persist()
	}
	if err != nil {
		result.ErrMsg = err.Error()
		return result
	}
	for _, edit := range changed {
		value := edit.Value
		if edit.Delete {
			value = a.pluginInstance.Setting.ValueAfterDelete(edit.Key, edit.PlatformSpecific)
		}
		for _, callback := range a.pluginInstance.Callbacks().SettingChangeCallbacks {
			util.Go(ctx, "plugin setting change callback", func() { callback(ctx, edit.Key, value) })
		}
	}
	result.Success = true
	return result
}
