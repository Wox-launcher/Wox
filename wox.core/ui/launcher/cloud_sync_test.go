package launcher

import (
	"testing"
	"time"

	"wox/cloudsync"
	"wox/common/icons"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

func TestCloudSyncNeedsBootstrapAfterAuthentication(t *testing.T) {
	account := cloudAccountStatus{LoggedIn: true, SyncEligible: true}
	if !cloudSyncNeedsBootstrap(cloudSettingsSnapshot{Account: account}) {
		t.Fatal("eligible authenticated account without a key should continue bootstrap")
	}

	account.SyncEnabled = true
	ready := cloudSettingsSnapshot{
		Account: account,
		Sync: cloudSyncStatus{
			KeyStatus: cloudSyncKeyStatus{Available: true},
			State:     &cloudSyncState{Bootstrapped: true},
		},
	}
	if cloudSyncNeedsBootstrap(ready) {
		t.Fatal("fully bootstrapped account should not restart bootstrap")
	}
}

func TestCloudSyncPresentationShowsUnknownTotalProgress(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_sync_syncing":              "Syncing...",
				"ui_cloud_sync_progress_starting":    "Preparing sync...",
				"ui_cloud_sync_progress_count":       " ({count} items processed)",
				"ui_cloud_sync_progress_restoring":   "Restoring {target}{count}",
				"ui_cloud_sync_progress_plugin":      "plugin {plugin}",
				"ui_cloud_sync_progress_data":        "sync data",
				"ui_cloud_sync_progress_uploading":   "Uploading {target}{count}",
				"ui_cloud_sync_progress_wox_setting": "Wox settings",
			},
		},
		pluginSettings: newPluginSettingsController(CommonDeps{}),
	})
	_, detail, _, _ := app.cloudSettings.cloudSyncPresentation(settingsSnapshot{
		cloud: cloudSettingsSnapshot{
			Sync: cloudSyncStatus{
				Progress: &cloudSyncProgress{
					Active:     true,
					Operation:  cloudsync.CloudSyncProgressOperationRestore,
					EntityType: cloudsync.EntityInstalledPlugin,
					PluginID:   "plugin-gloss",
					Current:    17,
				},
			},
		},
	})
	if detail != "Restoring plugin plugin-gloss (17 items processed)" {
		t.Fatalf("restore detail = %q, want %q", detail, "Restoring plugin plugin-gloss (17 items processed)")
	}

	label, detail, _, _ := app.cloudSettings.cloudSyncPresentation(settingsSnapshot{cloud: cloudSettingsSnapshot{Busy: "sync"}})
	if label != "Syncing..." || detail != "Preparing sync..." {
		t.Fatalf("busy sync presentation = %q / %q, want Syncing... / Preparing sync...", label, detail)
	}
}

func TestNewCloudBootstrapFormUsesI18nKeys(t *testing.T) {
	restore := newCloudBootstrapForm(contract.CloudBootstrapStatus{HasRemoteData: true})
	if restore.title != "i18n:ui_cloud_sync_bootstrap_restore_title" {
		t.Fatalf("restore title = %q", restore.title)
	}
	if len(restore.definitions) != 1 || restore.definitions[0].Value.Label != "i18n:ui_cloud_sync_recovery_code" {
		t.Fatalf("restore fields = %#v", restore.definitions)
	}

	start := newCloudBootstrapForm(contract.CloudBootstrapStatus{HasRemoteData: false})
	if start.title != "i18n:ui_cloud_sync_bootstrap_start_title" {
		t.Fatalf("start title = %q", start.title)
	}
	if len(start.definitions) != 2 || start.definitions[1].Value.Label != "i18n:ui_cloud_sync_recovery_code_confirm" {
		t.Fatalf("start fields = %#v", start.definitions)
	}
	if got := cloudFormDescription(&cloudFormSnapshot{kind: "bootstrap", hasRemoteData: true}); got != "i18n:ui_cloud_sync_bootstrap_restore_description" {
		t.Fatalf("restore description = %q", got)
	}
	if got := validateCloudForm("bootstrap", map[string]string{"RecoveryCode": ""}, true); got != "i18n:ui_cloud_sync_recovery_code_required" {
		t.Fatalf("required validation = %q", got)
	}
	if got := validateCloudForm("register", map[string]string{"Email": "a@b.com", "Password": "longpassword12", "ConfirmPassword": "otherpassword12", "AcceptedLegal": "true"}, false); got != "i18n:ui_cloud_sync_account_password_mismatch" {
		t.Fatalf("register mismatch error = %q, want i18n:ui_cloud_sync_account_password_mismatch", got)
	}
	if got := validateCloudForm("verify", map[string]string{"Code": ""}, false); got != "i18n:ui_cloud_sync_account_verify_code_required" {
		t.Fatalf("verify missing code error = %q, want i18n:ui_cloud_sync_account_verify_code_required", got)
	}
	if got := validateCloudForm("change-password", map[string]string{"CurrentPassword": ""}, false); got != "i18n:ui_cloud_sync_account_current_password_required" {
		t.Fatalf("change-password missing current error = %q, want i18n:ui_cloud_sync_account_current_password_required", got)
	}
}

