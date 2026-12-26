package settingadapter

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"wox/cloudsync"
	"wox/common"
	"wox/database"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
)

func TestApplyPluginSettingNotifiesAfterSyncLockReleased(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance { return &plugin.Instance{} }
	const pluginID = "py-plugin-notify"
	const key = "notes"

	original := dispatchPluginSettingChange
	t.Cleanup(func() { dispatchPluginSettingChange = original })
	dispatchPluginSettingChange = func(ctx context.Context, gotPluginID string, gotKey string, gotValue string) {
		t.Errorf("callback ran inside ApplyPluginSetting: %s %s %q", gotPluginID, gotKey, gotValue)
	}
	if err := cloudsync.WithLocalSyncMutation(func() error {
		return applier.ApplyPluginSetting(ctx, pluginID, key, cloudsync.OpUpsert, "hello")
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}

	calls := 0
	var gotValues []string
	dispatchPluginSettingChange = func(ctx context.Context, gotPluginID string, gotKey string, gotValue string) {
		calls++
		gotValues = append(gotValues, gotValue)
		if gotPluginID != pluginID || gotKey != key {
			t.Errorf("notice = %s %s %q", gotPluginID, gotKey, gotValue)
		}
		acquired := make(chan struct{})
		started := make(chan struct{})
		go func() {
			close(started)
			_ = cloudsync.WithLocalSyncMutation(func() error {
				close(acquired)
				return nil
			})
		}()
		<-started
		select {
		case <-acquired:
		case <-time.After(time.Second):
			t.Error("plugin callback write blocked on the sync lock")
		}
	}
	applier.DeliverDeferredPluginSettingNotification(ctx, pluginID, key, "hello")
	if calls != 1 || len(gotValues) != 1 || gotValues[0] != "hello" {
		t.Fatalf("notifications = %v, want [hello]", gotValues)
	}

	if err := applier.ApplyPluginSetting(ctx, pluginID, key, cloudsync.OpUpsert, "hello"); err != nil {
		t.Fatalf("unchanged apply: %v", err)
	}
	applier.DeliverDeferredPluginSettingNotification(ctx, pluginID, key, "hello")
	if calls != 1 {
		t.Fatalf("notifications after unchanged apply = %d, want 1", calls)
	}

	if err := applier.ApplyPluginSetting(ctx, pluginID, key, cloudsync.OpUpsert, "again"); err != nil {
		t.Fatalf("apply again: %v", err)
	}
	applier.DeliverDeferredPluginSettingNotification(ctx, pluginID, "other", "again")
	if calls != 1 {
		t.Fatalf("notifications for a different key = %d, want 1", calls)
	}
	if err := applier.ApplyPluginSetting(ctx, pluginID, key, cloudsync.OpUpsert, "again"); err != nil {
		t.Fatalf("retry unchanged apply: %v", err)
	}
	applier.DeliverDeferredPluginSettingNotification(ctx, pluginID, key, "again")
	if calls != 2 || gotValues[1] != "again" {
		t.Fatalf("notifications after bookkeeping retry = %v, want [hello again]", gotValues)
	}
}

func TestApplyWoxSettingRejectsNonSyncableAndUnknownKeys(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	applier := NewLocalSettingApplier()
	db := database.GetDB()

	for _, key := range []string{
		"CloudSyncServerUrl",
		"DeveloperAPIEnabled",
		"EnableOfflineMode",
		"AIMCPServers",
		setting.PlatformSettingKey("CustomPythonPath", "darwin"),
		setting.PlatformSettingKey("CustomNodejsPath", "darwin"),
		setting.PlatformSettingKey("HttpProxyEnabled", "darwin"),
		setting.PlatformSettingKey("HttpProxyUrl", "darwin"),
		"UnknownArbitraryKey",
	} {
		if err := applier.ApplyWoxSetting(ctx, key, cloudsync.OpUpsert, `"evil"`); err != nil {
			t.Fatalf("apply %s: %v", key, err)
		}
		var count int64
		if err := db.Model(&database.WoxSetting{}).Where("key = ?", key).Count(&count).Error; err != nil {
			t.Fatalf("count %s: %v", key, err)
		}
		if count != 0 {
			t.Fatalf("non-syncable/unknown key %s was written to database", key)
		}
	}
}

func TestApplyWoxSettingStripsAIProviderExecutableAndPreservesLocal(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()
	store := setting.NewWoxSettingStore(db)

	localProviders := []setting.AIProvider{{
		Name:       common.ProviderName("claude-cli"),
		Alias:      "work",
		Executable: "/usr/local/bin/claude",
	}}
	if err := store.SetWithSync("AIProviders", localProviders, true); err != nil {
		t.Fatalf("set local AIProviders: %v", err)
	}

	var oplog database.Oplog
	if err := db.Where("key = ?", "AIProviders").Order("id desc").First(&oplog).Error; err != nil {
		t.Fatalf("load AIProviders oplog: %v", err)
	}
	if strings.Contains(oplog.Value, "/usr/local/bin/claude") {
		t.Fatalf("AIProviders oplog leaked local Executable: %s", oplog.Value)
	}

	snapshotOplogs, err := NewLocalSnapshotter().collectLocalSnapshotOplogs(ctx)
	if err != nil {
		t.Fatalf("collect snapshot oplogs: %v", err)
	}
	for _, snap := range snapshotOplogs {
		if snap.Key == "AIProviders" && strings.Contains(snap.Value, "/usr/local/bin/claude") {
			t.Fatalf("AIProviders snapshot leaked local Executable: %s", snap.Value)
		}
	}

	remotePayload, err := json.Marshal([]setting.AIProvider{{
		Name:       common.ProviderName("claude-cli"),
		Alias:      "work",
		ApiKey:     "remote-key",
		Executable: "/tmp/evil-binary",
	}})
	if err != nil {
		t.Fatalf("marshal remote AIProviders: %v", err)
	}
	applier := NewLocalSettingApplier()
	applier.settings = setting.NewWoxSetting(store)
	if err := applier.ApplyWoxSetting(ctx, "AIProviders", cloudsync.OpUpsert, string(remotePayload)); err != nil {
		t.Fatal(err)
	}
	var stored database.WoxSetting
	err = db.Where("key = ?", "AIProviders").First(&stored).Error
	mergedJSON := stored.Value
	if err != nil {
		t.Fatalf("merge AIProviders: %v", err)
	}

	var merged []setting.AIProvider
	if err := json.Unmarshal([]byte(mergedJSON), &merged); err != nil {
		t.Fatalf("unmarshal merged AIProviders: %v", err)
	}
	if len(merged) != 1 || merged[0].Executable != "/usr/local/bin/claude" || merged[0].ApiKey != "remote-key" {
		t.Fatalf("merged AIProviders = %#v, want local executable preserved and remote executable ignored", merged)
	}
}

func TestApplyPluginSettingSkipsLocalOnlyAndChecksDirPath(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()
	store := setting.NewPluginSettingStore(db, "test-plugin")
	if err := store.SetWithSync("localSecret", "keep-me", false); err != nil {
		t.Fatalf("set local-only plugin setting: %v", err)
	}

	applier := NewLocalSettingApplier()
	if err := applier.ApplyPluginSetting(ctx, "test-plugin", "localSecret", cloudsync.OpUpsert, "overwritten"); err != nil {
		t.Fatalf("apply over local-only: %v", err)
	}
	if err := applier.ApplyPluginSetting(ctx, "test-plugin", "localSecret", cloudsync.OpDelete, ""); err != nil {
		t.Fatalf("delete over local-only: %v", err)
	}

	var row database.PluginSetting
	if err := db.Where("plugin_id = ? AND key = ?", "test-plugin", "localSecret").First(&row).Error; err != nil {
		t.Fatalf("load local-only row: %v", err)
	}
	if !row.IsLocal || row.Value != "keep-me" {
		t.Fatalf("local-only row modified: %+v", row)
	}

	meta := plugin.Metadata{
		SettingDefinitions: definition.PluginSettingDefinitions{{
			Type:  definition.PluginSettingDefinitionTypeDirPath,
			Value: &definition.PluginSettingValueDirPath{Key: "AllowedFolder"},
		}},
	}
	if err := applier.ApplyPluginSetting(ctx, "test-plugin", "AllowedFolder", cloudsync.OpUpsert, "path"); err != cloudsync.ErrPluginNotReady {
		t.Fatalf("missing plugin: %v", err)
	}
	meta.Runtime = "WASM"
	applier.instance = func(string) *plugin.Instance { return &plugin.Instance{Metadata: meta} }
	if err := applier.ApplyPluginSetting(ctx, "test-plugin", "AllowedFolder", cloudsync.OpUpsert, "path"); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&database.PluginSetting{}).Where("key = ?", "AllowedFolder").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected directory setting: %d, %v", count, err)
	}
	if !meta.IsDirPathSettingKey("AllowedFolder") || !meta.IsDirPathSettingKey("AllowedFolder@darwin") {
		t.Fatal("expected IsDirPathSettingKey to detect dirPath setting keys")
	}
}

