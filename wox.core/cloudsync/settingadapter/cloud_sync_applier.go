package settingadapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"wox/cloudsync"
	"wox/common"
	"wox/common/widget"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/ui"
	"wox/util"
	"wox/util/diagnostic"

	"gorm.io/gorm"
)

type LocalSettingApplier struct {
	instance func(string) *plugin.Instance
	settings *setting.WoxSetting
	// deferredNotices are filled by ApplyPluginSetting and delivered only after
	// the caller releases the sync mutation lock. One entry per plugin setting
	// so a later record cannot erase a notice whose bookkeeping has not finished.
	deferredNotices map[string]*pluginSettingNotice
}

type pluginSettingNotice struct {
	pluginID string
	key      string
	value    string
}

func NewLocalSettingApplier() *LocalSettingApplier {
	return &LocalSettingApplier{instance: plugin.GetPluginManager().GetPluginInstanceById}
}

func (a *LocalSettingApplier) ApplyWoxSetting(ctx context.Context, key string, op string, rawValue string) error {
	if strings.HasPrefix(key, setting.PluginNetworkPermissionPrefix) || strings.HasPrefix(key, setting.PluginFilesystemPermissionPrefix) || strings.HasPrefix(key, setting.PluginFilesystemWritePermissionPrefix) || strings.HasPrefix(key, setting.PluginRuntimeTriggerKeywordsPrefix) {
		return nil
	}
	if cloudsync.PluginProcessSettingID(key) != "" {
		value := setting.NewWoxSettingValue(setting.NewWoxSettingStore(database.GetDB()), key, false)
		switch op {
		case cloudsync.OpDelete:
			return value.DeleteLocal()
		case cloudsync.OpUpsert:
			if _, err := strconv.ParseBool(strings.TrimSpace(rawValue)); err != nil {
				return fmt.Errorf("invalid plugin process setting value for %s: %w", key, err)
			}
			return value.SetFromString(rawValue)
		default:
			return fmt.Errorf("unknown oplog op: %s", op)
		}
	}
	rawValue = setting.PortableSettingIcons("", key, rawValue)
	if base := cloudsync.SharedHotkeyBase(key); base != "" {
		return a.applySharedHotkey(ctx, base, op, rawValue)
	}
	woxSetting := a.settings
	if woxSetting == nil {
		woxSetting = setting.GetSettingManager().GetWoxSetting(ctx)
	}
	if woxSetting == nil {
		return fmt.Errorf("wox setting not initialized")
	}
	if key == woxSetting.HomepageWidgetLayout.Key() {
		var layout widget.Layout
		switch op {
		case cloudsync.OpUpsert:
			var err error
			layout, err = widget.DecodeHomepageConfig(rawValue)
			if err != nil {
				return err
			}
		case cloudsync.OpDelete:
		default:
			return fmt.Errorf("unknown oplog op: %s", op)
		}
		return plugin.GetPluginManager().Widgets.ApplySyncedHomepage(layout, op == cloudsync.OpDelete, currentCloudSyncDisabledPlugins(ctx))
	}
	if key == cloudsync.LegacyCrossPlatformHotkeysSetting {
		return applyLegacyCrossPlatformHotkeys(woxSetting, op, rawValue)
	}
	if key == woxSetting.ResultBindings.Key() && woxSetting.CloudSyncCrossPlatformQueryHotkeys.Get() {
		return applySyncedResultAliases(woxSetting, op, rawValue)
	}

	store := setting.NewWoxSettingStore(database.GetDB())
	previousValue, hadPrevious := loadStoredString(store, key)

	if value, ok := findWoxSettingValueByKey(woxSetting, key); ok {
		if !value.IsSyncable() {
			util.GetLogger().Warn(ctx, "skipped non-syncable remote wox setting")
			return nil
		}
		switch op {
		case cloudsync.OpDelete:
			if err := value.DeleteLocal(); err != nil {
				return err
			}
			// Deletes do not go through PostSettingUpdate, so the live client is refreshed here.
			if key == "LangCode" {
				ui.GetUIManager().PostSettingUpdate(ctx, key, "")
			}
			return nil
		case cloudsync.OpUpsert:
			if key == woxSetting.AIProviders.Key() {
				merged, err := setting.MergeSyncedAIProvidersJSON(woxSetting.AIProviders.Get(), rawValue)
				if err != nil {
					return err
				}
				rawValue = merged
			}
			if err := value.SetFromString(rawValue); err != nil {
				return err
			}
			if shouldNotifySettingChange(op, hadPrevious, previousValue, rawValue) {
				ui.GetUIManager().PostSettingUpdate(ctx, key, rawValue)
			}
			return nil
		default:
			return fmt.Errorf("unknown oplog op: %s", op)
		}
	}

	util.GetLogger().Warn(ctx, "skipped unknown remote wox setting")
	return nil
}