func TestCloudBillingPriceTextPrefersFormattedServerPrice(t *testing.T) {
	amount := 300
	if got := cloudBillingPriceText(cloudBillingPlanPrice{Formatted: "$3/month", Currency: "usd", UnitAmount: &amount, Interval: "month"}); got != "$3/month" {
		t.Fatalf("formatted price = %q, want $3/month", got)
	}
	if got := cloudBillingPriceText(cloudBillingPlanPrice{Currency: "usd", UnitAmount: &amount, Interval: "month"}); got != "USD 3/month" {
		t.Fatalf("reconstructed price = %q, want USD 3/month", got)
	}
	if got := cloudBillingPriceText(cloudBillingPlanPrice{}); got != "" {
		t.Fatalf("empty price = %q, want empty", got)
	}
}

func TestFormatCloudSyncProgressUsesCachedPluginName(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_sync_progress_count":     " ({count} items processed)",
				"ui_cloud_sync_progress_restoring": "Restoring {target}{count}",
				"ui_cloud_sync_progress_plugin":    "plugin {plugin}",
			},
		},
		pluginSettings: newPluginSettingsController(CommonDeps{}),
	})
	app.pluginSettings.cachePlugins(false, []pluginSettingsPlugin{{
		ID:   "aaaaaaaa-0000-4000-8aaa-000000000001",
		Name: "Gloss",
	}})
	detail := app.cloudSettings.formatCloudSyncProgress(&cloudSyncProgress{
		Active:     true,
		Operation:  cloudsync.CloudSyncProgressOperationRestore,
		EntityType: cloudsync.EntityInstalledPlugin,
		PluginID:   "aaaaaaaa-0000-4000-8aaa-000000000001",
		Current:    100,
	}, false)
	if detail != "Restoring plugin Gloss (100 items processed)" {
		t.Fatalf("restore detail = %q, want plugin display name", detail)
	}
}

func TestFormatCloudSyncProgressUsesPushTargetAndTotal(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_sync_progress_count":       " ({count} items processed)",
				"ui_cloud_sync_progress_uploading":   "Uploading {target}{count}",
				"ui_cloud_sync_progress_wox_setting": "Wox settings",
			},
		},
		pluginSettings: newPluginSettingsController(CommonDeps{}),
	})
	detail := app.cloudSettings.formatCloudSyncProgress(&cloudSyncProgress{
		Active:     true,
		Operation:  cloudsync.CloudSyncProgressOperationPush,
		EntityType: cloudsync.EntityWoxSetting,
		Current:    3,
		Total:      10,
	}, false)
	if detail != "Uploading Wox settings (3/10 items processed)" {
		t.Fatalf("push detail = %q", detail)
	}
}

