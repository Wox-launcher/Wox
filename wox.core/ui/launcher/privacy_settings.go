package launcher

import (
	"context"
	"fmt"
	"sort"
	"strings"
	woxplugin "wox/plugin"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

type privacyRevokeKind int

const (
	privacyRevokeNetwork privacyRevokeKind = iota
	privacyRevokeFilesystemRead
	privacyRevokeFilesystemWrite
)

type privacyRevokeTarget struct {
	kind     privacyRevokeKind
	pluginID string
	target   string
}

type privacySamplePayload struct {
	SchemaVersion int    `json:"schema_version"`
	InstallHash   string `json:"install_hash"`
	OSFamily      string `json:"os_family"`
	WoxVersion    string `json:"wox_version"`
	SentAt        int64  `json:"sent_at"`
}

func privacyInstalledPlugins(snapshot settingsSnapshot) []pluginSettingsPlugin {
	if len(snapshot.plugins.InstalledPlugins) > 0 || snapshot.plugins.InstalledLoaded {
		return snapshot.plugins.InstalledPlugins
	}
	if !snapshot.plugins.PluginsStore {
		return snapshot.plugins.Plugins
	}
	return nil
}

// buildPrivacySettingsPage adapts controller state to the package-independent privacy view.
func (a *App) buildPrivacySettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	installed := privacyInstalledPlugins(snapshot)
	revokeLabel := a.language.translate("i18n:ui_plugin_privacy_revoke")
	revokeAllLabel := a.language.translate("i18n:ui_privacy_plugin_permissions_revoke_all")
	showAllFormat := a.language.translate("i18n:ui_privacy_plugin_permissions_show_all")
	showLessLabel := a.language.translate("i18n:ui_privacy_plugin_permissions_show_less")
	readTag := a.language.translate("i18n:ui_privacy_plugin_access_read")
	writeTag := a.language.translate("i18n:ui_privacy_plugin_access_write")
	backgroundTag := a.language.translate("i18n:ui_plugin_process_background")
	openPluginLabel := a.language.translate("i18n:ui_privacy_open_plugin")
	uninstallTitle := a.language.translate("i18n:ui_plugin_uninstall")
	confirmUninstall := a.language.translate("i18n:ui_cloud_sync_confirm") + " " + uninstallTitle
	iconSize := physicalImageSize(int(snapshot.palette.Scaled(launcherview.PrivacyPluginIconSize)), imageScale)

	var networkGrants []launcherview.PrivacyPermissionPluginGroup
	var fsGrants []launcherview.PrivacyPermissionPluginGroup
	var unsandboxed []launcherview.PrivacyUnsandboxedPluginRow

	for index, p := range installed {
		pid := p.ID
		pName := p.Name
		fallback := resultColors[index%len(resultColors)]
		icon := a.imageForSurface(p.Icon, iconSize, settingsPalette().Background)
		openFn := func() { a.openInstalledPluginSettings(pid) }
		// Keep the full target list for bulk revocation even when the view only shows a preview.
		grantGroup := func(id string, entries []launcherview.PrivacyPermissionEntry, targets []privacyRevokeTarget) launcherview.PrivacyPermissionPluginGroup {
			group := launcherview.PrivacyPermissionPluginGroup{
				ID: id, PluginName: pName, PluginIcon: icon, FallbackColor: fallback, OnOpenPlugin: openFn, Entries: entries,
			}
			if len(entries) > 1 {
				group.RevokeAllLabel = revokeAllLabel
				group.OnRevokeAll = func() { a.revokeAllPrivacyPluginPermissions(targets) }
			}
			if len(entries) > launcherview.PrivacyGrantPreviewLimit {
				group.ShowAllLabel = fmt.Sprintf(showAllFormat, len(entries))
				group.ShowLessLabel = showLessLabel
			}
			return group
		}

		if len(p.GrantedNetworkHosts) > 0 {
			hosts := append([]string(nil), p.GrantedNetworkHosts...)
			sort.Strings(hosts)
			entries := make([]launcherview.PrivacyPermissionEntry, 0, len(hosts))
			pluginTargets := make([]privacyRevokeTarget, 0, len(hosts))
			for _, host := range hosts {
				h := host
				pluginTargets = append(pluginTargets, privacyRevokeTarget{kind: privacyRevokeNetwork, pluginID: pid, target: h})
				entries = append(entries, launcherview.PrivacyPermissionEntry{
					ID:          "privacy-net-" + pid + "-" + h,
					Target:      h,
					RevokeLabel: revokeLabel,
					OnRevoke: func() {
						if a.pluginSettings != nil {
							a.pluginSettings.revokePluginNetworkHost(pid, h)
						}
					},
				})
			}
			networkGrants = append(networkGrants, grantGroup("privacy-net-group-"+pid, entries, pluginTargets))
		}
		if len(p.GrantedFilesystemWritePaths) > 0 || len(p.GrantedFilesystemPaths) > 0 {
			entries := make([]launcherview.PrivacyPermissionEntry, 0, len(p.GrantedFilesystemWritePaths)+len(p.GrantedFilesystemPaths))
			pluginTargets := make([]privacyRevokeTarget, 0, len(p.GrantedFilesystemWritePaths)+len(p.GrantedFilesystemPaths))
			for _, path := range p.GrantedFilesystemWritePaths {
				target := path
				pluginTargets = append(pluginTargets, privacyRevokeTarget{kind: privacyRevokeFilesystemWrite, pluginID: pid, target: target})
				entries = append(entries, launcherview.PrivacyPermissionEntry{
					ID:            "privacy-fs-write-" + pid + "-" + target,
					Target:        target,
					AccessTag:     writeTag,
					AccessWarning: true,
					RevokeLabel:   revokeLabel,
					OnRevoke: func() {
						if a.pluginSettings != nil {
							a.pluginSettings.revokePluginFilesystemWritePath(pid, target)
						}
					},
				})
			}
			for _, path := range p.GrantedFilesystemPaths {
				target := path
				pluginTargets = append(pluginTargets, privacyRevokeTarget{kind: privacyRevokeFilesystemRead, pluginID: pid, target: target})
				entries = append(entries, launcherview.PrivacyPermissionEntry{
					ID:            "privacy-fs-read-" + pid + "-" + target,
					Target:        target,
					AccessTag:     readTag,
					AccessWarning: false,
					RevokeLabel:   revokeLabel,
					OnRevoke: func() {
						if a.pluginSettings != nil {
							a.pluginSettings.revokePluginFilesystemPath(pid, target)
						}
					},
				})
			}
			sort.Slice(entries, func(i, j int) bool {
				if entries[i].Target != entries[j].Target {
					return entries[i].Target < entries[j].Target
				}
				return entries[i].AccessWarning && !entries[j].AccessWarning
			})
			fsGrants = append(fsGrants, grantGroup("privacy-fs-group-"+pid, entries, pluginTargets))
		}
		if !p.IsSystem && !strings.EqualFold(p.Runtime, string(woxplugin.PLUGIN_RUNTIME_WASM)) {
			busy := snapshot.plugins.PluginOperation != ""
			armed := snapshot.plugins.PluginUninstallArmed == pid
			uninstallLabel := uninstallTitle
			if armed {
				uninstallLabel = confirmUninstall
			}
			uninstallLabel = pluginOperationButtonLabel(snapshot.plugins, "uninstall", pid, uninstallLabel)
			rowBackgroundTag := ""
			if p.Process != nil && p.Process.Policy.Background {
				rowBackgroundTag = backgroundTag
			}
			unsandboxed = append(unsandboxed, launcherview.PrivacyUnsandboxedPluginRow{
				ID:               "privacy-unsandboxed-" + pid,
				PluginName:       pName,
				PluginIcon:       icon,
				FallbackColor:    fallback,
				BackgroundTag:    rowBackgroundTag,
				RuntimeLabel:     pluginRuntimeLabel(p.Runtime),
				ActionLabel:      openPluginLabel,
				OnOpenPlugin:     openFn,
				UninstallLabel:   uninstallLabel,
				UninstallEnabled: !busy,
				UninstallArmed:   armed,
				OnUninstall: func() {
					if a.pluginSettings != nil {
						a.pluginSettings.uninstallInstalledPlugin(pid, func(msg string) {
							if a.privacySettings != nil {
								a.privacySettings.SetError(msg)
							}
						})
					}
				},
			})
		}
	}

	sort.Slice(networkGrants, func(i, j int) bool {
		li, lj := strings.ToLower(networkGrants[i].PluginName), strings.ToLower(networkGrants[j].PluginName)
		if li != lj {
			return li < lj
		}
		return networkGrants[i].ID < networkGrants[j].ID
	})
	sort.Slice(fsGrants, func(i, j int) bool {
		li, lj := strings.ToLower(fsGrants[i].PluginName), strings.ToLower(fsGrants[j].PluginName)
		if li != lj {
			return li < lj
		}
		return fsGrants[i].ID < fsGrants[j].ID
	})
	sort.Slice(unsandboxed, func(i, j int) bool {
		bi, bj := unsandboxed[i].BackgroundTag != "", unsandboxed[j].BackgroundTag != ""
		if bi != bj {
			return bi
		}
		li, lj := strings.ToLower(unsandboxed[i].PluginName), strings.ToLower(unsandboxed[j].PluginName)
		if li != lj {
			return li < lj
		}
		return unsandboxed[i].ID < unsandboxed[j].ID
	})

	totalUnsandboxed := len(unsandboxed)
	unsandboxedTitle := a.language.translate("i18n:ui_privacy_unsandboxed_section")
	if totalUnsandboxed > 0 {
		unsandboxedTitle = fmt.Sprintf(a.language.translate("i18n:ui_privacy_unsandboxed_section_count"), totalUnsandboxed)
	}
	var toggleLabel string
	var onToggleExpanded func()

	return launcherview.PrivacySettingsView(launcherview.PrivacySettingsProps{
		Width: width, Height: height, Theme: snapshot.palette,
		Title: a.language.translate("i18n:ui_privacy"), Description: a.language.translate("i18n:ui_privacy_description"),
		PrivateModeTitle: a.language.translate("i18n:ui_privacy_mode_title"), PrivateModeDescription: a.language.translate("i18n:ui_privacy_mode_description"),
		PrivateModeEnabled: snapshot.general.Data.EnablePrivacyMode,
		OfflineTitle:       a.language.translate("i18n:ui_offline_title"), OfflineDescription: a.language.translate("i18n:ui_offline_description"), OfflineEnabled: snapshot.general.Data.EnableOfflineMode, OfflineReason: a.language.translate("i18n:ui_offline_paused"),
		OnToggleOffline: func() { a.generalSettings.selectSettingRow(1); a.generalSettings.activateSetting(1) },
		TelemetryTitle:  a.language.translate("i18n:ui_privacy_anonymous_stats_title"), TelemetryDescription: a.language.translate("i18n:ui_privacy_anonymous_stats_description"),
		TelemetryEnabled: snapshot.general.Data.EnableAnonymousUsageStats, ViewSampleLabel: a.language.translate("i18n:ui_privacy_view_sample"), Error: snapshot.privacy.Error,
		OnTogglePrivateMode: func() {
			a.generalSettings.selectSettingRow(0)
			a.generalSettings.activateSetting(1)
		},
		OnToggleTelemetry: func() {
			if snapshot.general.Data.EnableOfflineMode {
				return
			}
			a.generalSettings.selectSettingRow(2)
			a.generalSettings.activateSetting(1)
		},
		OnViewSample: a.togglePrivacySample,

		PermissionsSectionTitle:       a.language.translate("i18n:ui_privacy_plugin_permissions_title"),
		PermissionsSectionDescription: a.language.translate("i18n:ui_privacy_plugin_permissions_desc"),
		PermissionsEmptyText:          a.language.translate("i18n:ui_privacy_plugin_permissions_empty"),
		NetworkGrantsTitle:            a.language.translate("i18n:ui_plugin_privacy_custom_network"),
		NetworkGrants:                 networkGrants,
		FilesystemGrantsTitle:         a.language.translate("i18n:ui_plugin_privacy_custom_filesystem"),
		FilesystemGrants:              fsGrants,
		UnsandboxedSectionTitle:       unsandboxedTitle,
		UnsandboxedSectionDescription: a.language.translate("i18n:ui_privacy_unsandboxed_section_desc"),
		UnsandboxedEmptyText:          a.language.translate("i18n:ui_privacy_unsandboxed_empty"),
		UnsandboxedPlugins:            unsandboxed,
		ConfirmUninstallLabel:         confirmUninstall,
		UnsandboxedToggleLabel:        toggleLabel,
		OnToggleUnsandboxedExpanded:   onToggleExpanded,
	})
}

