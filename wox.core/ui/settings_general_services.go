package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"wox/ai"
	"wox/cloudsync"
	"wox/common"
	"wox/developerapi"
	corehotkey "wox/hotkey"
	"wox/i18n"
	"wox/plugin"
	pluginhost "wox/plugin/host"
	"wox/privacy"
	"wox/setting"
	"wox/telemetry"
	"wox/ui/contract"
	"wox/updater"
	"wox/util"
	"wox/util/autostart"
	"wox/util/font"
	utilhotkey "wox/util/hotkey"
	"wox/util/keyboard"
	"wox/util/permission"
	"wox/util/selection"
	"wox/util/shell"
	"wox/util/tray"
	"wox/util/window"
)

// AutostartStatus refreshes just the login item when Settings regains focus.
func (s *CoreServices) AutostartStatus(ctx context.Context, sessionID string) (autostart.Status, error) {
	return setting.GetSettingManager().AutostartStatus(uiServiceContext(ctx, sessionID)), nil
}

// GeneralSettings returns the core-owned settings snapshot used across embedded settings pages.
func (s *CoreServices) GeneralSettings(ctx context.Context, sessionID string) (contract.GeneralSettings, error) {
	ctx = uiServiceContext(ctx, sessionID)
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	skills := woxSetting.AISkills.Get()
	if chater := plugin.GetPluginManager().GetAIChatPluginChater(ctx); chater != nil {
		skills = chater.GetAllSkills(ctx)
	}
	language, languageRevision := i18n.GetI18nManager().ActiveLanguage()
	ignoredApps := append([]setting.IgnoredHotkeyApp(nil), woxSetting.IgnoredHotkeyApps.Get()...)
	resolveIcon := localAppIconResolver(ctx)
	for i, app := range ignoredApps {
		if app.Icon.IsEmpty() || app.Icon.IsDeviceLocal() {
			ignoredApps[i].Icon = resolveIcon(app.Identity, app.Path)
		}
	}
	return contract.GeneralSettings{
		Autostart:                             setting.GetSettingManager().AutostartStatus(ctx),
		MainHotkey:                            woxSetting.MainHotkey.Get(),
		MainHotkeyRegistrationFailed:          GetUIManager().hasMainHotkeyToolbarWarning(),
		MainHotkeyDeliveryPending:             GetUIManager().hotkeyService.MainHotkeyDeliveryPending(),
		MainHotkeyRegistrationError:           GetUIManager().mainHotkeyRegistrationErrorKey(),
		SelectionHotkey:                       woxSetting.SelectionHotkey.Get(),
		RefinementHotkey:                      woxSetting.RefinementHotkey.Get(),
		ActionPanelHotkey:                     woxSetting.ActionPanelHotkey.Get(),
		PreviewToggleHotkey:                   woxSetting.PreviewToggleHotkey.Get(),
		ClearQueryHotkey:                      woxSetting.ClearQueryHotkey.Get(),
		RecallQueryHotkey:                     woxSetting.RecallQueryHotkey.Get(),
		NavigationBindings:                    woxSetting.NavigationBindings.Get(),
		NavigationUpHotkey:                    woxSetting.NavigationUpHotkey.Get(),
		NavigationDownHotkey:                  woxSetting.NavigationDownHotkey.Get(),
		NavigationLeftHotkey:                  woxSetting.NavigationLeftHotkey.Get(),
		NavigationRightHotkey:                 woxSetting.NavigationRightHotkey.Get(),
		IgnoreHotkeysOnFullscreen:             woxSetting.IgnoreHotkeysOnFullscreen.Get(),
		FullscreenDetectionSupported:          window.SupportsActiveWindowFullscreen(),
		IgnoredHotkeyApps:                     ignoredApps,
		LogLevel:                              util.NormalizeLogLevel(woxSetting.LogLevel.Get()),
		UsePinYin:                             woxSetting.UsePinYin.Get(),
		SwitchInputMethodABC:                  woxSetting.SwitchInputMethodABC.Get(),
		HideOnStart:                           woxSetting.HideOnStart.Get(),
		OnboardingFinished:                    woxSetting.OnboardingFinished.Get(),
		HideOnLostFocus:                       woxSetting.HideOnLostFocus.Get(),
		ShowTray:                              woxSetting.ShowTray.Get(),
		LangCode:                              language,
		LanguageRevision:                      languageRevision,
		QueryHotkeys:                          append([]setting.QueryHotkey(nil), woxSetting.QueryHotkeys.Get()...),
		ResultBindings:                        resultBindingsFromWoxSetting(woxSetting),
		QueryAliases:                          append([]setting.QueryAlias(nil), woxSetting.QueryAliases.Get()...),
		TrayQueries:                           append([]setting.TrayQuery(nil), woxSetting.TrayQueries.Get()...),
		LaunchMode:                            woxSetting.LaunchMode.Get(),
		StartPage:                             woxSetting.StartPage.Get(),
		AIProviders:                           append([]setting.AIProvider(nil), woxSetting.AIProviders.Get()...),
		AIMCPServers:                          append([]common.AIChatMCPServerConfig(nil), woxSetting.AIMCPServers.Get()...),
		AISkills:                              append([]common.Skill(nil), skills...),
		AIDisabledBuiltinTools:                append([]string(nil), woxSetting.AIDisabledBuiltinTools.Get()...),
		AIConfigurableBuiltinTools:            ai.ConfigurableBuiltinToolInfos(),
		HTTPProxyEnabled:                      woxSetting.HttpProxyEnabled.Get(),
		HTTPProxyURL:                          woxSetting.HttpProxyUrl.Get(),
		ShowPosition:                          woxSetting.ShowPosition.Get(),
		ShowDisplay:                           woxSetting.ShowDisplay.Get(),
		IsLinuxWaylandSession:                 util.IsLinuxWaylandSession(),
		WaylandHotkeyExclusions:               window.SupportsWaylandHotkeyExclusions(),
		SelectionQuerySupported:               selection.SupportsSelectionQuery(),
		TrayQuerySupported:                    tray.SupportsQueryIcons(),
		IsEvdevReadAvailable:                  keyboard.IsEvdevReadAvailable(),
		EnableAutoBackup:                      woxSetting.EnableAutoBackup.Get(),
		EnableAutoUpdate:                      woxSetting.EnableAutoUpdate.Get(),
		ManagedUpdateCommand:                  updater.ManagedUpdateCommand(),
		ReleaseChannel:                        woxSetting.ReleaseChannel.Get(),
		EnableAnonymousUsageStats:             woxSetting.EnableAnonymousUsageStats.Get(),
		DeveloperAPIEnabled:                   woxSetting.DeveloperAPIEnabled.Get() && !privacy.IsEnabled(),
		DeveloperAPIActive:                    developerapi.Default.Token() != "",
		DeveloperAPIPort:                      woxSetting.DeveloperAPIPort.Get(),
		EnablePrivacyMode:                     privacy.IsEnabled(),
		EnableOfflineMode:                     woxSetting.EnableOfflineMode.Get(),
		CustomPythonPath:                      woxSetting.CustomPythonPath.Get(),
		CustomNodejsPath:                      woxSetting.CustomNodejsPath.Get(),
		FileManager:                           woxSetting.FileManager.Get(),
		CloudSyncServerURL:                    woxSetting.CloudSyncServerUrl.Get(),
		CloudSyncDisabledPlugins:              append([]string(nil), woxSetting.CloudSyncDisabledPlugins.Get()...),
		CloudSyncCrossPlatformLaunchHotkeys:   woxSetting.CloudSyncCrossPlatformLaunchHotkeys.Get(),
		CloudSyncCrossPlatformQueryHotkeys:    woxSetting.CloudSyncCrossPlatformQueryHotkeys.Get(),
		CloudSyncCrossPlatformLauncherHotkeys: woxSetting.CloudSyncCrossPlatformLauncherHotkeys.Get(),
		HiddenPluginStores:                    append([]string(nil), woxSetting.HiddenPluginStores.Get()...),
		AppWidth:                              woxSetting.AppWidth.Get(),
		MaxResultCount:                        woxSetting.MaxResultCount.Get(),
		PluginIdleExitSeconds:                 setting.NormalizePluginIdleExitSeconds(woxSetting.PluginIdleExitSeconds.Get()),
		EnablePluginStandby:                   woxSetting.EnablePluginStandby.Get(),
		UIDensity:                             woxSetting.UiDensity.Get(),
		ThemeID:                               woxSetting.ThemeId.Get(),
		AppFontFamily:                         woxSetting.AppFontFamily.Get(),
		HolidayDecorations:                    woxSetting.HolidayDecorations.Get(),
		ShowHomepageResults:                   woxSetting.ShowHomepageResults.Get(),
		HomepageMaxResultCount:                woxSetting.HomepageResultLimit(),
		EnableQueryCompletionHint:             woxSetting.EnableQueryCompletionHint.Get(),
		EnableGlance:                          woxSetting.EnableGlance.Get(),
		PrimaryGlance:                         woxSetting.PrimaryGlance.Get(),
		HideGlanceIcon:                        woxSetting.HideGlanceIcon.Get(),
		ShowScoreTail:                         woxSetting.ShowScoreTail.Get(),
		ShowPerformanceTail:                   woxSetting.ShowPerformanceTail.Get(),
		ShowPerformanceTailBatch:              woxSetting.ShowPerformanceTailBatch.Get(),
		ShowPerformanceTailPluginQuery:        woxSetting.ShowPerformanceTailPluginQuery.Get(),
		ShowPerformanceTailBackendPrepared:    woxSetting.ShowPerformanceTailBackendPrepared.Get(),
		ShowPerformanceTailUIReceived:         woxSetting.ShowPerformanceTailUiReceived.Get(),
		DebugHolidayDecoration:                woxSetting.DebugHolidayDecoration.Get(),
		DebugHomepageHighlight:                woxSetting.DebugHomepageHighlight.Get(),
		DebugQueryShortcuts:                   woxSetting.DebugQueryShortcuts.Get(),
		DisableQueryHotkeySuggestions:         woxSetting.DisableQueryHotkeySuggestions.Get(),
	}, nil
}

