package ui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"wox/cloudsync"
	corehotkey "wox/hotkey"
	"wox/plugin"
	"wox/privacy"
	"wox/setting"
)

// updateLocalHotkeySetting uses the same sync lock as remote registration and persistence.
func updateLocalHotkeySetting(ctx context.Context, settings *setting.WoxSetting, key, value string) error {
	var saveErr error
	switch key {
	case "MainHotkey":
		manager := GetUIManager()
		// Re-recording the configured shortcut can recover a failed native binding.
		if value != settings.MainHotkey.Get() || (strings.TrimSpace(value) != "" && !manager.hotkeyService.IsRegistered(corehotkey.SourceMain, "main")) {
			if err := manager.RegisterMainHotkey(ctx, value); err != nil {
				return err
			}
		}
		saveErr = settings.MainHotkey.Set(value)
	case "SelectionHotkey":
		if value != settings.SelectionHotkey.Get() {
			if err := GetUIManager().RegisterSelectionHotkey(ctx, value); err != nil {
				return err
			}
		}
		saveErr = settings.SelectionHotkey.Set(value)
	case "RefinementHotkey":
		saveErr = settings.RefinementHotkey.Set(value)
	case "ActionPanelHotkey":
		saveErr = settings.ActionPanelHotkey.Set(value)
	case "PreviewToggleHotkey":
		saveErr = settings.PreviewToggleHotkey.Set(value)
	case "ClearQueryHotkey":
		saveErr = settings.ClearQueryHotkey.Set(value)
	case "RecallQueryHotkey":
		saveErr = settings.RecallQueryHotkey.Set(value)
	case "NavigationUpHotkey":
		saveErr = settings.NavigationUpHotkey.Set(value)
	case "NavigationDownHotkey":
		saveErr = settings.NavigationDownHotkey.Set(value)
	case "NavigationLeftHotkey":
		saveErr = settings.NavigationLeftHotkey.Set(value)
	case "NavigationRightHotkey":
		saveErr = settings.NavigationRightHotkey.Set(value)
	case "QueryHotkeys":
		queryHotkeys, err := parseQueryHotkeysSettingValue(value)
		if err != nil {
			return err
		}
		return saveLocalQueryHotkeys(ctx, settings, queryHotkeys)
	case "ResultBindings":
		bindings, err := parseResultBindingsSettingValue(value)
		if err != nil {
			return err
		}
		return GetUIManager().applyResultBindings(ctx, bindings)
	}
	if saveErr != nil {
		return saveErr
	}
	return privacy.RefreshPreservedSettings(settings)
}

// saveLocalQueryHotkeys accepts typed entries so editing one binding need not normalize other records.
func saveLocalQueryHotkeys(ctx context.Context, settings *setting.WoxSetting, next []setting.QueryHotkey) error {
	if err := plugin.ValidateQueryHotkeysAgainstBindings(next, resultBindingsFromWoxSetting(settings)); err != nil {
		return err
	}
	previous := settings.QueryHotkeys.Get()
	if err := commitQueryHotkeys(ctx, previous, next, GetUIManager().RegisterQueryHotkeys, settings.QueryHotkeys.Set); err != nil {
		return err
	}
	plugin.GetPluginManager().DismissRemovedQueryHotkeys(ctx, previous, next)
	return nil
}

// commitQueryHotkeys replaces callbacks even when only the query changed. Keep registration
// outside SQLite retries and restore the old callbacks if the transaction fails.
func commitQueryHotkeys(ctx context.Context, previous, next []setting.QueryHotkey, register func(context.Context, []setting.QueryHotkey) error, persist func([]setting.QueryHotkey) error) error {
	if err := register(ctx, next); err != nil {
		return err
	}
	if err := persist(next); err != nil {
		if restoreErr := register(ctx, previous); restoreErr != nil {
			return errors.Join(corehotkey.ErrRestoreFailed, err, restoreErr)
		}
		return err
	}
	return nil
}

// ApplySyncedHotkeySetting saves the mapped settings even when a native binding is unavailable.
func (m *Manager) ApplySyncedHotkeySetting(ctx context.Context, key string, value any) error {
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	config := corehotkey.WoxConfigFromSetting(settings)
	var previous any
	var persist func() error
	switch key {
	case "MainHotkey":
		previous, config.MainHotkey = config.MainHotkey, value.(string)
		persist = func() error { return settings.MainHotkey.SetLocal(config.MainHotkey) }
	case "SelectionHotkey":
		previous, config.SelectionHotkey = config.SelectionHotkey, value.(string)
		persist = func() error { return settings.SelectionHotkey.SetLocal(config.SelectionHotkey) }
	case "QueryHotkeys":
		previous, config.QueryHotkeys = settings.QueryHotkeys.Get(), value.([]setting.QueryHotkey)
		persist = func() error { return settings.QueryHotkeys.SetLocal(config.QueryHotkeys) }
	case "ResultBindings":
		local := settings.ResultBindings.Get()
		previous = local
		config.ResultBindings = setting.MergeResultHotkeysAndAliases(value.([]setting.ResultBinding), local)
		value = config.ResultBindings
		persist = func() error { return settings.ResultBindings.SetLocal(config.ResultBindings) }
	case "ActionPanelHotkey":
		return settings.ActionPanelHotkey.SetLocal(value.(string))
	case "RefinementHotkey":
		return settings.RefinementHotkey.SetLocal(value.(string))
	case "PreviewToggleHotkey":
		return settings.PreviewToggleHotkey.SetLocal(value.(string))
	case "ClearQueryHotkey":
		return settings.ClearQueryHotkey.SetLocal(value.(string))
	case "RecallQueryHotkey":
		return settings.RecallQueryHotkey.SetLocal(value.(string))
	case "NavigationUpHotkey":
		return settings.NavigationUpHotkey.SetLocal(value.(string))
	case "NavigationDownHotkey":
		return settings.NavigationDownHotkey.SetLocal(value.(string))
	case "NavigationLeftHotkey":
		return settings.NavigationLeftHotkey.SetLocal(value.(string))
	case "NavigationRightHotkey":
		return settings.NavigationRightHotkey.SetLocal(value.(string))
	default:
		return fmt.Errorf("unsupported synced shortcut setting %q", key)
	}
	if reflect.DeepEqual(previous, value) {
		return nil
	}
	err := m.hotkeyService.ApplySyncedConfig(ctx, config, persist)
	unavailable := errors.Is(err, corehotkey.ErrHotkeyRegistrationConflict)
	if err == nil || unavailable {
		m.syncMainHotkeyToolbarWarning(ctx, config.MainHotkey, err)
	}
	if unavailable || (err == nil && key == "SelectionHotkey" && config.SelectionHotkey != "" &&
		corehotkey.EffectiveSelectionHotkeyForRuntime(config.SelectionHotkey) == "") {
		return cloudsync.ErrSyncedHotkeyUnavailable
	}
	return err
}