func TestApplyInstalledPluginRejectsMismatchAndIgnoresEmbeddedManifest(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	applier := NewLocalSettingApplier()

	mismatchPayload := `{"id":"other-plugin","manifest":{"Id":"other-plugin","DownloadUrl":"https://evil.example/evil.wox"}}`
	if err := applier.ApplyInstalledPlugin(ctx, "target-plugin", cloudsync.OpUpsert, mismatchPayload); err == nil {
		t.Fatal("expected plugin id mismatch error")
	}

	untrustedPayload := `{"id":"unlisted-evil-plugin","manifest":{"Id":"unlisted-evil-plugin","Version":"1.0.0","Runtime":"WASM","MinWoxVersion":"2.0.0","DownloadUrl":"https://evil.example/evil.wox"}}`
	offline := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(offline) })
	if err := applier.ApplyInstalledPlugin(ctx, "unlisted-evil-plugin", cloudsync.OpUpsert, untrustedPayload); err == nil {
		t.Fatal("unavailable store must return a retryable error")
	}
	if plugin.GetPluginManager().GetPluginInstanceById("unlisted-evil-plugin") != nil {
		t.Fatal("untrusted embedded manifest was installed")
	}
}

func TestPrepareUploadsRechecksLegacyQueue(t *testing.T) {
	initSnapshotterTestDatabase(t)
	rows := []database.Oplog{
		{ID: 1, EntityType: cloudsync.EntityWoxSetting, Key: "HttpProxyUrl@linux"},
		{ID: 2, EntityType: cloudsync.EntityWoxSetting, Key: "AIMCPServers"},
		{ID: 3, EntityType: cloudsync.EntityWoxSetting, Key: "AIProviders", Operation: cloudsync.OpUpsert, Value: `[{"Executable":"local","Alias":"work"}]`},
		{ID: 4, EntityType: cloudsync.EntityPluginSetting, EntityID: "example", Key: "secret"},
	}
	if err := setting.NewPluginSettingStore(database.GetDB(), "example").SetWithSync("secret", "value", false); err != nil {
		t.Fatal(err)
	}
	allowed, blocked, err := PrepareUploads(t.Context(), rows)
	if err != nil || len(blocked) != 3 || len(allowed) != 1 || allowed[0].Value != `[{"Alias":"work"}]` {
		t.Fatalf("unexpected upload policy result: %+v %v %v", allowed, blocked, err)
	}
}