// NotifySyncedWoxSetting delivers widget observers after record bookkeeping.
func (a *LocalSettingApplier) NotifySyncedWoxSetting(key string) {
	if key == "HomepageWidgetLayout" {
		plugin.GetPluginManager().Widgets.NotifySyncedHomepage()
	}
}

func (a *LocalSettingApplier) RefreshSyncedPluginProcess(ctx context.Context, pluginID string) {
	plugin.GetPluginManager().RefreshSyncedProcessPermissions(ctx, pluginID)
}

func (a *LocalSettingApplier) ApplyPluginSetting(ctx context.Context, pluginID string, key string, op string, rawValue string) error {
	if db := database.GetDB(); db != nil {
		var existing database.PluginSetting
		err := db.Select("is_local").Where("plugin_id = ? AND key = ?", pluginID, key).First(&existing).Error
		if err == nil && existing.IsLocal {
			util.GetLogger().Warn(ctx, "skipped local-only plugin setting sync")
			return nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}

	instance := a.instance(pluginID)
	if instance == nil && op != cloudsync.OpDelete {
		return cloudsync.ErrPluginNotReady
	}
	if instance != nil && instance.IsSandboxed() && instance.Metadata.IsDirPathSettingKey(key) {
		return nil
	}
	store := setting.NewPluginSettingStore(database.GetDB(), pluginID)
	previousValue, hadPrevious := loadStoredStringPlugin(store, key)

	switch op {
	case cloudsync.OpDelete:
		if err := store.Delete(key); err != nil {
			return err
		}
		// A retry after the row is already gone leaves the undelivered notice in place.
		if hadPrevious {
			a.rememberPluginSettingNotice(pluginID, normalizePluginSettingKey(key), "")
		}
		return nil
	case cloudsync.OpUpsert:
		rawValue = setting.PortableSettingIcons(pluginID, key, rawValue)
		if err := store.Set(key, rawValue); err != nil {
			return err
		}
		if shouldNotifySettingChange(op, hadPrevious, previousValue, rawValue) {
			a.rememberPluginSettingNotice(pluginID, normalizePluginSettingKey(key), rawValue)
		}
		return nil
	default:
		return fmt.Errorf("unknown oplog op: %s", op)
	}
}

// RestorePluginSettings merges decrypted backup settings into an installed plugin's local store,
// skipping local-only and sandboxed directory-path keys and writing fresh syncable oplogs.
func (a *LocalSettingApplier) RestorePluginSettings(ctx context.Context, pluginID string, settings map[string]string) (applied int, skippedLocal int, skippedSandbox int, err error) {
	instance := a.instance(pluginID)
	if instance == nil {
		return 0, 0, 0, cloudsync.ErrPluginNotReady
	}
	db := database.GetDB()
	if db == nil {
		return 0, 0, 0, fmt.Errorf("database not initialized")
	}

	keys := make([]string, 0, len(settings))
	for k := range settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	store := setting.NewPluginSettingStore(db, pluginID)
	entries := make([]setting.PluginSettingSyncEntry, 0, len(keys))
	for _, key := range keys {
		if instance.IsSandboxed() && instance.Metadata.IsDirPathSettingKey(key) {
			skippedSandbox++
			continue
		}
		entries = append(entries, setting.PluginSettingSyncEntry{
			Key:      key,
			Value:    setting.PortableSettingIcons(pluginID, key, settings[key]),
			Syncable: true,
		})
	}

	restored, skippedLocal, err := store.RestoreManyWithSync(entries)
	if err != nil {
		return 0, 0, skippedSandbox, err
	}

	for _, item := range restored {
		if item.Changed {
			dispatchPluginSettingChange(ctx, pluginID, normalizePluginSettingKey(item.Key), item.Value)
		}
	}
	return len(restored), skippedLocal, skippedSandbox, nil
}

func (a *LocalSettingApplier) rememberPluginSettingNotice(pluginID string, key string, value string) {
	if a.deferredNotices == nil {
		a.deferredNotices = map[string]*pluginSettingNotice{}
	}
	a.deferredNotices[pluginSettingNoticeID(pluginID, key)] = &pluginSettingNotice{pluginID: pluginID, key: key, value: value}
}

func pluginSettingNoticeID(pluginID string, key string) string {
	return pluginID + "\x00" + key
}

// DeliverDeferredPluginSettingNotification runs the plugin callback after apply
// and oplog bookkeeping have released the sync mutation lock.
func (a *LocalSettingApplier) DeliverDeferredPluginSettingNotification(ctx context.Context, pluginID string, key string, value string) {
	normalizedKey := normalizePluginSettingKey(key)
	notice := a.deferredNotices[pluginSettingNoticeID(pluginID, normalizedKey)]
	// The sync engine supplies the original wire value, while the notice holds the cleaned setting.
	if notice == nil || notice.value != setting.PortableSettingIcons(pluginID, key, value) {
		return
	}
	delete(a.deferredNotices, pluginSettingNoticeID(pluginID, normalizedKey))
	dispatchPluginSettingChange(ctx, notice.pluginID, notice.key, notice.value)
}

// ApplyInstalledPlugin replays remote plugin install-list changes without
// writing new local install oplogs.
func (a *LocalSettingApplier) ApplyInstalledPlugin(ctx context.Context, pluginID string, op string, rawValue string) error {
	switch op {
	case cloudsync.OpDelete:
		return uninstallPluginLocal(ctx, pluginID)
	case cloudsync.OpUpsert:
		manifest, ok, err := decodeInstalledPluginManifest(ctx, pluginID, rawValue)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		if !plugin.IsAnySupportedInCurrentOS(manifest.SupportedOS) {
			util.GetLogger().Info(ctx, "skipped plugin sync: unsupported OS")
			return cloudsync.ErrSkippedUnsupportedOS
		}
		if shouldSkipPluginInstall(ctx, manifest) {
			return nil
		}
		return plugin.GetStoreManager().InstallLocal(ctx, manifest)
	default:
		return fmt.Errorf("unknown oplog op: %s", op)
	}
}

// ApplyInstalledTheme replays remote theme install-list changes without writing
// new local install oplogs.
func (a *LocalSettingApplier) ApplyInstalledTheme(ctx context.Context, themeID string, op string, rawValue string) error {
	switch op {
	case cloudsync.OpDelete:
		theme := ui.GetUIManager().GetThemeById(themeID)
		if theme.ThemeId == "" || theme.IsSystem {
			return nil
		}
		return ui.GetStoreManager().UninstallLocal(ctx, theme)
	case cloudsync.OpUpsert:
		id, err := installedThemeID(themeID, rawValue)
		if err != nil {
			return err
		}
		manifest, ok, err := ui.GetStoreManager().ResolveThemeManifest(ctx, id)
		if err != nil {
			return fmt.Errorf("resolve synced theme %s: %w", id, err)
		}
		if !ok {
			util.GetLogger().Info(ctx, "skipped theme sync: manifest missing")
			return nil
		}
		if installed := ui.GetUIManager().GetThemeById(id); installed.ThemeId != "" && !ui.GetUIManager().IsThemeUpgradable(id, manifest.Version) {
			return nil
		}
		return ui.GetStoreManager().InstallManifestLocal(ctx, manifest)
	default:
		return fmt.Errorf("unknown oplog op: %s", op)
	}
}

type syncValue interface {
	Key() string
	IsSyncable() bool
	SetFromString(value string) error
	DeleteLocal() error
}

func findWoxSettingValueByKey(woxSetting *setting.WoxSetting, key string) (syncValue, bool) {
	if woxSetting == nil {
		return nil, false
	}

	v := reflect.ValueOf(woxSetting).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Kind() != reflect.Pointer || field.IsNil() {
			continue
		}
		value, ok := field.Interface().(syncValue)
		if !ok {
			continue
		}
		if value.Key() == key {
			return value, true
		}
	}

	return nil, false
}

