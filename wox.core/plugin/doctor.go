package plugin

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/i18n"
	"wox/network"
	"wox/setting"
	"wox/updater"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/hotkey"
	"wox/util/permission"
	"wox/util/shell"
)

type DoctorCheckType string

const (
	DoctorCheckUpdate                 DoctorCheckType = "update"
	DoctorCheckAccessibility          DoctorCheckType = "accessibility"
	DoctorCheckDatabase               DoctorCheckType = "database"
	DoctorCheckTriggerKeywordConflict DoctorCheckType = "triggerKeywordConflict"
	DoctorCheckGnomeTrayIndicator     DoctorCheckType = "gnomeTrayIndicator"
	DoctorCheckGnomeExtension         DoctorCheckType = "gnomeExtension"
	DoctorCheckWaylandLayerShell      DoctorCheckType = "waylandLayerShell"
	DoctorCheckWaylandDesktopLaunch   DoctorCheckType = "waylandDesktopLaunch"
	DoctorCheckLinuxInputGroup        DoctorCheckType = "linuxInputGroup"
	DoctorCheckLinuxUinputGroup       DoctorCheckType = "linuxUinputGroup"
)

type DoctorCheckSeverity string

const (
	DoctorCheckSeverityDefault DoctorCheckSeverity = ""
	DoctorCheckSeverityWarning DoctorCheckSeverity = "warning"
)

type DoctorCheckResult struct {
	Name   string
	Type   DoctorCheckType
	Passed bool
	// Severity controls the visual state in the doctor query without changing
	// whether a check should be treated as a blocking launcher warning.
	Severity DoctorCheckSeverity
	// Ignored is true when the user has dismissed this check type. Ignored
	// checks are skipped in the launcher toolbar but still appear in the
	// doctor query so the user can un-ignore them.
	Ignored                bool
	Description            string
	ActionName             string
	ActionIconName         string                                                 `json:"-"`
	Action                 func(ctx context.Context, actionContext ActionContext) `json:"-"`
	PreventHideAfterAction bool
}

// RunDoctorChecks runs all doctor checks
func RunDoctorChecks(ctx context.Context) []DoctorCheckResult {
	results := []DoctorCheckResult{
		checkWoxVersion(ctx),
		checkDatabaseHealth(ctx),
		checkTriggerKeywordConflicts(ctx),
	}

	if util.IsMacOS() {
		permissionStatus, err := permission.ProbeMacOSPermissionStatus(ctx)
		if err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to run isolated macOS permission probe for Doctor: %s", diagnostic.ErrorKind(err)))
			permissionStatus = permission.GetMacOSPermissionStatusDirect(ctx)
		}
		hasAccessibility := permissionStatus.Accessibility == permission.MacOSPermissionGranted
		results = append(results, checkAccessibilityPermission(
			hasAccessibility, hotkey.HasRegisteredCapsLockCombos(), permission.MacOSUsesDeviceControlAndDataAccess(),
		))
	}
	if result, ok := checkGnomeExtension(ctx); ok {
		results = append(results, result)
	}
	if result, ok := checkGnomeTrayIndicator(ctx); ok {
		results = append(results, result)
	}
	if diagnostic.LayerShellLoadFailed.Load() {
		results = append(results, DoctorCheckResult{
			Name:        "i18n:plugin_doctor_wayland_layer_shell",
			Type:        DoctorCheckWaylandLayerShell,
			Description: "i18n:plugin_doctor_wayland_layer_shell_missing",
		})
	}
	if result, ok := checkWaylandDesktopLaunch(ctx); ok {
		results = append(results, result)
	}
	if result, ok := checkLinuxInputGroup(ctx); ok {
		results = append(results, result)
	}
	if result, ok := checkLinuxUinputGroup(ctx); ok {
		results = append(results, result)
	}

	// Mark ignored checks so the toolbar can skip them. The doctor query
	// still shows them with an Unignore action so the user can restore them.
	ignoredChecks := setting.GetSettingManager().GetWoxSetting(ctx).IgnoredDoctorChecks.Get()
	ignoredSet := make(map[DoctorCheckType]bool, len(ignoredChecks))
	for _, t := range ignoredChecks {
		ignoredSet[DoctorCheckType(t)] = true
	}
	for i := range results {
		if ignoredSet[results[i].Type] {
			results[i].Ignored = true
		}
		results[i] = translateDoctorCheckResult(ctx, results[i])
	}

	// Sort by status: non-ignored failing checks first, then ignored, then passed.
	// This ensures the toolbar surfaces the most actionable warnings.
	sort.Slice(results, func(i, j int) bool {
		ri, rj := !results[i].Passed, !results[j].Passed
		ii, ij := results[i].Ignored, results[j].Ignored
		if ri != rj {
			return ri && !rj
		}
		if ii != ij {
			return !ii && ij
		}
		return false
	})

	return results
}