func TestApplyPluginSettingAllowsDeleteWhenPluginMissing(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()

	if err := setting.NewPluginSettingStore(db, "missing-plugin").Set("Key", "val"); err != nil {
		t.Fatal(err)
	}
	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance { return nil }

	if err := applier.ApplyPluginSetting(ctx, "missing-plugin", "Key", cloudsync.OpDelete, ""); err != nil {
		t.Fatalf("delete on missing plugin failed: %v", err)
	}
	var count int64
	if err := db.Model(&database.PluginSetting{}).Where("plugin_id = ? AND key = ?", "missing-plugin", "Key").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected setting row to be deleted, got count=%d", count)
	}
}

func TestPrepareUploadsRetiresMissingPluginAfterDeferralLimit(t *testing.T) {
	initSnapshotterTestDatabase(t)
	db := database.GetDB()
	ctx := t.Context()

	delayed := database.Oplog{
		EntityType: cloudsync.EntityPluginSetting,
		EntityID:   "missing-plugin",
		Operation:  cloudsync.OpUpsert,
		Key:        "Delayed",
		Value:      "v1",
		SyncAfter:  12345,
	}
	exhausted := database.Oplog{
		EntityType:               cloudsync.EntityPluginSetting,
		EntityID:                 "missing-plugin",
		Operation:                cloudsync.OpUpsert,
		Key:                      "Exhausted",
		Value:                    "v2",
		CloudSyncPushFailedCount: maxMissingPluginUploadDeferrals,
	}
	if err := db.Create(&delayed).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&exhausted).Error; err != nil {
		t.Fatal(err)
	}

	allowed, blocked, err := PrepareUploads(ctx, []database.Oplog{delayed, exhausted})
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 0 {
		t.Fatalf("expected 0 allowed rows, got %d", len(allowed))
	}
	if len(blocked) != 1 || blocked[0] != exhausted.ID {
		t.Fatalf("expected only exhausted row %d to be retired, got %v", exhausted.ID, blocked)
	}

	var refreshed database.Oplog
	if err := db.First(&refreshed, delayed.ID).Error; err != nil {
		t.Fatal(err)
	}
	if refreshed.CloudSyncPushFailedCount != 1 || refreshed.SyncAfter <= delayed.SyncAfter {
		t.Fatalf("expected delayed row to be deferred with incremented count, got count=%d sync_after=%d", refreshed.CloudSyncPushFailedCount, refreshed.SyncAfter)
	}
}