// AvailableLanguages returns the supported UI language catalog.
func (s *CoreServices) AvailableLanguages(ctx context.Context, sessionID string) ([]i18n.Lang, error) {
	manager := i18n.GetI18nManager()
	languages := i18n.GetSupportedLanguages()
	for index := range languages {
		code := languages[index].Code
		languages[index].Installed = manager.PackInstalled(code)
		if !languages[index].Installed {
			languages[index].DownloadError, _ = languageAutomaticErrors.Load(code)
		}
	}
	return languages, nil
}

// MacOSPermissionStatus checks current permission state without prompting.
func (s *CoreServices) MacOSPermissionStatus(ctx context.Context, sessionID string) (contract.MacOSPermissionStatus, error) {
	ctx = uiServiceContext(ctx, sessionID)
	status, err := permission.ProbeMacOSPermissionStatus(ctx)
	if err != nil {
		status = permission.GetMacOSPermissionStatusDirect(ctx)
	}
	return contract.MacOSPermissionStatus{
		Accessibility:  string(status.Accessibility),
		FullDiskAccess: string(status.FullDiskAccess),
	}, nil
}

// OpenMacOSPermission opens the system privacy surface only after an explicit user action.
func (s *CoreServices) OpenMacOSPermission(ctx context.Context, sessionID string, permissionType string) error {
	if !permission.IsValidMacOSPermissionType(permission.MacOSPermissionType(permissionType)) {
		return fmt.Errorf("invalid macOS permission type: %s", permissionType)
	}
	permission.OpenPrivacySecuritySettings(uiServiceContext(ctx, sessionID))
	return nil
}