func TestCloudDeviceInactiveHidesStaleDevices(t *testing.T) {
	now := time.Date(2026, 8, 25, 11, 34, 0, 0, time.Local)
	stale := now.Add(-14*24*time.Hour - time.Second).UnixMilli()
	fresh := now.Add(-14*24*time.Hour + time.Second).UnixMilli()

	if !cloudDeviceInactive(cloudDevice{DeviceID: "old", LastSeenAt: stale}, now) {
		t.Fatal("device unseen for more than two weeks should be hidden")
	}
	if cloudDeviceInactive(cloudDevice{DeviceID: "recent", LastSeenAt: fresh}, now) {
		t.Fatal("device seen within two weeks should stay visible")
	}
	if cloudDeviceInactive(cloudDevice{DeviceID: "current", LastSeenAt: stale, Current: true}, now) {
		t.Fatal("current device should stay visible even when last seen is stale")
	}
	if cloudDeviceInactive(cloudDevice{DeviceID: "unknown"}, now) {
		t.Fatal("device without a last-seen timestamp should stay visible")
	}
}

// TestCloudDevicePlatformIcons keeps aliases and unknown devices distinct from known platforms.
func TestCloudDevicePlatformIcons(t *testing.T) {
	for platform, want := range map[string]string{
		"windows": icons.SystemWindows,
		" win32 ": icons.SystemWindows,
		"WIN":     icons.SystemWindows,
		"darwin":  icons.SystemMacOS,
		"macOS":   icons.SystemMacOS,
		"mac":     icons.SystemMacOS,
		"ios":     icons.SystemIOS,
		" iOS ":   icons.SystemIOS,
		"iphone":  icons.SystemIOS,
		"ipad":    icons.SystemIOS,
		"ipados":  icons.SystemIOS,
		"Linux":   icons.SystemLinux,
		"":        icons.SystemDevice,
		"other":   icons.SystemDevice,
	} {
		if got := cloudDevicePlatformIcon(platform); got != want || icons.Get(got).IsEmpty() {
			t.Errorf("platform %q icon = %q, want registered %q", platform, got, want)
		}
	}
}

// TestCloudDevicePlatformLabels keeps user-facing platform labels consistent across desktop and iOS.
func TestCloudDevicePlatformLabels(t *testing.T) {
	language := &languageCatalog{translations: map[string]string{"ui_cloud_sync_devices_unknown_platform": "Unknown platform"}}
	for platform, want := range map[string]string{
		"darwin":  "macOS",
		"ios":     "iOS",
		"iPhone":  "iOS",
		"iPadOS":  "iOS",
		"windows": "Windows",
		"linux":   "Linux",
		"":        "Unknown platform",
		"other":   "Unknown platform",
	} {
		if got := cloudDevicePlatform(language, platform); got != want {
			t.Errorf("platform %q label = %q, want %q", platform, got, want)
		}
	}
}

// TestCloudActivityTime uses the viewer's local date, including year and day transitions.
func TestCloudActivityTime(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_cloud_sync_today": "Today", "ui_cloud_sync_never": "Never"}}})
	now := time.Date(2026, 1, 2, 0, 30, 0, 0, time.FixedZone("local", 8*3600))
	for _, test := range []struct {
		date time.Time
		want string
	}{
		{now, "Today 00:30"},
		{now.Add(-time.Hour), "01-01 23:30"},
		{now.Add(-48 * time.Hour), "2025-12-31 00:30"},
	} {
		if got := app.cloudSettings.formatCloudActivityTime(test.date.UnixMilli(), now); got != test.want {
			t.Errorf("time = %q, want %q", got, test.want)
		}
	}
	if got := app.cloudSettings.formatCloudActivityTime(0, now); got != "Never" {
		t.Fatalf("unset activity = %q", got)
	}
}

// TestCloudSyncStatusIcons never presents loading, errors or disabled sync as successful.
func TestCloudSyncStatusIcons(t *testing.T) {
	app := bindTestApp(&App{})
	ready := cloudSettingsSnapshot{Account: cloudAccountStatus{SyncEligible: true, SyncEnabled: true}, Sync: cloudSyncStatus{Enabled: true, KeyStatus: cloudSyncKeyStatus{Available: true}, State: &cloudSyncState{Bootstrapped: true}}}
	for _, test := range []struct {
		state cloudSettingsSnapshot
		icon  string
	}{
		{ready, icons.ControlCheckCircle},
		{cloudSettingsSnapshot{Loading: true}, icons.ControlHourglassEmpty},
		{cloudSettingsSnapshot{Busy: "sync"}, icons.ControlHourglassEmpty},
		{cloudSettingsSnapshot{Error: "Network unavailable"}, icons.ControlError},
		{cloudSettingsSnapshot{}, icons.SettingsDataCloudsync},
	} {
		_, _, _, got := app.cloudSettings.cloudSyncPresentation(settingsSnapshot{cloud: test.state})
		if got != test.icon {
			t.Errorf("state %+v icon = %q, want %q", test.state, got, test.icon)
		}
	}
}

