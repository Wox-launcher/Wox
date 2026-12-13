package cloudsync

import (
	"context"
	"testing"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type hotkeySyncTestApplier struct {
	testCloudSyncApplier
	policies    map[string]bool
	unavailable bool
}

func (a *hotkeySyncTestApplier) CrossPlatformHotkeyPolicyEnabled(settingKey string) bool {
	return a.policies[settingKey]
}

func (a *hotkeySyncTestApplier) ApplyWoxSetting(ctx context.Context, key, op, value string) error {
	if IsCrossPlatformHotkeyPolicyKey(key) {
		if a.policies == nil {
			a.policies = map[string]bool{}
		}
		a.policies[key] = value == "true"
	} else if key == LegacyCrossPlatformHotkeysSetting && len(a.policies) == 0 && op == OpUpsert && value == "true" {
		a.policies = map[string]bool{}
		for _, policyKey := range CrossPlatformHotkeyPolicyKeys() {
			a.policies[policyKey] = true
		}
	}
	if err := a.testCloudSyncApplier.ApplyWoxSetting(ctx, key, op, value); err != nil {
		return err
	}
	if a.unavailable && SharedHotkeyBase(key) != "" {
		return ErrSyncedHotkeyUnavailable
	}
	return nil
}

func TestCrossPlatformHotkeyPolicyAndConflictHistory(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := context.Background()
	applier := &hotkeySyncTestApplier{}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Crypto: testCloudSyncCrypto{}, Applier: applier,
	})
	record := func(key, value string, ts int64) CloudSyncRecord {
		return CloudSyncRecord{EntityType: EntityWoxSetting, Key: key, Op: OpUpsert, ClientTs: ts,
			Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: value},
		}
	}
	sharedQuery := SharedHotkeyKey("QueryHotkeys")
	localQuery := "QueryHotkeys@" + util.GetCurrentPlatform()
	sharedMain := SharedHotkeyKey("MainHotkey")
	localMain := "MainHotkey@" + util.GetCurrentPlatform()
	sharedAction := SharedHotkeyKey("ActionPanelHotkey")
	localAction := "ActionPanelHotkey@" + util.GetCurrentPlatform()

	require.NoError(t, manager.applyRecords(ctx, []CloudSyncRecord{
		record(sharedQuery, "ignored while off", 110),
		record(localQuery, "local query", 110),
		record(sharedMain, "ignored main while off", 110),
		record(localMain, "local main", 110),
	}))
	require.Equal(t, "local query", applier.wox[localQuery])
	require.Equal(t, "local main", applier.wox[localMain])
	require.NotContains(t, applier.wox, sharedQuery)
	require.NotContains(t, applier.wox, sharedMain)

	// Enable only query + launcher; launch stays off so MainHotkey remains platform-scoped.
	require.NoError(t, manager.applyRecords(ctx, []CloudSyncRecord{
		record(sharedQuery, "first device query", 210),
		record(localQuery, "ignored while query on", 210),
		record(sharedAction, "first device action", 210),
		record(localAction, "ignored while launcher on", 210),
		record(sharedMain, "ignored main", 210),
		record(localMain, "alt+space", 210),
		record(CrossPlatformQueryHotkeysSetting, "true", 210),
		record(CrossPlatformLauncherHotkeysSetting, "true", 210),
	}))
	require.Equal(t, "first device query", applier.wox[sharedQuery])
	require.Equal(t, "local query", applier.wox[localQuery])
	require.Equal(t, "first device action", applier.wox[sharedAction])
	require.Equal(t, "alt+space", applier.wox[localMain])
	require.NotContains(t, applier.wox, sharedMain)

	require.NoError(t, manager.applyRecords(ctx, []CloudSyncRecord{record(sharedQuery, "second device query", 211)}))
	require.Equal(t, "second device query", applier.wox[sharedQuery])

	applier.unavailable = true
	result := manager.applyRecordsWithDetails(ctx, []CloudSyncRecord{record(sharedQuery, "conflict", 230)}, nil, false)
	require.NoError(t, result.Err())
	require.Len(t, result.Details, 1)
	require.Equal(t, CloudSyncHistoryStatusHotkeyUnavailable, result.Details[0].Status)
	require.Equal(t, "conflict", applier.wox[sharedQuery])
	require.Equal(t, 1, result.Succeeded)
	require.Equal(t, int64(230), latestLocalChangeTimestamp(record(sharedQuery, "", 230)))

	require.NoError(t, manager.applyRecords(ctx, []CloudSyncRecord{
		record(localQuery, "same platform again", 240), record(CrossPlatformQueryHotkeysSetting, "false", 240),
	}))
	require.Equal(t, "same platform again", applier.wox[localQuery])
}

func TestRestoreSnapshotAppliesSharedHotkeysAfterPolicyFromLaterPage(t *testing.T) {
	initCloudSyncTestDatabase(t)
	sharedAction := SharedHotkeyKey("ActionPanelHotkey")
	legacyAction := "ActionPanelHotkey@" + util.GetCurrentPlatform()
	sharedMain := SharedHotkeyKey("MainHotkey")
	localMain := "MainHotkey@" + util.GetCurrentPlatform()

	records := []CloudSyncRecord{
		{EntityType: EntityWoxSetting, Key: sharedAction, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "shared-action"}},
		{EntityType: EntityWoxSetting, Key: legacyAction, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "legacy-action"}},
		{EntityType: EntityWoxSetting, Key: sharedMain, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "shared-main"}},
		{EntityType: EntityWoxSetting, Key: localMain, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "local-main"}},
		// New launch=false must override legacy=true even when both appear in the snapshot.
		{EntityType: EntityWoxSetting, Key: CrossPlatformLaunchHotkeysSetting, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "false"}},
		{EntityType: EntityWoxSetting, Key: LegacyCrossPlatformHotkeysSetting, Op: OpUpsert, Value: &CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: "true"}},
	}
	client := &testCloudSyncClient{snapshotResponses: []*CloudSyncPullResponse{
		{Records: records[:3], HasMore: true, NextCursor: "1"},
		{Records: records[3:]},
	}}
	applier := &hotkeySyncTestApplier{}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client: client, Crypto: testCloudSyncCrypto{}, Applier: applier,
		DeviceProvider: testCloudSyncDeviceProvider{deviceID: "device-a"},
	})
	require.NoError(t, manager.RestoreSnapshot(context.Background()))
	require.Equal(t, "shared-action", applier.wox[sharedAction])
	require.NotContains(t, applier.wox, legacyAction)
	require.Equal(t, "local-main", applier.wox[localMain])
	require.NotContains(t, applier.wox, sharedMain)
}
