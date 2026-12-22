package cloudsync

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
	"wox/database"

	"github.com/stretchr/testify/require"
)

type pluginBackupTestClient struct {
	*testCloudSyncClient
	pluginSnapshotResp *CloudSyncPullResponse
	pluginSnapshotErr  error
	snapshotCalls      int
	backupGetResp      *CloudSyncPluginBackupGetResponse
	backupGetErr       error
	pushedRequests     []CloudSyncPushRequest
}

func (c *pluginBackupTestClient) PluginSnapshot(_ context.Context, _ CloudSyncPluginSnapshotRequest) (*CloudSyncPullResponse, error) {
	c.snapshotCalls++
	if c.pluginSnapshotErr != nil {
		return nil, c.pluginSnapshotErr
	}
	if c.pluginSnapshotResp != nil {
		return c.pluginSnapshotResp, nil
	}
	return &CloudSyncPullResponse{}, nil
}

func (c *pluginBackupTestClient) ListPluginBackups(_ context.Context, _ CloudSyncPluginBackupListRequest) (*CloudSyncPluginBackupListResponse, error) {
	return &CloudSyncPluginBackupListResponse{}, nil
}

func (c *pluginBackupTestClient) GetPluginBackup(_ context.Context, _ CloudSyncPluginBackupGetRequest) (*CloudSyncPluginBackupGetResponse, error) {
	if c.backupGetErr != nil {
		return nil, c.backupGetErr
	}
	return c.backupGetResp, nil
}

func (c *pluginBackupTestClient) DeletePluginBackup(_ context.Context, _ CloudSyncPluginBackupDeleteRequest) (*CloudSyncPluginBackupDeleteResponse, error) {
	return &CloudSyncPluginBackupDeleteResponse{OK: true, Deleted: true}, nil
}

func (c *pluginBackupTestClient) Push(ctx context.Context, req CloudSyncPushRequest) (*CloudSyncPushResponse, error) {
	c.pushedRequests = append(c.pushedRequests, req)
	return c.testCloudSyncClient.Push(ctx, req)
}

type pluginBackupTestApplier struct {
	*testCloudSyncApplier
	restoredPluginID string
	restoredSettings map[string]string
	restoreErr       error
}

func (a *pluginBackupTestApplier) RestorePluginSettings(_ context.Context, pluginID string, settings map[string]string) (int, int, int, error) {
	if a.restoreErr != nil {
		return 0, 0, 0, a.restoreErr
	}
	a.restoredPluginID = pluginID
	a.restoredSettings = settings
	return len(settings), 0, 0, nil
}

func TestRetryPendingParksPluginNotReadyForeverAndReplaysOnInstall(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &testCloudSyncApplier{err: ErrPluginNotReady}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	_, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Bootstrapped = true
	})
	require.NoError(t, err)

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	cOld, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "E201DC19-34FB-4AD8-8829-BFB2B2EB25D0", Key: "btc_addresses", Operation: OpUpsert, Timestamp: 100, Value: "old"}, RecordAuthenticated)
	require.NoError(t, err)
	cNew, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "E201DC19-34FB-4AD8-8829-BFB2B2EB25D0", Key: "btc_addresses", Operation: OpUpsert, Timestamp: 200, Value: "new"}, RecordAuthenticated)
	require.NoError(t, err)

	// Pull old then newer while plugin is not installed: deduplicates to 1 parked row and never retires.
	client.pullResponses = []*CloudSyncPullResponse{
		{
			NextCursor: "c1",
			Records: []CloudSyncRecord{
				{EntityType: EntityPluginSetting, PluginID: cOld.PluginID, Key: cOld.Key, Op: OpUpsert, ClientTs: 100, Value: cOld.Value},
				{EntityType: EntityPluginSetting, PluginID: cNew.PluginID, Key: cNew.Key, Op: OpUpsert, ClientTs: 200, Value: cNew.Value},
			},
		},
	}
	manager.Pull(ctx, "startup")

	var rows []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, "e201dc19-34fb-4ad8-8829-bfb2b2eb25d0", rows[0].PluginID)
	require.Equal(t, string(CloudSyncRetryReasonPluginNotReady), rows[0].Reason)

	// Even after 15 periodic retryPending runs, parked row is still preserved.
	for i := 0; i < 15; i++ {
		require.NoError(t, manager.retryPending(ctx))
	}
	require.NoError(t, database.GetDB().Find(&rows).Error)
	require.Len(t, rows, 1)

	// Plugin gets installed: SyncInstalledPlugin replays immediately.
	applier.err = nil
	applied, err := manager.SyncInstalledPlugin(ctx, "e201dc19-34fb-4ad8-8829-bfb2b2eb25d0")
	require.NoError(t, err)
	require.Equal(t, 1, applied)
	require.Equal(t, "new", applier.plugins["E201DC19-34FB-4AD8-8829-BFB2B2EB25D0:btc_addresses"])

	require.NoError(t, database.GetDB().Find(&rows).Error)
	require.Empty(t, rows)
}