// SaveMainHotkey reports whether the resulting listener still needs a real press.
func (s *CoreServices) SaveMainHotkey(ctx context.Context, sessionID, hotkey string) (contract.MainHotkeyStatus, error) {
	if err := s.UpdateGeneralSetting(ctx, sessionID, "MainHotkey", hotkey); err != nil {
		return contract.MainHotkeyUnavailable, err
	}
	return GetUIManager().mainHotkeyStatus(), nil
}

func (m *Manager) mainHotkeyStatus() contract.MainHotkeyStatus {
	if m.hotkeyService.MainHotkeyDeliveryPending() {
		return contract.MainHotkeyAwaitingPress
	}
	return contract.MainHotkeyReady
}

// TryRecoverMainHotkey quietly retries a failed shortcut without probing another Wox owner's binding.
func (s *CoreServices) TryRecoverMainHotkey(ctx context.Context, sessionID string, request contract.MainHotkeyRecovery) (contract.MainHotkeyStatus, error) {
	ctx = uiServiceContext(ctx, sessionID)
	request.Hotkey = strings.TrimSpace(request.Hotkey)
	if request.Hotkey == "" {
		return contract.MainHotkeyUnavailable, nil
	}
	manager := GetUIManager()
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if manager.hotkeyService.IsRegistered(corehotkey.SourceMain, "main") &&
		hotkeyCompareKeysIntersect(hotkeyCompareKeys(request.Hotkey), hotkeyCompareKeys(woxSetting.MainHotkey.Get())) {
		return manager.mainHotkeyStatus(), nil
	}
	if mainHotkeyRecoveryConflict(request.Hotkey, manager.hotkeyService.Snapshot()) {
		return contract.MainHotkeyUnavailable, nil
	}
	available, err := utilhotkey.ProbeHotkeyAvailability(ctx, request.Hotkey)
	if errors.Is(err, keyboard.ErrHotkeyNeedsConfirmation) {
		// Only a live registration can establish delivery. Keep the guide blocked until it does.
		available = true
	} else if err != nil {
		if errors.Is(err, keyboard.ErrHotkeyConflict) {
			return contract.MainHotkeyUnavailable, nil
		}
		return contract.MainHotkeyUnavailable, err
	}
	if !available {
		return contract.MainHotkeyUnavailable, nil
	}
	err = manager.commitMainHotkeyRecovery(ctx, woxSetting, request)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, keyboard.ErrGlobalHotkeysUnavailable) {
			return contract.MainHotkeyUnavailable, err
		}
		// Wayland portals do not probe OS conflicts, so avoid looping portal registrations.
		if util.IsLinuxWaylandSession() && !util.IsHyprlandSession() && !util.IsCosmicDesktopSession() && !errors.Is(err, keyboard.ErrHotkeyConflict) {
			return contract.MainHotkeyUnavailable, err
		}
		return contract.MainHotkeyUnavailable, nil
	}
	return manager.mainHotkeyStatus(), nil
}

