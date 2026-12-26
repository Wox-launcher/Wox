package settingadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
	"wox/cloudsync"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/ui"
	"wox/util"

	"gorm.io/gorm"
)

const maxMissingPluginUploadDeferrals = 5

type LocalSnapshotter struct{}

func NewLocalSnapshotter() *LocalSnapshotter {
	return &LocalSnapshotter{}
}

// EnqueueLocalSnapshot captures persisted local settings as upsert oplogs for an explicit full push.
func (s *LocalSnapshotter) EnqueueLocalSnapshot(ctx context.Context) error {
	oplogs, err := s.collectLocalSnapshotOplogs(ctx)
	if err != nil {
		return err
	}
	return createSnapshotOplogs(oplogs)
}

// EnqueueMissingLocalSnapshot captures only persisted local records whose cloud identity is absent remotely.
func (s *LocalSnapshotter) EnqueueMissingLocalSnapshot(ctx context.Context, remoteKeys []cloudsync.CloudSyncRecordKey) error {
	remote := cloudSyncRecordKeySet(remoteKeys)
	oplogs, err := s.collectLocalSnapshotOplogs(ctx)
	if err != nil {
		return err
	}

	missing := make([]database.Oplog, 0, len(oplogs))
	for _, oplog := range oplogs {
		if _, exists := remote[cloudSyncOplogIdentity(oplog)]; exists {
			continue
		}
		missing = append(missing, oplog)
	}

	return createSnapshotOplogs(missing)
}

// collectLocalSnapshotOplogs builds the same local upsert set for both full and missing-key snapshots.
func (s *LocalSnapshotter) collectLocalSnapshotOplogs(ctx context.Context) ([]database.Oplog, error) {
	db := database.GetDB()
	if db == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var woxSettings []database.WoxSetting
	if err := db.Find(&woxSettings).Error; err != nil {
		return nil, err
	}

	var pluginSettings []database.PluginSetting
	if err := db.Find(&pluginSettings).Error; err != nil {
		return nil, err
	}

	syncableWoxSettings := currentWoxSettingSyncability(ctx)
	disabledPlugins := currentCloudSyncDisabledPlugins(ctx)
	timestamp := util.GetSystemTimestamp()
	oplogs := make([]database.Oplog, 0, len(woxSettings)+len(pluginSettings))

	for _, item := range woxSettings {
		if !isCurrentPlatformSettingKey(item.Key) || cloudsync.SharedHotkeyBase(item.Key) != "" || item.Key == cloudsync.LegacyCrossPlatformHotkeysSetting {
			continue
		}
		if !allowsWoxUpload(syncableWoxSettings, item.Key) {
			continue
		}
		if _, blocked := disabledPlugins[cloudsync.PluginProcessSettingID(item.Key)]; blocked {
			continue
		}
		value := item.Value
		if item.Key == "HomepageWidgetLayout" {
			var err error
			value, err = plugin.GetPluginManager().Widgets.HomepageUpload(item.Value, disabledPlugins)
			if err != nil {
				return nil, err
			}
		}
		if item.Key == "AIProviders" {
			sanitized, err := setting.SanitizeSyncedAIProvidersJSON(item.Value)
			if err != nil {
				return nil, fmt.Errorf("failed to sanitize AIProviders snapshot: %w", err)
			}
			value = sanitized
		}
		oplogs = append(oplogs, database.Oplog{
			EntityType: cloudsync.EntityWoxSetting,
			EntityID:   item.Key,
			Operation:  cloudsync.OpUpsert,
			Key:        item.Key,
			Value:      setting.PortableSettingIcons("", item.Key, value),
			Timestamp:  timestamp,
		})
	}
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	if settings != nil {
		hotkeys, err := settings.EnabledSharedHotkeyOplogs(timestamp)
		if err != nil {
			return nil, err
		}
		oplogs = append(oplogs, hotkeys...)
	}

	for _, item := range pluginSettings {
		if !isCurrentPlatformSettingKey(item.Key) {
			continue
		}
		if item.IsLocal {
			continue
		}
		if _, blocked := disabledPlugins[strings.ToLower(item.PluginID)]; blocked {
			continue
		}
		if instance := plugin.GetPluginManager().GetPluginInstanceById(item.PluginID); instance != nil && instance.IsSandboxed() && instance.Metadata.IsDirPathSettingKey(item.Key) {
			continue
		}
		oplogs = append(oplogs, database.Oplog{
			EntityType: cloudsync.EntityPluginSetting,
			EntityID:   item.PluginID,
			Operation:  cloudsync.OpUpsert,
			Key:        item.Key,
			Value:      setting.PortableSettingIcons(item.PluginID, item.Key, item.Value),
			Timestamp:  timestamp,
		})
	}

	if err := appendInstalledPluginOplogs(ctx, disabledPlugins, timestamp, &oplogs); err != nil {
		return nil, err
	}
	if err := appendInstalledThemeOplogs(ctx, timestamp, &oplogs); err != nil {
		return nil, err
	}

	return oplogs, nil
}