func TestSyncInstalledPluginCloudFallbackAnd404(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &testCloudSyncApplier{}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	_, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Bootstrapped = true
	})
	require.NoError(t, err)

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	// Older server returning 404 degrades gracefully without error.
	client.pluginSnapshotErr = &CloudSyncRequestError{StatusCode: http.StatusNotFound, Code: "not_found"}
	applied, err := manager.SyncInstalledPlugin(ctx, "crypto-portfolio")
	require.NoError(t, err)
	require.Equal(t, 0, applied)

	// Newer server returns targeted plugin snapshot.
	change, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "crypto-portfolio", Key: "min_value", Operation: OpUpsert, Timestamp: 300, Value: "10"}, RecordAuthenticated)
	require.NoError(t, err)
	client.pluginSnapshotErr = nil
	client.pluginSnapshotResp = &CloudSyncPullResponse{
		Records: []CloudSyncRecord{
			{EntityType: EntityPluginSetting, PluginID: "crypto-portfolio", Key: "min_value", Op: OpUpsert, ClientTs: 300, Value: change.Value},
		},
	}
	applied, err = manager.SyncInstalledPlugin(ctx, "crypto-portfolio")
	require.NoError(t, err)
	require.Equal(t, 1, applied)
	require.Equal(t, "10", applier.plugins["crypto-portfolio:min_value"])
}

func TestRestorePluginBackupAuthenticatesAndWritesFreshOplogs(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &pluginBackupTestApplier{testCloudSyncApplier: &testCloudSyncApplier{}}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	c1, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "crypto-portfolio", Key: "btc_addresses", Operation: OpUpsert, Timestamp: 100, Value: "bc1q..."}, RecordAuthenticated)
	require.NoError(t, err)
	c2, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "crypto-portfolio", Key: "min_value", Operation: OpUpsert, Timestamp: 100, Value: "5"}, RecordAuthenticated)
	require.NoError(t, err)

	// Rejects a response whose Backup.PluginID does not match the requested pluginID before decrypting.
	otherPluginChange, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "other-plugin", Key: "secret", Operation: OpUpsert, Timestamp: 100, Value: "other"}, RecordAuthenticated)
	require.NoError(t, err)
	client.backupGetResp = &CloudSyncPluginBackupGetResponse{
		Backup: CloudSyncPluginBackupSummary{PluginID: "other-plugin", KeyVersion: 1, RecordFormat: RecordAuthenticated, RecordCount: 1, UpdatedAt: 999},
		Records: []CloudSyncRecord{
			{EntityType: EntityPluginSetting, PluginID: "other-plugin", Key: "secret", Op: OpUpsert, ClientTs: 100, Value: otherPluginChange.Value},
		},
	}
	_, err = manager.RestorePluginBackup(ctx, "crypto-portfolio")
	require.Error(t, err)
	require.Empty(t, applier.restoredSettings)

	// Tamper with c2's ClientTs so AES-GCM AAD verification must fail BEFORE any local write.
	client.backupGetResp = &CloudSyncPluginBackupGetResponse{
		Backup: CloudSyncPluginBackupSummary{PluginID: "crypto-portfolio", KeyVersion: 1, RecordFormat: RecordAuthenticated, RecordCount: 2, UpdatedAt: 999},
		Records: []CloudSyncRecord{
			{EntityType: EntityPluginSetting, PluginID: "crypto-portfolio", Key: "btc_addresses", Op: OpUpsert, ClientTs: 100, Value: c1.Value},
			{EntityType: EntityPluginSetting, PluginID: "crypto-portfolio", Key: "min_value", Op: OpUpsert, ClientTs: 999, Value: c2.Value},
		},
	}
	_, err = manager.RestorePluginBackup(ctx, "crypto-portfolio")
	require.Error(t, err)
	require.Empty(t, applier.restoredSettings)

	// Fix ClientTs and verify clean restore + push.
	client.backupGetResp.Records[1].ClientTs = 100
	res, err := manager.RestorePluginBackup(ctx, "crypto-portfolio")
	require.NoError(t, err)
	require.Equal(t, 2, res.Applied)
	require.Equal(t, map[string]string{"btc_addresses": "bc1q...", "min_value": "5"}, applier.restoredSettings)
}