func checkTriggerKeywordConflicts(ctx context.Context) DoctorCheckResult {
	conflicts := GetPluginManager().findTriggerKeywordConflicts("")
	if len(conflicts) == 0 {
		return DoctorCheckResult{
			Name:        "i18n:plugin_doctor_trigger_keyword_conflict",
			Type:        DoctorCheckTriggerKeywordConflict,
			Passed:      true,
			Description: "i18n:plugin_doctor_trigger_keyword_conflict_ok",
			ActionName:  "",
			Action:      func(ctx context.Context, actionContext ActionContext) {},
		}
	}

	description := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_trigger_keyword_conflict_found"), formatTriggerKeywordConflictDetails(ctx, conflicts))
	firstPlugin := conflicts[0].PluginInstances[0]

	// Doctor reports duplicate concrete triggers before the user hits the ambiguous
	// query path. Opening one involved plugin setting gives the user a direct place
	// to change the trigger keyword without adding a new settings API surface.
	return DoctorCheckResult{
		Name:                   "i18n:plugin_doctor_trigger_keyword_conflict",
		Type:                   DoctorCheckTriggerKeywordConflict,
		Passed:                 false,
		Description:            description,
		ActionName:             "i18n:plugin_doctor_trigger_keyword_conflict_action",
		ActionIconName:         icons.ActionSettings,
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext ActionContext) {
			GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{
				Path:  "/plugin/setting",
				Param: firstPlugin.Metadata.Id,
			})
		},
	}
}

func translateDoctorCheckResult(ctx context.Context, result DoctorCheckResult) DoctorCheckResult {
	// The query can resolve i18n keys later, but the toolbar also reads these
	// descriptions directly from the check results.
	result.Name = translateDoctorCheckText(ctx, result.Name)
	result.Description = translateDoctorCheckText(ctx, result.Description)
	result.ActionName = translateDoctorCheckText(ctx, result.ActionName)
	return result
}

func translateDoctorCheckText(ctx context.Context, text string) string {
	if text == "" {
		return ""
	}

	return i18n.GetI18nManager().TranslateWox(ctx, text)
}

func checkWoxVersion(ctx context.Context) DoctorCheckResult {
	if command := updater.ManagedUpdateCommand(); command != "" {
		return DoctorCheckResult{
			Name:        "i18n:plugin_doctor_version",
			Type:        DoctorCheckUpdate,
			Passed:      true,
			Description: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_update_homebrew_instructions"), command),
		}
	}
	if network.IsOffline() {
		return DoctorCheckResult{
			Name:                   "i18n:plugin_doctor_version",
			Type:                   DoctorCheckUpdate,
			Passed:                 true,
			Severity:               DoctorCheckSeverityWarning,
			Description:            i18n.GetI18nManager().TranslateWox(ctx, "ui_offline_paused"),
			ActionName:             "i18n:ui_offline_open_settings",
			ActionIconName:         icons.ActionSettings,
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext ActionContext) {
				GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/privacy"})
			},
		}
	}
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting != nil && !woxSetting.EnableAutoUpdate.Get() {
		return DoctorCheckResult{
			Name:        i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_version"),
			Type:        DoctorCheckUpdate,
			Passed:      true,
			Severity:    DoctorCheckSeverityWarning,
			Description: i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_version_auto_update_disabled"),
			ActionName:  "",
			Action: func(ctx context.Context, actionContext ActionContext) {
			},
		}
	}

	return doctorCheckResultForUpdateInfo(ctx, updater.GetUpdateInfo())
}