func loadStoredString(store *setting.WoxSettingStore, key string) (string, bool) {
	var value string
	if err := store.Get(key, &value); err != nil {
		return "", false
	}
	return value, true
}

func loadStoredStringPlugin(store *setting.PluginSettingStore, key string) (string, bool) {
	var value string
	if err := store.Get(key, &value); err != nil {
		return "", false
	}
	return value, true
}

// decodeInstalledPluginManifest resolves the plugin manifest strictly from the official store catalog.
// Embedded manifests in sync payloads are never trusted as download sources.
func decodeInstalledPluginManifest(ctx context.Context, pluginID string, rawValue string) (plugin.StorePluginManifest, bool, error) {
	if strings.TrimSpace(rawValue) != "" {
		var value cloudsync.InstalledPluginValue
		if err := json.Unmarshal([]byte(rawValue), &value); err != nil {
			return plugin.StorePluginManifest{}, false, err
		}
		if value.ID != "" && !strings.EqualFold(value.ID, pluginID) {
			return plugin.StorePluginManifest{}, false, fmt.Errorf("synced plugin id mismatch: record key %s, payload id %s", pluginID, value.ID)
		}
	}

	return plugin.GetStoreManager().ResolveStorePluginManifest(ctx, pluginID)
}

// installedThemeID reads the store theme id and ignores any legacy theme document.
func installedThemeID(themeID string, rawValue string) (string, error) {
	if strings.TrimSpace(rawValue) == "" {
		return themeID, nil
	}
	var value cloudsync.InstalledThemeValue
	if err := json.Unmarshal([]byte(rawValue), &value); err != nil {
		return "", err
	}
	if value.ID != "" {
		return value.ID, nil
	}
	return themeID, nil
}