type autoInstallApplier struct {
	*testCloudSyncApplier
	installed map[string]bool
}

func (a *autoInstallApplier) ApplyPluginSetting(ctx context.Context, pluginID, key string, op string, value string) error {
	if !a.installed[pluginID] {
		return ErrPluginNotReady
	}
	return a.testCloudSyncApplier.ApplyPluginSetting(ctx, pluginID, key, op, value)
}

func (a *autoInstallApplier) ApplyInstalledPlugin(_ context.Context, pluginID string, op string, _ string) error {
	if op == OpUpsert {
		a.installed[pluginID] = true
	} else if op == OpDelete {
		delete(a.installed, pluginID)
	}
	return nil
}

func TestAutoInstallDuringPullReplaysParkedPluginSettings(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &autoInstallApplier{
		testCloudSyncApplier: &testCloudSyncApplier{},
		installed:            map[string]bool{},
	}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	_, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Bootstrapped = true
	})
	require.NoError(t, err)

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	settingChange, err := manager.oplogToChange(ctx, database.Oplog{
		EntityType: EntityPluginSetting,
		EntityID:   "store-plugin-1",
		Key:        "api_token",
		Operation:  OpUpsert,
		Timestamp:  100,
		Value:      "secret-xyz",
	}, RecordAuthenticated)
	require.NoError(t, err)

	installChange, err := manager.oplogToChange(ctx, database.Oplog{
		EntityType: EntityInstalledPlugin,
		Key:        "store-plugin-1",
		Operation:  OpUpsert,
		Timestamp:  200,
		Value:      `{"id":"store-plugin-1"}`,
	}, RecordAuthenticated)
	require.NoError(t, err)

	// Pull #1 delivers plugin_setting before plugin is installed -> parked in cloud_sync_retries.
	client.pullResponses = []*CloudSyncPullResponse{
		{
			NextCursor: "c1",
			Records: []CloudSyncRecord{
				{EntityType: EntityPluginSetting, PluginID: "store-plugin-1", Key: "api_token", Op: OpUpsert, ClientTs: 100, Value: settingChange.Value},
			},
		},
	}
	manager.Pull(ctx, "startup")
	require.Empty(t, applier.plugins)

	var parked []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Find(&parked).Error)
	require.Len(t, parked, 1)
	require.Equal(t, "store-plugin-1", parked[0].PluginID)
	require.Equal(t, "api_token", parked[0].RecordKey)
	require.Equal(t, string(CloudSyncRetryReasonPluginNotReady), parked[0].Reason)

	// Pull #2 delivers EntityInstalledPlugin (auto-install): parked settings must replay immediately in the same Pull.
	client.pullResponses = []*CloudSyncPullResponse{
		{
			NextCursor: "c2",
			Records: []CloudSyncRecord{
				{EntityType: EntityInstalledPlugin, Key: "store-plugin-1", Op: OpUpsert, ClientTs: 200, Value: installChange.Value},
			},
		},
	}
	manager.Pull(ctx, "startup")
	require.True(t, applier.installed["store-plugin-1"], "expected EntityInstalledPlugin to mark plugin installed")
	require.Equal(t, "secret-xyz", applier.plugins["store-plugin-1:api_token"])

	require.NoError(t, database.GetDB().Find(&parked).Error)
	require.Empty(t, parked)
}

