package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"wox/cloudsync"
	corehotkey "wox/hotkey"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	utilhotkey "wox/util/hotkey"
)

var errPluginHotkeyChanged = errors.New("plugin shortcut target changed")

// ListPluginQueryHotkeys resolves the installed plugin's current entries in the parent process.
func (*CoreServices) ListPluginQueryHotkeys(ctx context.Context, pluginID string) ([]plugin.PluginHotkeyTarget, error) {
	instance, ok := findPluginInstance(pluginID)
	if !ok {
		return nil, errPluginHotkeyChanged
	}
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	return plugin.GetPluginManager().PluginHotkeyTargets(ctx, instance, s.QueryAliases.Get(), s.QueryHotkeys.Get()), nil
}

// editedPluginHotkeys applies a single change to a fresh list. Even identical queries can
// have independent display options, so a changed original must be reloaded before retrying.
func editedPluginHotkeys(items []setting.QueryHotkey, targets []plugin.PluginHotkeyTarget, edit contract.PluginQueryHotkeyEdit) ([]setting.QueryHotkey, error) {
	index := slices.IndexFunc(targets, func(t plugin.PluginHotkeyTarget) bool { return t.Query == edit.Query })
	if index < 0 {
		return nil, errPluginHotkeyChanged
	}
	next := slices.Clone(items)
	i := len(items)
	if original := edit.Original; original != nil {
		i = original.Index
		if i < 0 || i >= len(items) || items[i] != original.Value || !slices.Contains(targets[index].Bindings, *original) {
			return nil, errPluginHotkeyChanged
		}
	} else {
		next = append(next, setting.QueryHotkey{Query: edit.Query, Position: setting.QueryHotkeyPositionSystemDefault})
	}
	next[i].Hotkey = strings.TrimSpace(edit.Hotkey)
	next[i].IsSilentExecution = edit.IsSilentExecution
	return next, nil
}

// SavePluginQueryHotkey uses the same native registration and persistence path as the Hotkey page.
func (s *CoreServices) SavePluginQueryHotkey(ctx context.Context, edit contract.PluginQueryHotkeyEdit) ([]setting.QueryHotkey, error) {
	var saved []setting.QueryHotkey
	err := cloudsync.WithLocalSyncMutation(func() error {
		settings := setting.GetSettingManager().GetWoxSetting(ctx)
		targets, err := s.ListPluginQueryHotkeys(ctx, edit.PluginID)
		if err != nil {
			return err
		}
		next, err := editedPluginHotkeys(settings.QueryHotkeys.Get(), targets, edit)
		if err != nil {
			return err
		}
		key, err := utilhotkey.BindingKey(edit.Hotkey)
		if err != nil || key == "" {
			return errors.New("invalid shortcut")
		}
		var originalKey string
		if edit.Original != nil {
			originalKey, _ = utilhotkey.BindingKey(edit.Original.Value.Hotkey)
		}
		if key != originalKey && !GetUIManager().CheckHotkeyAvailability(ctx, edit.Hotkey).Available {
			return errors.New("shortcut unavailable")
		}
		if err := saveLocalQueryHotkeys(ctx, settings, next); err != nil {
			return err
		}
		saved = slices.Clone(settings.QueryHotkeys.Get())
		return nil
	})
	return saved, pluginHotkeySaveError(err)
}

// RenamePluginTriggerKeyword handles only explicit edits. Removing a keyword never
// redirects its bindings to a potentially unrelated command.
func (*CoreServices) RenamePluginTriggerKeyword(ctx context.Context, rename contract.PluginKeywordRename) ([]setting.QueryHotkey, error) {
	var saved []setting.QueryHotkey
	err := cloudsync.WithLocalSyncMutation(func() error {
		instance, ok := findPluginInstance(rename.PluginID)
		if !ok || !slices.Equal(instance.StaticTriggerKeywords(), rename.Keywords) {
			return errPluginHotkeyChanged
		}
		old, keyword := rename.OldKeyword, rename.NewKeyword
		index := slices.Index(rename.Keywords, old)
		if index < 0 || old == "*" || keyword == "" || keyword == "*" || strings.ContainsAny(keyword, ", \t\n\r") {
			return errPluginHotkeyChanged
		}
		manager := plugin.GetPluginManager()
		for _, other := range manager.GetPluginInstances() {
			if slices.Contains(other.GetTriggerKeywords(), keyword) {
				return errPluginHotkeyChanged
			}
		}
		keywords := slices.Clone(rename.Keywords)
		keywords[index] = keyword
		settings := setting.GetSettingManager().GetWoxSetting(ctx)
		if err := plugin.ValidateTriggerKeywordsAgainstAliases(keywords, resultBindingsFromWoxSetting(settings)); err != nil {
			return err
		}
		previous := settings.QueryHotkeys.Get()
		next, err := manager.RenameHotkeyQueries(ctx, instance, settings.QueryAliases.Get(), previous, old, keyword)
		if err != nil {
			return err
		}
		if slices.Equal(next, previous) {
			if err := instance.Setting.TriggerKeywords.Set(keywords); err != nil {
				return err
			}
		} else {
			if err := commitQueryHotkeys(ctx, previous, next, GetUIManager().RegisterQueryHotkeys, func(items []setting.QueryHotkey) error {
				return instance.Setting.SetTriggerKeywordsAndHotkeys(keywords, settings.QueryHotkeys, items)
			}); err != nil {
				return err
			}
		}
		saved = slices.Clone(next)
		return nil
	})
	return saved, pluginHotkeySaveError(err)
}

// Preserve an actionable recovery message across the Settings RPC boundary without exposing query text.
func pluginHotkeySaveError(err error) error {
	if errors.Is(err, corehotkey.ErrRestoreFailed) {
		return &contract.PluginSettingUpdateError{Key: "QueryHotkeys", Err: errors.New("i18n:ui_plugin_hotkey_restore_failed")}
	}
	return err
}

// QueryHotkeyPlugins resolves the catalog once per editor, without running a
// query or sending the user's partially typed text to any plugin.
func (*CoreServices) QueryHotkeyPlugins(ctx context.Context) ([]contract.QueryHotkeyPlugin, error) {
	m := plugin.GetPluginManager()
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	aliases, bindings := s.QueryAliases.Get(), s.QueryHotkeys.Get()
	var catalog []contract.QueryHotkeyPlugin
	for _, instance := range m.GetPluginInstances() {
		if instance.IsOfflineSuspended() || instance.Setting.Disabled.Get() {
			continue
		}
		targets := m.PluginHotkeyTargets(ctx, instance, aliases, bindings)
		if len(targets) == 0 {
			continue
		}
		item := contract.QueryHotkeyPlugin{Name: instance.GetName(ctx), NameEn: instance.Metadata.GetNameEn(ctx), Icon: resolvePluginInstanceIcon(ctx, instance)}
		if instance.IsSystemPlugin {
			item.SystemNameKey = string(instance.Metadata.Name)
		}
		descriptions := make(map[string]string)
		for _, cmd := range instance.GetQueryCommands() {
			descriptions[cmd.Command] = string(cmd.Description)
		}
		for _, target := range targets {
			entry := contract.QueryHotkeyEntry{Query: target.Query, Command: target.Command, Description: descriptions[target.Command]}
			for _, binding := range target.Bindings {
				if !binding.Value.Disabled && binding.Value.Hotkey != "" {
					entry.Hotkey = binding.Value.Hotkey
					break
				}
			}
			item.Entries = append(item.Entries, entry)
		}
		catalog = append(catalog, item)
	}
	return catalog, nil
}