// doctorCheckResultForUpdateInfo converts updater state into a Doctor check result.
// Transient manifest fetch errors stay visible as warnings in Doctor without blocking the launcher toolbar.
func doctorCheckResultForUpdateInfo(ctx context.Context, updateInfo updater.UpdateInfo) DoctorCheckResult {
	if updateInfo.Status == updater.UpdateStatusError || updateInfo.UpdateError != nil {
		description := i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_version_update_error")
		if updateInfo.UpdateError != nil {
			description = updateInfo.UpdateError.Error()
		}
		passed := false
		severity := DoctorCheckSeverityDefault
		if updateInfo.ManifestFetchFailed {
			passed = true
			severity = DoctorCheckSeverityWarning
		}

		return DoctorCheckResult{
			Name:                   i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_version"),
			Type:                   DoctorCheckUpdate,
			Passed:                 passed,
			Severity:               severity,
			Description:            description,
			ActionName:             i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_go_to_update"),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext ActionContext) {
				GetPluginManager().GetUI().ChangeQuery(ctx, common.PlainQuery{
					QueryType: QueryTypeInput,
					QueryText: "update ",
				})
			},
		}
	}

	if !updateInfo.HasUpdate {
		return DoctorCheckResult{
			Name:        i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_version"),
			Type:        DoctorCheckUpdate,
			Passed:      true,
			Description: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_version_latest"), updateInfo.CurrentVersion),
			ActionName:  "",
			Action: func(ctx context.Context, actionContext ActionContext) {
			},
		}
	} else {
		return DoctorCheckResult{
			Name:                   i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_version"),
			Type:                   DoctorCheckUpdate,
			Passed:                 false,
			Description:            i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_version_update_available"),
			ActionName:             i18n.GetI18nManager().TranslateWox(ctx, "i18n:plugin_doctor_go_to_update"),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext ActionContext) {
				GetPluginManager().GetUI().ChangeQuery(ctx, common.PlainQuery{
					QueryType: QueryTypeInput,
					QueryText: "update ",
				})
			},
		}
	}
}

// checkAccessibilityPermission describes the shortcut failure when a Caps Lock binding depends on this permission.
func checkAccessibilityPermission(hasPermission, hasCapsLockCombos, usesCombinedSetting bool) DoctorCheckResult {
	name := "i18n:plugin_doctor_accessibility"
	grantedDescription := "i18n:plugin_doctor_accessibility_granted"
	if usesCombinedSetting {
		name = "i18n:plugin_doctor_device_control_and_data_access"
		grantedDescription = "i18n:plugin_doctor_device_control_and_data_access_granted"
	}

	if !hasPermission {
		description := "i18n:plugin_doctor_accessibility_required"
		if hasCapsLockCombos {
			description = "i18n:ui_hotkey_caps_lock_permission_required"
		}
		actionName := "i18n:plugin_doctor_accessibility_open_settings"
		if hasCapsLockCombos || usesCombinedSetting {
			actionName = "i18n:plugin_sys_open_system_settings"
		}
		return DoctorCheckResult{
			Name:           name,
			Type:           DoctorCheckAccessibility,
			Passed:         false,
			Description:    description,
			ActionName:     actionName,
			ActionIconName: icons.ActionSettings,
			Action: func(ctx context.Context, actionContext ActionContext) {
				GetPluginManager().GetUI().OpenMacOSPermissionFlow(ctx, string(permission.MacOSPermissionAccessibility))
			},
		}
	}

	return DoctorCheckResult{
		Name:        name,
		Type:        DoctorCheckAccessibility,
		Passed:      hasPermission,
		Description: grantedDescription,
		ActionName:  "",
		Action: func(ctx context.Context, actionContext ActionContext) {
		},
	}
}