func TestAutoInstallReArmsParkedRetriesWhenSamePageHalts(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &autoInstallApplier{
		testCloudSyncApplier: &testCloudSyncApplier{},
		installed:            map[string]bool{},
	}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	_, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Bootstrapped = true
	})
	require.NoError(t, err)

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	settingChange, err := manager.oplogToChange(ctx, database.Oplog{
		EntityType: EntityPluginSetting,
		EntityID:   "store-plugin-2",
		Key:        "api_token",
		Operation:  OpUpsert,
		Timestamp:  100,
		Value:      "secret-rearm",
	}, RecordAuthenticated)
	require.NoError(t, err)

	installChange, err := manager.oplogToChange(ctx, database.Oplog{
		EntityType: EntityInstalledPlugin,
		Key:        "store-plugin-2",
		Operation:  OpUpsert,
		Timestamp:  200,
		Value:      `{"id":"store-plugin-2"}`,
	}, RecordAuthenticated)
	require.NoError(t, err)

	badWoxChange, err := manager.oplogToChange(ctx, database.Oplog{
		EntityType: EntityWoxSetting,
		Key:        "ThemeId",
		Operation:  OpUpsert,
		Timestamp:  300,
		Value:      "dark",
	}, RecordAuthenticated)
	require.NoError(t, err)

	// Pull #1 parks setting for uninstalled plugin -> attempts becomes 1 after initial retryPending pass.
	client.pullResponses = []*CloudSyncPullResponse{
		{
			NextCursor: "c1",
			Records: []CloudSyncRecord{
				{EntityType: EntityPluginSetting, PluginID: "store-plugin-2", Key: "api_token", Op: OpUpsert, ClientTs: 100, Value: settingChange.Value},
			},
		},
	}
	manager.Pull(ctx, "startup")

	var parked []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Find(&parked).Error)
	require.Len(t, parked, 1)
	require.Equal(t, uint(1), parked[0].Attempts)

	// Pull #2 installs store-plugin-2, then hits haltErr on a tampered later record (ClientTs mismatch -> AAD error).
	// Immediate post-loop replay is skipped due to haltErr, but parked row must be re-armed to attempts=0.
	client.pullResponses = []*CloudSyncPullResponse{
		{
			NextCursor: "c2",
			Records: []CloudSyncRecord{
				{EntityType: EntityInstalledPlugin, Key: "store-plugin-2", Op: OpUpsert, ClientTs: 200, Value: installChange.Value},
				{EntityType: EntityWoxSetting, Key: "ThemeId", Op: OpUpsert, ClientTs: 999, Value: badWoxChange.Value},
			},
		},
	}
	manager.Pull(ctx, "startup")
	require.True(t, applier.installed["store-plugin-2"])
	require.Empty(t, applier.plugins["store-plugin-2:api_token"])

	require.NoError(t, database.GetDB().Find(&parked).Error)
	require.Len(t, parked, 1)
	require.Equal(t, uint(0), parked[0].Attempts)

	// Once backoff elapses, next normal Pull replays the re-armed setting via retryPending!
	_, err = UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.BackoffUntil = 0
	})
	require.NoError(t, err)
	client.pullResponses = []*CloudSyncPullResponse{{NextCursor: "c2"}}
	manager.Pull(ctx, "startup")

	require.Equal(t, "secret-rearm", applier.plugins["store-plugin-2:api_token"])
	require.NoError(t, database.GetDB().Find(&parked).Error)
	require.Empty(t, parked)
}