// Only the main shortcut can conflict with its own saved definition during recovery.
func mainHotkeyRecoveryConflict(hotkey string, entries []corehotkey.Entry) bool {
	keys := hotkeyCompareKeys(hotkey)
	for _, entry := range entries {
		if entry.Source != corehotkey.SourceMain && hotkeyCompareKeysIntersect(keys, hotkeyCompareKeys(entry.CombineKey)) {
			return true
		}
	}
	return false
}

// A recording or sync can win while the native probe is running. Check the
// original value under the same lock as those writes, including for staged imports.
func (m *Manager) commitMainHotkeyRecovery(ctx context.Context, settings *setting.WoxSetting, request contract.MainHotkeyRecovery) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		current := settings.MainHotkey.Get()
		if current != request.Expected {
			return context.Canceled
		}
		if strings.TrimSpace(current) == request.Hotkey {
			// Rebinding the configured key is local and must not produce a sync write.
			if m.hotkeyService.IsRegistered(corehotkey.SourceMain, "main") {
				return nil
			}
			return m.RegisterMainHotkey(ctx, request.Hotkey)
		}
		return updateLocalHotkeySetting(ctx, settings, "MainHotkey", request.Hotkey)
	})
}

// LanguageBundle returns one validated translation table shared with the i18n manager.
func (s *CoreServices) LanguageBundle(ctx context.Context, sessionID string, langCode i18n.LangCode) (map[string]string, error) {
	if !i18n.IsSupportedLangCode(string(langCode)) {
		return nil, fmt.Errorf("unsupported lang code: %s", langCode)
	}
	return i18n.GetI18nManager().GetLangMap(uiServiceContext(ctx, sessionID), langCode)
}

