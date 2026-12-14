package cloudsync

import (
	"os"
	"testing"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// TestSyncInteropV2 exercises the production HTTP, KDF, key wrap, snapshot and incremental paths.
func TestSyncInteropV2(t *testing.T) {
	if os.Getenv("WOX_INTEROP_PHASE") != "v2" {
		t.Skip("requires the wox-sync interop fixture")
	}
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	client, keys, sender, _ := interopDevice(t, "first")
	status, err := client.Status(ctx)
	require.NoError(t, err)
	require.True(t, status.SupportsAuthenticatedRecords)
	init, err := keys.InitWithRecordFormat(ctx, "interop passphrase", "first", RecordAuthenticated)
	require.NoError(t, err)
	require.Greater(t, init.KeyVersion, 1)
	sender.recordFormat = keys.RecordFormat
	reader, second, receiver, applier := interopDevice(t, "second")
	_, err = second.FetchWithRecoveryCode(ctx, "interop passphrase")
	require.NoError(t, err)
	receiver.recordFormat = second.RecordFormat
	receiver.localKeyStatus = second.GetStatus
	remote, err := reader.Status(ctx)
	require.NoError(t, err)
	require.Equal(t, init.KeyVersion, remote.Version)
	push := func(op string, ts int64) {
		changes, _, err := sender.buildPushBatch(ctx, []database.Oplog{{EntityType: EntityWoxSetting, Key: "ThemeId", Operation: op, Timestamp: ts, Value: "dark"}})
		require.NoError(t, err)
		resp, err := client.Push(ctx, CloudSyncPushRequest{DeviceID: "first", Platform: "darwin", Changes: changes})
		require.NoError(t, err)
		require.Len(t, resp.Applied, 1)
		require.Equal(t, "ok", resp.Applied[0].Status)
	}
	push(OpUpsert, 100)
	require.NoError(t, receiver.RestoreSnapshot(ctx))
	require.Equal(t, "dark", applier.wox["ThemeId"])
	push(OpDelete, 200)
	push(OpUpsert, 100)
	receiver.Pull(ctx, "interop")
	require.Equal(t, "", applier.wox["ThemeId"])
	page, err := reader.Snapshot(ctx, CloudSyncPullRequest{DeviceID: "second", Platform: "darwin", Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Records, 1)
	record := page.Records[0]
	require.Equal(t, OpDelete, record.Op)
	require.EqualValues(t, 200, record.ClientTs)
	require.NotNil(t, record.Value)
	_, err = receiver.openRecord(ctx, RecordAuthenticated, record)
	require.NoError(t, err)

	prepared, err := client.PrepareKeyReset(ctx)
	require.NoError(t, err)
	_, err = client.ResetKey(ctx, CloudSyncKeyResetRequest{ResetToken: prepared.ResetToken, Confirm: true})
	require.NoError(t, err)
	receiver.Pull(ctx, "after-reset")
	state, err := LoadCloudSyncState(ctx)
	require.NoError(t, err)
	require.False(t, state.Bootstrapped)
	require.NotEmpty(t, state.Cursor)
	pending := database.Oplog{EntityType: EntityWoxSetting, Key: "ThemeId", Operation: OpUpsert, Value: "pending", Timestamp: 300}
	require.NoError(t, database.GetDB().Create(&pending).Error)
	_, err = keys.InitWithRecordFormat(ctx, "replacement passphrase", "first", RecordAuthenticated)
	require.NoError(t, err)
	_, err = second.FetchWithRecoveryCode(ctx, "replacement passphrase")
	require.NoError(t, err)
	state, err = LoadCloudSyncState(ctx)
	require.NoError(t, err)
	require.Empty(t, state.Cursor)
	require.True(t, state.Bootstrapped)
	rows, err := NewDefaultOplogStore().LoadPending(ctx, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "pending", rows[0].Value)
}
