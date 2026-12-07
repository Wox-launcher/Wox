package settingadapter

import (
	"context"
	"path/filepath"
	"runtime/debug"
	"slices"
	"testing"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"
	"wox/util"
)

func TestCollectLocalSnapshotOplogsKeepsOnlyCommonAndCurrentPlatformSettings(t *testing.T) {
	ctx := context.Background()
	initSnapshotterTestDatabase(t)

	currentPlatform := util.GetCurrentPlatform()
	otherPlatform := snapshotterTestOtherPlatform()
	db := database.GetDB()
	backgroundKey := cloudsync.PluginBackgroundSettingPrefix + "fixture"
	scheduledKey := cloudsync.PluginScheduledSettingPrefix + "fixture"
	networkKey := setting.PluginNetworkPermissionPrefix + "fixture"
	runtimeTriggerKey := setting.PluginRuntimeTriggerKeywordsPrefix + "fixture"
	rows := []database.WoxSetting{
		{Key: backgroundKey, Value: "true"},
		{Key: scheduledKey, Value: "false"},
		{Key: networkKey, Value: "local"},
		{Key: runtimeTriggerKey, Value: "local"},
		{Key: "ThemeId", Value: "dark"},
		{Key: setting.PlatformSettingKey("MainHotkey", currentPlatform), Value: "current-hotkey"},
		{Key: setting.PlatformSettingKey("MainHotkey", otherPlatform), Value: "other-hotkey"},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("create wox settings: %v", err)
	}

	pluginRows := []database.PluginSetting{
		{PluginID: "browser", Key: "defaultBrowser", Value: "system"},
		{PluginID: "browser", Key: setting.PlatformSettingKey("defaultBrowser", currentPlatform), Value: "current-browser"},
		{PluginID: "browser", Key: setting.PlatformSettingKey("defaultBrowser", otherPlatform), Value: "other-browser"},
	}
	if err := db.Create(&pluginRows).Error; err != nil {
		t.Fatalf("create plugin settings: %v", err)
	}

	oplogs, err := NewLocalSnapshotter().collectLocalSnapshotOplogs(ctx)
	if err != nil {
		t.Fatalf("collect snapshot oplogs: %v", err)
	}

	woxKeys := snapshotterTestOplogKeys(oplogs, cloudsync.EntityWoxSetting, "")
	if !slices.Contains(woxKeys, backgroundKey) || !slices.Contains(woxKeys, scheduledKey) {
		t.Fatal("snapshot omitted a plugin process permission")
	}
	applier := NewLocalSettingApplier()
	if err := applier.ApplyWoxSetting(ctx, scheduledKey, cloudsync.OpUpsert, "true"); err != nil {
		t.Fatal(err)
	}
	if err := applier.ApplyWoxSetting(ctx, backgroundKey, cloudsync.OpDelete, ""); err != nil {
		t.Fatal(err)
	}
	store := setting.NewWoxSettingStore(db)
	var allowed bool
	if err := store.Get(scheduledKey, &allowed); err != nil || !allowed {
		t.Fatalf("scheduled permission = %v, %v", allowed, err)
	}
	if err := store.Get(backgroundKey, &allowed); err == nil {
		t.Fatal("remote delete left the background permission in the store")
	}
	if slices.Contains(woxKeys, runtimeTriggerKey) {
		t.Fatal("snapshot exported local runtime trigger keywords")
	}
	if slices.Contains(woxKeys, networkKey) {
		t.Fatal("snapshot exported local network permission")
	}
	for _, key := range []string{networkKey, runtimeTriggerKey} {
		for _, op := range []string{cloudsync.OpUpsert, cloudsync.OpDelete} {
			if err := NewLocalSettingApplier().ApplyWoxSetting(ctx, key, op, "remote"); err != nil {
				t.Fatal(err)
			}
			var stored database.WoxSetting
			if err := db.Where("key = ?", key).First(&stored).Error; err != nil || stored.Value != "local" {
				t.Fatalf("remote %s changed local key %s: %v, %v", op, key, stored, err)
			}
		}
	}
	if !slices.Contains(woxKeys, "ThemeId") {
		t.Fatalf("wox keys = %#v, want ThemeId", woxKeys)
	}
	if !slices.Contains(woxKeys, setting.PlatformSettingKey("MainHotkey", currentPlatform)) {
		t.Fatalf("wox keys = %#v, want current platform hotkey", woxKeys)
	}
	if slices.Contains(woxKeys, setting.PlatformSettingKey("MainHotkey", otherPlatform)) {
		t.Fatalf("wox keys = %#v, must not include other platform hotkey", woxKeys)
	}

	pluginKeys := snapshotterTestOplogKeys(oplogs, cloudsync.EntityPluginSetting, "browser")
	if !slices.Contains(pluginKeys, "defaultBrowser") {
		t.Fatalf("plugin keys = %#v, want defaultBrowser", pluginKeys)
	}
	if !slices.Contains(pluginKeys, setting.PlatformSettingKey("defaultBrowser", currentPlatform)) {
		t.Fatalf("plugin keys = %#v, want current platform browser", pluginKeys)
	}
	if slices.Contains(pluginKeys, setting.PlatformSettingKey("defaultBrowser", otherPlatform)) {
		t.Fatalf("plugin keys = %#v, must not include other platform browser", pluginKeys)
	}
}

func initSnapshotterTestDatabase(t *testing.T) {
	t.Helper()
	t.Setenv(util.TestWoxDataDirEnv, filepath.Join(t.TempDir(), "wox"))
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(t.TempDir(), "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init location: %v", err)
	}
	if err := database.Init(context.Background()); err != nil {
		t.Fatalf("init database: %v", err)
	}
	sqlDB, err := database.GetDB().DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = util.GetLogger().CloseFile()
	})
}

func snapshotterTestOplogKeys(oplogs []database.Oplog, entityType string, entityID string) []string {
	keys := []string{}
	for _, oplog := range oplogs {
		if oplog.EntityType != entityType {
			continue
		}
		if entityID != "" && oplog.EntityID != entityID {
			continue
		}
		keys = append(keys, oplog.Key)
	}
	return keys
}

func snapshotterTestOtherPlatform() string {
	switch util.GetCurrentPlatform() {
	case util.PlatformWindows:
		return util.PlatformMacOS
	case util.PlatformMacOS:
		return util.PlatformWindows
	default:
		return util.PlatformMacOS
	}
}