// UpdateGeneralSetting applies one string-encoded setting while preserving runtime side effects.
func (s *CoreServices) UpdateGeneralSetting(ctx context.Context, sessionID string, key string, value string) error {
	ctx = uiServiceContext(ctx, sessionID)
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if key == "ReleaseChannel" {
		updatedValue, err := updateWoxSettingValue(ctx, woxSetting, key, value)
		if err != nil {
			return err
		}
		GetUIManager().PostSettingUpdate(ctx, key, updatedValue)
		return privacy.RefreshPreservedSettings(woxSetting)
	}

	boolValue, _ := strconv.ParseBool(value)
	floatValue, _ := strconv.ParseFloat(value, 64)
	updatedValue := value

	if cloudsync.SharedHotkeyKey(key) != "" {
		return cloudsync.WithLocalSyncMutation(func() error {
			return updateLocalHotkeySetting(ctx, woxSetting, key, value)
		})
	}
	if cloudsync.IsCrossPlatformHotkeyPolicyKey(key) {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		var target *setting.WoxSettingValue[bool]
		switch key {
		case cloudsync.CrossPlatformLaunchHotkeysSetting:
			target = woxSetting.CloudSyncCrossPlatformLaunchHotkeys
		case cloudsync.CrossPlatformQueryHotkeysSetting:
			target = woxSetting.CloudSyncCrossPlatformQueryHotkeys
		case cloudsync.CrossPlatformLauncherHotkeysSetting:
			target = woxSetting.CloudSyncCrossPlatformLauncherHotkeys
		}
		return cloudsync.WithLocalSyncMutation(func() error {
			if target == nil || enabled == target.Get() {
				return nil
			}
			return target.Set(enabled)
		})
	}

	switch key {
	case "NavigationBindings":
		mode := setting.NavigationBindingMode(value)
		if mode != setting.NavigationBindingModeOff && mode != setting.NavigationBindingModeEmacs && mode != setting.NavigationBindingModeVim && mode != setting.NavigationBindingModeCustom {
			return fmt.Errorf("invalid navigation bindings: %q", value)
		}
		if err := woxSetting.NavigationBindings.Set(mode); err != nil {
			return err
		}
	case "EnableAutostart":
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		if err := setting.GetSettingManager().SetAutostart(ctx, enabled); err != nil {
			return err
		}
		return privacy.RefreshPreservedSettings(woxSetting)
	case "IgnoreHotkeysOnFullscreen":
		ignored, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		if err := woxSetting.IgnoreHotkeysOnFullscreen.Set(ignored); err != nil {
			return err
		}
	case "IgnoredHotkeyApps":
		var ignoredApps []setting.IgnoredHotkeyApp
		if err := json.Unmarshal([]byte(value), &ignoredApps); err != nil {
			return err
		}
		woxSetting.IgnoredHotkeyApps.Set(normalizeIgnoredHotkeyApps(ignoredApps))
	case "LogLevel":
		updatedValue = util.NormalizeLogLevel(value)
		if err := woxSetting.LogLevel.Set(updatedValue); err != nil {
			return err
		}
	case "UsePinYin":
		woxSetting.UsePinYin.Set(boolValue)
	case "SwitchInputMethodABC":
		woxSetting.SwitchInputMethodABC.Set(boolValue)
	case "HideOnStart":
		woxSetting.HideOnStart.Set(boolValue)
	case "OnboardingFinished":
		woxSetting.OnboardingFinished.Set(boolValue)
	case "HideOnLostFocus":
		woxSetting.HideOnLostFocus.Set(boolValue)
	case "ShowTray":
		woxSetting.ShowTray.Set(boolValue)
	case "LangCode":
		return s.ChangeLanguage(ctx, sessionID, i18n.LangCode(value), nil)
	case "QueryAliases":
		var aliases []setting.QueryAlias
		if err := json.Unmarshal([]byte(value), &aliases); err != nil {
			return err
		}
		for _, alias := range aliases {
			if err := plugin.ValidateQueryAliasAgainstResultAliases(alias, resultBindingsFromWoxSetting(woxSetting)); err != nil {
				return err
			}
		}
		woxSetting.QueryAliases.Set(aliases)
	case "CloudSyncServerUrl":
		serverURL := strings.TrimSpace(value)
		if err := applyCloudSyncServerURL(ctx, serverURL); err != nil {
			return err
		}
		if err := woxSetting.CloudSyncServerUrl.Set(serverURL); err != nil {
			return err
		}
	case "CloudSyncDisabledPlugins":
		var disabledPlugins []string
		if err := json.Unmarshal([]byte(value), &disabledPlugins); err != nil {
			return err
		}
		woxSetting.CloudSyncDisabledPlugins.Set(disabledPlugins)
	case "HiddenPluginStores":
		var stores []string
		if err := json.Unmarshal([]byte(value), &stores); err != nil {
			return err
		}
		woxSetting.HiddenPluginStores.Set(normalizeHiddenPluginStores(stores))
	case "TrayQueries":
		trayQueries, err := decodeTrayQueries(value)
		if err != nil {
			return err
		}
		woxSetting.TrayQueries.Set(trayQueries)
	case "LaunchMode":
		woxSetting.LaunchMode.Set(setting.LaunchMode(value))
	case "StartPage":
		woxSetting.StartPage.Set(setting.StartPage(value))
	case "ShowPosition":
		woxSetting.ShowPosition.Set(setting.PositionType(value))
	case "ShowDisplay":
		var target setting.ShowDisplayTarget
		if err := json.Unmarshal([]byte(value), &target); err != nil {
			return err
		}
		woxSetting.ShowDisplay.Set(target)
	case "AIProviders":
		var providers []setting.AIProvider
		if err := json.Unmarshal([]byte(value), &providers); err != nil {
			return err
		}
		woxSetting.AIProviders.Set(providers)
	case "AIMCPServers":
		var servers []common.AIChatMCPServerConfig
		if err := json.Unmarshal([]byte(value), &servers); err != nil {
			return err
		}
		woxSetting.AIMCPServers.Set(servers)
	case "AISkills":
		var skills []common.Skill
		if err := json.Unmarshal([]byte(value), &skills); err != nil {
			return err
		}
		woxSetting.AISkills.Set(ai.SanitizeUserSkills(skills))
	case "AIDisabledBuiltinTools":
		var names []string
		if err := json.Unmarshal([]byte(value), &names); err != nil {
			return err
		}
		woxSetting.AIDisabledBuiltinTools.Set(ai.SanitizeDisabledBuiltinTools(names))
	case "EnableAutoBackup":
		woxSetting.EnableAutoBackup.Set(boolValue)
	case "EnableAutoUpdate":
		woxSetting.EnableAutoUpdate.Set(boolValue)
	case "FileManager":
		var manager shell.FileManager
		if err := json.Unmarshal([]byte(value), &manager); err != nil {
			return err
		}
		if manager.Custom && manager.Validate() != nil {
			return errors.New(i18n.GetI18nManager().TranslateWox(ctx, "ui_file_manager_invalid"))
		}
		if err := woxSetting.FileManager.Set(manager); err != nil {
			return err
		}
	case "CustomPythonPath":
		if strings.TrimSpace(value) != "" {
			if _, err := pluginhost.ValidatePythonExecutable(ctx, value); err != nil {
				return err
			}
		}
		woxSetting.CustomPythonPath.Set(value)
	case "CustomNodejsPath":
		if strings.TrimSpace(value) != "" {
			if _, err := pluginhost.ValidateNodejsExecutable(ctx, value); err != nil {
				return err
			}
		}
		woxSetting.CustomNodejsPath.Set(value)
	case "DeveloperAPIEnabled", "DeveloperAPIPort", "DeveloperAPIRotate":
		if err := developerapi.Default.Update(ctx, key, value); err != nil {
			return err
		}
	case "HttpProxyEnabled":
		woxSetting.HttpProxyEnabled.Set(boolValue)
	case "HttpProxyUrl":
		woxSetting.HttpProxyUrl.Set(value)
	case "AppWidth":
		woxSetting.AppWidth.Set(int(floatValue))
	case "MaxResultCount":
		woxSetting.MaxResultCount.Set(int(floatValue))
	case "PluginIdleExitSeconds":
		seconds, parseErr := strconv.Atoi(strings.TrimSpace(value))
		if parseErr != nil || seconds < setting.MinPluginIdleExitSeconds {
			return fmt.Errorf("%s", i18n.GetI18nManager().TranslateWox(ctx, "ui_runtime_processes_idle_exit_error"))
		}
		if err := woxSetting.PluginIdleExitSeconds.Set(seconds); err != nil {
			return err
		}
		// Wake the watchdog so countdowns and idle exits follow the new timeout promptly.
		plugin.GetPluginManager().CheckHostsAfterWake()
	case "EnablePluginStandby":
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		if err := woxSetting.EnablePluginStandby.Set(enabled); err != nil {
			return err
		}
		updatedValue = strconv.FormatBool(enabled)
		plugin.GetPluginManager().CheckHostsAfterWake()
	case "UiDensity":
		density := setting.NormalizeUiDensity(value)
		updatedValue = string(density)
		if err := woxSetting.UiDensity.Set(density); err != nil {
			return err
		}
	case "ThemeId":
		woxSetting.ThemeId.Set(value)
	case "AppFontFamily":
		normalized := font.NormalizeConfiguredFontFamily(value, font.GetSystemFontFamilies(ctx))
		woxSetting.AppFontFamily.Set(normalized)
	case "HolidayDecorations":
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		if err := woxSetting.HolidayDecorations.Set(enabled); err != nil {
			return err
		}
	case "ShowHomepageResults":
		if err := woxSetting.ShowHomepageResults.Set(boolValue); err != nil {
			return err
		}
	case "HomepageMaxResultCount":
		count, err := strconv.Atoi(value)
		if err != nil || count < setting.MinHomepageResultCount || count > setting.MaxHomepageResultCount {
			return fmt.Errorf("homepage result count must be between %d and %d", setting.MinHomepageResultCount, setting.MaxHomepageResultCount)
		}
		if err := woxSetting.HomepageMaxResultCount.Set(count); err != nil {
			return err
		}
	case "EnableQueryCompletionHint":
		woxSetting.EnableQueryCompletionHint.Set(boolValue)
	case "EnableGlance":
		woxSetting.EnableGlance.Set(boolValue)
	case "PrimaryGlance":
		var glance setting.GlanceRef
		if err := json.Unmarshal([]byte(value), &glance); err != nil {
			return err
		}
		woxSetting.PrimaryGlance.Set(glance)
	case "HideGlanceIcon":
		woxSetting.HideGlanceIcon.Set(boolValue)
	case "ShowScoreTail":
		woxSetting.ShowScoreTail.Set(boolValue)
	case "ShowPerformanceTail":
		woxSetting.ShowPerformanceTail.Set(boolValue)
	case "ShowPerformanceTailBatch":
		woxSetting.ShowPerformanceTailBatch.Set(boolValue)
	case "ShowPerformanceTailPluginQuery":
		woxSetting.ShowPerformanceTailPluginQuery.Set(boolValue)
	case "ShowPerformanceTailBackendPrepared":
		woxSetting.ShowPerformanceTailBackendPrepared.Set(boolValue)
	case "ShowPerformanceTailUiReceived":
		woxSetting.ShowPerformanceTailUiReceived.Set(boolValue)
	case "DebugHolidayDecoration":
		woxSetting.DebugHolidayDecoration.Set(strings.TrimSpace(value))
	case "DisableQueryHotkeySuggestions":
		if err := woxSetting.DisableQueryHotkeySuggestions.Set(boolValue); err != nil {
			return err
		}
	case "DebugQueryShortcuts":
		if err := woxSetting.DebugQueryShortcuts.Set(boolValue); err != nil {
			return err
		}
	case "DebugHomepageHighlight":
		woxSetting.DebugHomepageHighlight.Set(strings.TrimSpace(value))
	case "EnableAnonymousUsageStats":
		woxSetting.EnableAnonymousUsageStats.Set(boolValue)
		if !boolValue {
			telemetry.DeleteTelemetryState(ctx)
		}
	case "EnableOfflineMode":
		if err := setOfflineMode(ctx, woxSetting, boolValue); err != nil {
			return err
		}
	case "EnablePrivacyMode":
		if boolValue {
			if err := developerapi.Default.Update(ctx, "DeveloperAPIEnabled", "false"); err != nil {
				return err
			}
		}
		if err := privacy.SetEnabled(boolValue, woxSetting); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown setting key: %s", key)
	}

	if key != "EnablePrivacyMode" && key != "EnableOfflineMode" {
		if err := privacy.RefreshPreservedSettings(woxSetting); err != nil {
			return err
		}
	}
	GetUIManager().PostSettingUpdate(ctx, key, updatedValue)
	return nil
}