func TestValidateCloudFormBootstrapMinimumLengthAndBillingURL(t *testing.T) {
	if got := validateCloudForm("bootstrap", map[string]string{
		"RecoveryCode":        "short",
		"ConfirmRecoveryCode": "short",
	}, false); got != "i18n:ui_cloud_sync_account_password_min_length" {
		t.Fatalf("short new recovery password = %q, want min length error", got)
	}
	if got := validateCloudForm("bootstrap", map[string]string{
		"RecoveryCode":        "------------",
		"ConfirmRecoveryCode": "------------",
	}, false); got != "i18n:ui_cloud_sync_recovery_code_required" {
		t.Fatalf("hyphen-only recovery password = %q, want required error", got)
	}
	if got := validateCloudForm("bootstrap", map[string]string{
		"RecoveryCode":        "StrongPassphrase12",
		"ConfirmRecoveryCode": "StrongPassphrase12",
	}, false); got != "" {
		t.Fatalf("valid new recovery password = %q, want empty", got)
	}
	// Existing accounts restoring from remote data keep compatibility with legacy codes.
	if got := validateCloudForm("bootstrap", map[string]string{
		"RecoveryCode": "legacy",
	}, true); got != "" {
		t.Fatalf("legacy restore recovery password = %q, want empty", got)
	}

	if err := validateBillingExternalURL("https://checkout.stripe.com/c/pay/test"); err != nil {
		t.Fatalf("expected https billing URL to pass, got %v", err)
	}
	if err := validateBillingExternalURL("http://evil.example/pay"); err == nil {
		t.Fatal("expected non-loopback http billing URL to fail")
	}
	if err := validateBillingExternalURL("mailto:attacker@evil.example"); err == nil {
		t.Fatal("expected mailto billing URL to fail")
	}
}

func TestNewCloudBootstrapFormWithRemoteKeyAndEmptyData(t *testing.T) {
	form := newCloudBootstrapForm(contract.CloudBootstrapStatus{
		HasRemoteKey:  true,
		HasRemoteData: false,
	})
	if !form.hasRemoteKey {
		t.Fatal("expected form.hasRemoteKey to be true")
	}
	if form.title != "i18n:ui_cloud_sync_bootstrap_restore_title" {
		t.Fatalf("form.title = %q, want restore title", form.title)
	}
	if len(form.definitions) != 1 || form.definitions[0].Value.Key != "RecoveryCode" {
		t.Fatalf("unexpected definitions for remote-key unlock: %+v", form.definitions)
	}
	snapshot := snapshotCloudFormLocked(form)
	if got := cloudFormDescription(snapshot); got != "i18n:ui_cloud_sync_bootstrap_restore_description" {
		t.Fatalf("cloudFormDescription = %q, want restore description", got)
	}
	if got := validateCloudForm("bootstrap", map[string]string{"RecoveryCode": "legacy"}, form.hasRemoteKey || form.hasRemoteData); got != "" {
		t.Fatalf("legacy recovery code with remote key = %q, want empty", got)
	}
}