func (a *App) reloadPrivacyInstalledPlugins() {
	if a.services == nil || a.pluginSettings == nil {
		return
	}
	_ = a.pluginSettings.PreloadPlugins(a.lifecycleCtx, a.services, a.sessionID, false)
}

func (a *App) revokeAllPrivacyPluginPermissions(targets []privacyRevokeTarget) {
	if a.services == nil || len(targets) == 0 {
		return
	}
	util.Go(a.lifecycleCtx, "revoke all plugin permissions", func() {
		var firstErr error
		for _, item := range targets {
			var err error
			switch item.kind {
			case privacyRevokeNetwork:
				err = a.services.RevokePluginNetworkHost(context.Background(), a.sessionID, item.pluginID, item.target)
			case privacyRevokeFilesystemRead:
				err = a.services.RevokePluginFilesystemPath(context.Background(), a.sessionID, item.pluginID, item.target)
			case privacyRevokeFilesystemWrite:
				err = a.services.RevokePluginFilesystemWritePath(context.Background(), a.sessionID, item.pluginID, item.target)
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if a.pluginSettings != nil {
			if refreshErr := a.pluginSettings.refreshInstalledPluginsAfterRevoke(""); refreshErr != nil && firstErr == nil {
				firstErr = refreshErr
			}
		}
		_ = a.runOnUI("update privacy revoke error", func() {
			if a.privacySettings == nil {
				return
			}
			if firstErr != nil {
				a.privacySettings.SetError(firstErr.Error())
			} else {
				a.privacySettings.SetError("")
			}
		})
	})
}

// buildPrivacySampleOverlay adapts the Flutter-compatible payload dialog to the settings window overlay.
func (a *App) buildPrivacySampleOverlay(snapshot settingsSnapshot, width, height float32) woxwidget.Widget {
	return launcherview.PrivacySampleDialog(launcherview.PrivacySampleDialogProps{
		Width: width, Height: height, Theme: snapshot.palette,
		Title: a.language.translate("i18n:ui_privacy_sample_title"), Sample: snapshot.privacy.Sample,
		CopyLabel: a.language.translate("i18n:toolbar_copy"), ConfirmLabel: a.language.translate("i18n:ui_ok"), Error: snapshot.privacy.Error,
		OnCopy: a.copyPrivacySample, OnClose: a.togglePrivacySample,
	})
}

// onPrivacySettingsKey keeps the modal sample dialog from driving settings behind it.
func (a *App) onPrivacySettingsKey(event woxui.KeyEvent) bool {
	settingsOpen := a.settingsWindow.open
	tab := a.settingsWindow.tab
	if !settingsOpen || tab != "privacy" || !a.privacySettings.SampleVisible() {
		return false
	}
	if event.Key == woxui.KeyEscape {
		a.togglePrivacySample()
	}
	return true
}

// togglePrivacySample snapshots one representative telemetry payload so its timestamp stays stable while visible.
func (a *App) togglePrivacySample() {
	a.privacySettings.ToggleSample(func() string { return a.aboutSettings.Snapshot().Version })
}

// copyPrivacySample publishes the visible sample through the portable clipboard boundary.
func (a *App) copyPrivacySample() {
	a.privacySettings.CopySample(a.settingsWindow.settingsNativeWindow().WriteClipboardText)
}