func decodeTrayQueries(value string) ([]setting.TrayQuery, error) {
	var rawQueries []map[string]any
	if err := json.Unmarshal([]byte(value), &rawQueries); err != nil {
		return nil, err
	}
	queries := make([]setting.TrayQuery, 0, len(rawQueries))
	for _, raw := range rawQueries {
		queryText, _ := raw["Query"].(string)
		query := setting.TrayQuery{Query: queryText}
		query.HideQueryBox = parseBool(raw["HideQueryBox"])
		query.HideToolbar = parseBool(raw["HideToolbar"])
		query.Disabled = parseBool(raw["Disabled"])
		query.Width = maxInt(parseInt(raw["Width"]), 0)
		query.MaxResultCount = normalizeOptionalMaxResultCount(parseInt(raw["MaxResultCount"]))
		if rawIcon, ok := raw["Icon"]; ok {
			switch icon := rawIcon.(type) {
			case map[string]any:
				iconData, err := json.Marshal(icon)
				if err == nil {
					_ = json.Unmarshal(iconData, &query.Icon)
				}
			case string:
				if parsed, err := common.ParseWoxImage(icon); err == nil {
					query.Icon = parsed
				}
			}
		}
		queries = append(queries, query)
	}
	return queries, nil
}

// normalizeHiddenPluginStores drops blanks and the official catalog. Wox Store stays visible.
func normalizeHiddenPluginStores(stores []string) []string {
	seen := map[string]struct{}{}
	next := make([]string, 0, len(stores))
	for _, id := range stores {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" || id == plugin.OfficialPluginStoreID {
			continue
		}
		if _, found := seen[id]; found {
			continue
		}
		seen[id] = struct{}{}
		next = append(next, id)
	}
	sort.Strings(next)
	return next
}

// DeveloperAPIToken keeps the secret out of general settings snapshots and search.
func (s *CoreServices) DeveloperAPIToken() string { return developerapi.Default.Token() }