func TestFormatCloudSoftDeletedNote(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_storage_soft_deleted_note":         "Includes {size} pending cleanup (auto-released later).",
				"ui_cloud_storage_soft_deleted_note_minute":  "Includes {size} pending cleanup (auto-released after 1 minute).",
				"ui_cloud_storage_soft_deleted_note_minutes": "Includes {size} pending cleanup (auto-released after {minutes} minutes).",
				"ui_cloud_storage_soft_deleted_note_hour":    "Includes {size} pending cleanup (auto-released after 1 hour).",
				"ui_cloud_storage_soft_deleted_note_hours":   "Includes {size} pending cleanup (auto-released after {hours} hours).",
			},
		},
		pluginSettings: newPluginSettingsController(CommonDeps{}),
	})

	size := int64(225 * 1024)
	tests := []struct {
		name             string
		softDeletedBytes int64
		retentionSeconds int64
		want             string
	}{
		{name: "zero bytes", softDeletedBytes: 0, retentionSeconds: 3600, want: ""},
		{name: "zero retention fallback", softDeletedBytes: size, retentionSeconds: 0, want: "Includes 225 KB pending cleanup (auto-released later)."},
		{name: "negative retention fallback", softDeletedBytes: size, retentionSeconds: -1, want: "Includes 225 KB pending cleanup (auto-released later)."},
		{name: "sub-minute rounds up to 1 minute", softDeletedBytes: size, retentionSeconds: 30, want: "Includes 225 KB pending cleanup (auto-released after 1 minute)."},
		{name: "exact 1 minute", softDeletedBytes: size, retentionSeconds: 60, want: "Includes 225 KB pending cleanup (auto-released after 1 minute)."},
		{name: "30 minutes", softDeletedBytes: size, retentionSeconds: 1800, want: "Includes 225 KB pending cleanup (auto-released after 30 minutes)."},
		{name: "59m10s rounds up to 1 hour", softDeletedBytes: size, retentionSeconds: 3550, want: "Includes 225 KB pending cleanup (auto-released after 1 hour)."},
		{name: "exact 1 hour", softDeletedBytes: size, retentionSeconds: 3600, want: "Includes 225 KB pending cleanup (auto-released after 1 hour)."},
		{name: "90 minutes rounds up to 2 hours", softDeletedBytes: size, retentionSeconds: 5400, want: "Includes 225 KB pending cleanup (auto-released after 2 hours)."},
		{name: "6 hours", softDeletedBytes: size, retentionSeconds: 21600, want: "Includes 225 KB pending cleanup (auto-released after 6 hours)."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.cloudSettings.formatCloudSoftDeletedNote(tc.softDeletedBytes, tc.retentionSeconds); got != tc.want {
				t.Fatalf("formatCloudSoftDeletedNote(%d, %d) = %q, want %q", tc.softDeletedBytes, tc.retentionSeconds, got, tc.want)
			}
		})
	}
}

func TestCloudIntroViewPropsPopulatesSyncGuideAndOpensBackupTab(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_sync_guide_drive_title":         "Try a cloud drive first",
				"ui_cloud_sync_guide_drive_badge":         "Free",
				"ui_cloud_sync_guide_drive_description":   "Use iCloud Drive, OneDrive, or Dropbox.",
				"ui_cloud_sync_guide_drive_action":        "Open Backup & Logs",
				"ui_cloud_sync_guide_when_title":          "When to use Wox Cloud Sync",
				"ui_cloud_sync_guide_when_cross_platform": "Cross-platform setups",
				"ui_cloud_sync_guide_when_conflict_free":  "Multiple active devices",
				"ui_cloud_sync_guide_when_encrypted":      "No third-party drive needed",
				"ui_cloud_sync_guide_when_support":        "Support Wox development",
			},
		},
		pluginSettings: newPluginSettingsController(CommonDeps{}),
	})
	app.cloudSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	var selectedTab string
	app.cloudSettings.selectSettingTab = func(tab string) {
		selectedTab = tab
	}

	intro := app.cloudSettings.cloudIntroViewProps(settingsSnapshot{}, 1)
	if intro.Guide.DriveTitle != "Try a cloud drive first" || intro.Guide.DriveBadge != "Free" || intro.Guide.DriveActionLabel != "Open Backup & Logs" {
		t.Fatalf("guide drive fields = %+v", intro.Guide)
	}
	if intro.Guide.WhenTitle != "When to use Wox Cloud Sync" || len(intro.Guide.WhenItems) != 4 {
		t.Fatalf("guide when fields = %+v", intro.Guide)
	}
	if intro.Guide.WhenItems[3] != "Support Wox development" {
		t.Fatalf("4th guide item = %q, want %q", intro.Guide.WhenItems[3], "Support Wox development")
	}
	if intro.Guide.OnOpenBackup == nil {
		t.Fatal("OnOpenBackup callback must be wired")
	}
	intro.Guide.OnOpenBackup()
	if selectedTab != "data" {
		t.Fatalf("selected tab = %q, want %q", selectedTab, "data")
	}
}