func checkDatabaseHealth(ctx context.Context) DoctorCheckResult {
	report := database.GetIntegrityReport()
	if !report.Ran {
		return DoctorCheckResult{
			Name:        "i18n:plugin_doctor_database",
			Type:        DoctorCheckDatabase,
			Passed:      true,
			Description: "i18n:plugin_doctor_database_not_run",
			ActionName:  "",
			Action:      func(ctx context.Context, actionContext ActionContext) {},
		}
	}

	passed := report.QuickCheckOK
	var desc string
	if passed {
		desc = i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_ok")
	} else {
		util.GetLogger().Warn(ctx, fmt.Sprintf("sqlite quick_check issues: %v", report.QuickCheckIssues))
		desc = i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_fix_guidance")
	}

	actionName := ""
	actionIcon := icons.ActionOpenContainingFolder
	action := func(ctx context.Context, actionContext ActionContext) {}
	if event, _ := database.LatestRecovery(util.GetLocation().GetBackupDirectory()); passed && event.Timestamp > 0 {
		desc = databaseRecoverySummary(ctx, event)
		actionName = "i18n:ui_toolbar_show_recovered_file"
		action = func(ctx context.Context, _ ActionContext) {
			notice := DatabaseRecoveryToast(ctx, event)
			notice.Action.Action(ctx)
		}
		if event.Mode == database.RecoveryEmpty {
			actionName = "i18n:plugin_doctor_database_open_cloud"
			actionIcon = icons.ActionSettings
		}
	}
	if !passed {
		actionName = "i18n:plugin_doctor_database_repair_action"
		actionIcon = icons.ActionExecute
		action = func(ctx context.Context, actionContext ActionContext) {
			GetPluginManager().GetUI().ShowToast(ctx, common.ToastMsg{
				Text:           i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_repair_start"),
				Icon:           icons.Get(icons.PluginDoctor).String(),
				DisplaySeconds: 6,
			})

			result, err := database.RecoverDatabase(ctx)
			if err != nil {
				util.GetLogger().Error(ctx, fmt.Sprintf("database repair failed: %s", diagnostic.ErrorKind(err)))
				if result.RecoveredPath != "" && !result.Swapped {
					msg := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_repair_manual"), result.RecoveredPath)
					GetPluginManager().GetUI().ShowToast(ctx, databaseRecoveryManualNotify(msg, result.RecoveredPath))
					return
				}
				msg := i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_repair_failed")
				GetPluginManager().GetUI().ShowToast(ctx, common.ToastMsg{Text: msg, Icon: icons.Get(icons.PluginDoctor).String(), DisplaySeconds: 6})
				GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/data"})
				return
			}

			if result.Swapped {
				msg := i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_repair_success")
				GetPluginManager().GetUI().ShowToast(ctx, common.ToastMsg{Text: msg, Icon: icons.Get(icons.PluginDoctor).String(), DisplaySeconds: 6})
				return
			}

			msg := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_doctor_database_repair_manual"), result.RecoveredPath)
			GetPluginManager().GetUI().ShowToast(ctx, databaseRecoveryManualNotify(msg, result.RecoveredPath))
		}
	}

	return DoctorCheckResult{
		Name:                   "i18n:plugin_doctor_database",
		Type:                   DoctorCheckDatabase,
		Passed:                 passed,
		Description:            desc,
		ActionName:             actionName,
		ActionIconName:         actionIcon,
		PreventHideAfterAction: !passed,
		Action:                 action,
	}
}

// DatabaseRecoveryToast keeps paths local and offers the appropriate recovery entry point.
func DatabaseRecoveryToast(ctx context.Context, event database.RecoveryEvent) common.ToastMsg {
	notice := databaseRecoveryManualNotify(databaseRecoverySummary(ctx, event), filepath.Join(event.QuarantineDir, database.FileName))
	notice.DisplaySeconds = 10
	if event.Mode == database.RecoveryEmpty {
		notice.Action = &common.ToastAction{Name: "i18n:plugin_doctor_database_open_cloud", Action: func(ctx context.Context) {
			GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/cloud"})
		}}
	}
	return notice
}

func databaseRecoverySummary(ctx context.Context, event database.RecoveryEvent) string {
	translate := i18n.GetI18nManager().TranslateWox
	switch event.Mode {
	case database.RecoveryBackup:
		return fmt.Sprintf(translate(ctx, "plugin_doctor_database_recovered_backup"), util.FormatTimestamp(event.BackupTime), event.QuarantineDir)
	case database.RecoveryEmpty:
		return fmt.Sprintf(translate(ctx, "plugin_doctor_database_recovered_empty"), event.QuarantineDir)
	default:
		return fmt.Sprintf(translate(ctx, "plugin_doctor_database_recovered_salvage"), event.SalvagedRows, event.QuarantineDir)
	}
}

// databaseRecoveryManualNotify lets the user locate a recovered database without replacing it automatically.
func databaseRecoveryManualNotify(message, path string) common.ToastMsg {
	notice := common.ToastMsg{Text: message, Icon: icons.Get(icons.PluginDoctor).String(), DisplaySeconds: 6}
	if strings.TrimSpace(path) != "" {
		notice.Action = &common.ToastAction{Name: "i18n:ui_toolbar_show_recovered_file", Action: func(ctx context.Context) {
			if err := shell.OpenFileInFolder(path); err != nil {
				util.GetLogger().Error(ctx, "open recovered database folder: "+diagnostic.ErrorKind(err))
			}
		}}
	}
	return notice
}