// The fallback reloads plugins after it has finished applying and persisting the retry.
type pluginReloadSignal chan struct{}

func (pluginReloadSignal) ReloadSetting(context.Context)          {}
func (pluginReloadSignal) ReloadSettingThemes(context.Context)    {}
func (s pluginReloadSignal) ReloadSettingPlugins(context.Context) { close(s) }

func TestSyncInstalledPluginLockTimeoutReturnsPromptlyAndSchedulesAsyncFallback(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &testCloudSyncApplier{}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	_, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Bootstrapped = true
	})
	require.NoError(t, err)

	change, err := (&CloudSyncManager{crypto: crypto}).oplogToChange(ctx, database.Oplog{
		EntityType: EntityPluginSetting,
		EntityID:   "async-plugin",
		Key:        "token",
		Operation:  OpUpsert,
		Timestamp:  100,
		Value:      "async-val",
	}, RecordAuthenticated)
	require.NoError(t, err)
	client.pluginSnapshotResp = &CloudSyncPullResponse{
		Records: []CloudSyncRecord{
			{EntityType: EntityPluginSetting, PluginID: "async-plugin", Key: "token", Op: OpUpsert, ClientTs: 100, Value: change.Value},
		},
	}

	reloaded := make(pluginReloadSignal)
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:          client,
		SettingReloader: reloaded,
		Applier:         applier,
		Crypto:          crypto,
		RecordFormat:    func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus:  func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:      NewDefaultOplogStore(),
		DeviceProvider:  testCloudSyncDeviceProvider{"dev-1"},
	})

	// Seed a parked retry (attempts = 1) and verify rearmPluginRetries succeeds even with a cancelled context.
	cancelledCtx, cancelOuter := context.WithCancel(ctx)
	cancelOuter()
	require.NoError(t, saveRetries(ctx, []cloudSyncRetryItem{{
		Record: CloudSyncRecord{EntityType: EntityPluginSetting, PluginID: "async-plugin", Key: "token", Op: OpUpsert, ClientTs: 100, Value: change.Value},
		Reason: CloudSyncRetryReasonPluginNotReady,
	}}))
	require.NoError(t, database.GetDB().Model(&database.CloudSyncRetry{}).Where("plugin_id = ?", "async-plugin").Update("attempts", 1).Error)

	// Hold pullMu to simulate a long-running background sync; SyncInstalledPlugin must return within ~100ms.
	manager.pullMu.Lock()
	syncCtx, cancelSync := context.WithTimeout(ctx, 80*time.Millisecond)
	defer cancelSync()
	start := time.Now()
	_, lockErr := manager.SyncInstalledPlugin(syncCtx, "async-plugin")
	elapsed := time.Since(start)
	require.Error(t, lockErr)
	require.Less(t, elapsed, time.Second)

	// Even before pullMu is released, parked retry was re-armed to attempts=0.
	var row database.CloudSyncRetry
	require.NoError(t, database.GetDB().Where("plugin_id = ?", "async-plugin").First(&row).Error)
	require.Equal(t, uint(0), row.Attempts)

	// Verify rearmPluginRetries works directly under an already-cancelled context.
	require.NoError(t, database.GetDB().Model(&database.CloudSyncRetry{}).Where("plugin_id = ?", "async-plugin").Update("attempts", 1).Error)
	require.NoError(t, rearmPluginRetries(cancelledCtx, "async-plugin"))
	require.NoError(t, database.GetDB().Where("plugin_id = ?", "async-plugin").First(&row).Error)
	require.Equal(t, uint(0), row.Attempts)

	// Releasing pullMu allows the async fallback goroutine to replay the parked setting.
	manager.pullMu.Unlock()
	select {
	case <-reloaded:
		require.Equal(t, "async-val", applier.plugins["async-plugin:token"])
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the async fallback to reload plugin settings")
	}
}