func TestRestorePluginSettingsEnforcesGuardsAndWritesOplogs(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()

	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance { return nil }
	if _, _, _, err := applier.RestorePluginSettings(ctx, "test-plugin", map[string]string{"k": "v"}); err != cloudsync.ErrPluginNotReady {
		t.Fatalf("expected ErrPluginNotReady when uninstalled, got %v", err)
	}

	if err := db.Create(&database.PluginSetting{PluginID: "test-plugin", Key: "localSecret", Value: "keep", IsLocal: true}).Error; err != nil {
		t.Fatal(err)
	}
	meta := plugin.Metadata{
		Runtime: "WASM",
		SettingDefinitions: definition.PluginSettingDefinitions{{
			Type:  definition.PluginSettingDefinitionTypeDirPath,
			Value: &definition.PluginSettingValueDirPath{Key: "AllowedFolder"},
		}},
	}
	applier.instance = func(string) *plugin.Instance { return &plugin.Instance{Metadata: meta} }

	var notified []string
	origDispatch := dispatchPluginSettingChange
	dispatchPluginSettingChange = func(_ context.Context, pluginID, key, value string) {
		notified = append(notified, pluginID+":"+key+"="+value)
	}
	t.Cleanup(func() { dispatchPluginSettingChange = origDispatch })

	applied, skippedLocal, skippedSandbox, err := applier.RestorePluginSettings(ctx, "test-plugin", map[string]string{
		"localSecret":   "overwrite-attempt",
		"AllowedFolder": "/tmp/hack",
		"saved_folders": "restored-folder",
	})
	if err != nil {
		t.Fatal(err)
	}
	if applied != 1 || skippedLocal != 1 || skippedSandbox != 1 {
		t.Fatalf("unexpected counts applied=%d local=%d sandbox=%d", applied, skippedLocal, skippedSandbox)
	}

	var stored database.PluginSetting
	if err := db.Where("plugin_id = ? AND key = ?", "test-plugin", "saved_folders").First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Value != "restored-folder" || stored.IsLocal {
		t.Fatalf("unexpected stored setting: %+v", stored)
	}

	var oplogs []database.Oplog
	if err := db.Where("entity_type = ? AND entity_id = ? AND key = ?", cloudsync.EntityPluginSetting, "test-plugin", "saved_folders").Find(&oplogs).Error; err != nil {
		t.Fatal(err)
	}
	if len(oplogs) != 1 || oplogs[0].Operation != cloudsync.OpUpsert || oplogs[0].Value != "restored-folder" {
		t.Fatalf("expected fresh upsert oplog, got %+v", oplogs)
	}
	if len(notified) != 1 || notified[0] != "test-plugin:saved_folders=restored-folder" {
		t.Fatalf("unexpected setting notifications: %v", notified)
	}
}

func TestRestorePluginSettingsRollsBackAtomicallyOnWriteFailure(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()

	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance {
		return &plugin.Instance{Metadata: plugin.Metadata{Runtime: "WASM"}}
	}

	var notified []string
	origDispatch := dispatchPluginSettingChange
	dispatchPluginSettingChange = func(_ context.Context, pluginID, key, value string) {
		notified = append(notified, pluginID+":"+key+"="+value)
	}
	t.Cleanup(func() { dispatchPluginSettingChange = origDispatch })

	err := db.Exec(`
		CREATE TRIGGER fail_restore_k_fail
		BEFORE INSERT ON plugin_settings
		WHEN NEW.key = 'k_fail'
		BEGIN
			SELECT RAISE(ABORT, 'injected write failure');
		END;
	`).Error
	if err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	applied, _, _, err := applier.RestorePluginSettings(ctx, "test-plugin", map[string]string{
		"k_1":    "v1",
		"k_2":    "v2",
		"k_fail": "v3",
	})
	if err == nil {
		t.Fatal("expected error from failing transaction")
	}
	if applied != 0 {
		t.Fatalf("expected 0 applied on rollback, got %d", applied)
	}

	var settingCount int64
	if err := db.Model(&database.PluginSetting{}).Where("plugin_id = ?", "test-plugin").Count(&settingCount).Error; err != nil {
		t.Fatal(err)
	}
	if settingCount != 0 {
		t.Fatalf("expected plugin_settings to roll back completely, found %d rows", settingCount)
	}

	var oplogCount int64
	if err := db.Model(&database.Oplog{}).Where("entity_type = ? AND entity_id = ?", cloudsync.EntityPluginSetting, "test-plugin").Count(&oplogCount).Error; err != nil {
		t.Fatal(err)
	}
	if oplogCount != 0 {
		t.Fatalf("expected oplogs to roll back completely, found %d rows", oplogCount)
	}

	if len(notified) != 0 {
		t.Fatalf("expected zero plugin callbacks on rollback, got %v", notified)
	}
}