// shouldSkipPluginInstall avoids reinstalling the same or newer local plugin
// while still allowing cloud sync to upgrade older installs.
func shouldSkipPluginInstall(ctx context.Context, manifest plugin.StorePluginManifest) bool {
	for _, instance := range plugin.GetPluginManager().GetPluginInstances() {
		if instance.Metadata.Id != manifest.Id {
			continue
		}
		if instance.Metadata.Version == manifest.Version || !plugin.IsVersionUpgradable(instance.Metadata.Version, manifest.Version) {
			return true
		}
		return false
	}
	return false
}

// uninstallPluginLocal removes cloud-synced plugins but leaves settings cleanup
// to separate plugin_setting delete records.
func uninstallPluginLocal(ctx context.Context, pluginID string) error {
	for _, instance := range plugin.GetPluginManager().GetPluginInstances() {
		if instance.Metadata.Id != pluginID {
			continue
		}
		if instance.IsSystemPlugin {
			return nil
		}
		return plugin.GetStoreManager().UninstallLocal(ctx, instance, true)
	}
	return nil
}

func shouldNotifySettingChange(op string, hadPrevious bool, previousValue string, newValue string) bool {
	if op != cloudsync.OpUpsert {
		return false
	}
	if !hadPrevious {
		return true
	}
	return previousValue != newValue
}

func normalizePluginSettingKey(key string) string {
	suffix := "@" + util.GetCurrentPlatform()
	if strings.HasSuffix(key, suffix) {
		return strings.TrimSuffix(key, suffix)
	}
	return key
}

// dispatchPluginSettingChange invokes plugin setting callbacks. Tests replace it.
var dispatchPluginSettingChange = notifyPluginSettingChanged

func notifyPluginSettingChanged(ctx context.Context, pluginID string, key string, value string) {
	instances := plugin.GetPluginManager().GetPluginInstances()
	for _, instance := range instances {
		if instance.Metadata.Id != pluginID {
			continue
		}
		if instance.Setting != nil {
			if allow := instance.Setting.AllowActionInjection; allow != nil && key == allow.Key() {
				allow.Invalidate()
				if launcher := plugin.GetPluginManager().GetUI(); launcher != nil {
					launcher.RefreshQuery(ctx, common.RefreshQueryOptions{PreserveSelectedIndex: true})
				}
			}
		}
		if refresher, ok := instance.API.(interface{ RefreshHotkeys(context.Context) error }); ok {
			if err := refresher.RefreshHotkeys(ctx); err != nil {
				util.GetLogger().Error(ctx, "synced plugin hotkeys unavailable: "+diagnostic.ErrorKind(err))
			}
		}
		for _, callback := range instance.Callbacks().SettingChangeCallbacks {
			callback(ctx, key, value)
		}
		return
	}
}
