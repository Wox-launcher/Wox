package main

import (
	"context"
	"strings"
	"wox/account"
	"wox/cloudsync"
	"wox/cloudsync/settingadapter"
	"wox/i18n"
	"wox/setting"
	"wox/ui"
	"wox/updater"
	"wox/util"
)

const defaultCloudSyncBaseURL = "https://sync.woxlauncher.com"

func initCloudSync(ctx context.Context) {
	cloudsync.StartOplogMaintenance(ctx)

	baseURL := resolveCloudSyncBaseURL(ctx)
	accountService := account.NewService(baseURL)
	accountService.SetAppVersion(updater.CURRENT_VERSION)
	accountService.SetLangProvider(func() string {
		return string(i18n.GetI18nManager().GetCurrentLangCode())
	})
	account.SetService(accountService)
	accountService.StartTokenRefresh(ctx)
	deviceProvider := cloudsync.NewDatabaseDeviceProvider()

	client, err := cloudsync.NewCloudSyncHTTPClient(cloudsync.CloudSyncHTTPClientConfig{
		BaseURL:        baseURL,
		AuthProvider:   accountService,
		DeviceProvider: deviceProvider,
		AppVersion:     updater.CURRENT_VERSION,
		Platform:       util.GetCurrentPlatform(),
	})
	if err != nil {
		util.GetLogger().Error(ctx, "cloud sync init failed: "+err.Error())
		return
	}

	keyManager := cloudsync.NewKeyManager(cloudsync.KeyManagerConfig{
		AccountID:      accountService.SyncIdentity,
		KeyClient:      client,
		DeviceProvider: deviceProvider,
	})
	historyStore := cloudsync.NewDefaultCloudSyncHistoryStore()

	crypto := cloudsync.NewAesGcmCrypto(keyManager)
	manager := cloudsync.NewCloudSyncManager(cloudsync.DefaultCloudSyncConfig(), cloudsync.CloudSyncDependencies{
		Client:            client,
		PrepareUploads:    settingadapter.PrepareUploads,
		RecordFormat:      keyManager.RecordFormat,
		LocalKeyStatus:    keyManager.GetStatus,
		Crypto:            crypto,
		DeviceProvider:    deviceProvider,
		Applier:           settingadapter.NewLocalSettingApplier(),
		OplogStore:        cloudsync.NewDefaultOplogStore(),
		Snapshotter:       settingadapter.NewLocalSnapshotter(),
		ProgressNotifier:  cloudSyncUIProgressNotifier{},
		ExclusionProvider: settingadapter.NewCloudSyncPluginExclusionProvider(),
		SettingReloader:   cloudSyncUISettingReloader{},
		HistoryStore:      historyStore,
		ConflictPreserver: settingadapter.LocalConflictPreserver{Crypto: crypto},
		AutoSyncAllowed:   cloudSyncAutoSyncAllowedFromAccount,
	})

	service := &cloudsync.Service{
		Manager:        manager,
		Client:         client,
		DeviceClient:   client,
		KeyManager:     keyManager,
		DeviceProvider: deviceProvider,
		HistoryStore:   historyStore,
	}
	cloudsync.SetService(service)
}

// cloudSyncAutoSyncAllowedFromAccount keeps scheduled sync execution tied to the server-resolved entitlement.
func cloudSyncAutoSyncAllowedFromAccount(ctx context.Context) bool {
	accountService := account.GetService()
	if accountService == nil {
		return false
	}
	status := accountService.Status(ctx)
	if !status.LoggedIn || !status.SyncEligible || !status.SyncEnabled {
		return false
	}
	// Servers older than the entitlement rollout only report the plan name.
	if status.Entitlement == nil {
		return status.Plan == "pro"
	}
	return status.AutoSyncAllowed
}

type cloudSyncUIProgressNotifier struct{}

// CloudSyncProgressChanged forwards transient sync progress over the existing UI websocket channel.
func (cloudSyncUIProgressNotifier) CloudSyncProgressChanged(ctx context.Context, progress cloudsync.CloudSyncProgress) {
	ui.GetUIManager().GetUI(ctx).CloudSyncProgressChanged(ctx, progress)
}

type cloudSyncUISettingReloader struct{}

func (cloudSyncUISettingReloader) ReloadSetting(ctx context.Context) {
	ui.GetUIManager().GetUI(ctx).ReloadSetting(ctx)
}

func (cloudSyncUISettingReloader) ReloadSettingPlugins(ctx context.Context) {
	ui.GetUIManager().GetUI(ctx).ReloadSettingPlugins(ctx)
}

func (cloudSyncUISettingReloader) ReloadSettingThemes(ctx context.Context) {
	ui.GetUIManager().GetUI(ctx).ReloadSettingThemes(ctx)
}

func (cloudSyncUISettingReloader) ApplyCurrentTheme(ctx context.Context) {
	ui.GetUIManager().ApplyCurrentTheme(ctx)
}

// resolveCloudSyncBaseURL applies the local development override while keeping
// the official sync endpoint as the normal production default.
func resolveCloudSyncBaseURL(ctx context.Context) string {
	if !util.IsDev() && !util.IsTestMode() {
		return defaultCloudSyncBaseURL
	}
	settingManager := setting.GetSettingManager()
	if settingManager == nil {
		return defaultCloudSyncBaseURL
	}

	configuredURL := strings.TrimSpace(settingManager.GetWoxSetting(ctx).CloudSyncServerUrl.Get())
	if configuredURL == "" {
		return defaultCloudSyncBaseURL
	}
	validated, err := cloudsync.ValidateBaseURL(configuredURL, true)
	if err != nil {
		return defaultCloudSyncBaseURL
	}
	return validated
}
