package settingadapter

import (
	"context"

	"os"
	"path/filepath"
	"testing"
	"wox/cloudsync"
	"wox/common"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type conflictPullClient struct {
	cloudsync.CloudSyncClient
	record cloudsync.CloudSyncRecord
}

func (c conflictPullClient) Pull(context.Context, cloudsync.CloudSyncPullRequest) (*cloudsync.CloudSyncPullResponse, error) {
	return &cloudsync.CloudSyncPullResponse{Records: []cloudsync.CloudSyncRecord{c.record}, NextCursor: "next"}, nil
}

type archiveTestKey struct{}

func (archiveTestKey) GetLatestKey(context.Context) ([]byte, int, error) {
	return make([]byte, 32), 1, nil
}
func (archiveTestKey) GetKey(context.Context, int) ([]byte, error) { return make([]byte, 32), nil }

type conflictPlaintextCrypto struct{ cloudsync.CloudSyncCrypto }

func (conflictPlaintextCrypto) Decrypt(_ context.Context, value cloudsync.CloudSyncEncryptedValue, _ string) (string, error) {
	return value.Ciphertext, nil
}

func TestCloudNoteUsesLastWriteWinsAndArchivesBothVersions(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	store := setting.NewPluginSettingStore(database.GetDB(), common.NotesPluginID)
	const key = "note:original"
	const local = `{"revision":"local","document":{"version":1,"blocks":[]}}`
	const remote = `{"revision":"remote","document":{"version":1,"blocks":[]}}`
	require.NoError(t, store.SetWithSync(key, local, true))
	require.NoError(t, store.Set("placement:original", map[string]string{"noteId": "original", "parentId": "group-1"}))
	applier := NewLocalSettingApplier()
	applier.instance = func(string) *plugin.Instance { return &plugin.Instance{} }
	manager := cloudsync.NewCloudSyncManager(cloudsync.DefaultCloudSyncConfig(), cloudsync.CloudSyncDependencies{
		Client: conflictPullClient{record: cloudsync.CloudSyncRecord{
			EntityType: cloudsync.EntityPluginSetting, PluginID: common.NotesPluginID, Key: key,
			Op: cloudsync.OpUpsert, ClientTs: util.GetSystemTimestamp() + 100,
			Value: &cloudsync.CloudSyncEncryptedValue{KeyVersion: 1, Ciphertext: remote},
		}},
		Crypto: conflictPlaintextCrypto{}, DeviceProvider: cloudsync.NewDatabaseDeviceProvider(),
		Applier: applier, OplogStore: cloudsync.NewDefaultOplogStore(), ConflictPreserver: LocalConflictPreserver{Crypto: cloudsync.NewAesGcmCrypto(archiveTestKey{})},
	})

	manager.Pull(ctx, "conflict-test")
	manager.Pull(ctx, "retry")
	var winner string
	require.NoError(t, store.Get(key, &winner))
	require.Equal(t, remote, winner)
	rows, err := store.ListByPrefix("note:")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	root := util.GetLocation().GetBackupDirectory()
	total, copies := cloudsync.ConflictCounts(root)
	require.Equal(t, 1, total)
	require.Equal(t, 0, copies)
	files, err := filepath.Glob(filepath.Join(root, "sync_conflicts", "conflict-*.json"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "revision")
	archived, err := cloudsync.DecodeConflictArchive(ctx, cloudsync.NewAesGcmCrypto(archiveTestKey{}), raw)
	require.NoError(t, err)
	require.Equal(t, local, archived.LocalValue)
	require.Equal(t, remote, archived.RemoteValue)
}

func TestCustomPluginConflictHandlerRunsWithoutSettingAdapterCoupling(t *testing.T) {
	initSnapshotterTestDatabase(t)
	ctx := context.Background()
	const pluginID = "com.wox.test.custom-conflict"

	calls := 0
	returnValue := "preserved-copy"
	cloudsync.RegisterPluginConflictHandler(pluginID, func(_ context.Context, conflict cloudsync.Conflict) (cloudsync.PluginConflictResult, error) {
		calls++
		return cloudsync.PluginConflictResult{
			ArchiveKind:  cloudsync.ConflictArchiveGeneric,
			SettingKey:   conflict.Key + ":copy",
			SettingValue: returnValue,
		}, nil
	})
	t.Cleanup(func() {
		cloudsync.RegisterPluginConflictHandler(pluginID, nil)
	})

	preserver := LocalConflictPreserver{Crypto: cloudsync.NewAesGcmCrypto(archiveTestKey{})}
	notify, err := preserver.PreserveConflict(ctx, cloudsync.Conflict{
		EntityType:  cloudsync.EntityPluginSetting,
		PluginID:    pluginID,
		Key:         "item:1",
		LocalValue:  "local-1",
		RemoteValue: "remote-1",
	})
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.NotNil(t, notify)

	root := util.GetLocation().GetBackupDirectory()
	total, noteCopies := cloudsync.ConflictCounts(root)
	require.Equal(t, 1, total)
	require.Equal(t, 0, noteCopies)
	files, err := filepath.Glob(filepath.Join(root, "sync_conflicts", "conflict-*.json"))
	require.NoError(t, err)
	require.Len(t, files, 1)

	returnValue = ""
	notifyRetry, err := preserver.PreserveConflict(ctx, cloudsync.Conflict{
		EntityType:  cloudsync.EntityPluginSetting,
		PluginID:    pluginID,
		Key:         "item:2",
		LocalValue:  "local-2",
		RemoteValue: "remote-2",
	})
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	require.Nil(t, notifyRetry)
}
