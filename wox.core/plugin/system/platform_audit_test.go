package system_test

import (
	"testing"
	"wox/common"
	"wox/plugin"
	"wox/setting/definition"

	_ "wox/plugin/system"
	_ "wox/plugin/system/app"
	_ "wox/plugin/system/browser"
	_ "wox/plugin/system/browser_bookmark"
	_ "wox/plugin/system/calculator"
	_ "wox/plugin/system/chat"
	_ "wox/plugin/system/clipboard"
	_ "wox/plugin/system/converter"
	_ "wox/plugin/system/doctor"
	_ "wox/plugin/system/emoji"
	_ "wox/plugin/system/feedback"
	_ "wox/plugin/system/file_search"
	_ "wox/plugin/system/folder"
	_ "wox/plugin/system/glance"
	_ "wox/plugin/system/mediaplayer"
	_ "wox/plugin/system/quickjump"
	screenshotplugin "wox/plugin/system/screenshot"
	_ "wox/plugin/system/shell"
	_ "wox/plugin/system/snippets"
	_ "wox/plugin/system/sys"
	_ "wox/plugin/system/websearch"
	_ "wox/plugin/system/window_manager"
	_ "wox/plugin/system/wpm"
)

func TestSystemPluginMachineSettingsStayOnTheirPlatform(t *testing.T) {
	for _, system := range plugin.AllSystemPlugin {
		metadata := system.GetMetadata()
		for _, item := range metadata.SettingDefinitions {
			if item.Value == nil || item.IsPlatformSpecific {
				continue
			}
			if metadata.Id == common.ScreenshotPluginID && item.Value.GetKey() == screenshotplugin.SaveDirectorySettingKey {
				// Screenshot storage is persisted in a device-local sidecar by its settings override.
				continue
			}
			machineSpecific := false
			switch value := item.Value.(type) {
			case *definition.PluginSettingValueDirPath, *definition.PluginSettingValueFilePath, *definition.PluginSettingValueHotkey:
				machineSpecific = true
			case *definition.PluginSettingValueTable:
				for _, column := range value.Columns {
					switch column.Type {
					case definition.PluginSettingValueTableColumnTypeDirPath, definition.PluginSettingValueTableColumnTypeFilePath,
						definition.PluginSettingValueTableColumnTypeHotkey, definition.PluginSettingValueTableColumnTypeApp,
						definition.PluginSettingValueTableColumnTypeIgnoredApps:
						machineSpecific = true
					}
				}
			}
			if machineSpecific {
				t.Errorf("%s/%s needs a platform or device-local setting contract", metadata.Id, item.Value.GetKey())
			}
		}
	}
}