// createSnapshotOplogs persists snapshot rows through the normal pending-oplog table.
func createSnapshotOplogs(oplogs []database.Oplog) error {
	if len(oplogs) == 0 {
		return nil
	}

	db := database.GetDB()
	if db == nil {
		return fmt.Errorf("database not initialized")
	}

	return cloudsync.WithLocalSyncMutation(func() error {
		return db.CreateInBatches(&oplogs, 100).Error
	})
}

// appendInstalledPluginOplogs snapshots store-installed plugins that can be reproduced on another device.
func appendInstalledPluginOplogs(ctx context.Context, disabledPlugins map[string]struct{}, timestamp int64, oplogs *[]database.Oplog) error {
	for _, instance := range plugin.GetPluginManager().GetPluginInstances() {
		if instance.IsSystemPlugin {
			continue
		}
		if _, blocked := disabledPlugins[strings.ToLower(instance.Metadata.Id)]; blocked {
			continue
		}

		manifest, ok := resolveStorePluginManifest(ctx, instance.Metadata.Id)
		if !ok {
			util.GetLogger().Warn(ctx, "skipped plugin snapshot: manifest missing")
			continue
		}

		manifestJSON, err := json.Marshal(manifest)
		if err != nil {
			return fmt.Errorf("failed to encode installed plugin sync value for %s: %w", manifest.Id, err)
		}
		value := cloudsync.InstalledPluginValue{
			ID:       manifest.Id,
			Version:  manifest.Version,
			Source:   cloudsync.InstallSyncSourceStore,
			Manifest: manifestJSON,
		}
		rawValue, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("failed to encode installed plugin snapshot for %s: %w", manifest.Id, err)
		}
		*oplogs = append(*oplogs, database.Oplog{
			EntityType: cloudsync.EntityInstalledPlugin,
			EntityID:   manifest.Id,
			Operation:  cloudsync.OpUpsert,
			Key:        manifest.Id,
			Value:      string(rawValue),
			Timestamp:  timestamp,
		})
	}

	return nil
}

// appendInstalledThemeOplogs snapshots store themes by ID. Local themes are omitted.
func appendInstalledThemeOplogs(ctx context.Context, timestamp int64, oplogs *[]database.Oplog) error {
	for _, theme := range ui.GetUIManager().GetAllThemes(ctx) {
		if theme.IsSystem {
			continue
		}
		if _, ok := ui.GetStoreManager().FindThemeManifest(ctx, theme.ThemeId); !ok {
			continue
		}
		rawValue, err := json.Marshal(cloudsync.InstalledThemeValue{ID: theme.ThemeId})
		if err != nil {
			return fmt.Errorf("failed to encode installed theme snapshot for %s: %w", theme.ThemeId, err)
		}
		*oplogs = append(*oplogs, database.Oplog{
			EntityType: cloudsync.EntityInstalledTheme,
			EntityID:   theme.ThemeId,
			Operation:  cloudsync.OpUpsert,
			Key:        theme.ThemeId,
			Value:      string(rawValue),
			Timestamp:  timestamp,
		})
	}

	return nil
}

// resolveStorePluginManifest finds the downloadable manifest required to replay an installed plugin.
func resolveStorePluginManifest(ctx context.Context, pluginID string) (plugin.StorePluginManifest, bool) {
	store := plugin.GetStoreManager()
	if manifest, err := store.GetStorePluginManifestById(ctx, pluginID); err == nil {
		return manifest, true
	}

	for _, manifest := range store.GetStorePluginManifests(ctx) {
		if manifest.Id == pluginID {
			return manifest, true
		}
	}
	return plugin.StorePluginManifest{}, false
}

// cloudSyncRecordKeySet indexes remote record identities regardless of their current operation.
func cloudSyncRecordKeySet(keys []cloudsync.CloudSyncRecordKey) map[string]struct{} {
	result := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		result[cloudSyncRecordKeyIdentity(key)] = struct{}{}
	}
	return result
}

func cloudSyncRecordKeyIdentity(key cloudsync.CloudSyncRecordKey) string {
	return cloudSyncIdentity(key.EntityType, key.PluginID, key.Key)
}

func cloudSyncOplogIdentity(oplog database.Oplog) string {
	pluginID := ""
	if oplog.EntityType == cloudsync.EntityPluginSetting {
		pluginID = oplog.EntityID
	}
	return cloudSyncIdentity(oplog.EntityType, pluginID, oplog.Key)
}

func cloudSyncIdentity(entityType string, pluginID string, key string) string {
	return entityType + "\x00" + pluginID + "\x00" + key
}

func isCurrentPlatformSettingKey(key string) bool {
	_, platform, ok := setting.SplitPlatformSettingKey(key)
	return !ok || platform == util.GetCurrentPlatform()
}

type syncableWoxSettingValue interface {
	Key() string
	IsSyncable() bool
}