func TestRestorePluginBackupPreservesMixedCaseRecordAAD(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &pluginBackupTestApplier{testCloudSyncApplier: &testCloudSyncApplier{}}
	client := &pluginBackupTestClient{testCloudSyncClient: &testCloudSyncClient{}}

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        applier,
		Crypto:         crypto,
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		LocalKeyStatus: func(context.Context) CloudSyncKeyStatus { return CloudSyncKeyStatus{Available: true, Version: 1} },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"dev-1"},
	})

	cUpper, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "ABC-123", Key: "setting_a", Operation: OpUpsert, Timestamp: 100, Value: "val-a"}, RecordAuthenticated)
	require.NoError(t, err)
	cLower, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "abc-123", Key: "setting_b", Operation: OpUpsert, Timestamp: 101, Value: "val-b"}, RecordAuthenticated)
	require.NoError(t, err)

	client.backupGetResp = &CloudSyncPluginBackupGetResponse{
		Backup: CloudSyncPluginBackupSummary{PluginID: "ABC-123", KeyVersion: 1, RecordFormat: RecordAuthenticated, RecordCount: 2, UpdatedAt: 999},
		Records: []CloudSyncRecord{
			{EntityType: EntityPluginSetting, PluginID: "ABC-123", Key: "setting_a", Op: OpUpsert, ClientTs: 100, Value: cUpper.Value},
			{EntityType: EntityPluginSetting, PluginID: "abc-123", Key: "setting_b", Op: OpUpsert, ClientTs: 101, Value: cLower.Value},
		},
	}

	res, err := manager.RestorePluginBackup(ctx, "abc-123")
	require.NoError(t, err)
	require.Equal(t, "abc-123", res.PluginID)
	require.Equal(t, "abc-123", applier.restoredPluginID)
	require.Equal(t, map[string]string{"setting_a": "val-a", "setting_b": "val-b"}, applier.restoredSettings)
}

func TestPluginBackupMixedCaseAADInterop(t *testing.T) {
	if os.Getenv("WOX_BACKUP_INTEROP_ENABLED") != "1" {
		t.Skip("requires the wox-sync plugin backup interop fixture")
	}
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	client, keys, sender, _ := interopDevice(t, "first")
	_, err := keys.InitWithRecordFormat(ctx, "interop passphrase", "first", RecordAuthenticated)
	require.NoError(t, err)
	sender.recordFormat = keys.RecordFormat

	changes, _, err := sender.buildPushBatch(ctx, []database.Oplog{
		{EntityType: EntityPluginSetting, EntityID: "ABC-123", Key: "setting_a", Operation: OpUpsert, Timestamp: 100, Value: "val-a"},
		{EntityType: EntityPluginSetting, EntityID: "abc-123", Key: "setting_b", Operation: OpUpsert, Timestamp: 101, Value: "val-b"},
	})
	require.NoError(t, err)
	pushResp, err := client.Push(ctx, CloudSyncPushRequest{DeviceID: "first", Platform: "darwin", Changes: changes})
	require.NoError(t, err)
	require.Len(t, pushResp.Applied, 2)

	resp, err := http.Post(os.Getenv("WOX_INTEROP_URL")+"/__test/run-backup", "application/json", nil)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	readerClient, readerKeys, _, _ := interopDevice(t, "second")
	_, err = readerKeys.FetchWithRecoveryCode(ctx, "interop passphrase")
	require.NoError(t, err)
	backupApplier := &pluginBackupTestApplier{testCloudSyncApplier: &testCloudSyncApplier{}}
	restorer := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         readerClient,
		Applier:        backupApplier,
		Crypto:         NewAesGcmCrypto(readerKeys),
		RecordFormat:   readerKeys.RecordFormat,
		LocalKeyStatus: readerKeys.GetStatus,
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"second"},
	})

	res, err := restorer.RestorePluginBackup(ctx, "abc-123")
	require.NoError(t, err)
	require.Equal(t, 2, res.Applied)
	require.Equal(t, "abc-123", backupApplier.restoredPluginID)
	require.Equal(t, map[string]string{"setting_a": "val-a", "setting_b": "val-b"}, backupApplier.restoredSettings)
}
