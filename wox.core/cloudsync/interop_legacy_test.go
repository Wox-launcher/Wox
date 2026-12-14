package cloudsync

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// interopDevice connects only to the throwaway loopback Worker fixture, with a fresh memory keyring per device.
func interopDevice(t *testing.T, id string) (*CloudSyncHTTPClient, *KeyManager, *CloudSyncManager, *testCloudSyncApplier) {
	t.Helper()
	url := os.Getenv("WOX_INTEROP_URL")
	if url == "" {
		t.Skip("requires the wox-sync interop fixture")
	}
	require.True(t, strings.HasPrefix(url, "http://127.0.0.1:"))
	device := testCloudSyncDeviceProvider{deviceID: id}
	client, err := NewCloudSyncHTTPClient(CloudSyncHTTPClientConfig{BaseURL: url, DeviceProvider: device, AuthProvider: StaticAuthProvider{Token: os.Getenv("WOX_INTEROP_TOKEN")}, Platform: "darwin", HTTPClient: &http.Client{Transport: &http.Transport{}}})
	require.NoError(t, err)
	keys := NewKeyManager(KeyManagerConfig{KeyClient: client, Keyring: &testCloudSyncKeyring{}, DeviceProvider: device})
	applier := &testCloudSyncApplier{}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{Client: client, Crypto: NewAesGcmCrypto(keys), DeviceProvider: device, Applier: applier, OplogStore: NewDefaultOplogStore()})
	return client, keys, manager, applier
}

// This file also compiles against the pre-v2 client in the cross-repository test.
func TestSyncInteropLegacy(t *testing.T) {
	phase := os.Getenv("WOX_INTEROP_PHASE")
	if phase == "" {
		t.Skip("requires the wox-sync interop fixture")
	}
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	device := "legacy"
	if phase == "upgrade" {
		device = "current"
	}
	client, keys, manager, applier := interopDevice(t, device)
	status, err := client.Status(ctx)
	if phase == "blocked" {
		var apiErr *CloudSyncRequestError
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, "sync_upgrade_required", apiErr.Code)
		return
	}
	require.NoError(t, err)
	if phase == "seed" {
		require.False(t, status.Available)
		_, err = keys.InitWithRecoveryCode(ctx, "interop passphrase", "legacy")
		require.NoError(t, err)
	} else {
		require.True(t, status.Available)
		_, err = keys.FetchWithRecoveryCode(ctx, "interop passphrase")
		require.NoError(t, err)
		require.NoError(t, manager.RestoreSnapshot(ctx))
		if phase == "readback" {
			require.Equal(t, "light", applier.wox["ThemeId"])
			return
		}
		require.Equal(t, "dark", applier.wox["ThemeId"])
		if phase == "before" {
			return
		}
	}
	value, ts := "dark", int64(100)
	if phase == "upgrade" {
		value, ts = "light", 200
	}
	changes, _, err := manager.buildPushBatch(ctx, []database.Oplog{{EntityType: EntityWoxSetting, Key: "ThemeId", Operation: OpUpsert, Timestamp: ts, Value: value}, {EntityType: EntityWoxSetting, Key: "Obsolete", Operation: OpDelete, Timestamp: ts}})
	require.NoError(t, err)
	resp, err := client.Push(ctx, CloudSyncPushRequest{DeviceID: device, Platform: "darwin", Changes: changes})
	require.NoError(t, err)
	require.Len(t, resp.Applied, 2)
	for _, item := range resp.Applied {
		require.Equal(t, "ok", item.Status)
	}
}