// currentWoxSettingSyncability reads typed setting definitions so local-only persisted keys stay out of snapshot oplogs.
func currentWoxSettingSyncability(ctx context.Context) map[string]bool {
	settingManager := setting.GetSettingManager()
	if settingManager == nil {
		return nil
	}

	woxSetting := settingManager.GetWoxSetting(ctx)
	if woxSetting == nil {
		return nil
	}

	result := map[string]bool{}
	v := reflect.ValueOf(woxSetting).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Kind() != reflect.Pointer || field.IsNil() {
			continue
		}
		value, ok := field.Interface().(syncableWoxSettingValue)
		if !ok {
			continue
		}
		key := value.Key()
		if base, _, ok := setting.SplitPlatformSettingKey(key); ok {
			key = base
		}
		result[key] = value.IsSyncable()
	}

	return result
}

// currentCloudSyncDisabledPlugins returns the plugin IDs intentionally excluded from cloud sync.
func currentCloudSyncDisabledPlugins(ctx context.Context) map[string]struct{} {
	settingManager := setting.GetSettingManager()
	if settingManager == nil {
		return nil
	}

	woxSetting := settingManager.GetWoxSetting(ctx)
	if woxSetting == nil {
		return nil
	}

	disabled := map[string]struct{}{}
	for _, pluginId := range woxSetting.CloudSyncDisabledPlugins.Get() {
		if pluginId == "" {
			continue
		}
		disabled[strings.ToLower(pluginId)] = struct{}{}
	}

	return disabled
}

// allowsWoxUpload checks physical keys from all platforms, including pre-upgrade oplogs.
func allowsWoxUpload(policy map[string]bool, key string) bool {
	if strings.HasPrefix(key, setting.PluginNetworkPermissionPrefix) || strings.HasPrefix(key, setting.PluginFilesystemPermissionPrefix) || strings.HasPrefix(key, setting.PluginFilesystemWritePermissionPrefix) || strings.HasPrefix(key, setting.PluginRuntimeTriggerKeywordsPrefix) {
		return false
	}
	if base, _, ok := setting.SplitPlatformSettingKey(key); ok {
		key = base
	}
	allowed, known := policy[key]
	return !known || allowed
}

// PrepareUploads applies the current policy even to queued writes from older clients and restored backups.
func PrepareUploads(ctx context.Context, rows []database.Oplog) ([]database.Oplog, []uint, error) {
	policy := currentWoxSettingSyncability(ctx)
	if policy == nil {
		return nil, nil, fmt.Errorf("setting policy unavailable")
	}
	var allowed []database.Oplog
	var skipped, deferred []uint
	for _, row := range rows {
		switch row.EntityType {
		case cloudsync.EntityWoxSetting:
			row.Value = setting.PortableSettingIcons("", row.Key, row.Value)
			if !allowsWoxUpload(policy, row.Key) {
				skipped = append(skipped, row.ID)
				continue
			}
			if row.Key == "HomepageWidgetLayout" && row.Operation == cloudsync.OpUpsert {
				value, err := plugin.GetPluginManager().Widgets.HomepageUpload(row.Value, currentCloudSyncDisabledPlugins(ctx))
				if err != nil {
					return nil, nil, err
				}
				row.Value = value
			}
			if row.Key == "AIProviders" && row.Operation == cloudsync.OpUpsert {
				value, err := setting.SanitizeSyncedAIProvidersJSON(row.Value)
				if err != nil {
					return nil, nil, err
				}
				row.Value = value
			}
		case cloudsync.EntityPluginSetting:
			row.Value = setting.PortableSettingIcons(row.EntityID, row.Key, row.Value)
			var count int64
			if err := database.GetDB().WithContext(ctx).Model(&database.PluginSetting{}).Where("plugin_id = ? AND key = ? AND is_local = ?", row.EntityID, row.Key, true).Count(&count).Error; err != nil {
				return nil, nil, err
			}
			instance := plugin.GetPluginManager().GetPluginInstanceById(row.EntityID)
			if count == 0 && instance == nil && row.Operation == cloudsync.OpUpsert {
				if row.CloudSyncPushFailedCount >= maxMissingPluginUploadDeferrals {
					// Retire missing-plugin uploads after repeated deferrals so uninstalled or unsupported-OS
					// plugins do not remain in the pending oplog indefinitely.
					skipped = append(skipped, row.ID)
					continue
				}
				deferred = append(deferred, row.ID)
				continue
			}
			if count > 0 || (instance.IsSandboxed() && instance.Metadata.IsDirPathSettingKey(row.Key)) {
				skipped = append(skipped, row.ID)
				continue
			}
		}
		allowed = append(allowed, row)
	}
	// Defer unknown plugin schemas without starving other pending uploads.
	if len(deferred) > 0 {
		if err := database.GetDB().WithContext(ctx).Model(&database.Oplog{}).Where("id IN ?", deferred).Updates(map[string]any{
			"sync_after":                   util.GetSystemTimestamp() + time.Minute.Milliseconds(),
			"cloud_sync_push_failed_count": gorm.Expr("cloud_sync_push_failed_count + 1"),
			"cloud_sync_last_push_error":   cloudsync.ErrPluginNotReady.Error(),
		}).Error; err != nil {
			return nil, nil, err
		}
	}
	return allowed, skipped, nil
}
