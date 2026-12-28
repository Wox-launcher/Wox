package contract

import (
	"context"
	"wox/common"
	"wox/plugin"
	"wox/setting"
)

// PluginQueryHotkeyEdit describes one edit, never a replacement of the whole settings snapshot.
type PluginQueryHotkeyEdit struct {
	PluginID          string
	Query             string
	Original          *plugin.PluginHotkeyBinding
	Hotkey            string
	IsSilentExecution bool
}

// PluginKeywordRename distinguishes a single explicit rename from a delete followed by an add.
type PluginKeywordRename struct {
	PluginID   string
	Keywords   []string
	OldKeyword string
	NewKeyword string
}

type PluginQueryHotkeyServices interface {
	ListPluginQueryHotkeys(context.Context, string) ([]plugin.PluginHotkeyTarget, error)
	SavePluginQueryHotkey(context.Context, PluginQueryHotkeyEdit) ([]setting.QueryHotkey, error)
	RenamePluginTriggerKeyword(context.Context, PluginKeywordRename) ([]setting.QueryHotkey, error)
}

// QueryHotkeyPlugin keeps each icon and localized name once in the settings
// response. Only direct routes and active chords cross the process boundary.
type QueryHotkeyPlugin struct {
	Name, NameEn, SystemNameKey string
	Icon                        common.WoxImage
	Entries                     []QueryHotkeyEntry
}

type QueryHotkeyEntry struct {
	Query, Command, Description, Hotkey string
}

type QueryHotkeySuggestionServices interface {
	QueryHotkeyPlugins(context.Context) ([]QueryHotkeyPlugin, error)
}
