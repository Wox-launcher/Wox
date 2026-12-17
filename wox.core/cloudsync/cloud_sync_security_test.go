package cloudsync

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type staticKeyProvider struct {
	key     []byte
	version int
}

func (p staticKeyProvider) GetLatestKey(context.Context) ([]byte, int, error) {
	return p.key, p.version, nil
}

func (p staticKeyProvider) GetKey(_ context.Context, version int) ([]byte, error) {
	if version != p.version {
		return nil, ErrKeyNotFound
	}
	return p.key, nil
}

func TestAesGcmCryptoDecryptRejectsInvalidNonceLength(t *testing.T) {
	ctx := context.Background()
	crypto := NewAesGcmCrypto(staticKeyProvider{key: make([]byte, 32), version: 1})

	for _, nonce := range [][]byte{{1, 2, 3}, make([]byte, 24)} {
		_, err := crypto.Decrypt(ctx, CloudSyncEncryptedValue{
			KeyVersion: 1,
			Nonce:      base64.StdEncoding.EncodeToString(nonce),
			Ciphertext: base64.StdEncoding.EncodeToString([]byte("ciphertext-payload-placeholder")),
		}, "aad")
		if err == nil {
			t.Fatalf("expected error for nonce length %d", len(nonce))
		}
	}
}

func TestDeriveKEKRejectsOutOfBoundsKDF(t *testing.T) {
	validSalt := base64.StdEncoding.EncodeToString(make([]byte, 16))
	cases := []struct {
		name string
		kdf  CloudSyncKDF
	}{
		{"unsupported alg", CloudSyncKDF{Alg: "pbkdf2", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 65536, Parallelism: 2, HashLen: 32}},
		{"bad version", CloudSyncKDF{Alg: "argon2id", Version: 16, Salt: validSalt, Iter: 3, MemKiB: 65536, Parallelism: 2, HashLen: 32}},
		{"short salt", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: base64.StdEncoding.EncodeToString([]byte("short")), Iter: 3, MemKiB: 65536, Parallelism: 2, HashLen: 32}},
		{"zero iter", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 0, MemKiB: 65536, Parallelism: 2, HashLen: 32}},
		{"excessive iter", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 11, MemKiB: 65536, Parallelism: 2, HashLen: 32}},
		{"low mem", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 1024, Parallelism: 2, HashLen: 32}},
		{"excessive mem", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 1024 * 1024, Parallelism: 2, HashLen: 32}},
		{"zero parallelism", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 65536, Parallelism: 0, HashLen: 32}},
		{"overflow parallelism", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 65536, Parallelism: 256, HashLen: 32}},
		{"bad hash len", CloudSyncKDF{Alg: "argon2id", Version: 19, Salt: validSalt, Iter: 3, MemKiB: 65536, Parallelism: 2, HashLen: 16}},
	}

	for _, tc := range cases {
		if _, err := deriveKEK("ABCD-EFGH-IJKL-MNOP", tc.kdf); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestRemoteChangeIsOlderRejectsZeroClientTsOverExistingLocal(t *testing.T) {
	initCloudSyncTestDatabase(t)
	if err := database.GetDB().Create(&database.CloudSyncRecordVersion{
		EntityType: EntityWoxSetting,
		EntityID:   "ThemeId",
		Key:        "ThemeId",
		ClientTs:   500,
	}).Error; err != nil {
		t.Fatalf("create version: %v", err)
	}

	older, localTs := remoteChangeIsOlder(CloudSyncRecord{
		EntityType: EntityWoxSetting,
		Key:        "ThemeId",
		Op:         OpUpsert,
		ClientTs:   0,
	})
	if !older || localTs != 500 {
		t.Fatalf("remoteChangeIsOlder = (%v, %d), want (true, 500)", older, localTs)
	}

	olderFresh, localTsFresh := remoteChangeIsOlder(CloudSyncRecord{
		EntityType: EntityWoxSetting,
		Key:        "FreshKey",
		Op:         OpUpsert,
		ClientTs:   0,
	})
	if olderFresh || localTsFresh != 0 {
		t.Fatalf("fresh key = (%v, %d), want (false, 0)", olderFresh, localTsFresh)
	}
}

type stagnantCursorClient struct {
	CloudSyncClient
}

func (stagnantCursorClient) Pull(context.Context, CloudSyncPullRequest) (*CloudSyncPullResponse, error) {
	return &CloudSyncPullResponse{
		NextCursor: "cursor-1",
		HasMore:    true,
	}, nil
}

func (stagnantCursorClient) Snapshot(context.Context, CloudSyncPullRequest) (*CloudSyncPullResponse, error) {
	return &CloudSyncPullResponse{
		NextCursor: "cursor-1",
		HasMore:    true,
	}, nil
}

func TestPullAndRestoreAbortOnStagnantCursor(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := context.Background()
	if _, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.Cursor = "cursor-1"
	}); err != nil {
		t.Fatalf("init state: %v", err)
	}

	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         stagnantCursorClient{},
		Crypto:         testCloudSyncCrypto{},
		DeviceProvider: NewDatabaseDeviceProvider(),
		Applier:        &testCloudSyncApplier{},
		OplogStore:     NewDefaultOplogStore(),
	})

	manager.Pull(ctx, "test")
	state, err := LoadCloudSyncState(ctx)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if !strings.Contains(state.LastError, "cursor did not advance") {
		t.Fatalf("pull last error = %q, want cursor did not advance", state.LastError)
	}

	if err := manager.RestoreSnapshot(ctx); err == nil || !strings.Contains(err.Error(), "cursor did not advance") {
		t.Fatalf("restore err = %v, want cursor did not advance", err)
	}
}

func TestCloudSyncHTTPClientRejectsRedirectsOversizedAndInsecureBaseURL(t *testing.T) {
	if _, err := ValidateBaseURL("http://sync.example.com", false); err == nil {
		t.Fatal("expected error for non-HTTPS non-loopback URL")
	}
	if _, err := ValidateBaseURL("http://sync.example.com", true); err == nil {
		t.Fatal("expected error for non-loopback HTTP URL even when loopback HTTP allowed")
	}
	if _, err := ValidateBaseURL("http://127.0.0.1:8787", true); err != nil {
		t.Fatalf("expected loopback HTTP URL to be allowed in dev/test, got %v", err)
	}

	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://attacker.example/steal", http.StatusTemporaryRedirect)
	}))
	defer redirectServer.Close()

	client, err := NewCloudSyncHTTPClient(CloudSyncHTTPClientConfig{
		BaseURL:      redirectServer.URL,
		AuthProvider: StaticAuthProvider{Token: "secret-token"},
	})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if _, err := client.Status(context.Background()); err == nil {
		t.Fatal("expected redirect response to not succeed")
	}

	oversizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		chunk := make([]byte, 1024*1024)
		for i := 0; i < 17; i++ {
			_, _ = w.Write(chunk)
		}
	}))
	defer oversizedServer.Close()

	oversizedClient, err := NewCloudSyncHTTPClient(CloudSyncHTTPClientConfig{
		BaseURL:      oversizedServer.URL,
		AuthProvider: StaticAuthProvider{Token: "secret-token"},
	})
	if err != nil {
		t.Fatalf("new oversized client: %v", err)
	}
	if _, err := oversizedClient.Status(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("expected oversized response error, got %v", err)
	}
}

func TestResetCloudSyncStateClearsPendingOplogsHistoryAndRestoreMarker(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := context.Background()
	db := database.GetDB()

	if err := db.Create(&database.Oplog{
		EntityType: EntityWoxSetting,
		EntityID:   "AIProviders",
		Operation:  OpUpsert,
		Key:        "AIProviders",
		Value:      `[{"ApiKey":"secret"}]`,
		Timestamp:  100,
	}).Error; err != nil {
		t.Fatalf("create oplog: %v", err)
	}
	if err := db.Create(&database.CloudSyncHistory{
		Operation: CloudSyncProgressOperationPush,
		Status:    CloudSyncHistoryStatusSucceeded,
		StartedAt: 100,
	}).Error; err != nil {
		t.Fatalf("create history: %v", err)
	}
	if err := MarkPendingRestoreSnapshot(); err != nil {
		t.Fatalf("mark pending restore: %v", err)
	}

	if err := ResetCloudSyncState(ctx); err != nil {
		t.Fatalf("reset state: %v", err)
	}
	if HasPendingRestoreSnapshot() {
		t.Fatal("pending restore marker was not cleared")
	}

	var oplog database.Oplog
	if err := db.First(&oplog).Error; err != nil {
		t.Fatalf("load oplog: %v", err)
	}
	if !oplog.CloudSyncDiscarded || oplog.Value != "" {
		t.Fatalf("oplog = %+v, want discarded=true and empty value", oplog)
	}

	var historyCount int64
	if err := db.Model(&database.CloudSyncHistory{}).Count(&historyCount).Error; err != nil {
		t.Fatalf("count history: %v", err)
	}
	if historyCount != 0 {
		t.Fatalf("history count = %d, want 0", historyCount)
	}
}

func TestLegacyConflictArchiveStillReadable(t *testing.T) {
	conflict, err := DecodeConflictArchive(t.Context(), nil, []byte(`{"EntityType":"wox_setting","Key":"ThemeId","LocalValue":"dark","RemoteValue":"light"}`))
	require.NoError(t, err)
	require.Equal(t, "dark", conflict.LocalValue)
	require.Equal(t, "light", conflict.RemoteValue)
}

func TestArchiveConflictTrimsToMaxLimit(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < maxConflictArchives+10; i++ {
		err := ArchiveConflict(t.Context(), NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1}), root, Conflict{
			EntityType:     EntityPluginSetting,
			PluginID:       "notes",
			Key:            "note:1",
			LocalTimestamp: int64(i + 1),
			LocalValue:     "local",
			RemoteValue:    "remote",
		}, false)
		if err != nil {
			t.Fatalf("archive %d: %v", i, err)
		}
	}
	total, _ := ConflictCounts(root)
	if total > maxConflictArchives {
		t.Fatalf("archived conflict count = %d, want <= %d", total, maxConflictArchives)
	}
	_ = util.GetSystemTimestamp()
}

type roundTripKeyClient struct {
	CloudSyncKeyClient
	init CloudSyncKeyInitRequest
}

func (c *roundTripKeyClient) InitKey(_ context.Context, req CloudSyncKeyInitRequest) (*CloudSyncKeyInitResponse, error) {
	c.init = req
	return &CloudSyncKeyInitResponse{RecordFormat: req.RecordFormat, KeyVersion: 1}, nil
}

func (c *roundTripKeyClient) FetchKey(context.Context, CloudSyncKeyFetchRequest) (*CloudSyncKeyFetchResponse, error) {
	return &CloudSyncKeyFetchResponse{RecordFormat: c.init.RecordFormat, KeyVersion: 1, KDF: c.init.KDF, EncryptedDEK: c.init.EncryptedDEK}, nil
}

func TestRecordFormatRoundTripAndAccountBinding(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	for _, format := range []RecordFormat{RecordLegacy, RecordAuthenticated} {
		client := &roundTripKeyClient{}
		owner := "alice"
		config := KeyManagerConfig{KeyClient: client, Keyring: &testCloudSyncKeyring{}, DeviceProvider: testCloudSyncDeviceProvider{"first"}, AccountID: func(context.Context) string { return owner }}
		writer := NewKeyManager(config)
		_, err := writer.InitWithRecordFormat(ctx, "example passphrase", "first", format)
		require.NoError(t, err)
		config.Keyring = &testCloudSyncKeyring{}
		reader := NewKeyManager(config)
		_, err = reader.FetchWithRecoveryCode(ctx, "example passphrase")
		require.NoError(t, err)
		got, err := reader.RecordFormat(ctx)
		require.NoError(t, err)
		require.Equal(t, format, got)
		sender := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{Crypto: NewAesGcmCrypto(writer), RecordFormat: writer.RecordFormat})
		receiver := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{Crypto: NewAesGcmCrypto(reader), RecordFormat: reader.RecordFormat})
		for _, op := range []string{OpUpsert, OpDelete} {
			changes, _, err := sender.buildPushBatch(ctx, []database.Oplog{{EntityType: EntityWoxSetting, Key: "ThemeId", Operation: op, Timestamp: 100, Value: "dark"}})
			require.NoError(t, err)
			require.Len(t, changes, 1)
			r := CloudSyncRecord{EntityType: EntityWoxSetting, Key: "ThemeId", Op: op, ClientTs: 100, Value: changes[0].Value}
			raw, err := receiver.openRecord(ctx, got, r)
			require.NoError(t, err)
			if op == OpUpsert {
				require.Equal(t, "dark", raw)
			} else {
				require.Empty(t, raw)
			}
			if format == RecordLegacy {
				if op == OpDelete {
					require.Nil(t, r.Value)
				} else {
					_, err = receiver.crypto.Decrypt(ctx, *r.Value, "wox_setting::ThemeId:upsert")
					require.NoError(t, err)
				}
				continue
			}
			r.ClientTs++
			_, err = receiver.openRecord(ctx, got, r)
			require.Error(t, err)
			r.Value = nil
			_, err = receiver.openRecord(ctx, got, r)
			require.Error(t, err)
		}
		owner = "bob"
		require.False(t, reader.GetStatus(ctx).Available)
	}
}

func TestResetRollsBackDatabaseAndRejectsBusyManager(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	db := database.GetDB()
	require.NoError(t, db.Create(&database.CloudSyncHistory{Operation: "pull"}).Error)
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{})
	manager.pushMu.Lock()
	require.Error(t, (&Service{Manager: manager}).ResetLocalState(ctx))
	manager.pushMu.Unlock()
	require.NoError(t, db.Migrator().DropTable(&database.CloudSyncRetry{}))
	require.Error(t, ResetCloudSyncState(ctx))
	var count int64
	require.NoError(t, db.Model(&database.CloudSyncHistory{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestEncryptedRetrySurvivesRestartAndRespectsNewerValues(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	crypto := NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1})
	applier := &testCloudSyncApplier{err: errors.New("temporarily unavailable")}
	client := &testCloudSyncClient{}
	deps := CloudSyncDependencies{Crypto: crypto, Client: client, Applier: applier, OplogStore: NewDefaultOplogStore(), DeviceProvider: testCloudSyncDeviceProvider{"test"}}
	page := &CloudSyncPullResponse{NextCursor: "next"}
	for _, key := range []string{"ThemeId", "LangCode"} {
		value, err := crypto.Encrypt(ctx, "private-value", buildCloudSyncAAD(EntityWoxSetting, "", key, OpUpsert))
		require.NoError(t, err)
		page.Records = append(page.Records, CloudSyncRecord{EntityType: EntityWoxSetting, Key: key, Op: OpUpsert, ClientTs: 100, Value: value})
	}
	client.pullResponses = []*CloudSyncPullResponse{page}
	NewCloudSyncManager(DefaultCloudSyncConfig(), deps).Pull(ctx, "initial")
	var rows []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Find(&rows).Error)
	require.Len(t, rows, 2)
	require.NotContains(t, rows[0].Record, "private-value")
	require.NoError(t, rememberAppliedClientTimestamp(CloudSyncRecord{EntityType: EntityWoxSetting, Key: "LangCode", ClientTs: 200}))
	require.Positive(t, rows[0].RetryAfter)
	require.NoError(t, database.GetDB().Model(&database.CloudSyncRetry{}).Where("retry_after > 0").Update("retry_after", 0).Error)
	applier.err = nil
	require.NoError(t, NewCloudSyncManager(DefaultCloudSyncConfig(), deps).retryPending(ctx))
	require.Equal(t, map[string]string{"ThemeId": "private-value"}, applier.wox)
	require.NoError(t, database.GetDB().Find(&rows).Error)
	require.Empty(t, rows)
}

func TestAuthenticatedSnapshotRejectsRollbackAndInvalidPage(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	client := &testCloudSyncClient{}
	applier := &testCloudSyncApplier{}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client: client, Applier: applier, Crypto: NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1}),
		RecordFormat: func(context.Context) (RecordFormat, error) { return RecordAuthenticated, nil },
		OplogStore:   NewDefaultOplogStore(), DeviceProvider: testCloudSyncDeviceProvider{"device"},
	})
	change, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityWoxSetting, Key: "ThemeId", Operation: OpUpsert, Timestamp: 100, Value: "old"}, RecordAuthenticated)
	require.NoError(t, err)
	record := CloudSyncRecord{EntityType: change.EntityType, Key: change.Key, Op: change.Op, ClientTs: 100, Value: change.Value}
	require.NoError(t, rememberAppliedClientTimestamp(CloudSyncRecord{EntityType: EntityWoxSetting, Key: "ThemeId", ClientTs: 200}))
	client.snapshotResponses = []*CloudSyncPullResponse{{Records: []CloudSyncRecord{record}}}
	require.NoError(t, manager.RestoreSnapshot(ctx))
	require.Empty(t, applier.wox)
	record.ClientTs = 300
	client.pullResponses = []*CloudSyncPullResponse{{NextCursor: "invalid", Records: []CloudSyncRecord{record}}}
	manager.Pull(ctx, "invalid")
	state, err := LoadCloudSyncState(ctx)
	require.NoError(t, err)
	require.Empty(t, state.Cursor)
	require.NotEmpty(t, state.LastError)
	require.Empty(t, applier.wox)
}

type blockingPullClient struct {
	*testCloudSyncClient
	started chan struct{}
}

func (c *blockingPullClient) Pull(ctx context.Context, req CloudSyncPullRequest) (*CloudSyncPullResponse, error) {
	close(c.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRetryPendingRetiresAfterMaxAttempts(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	applier := &testCloudSyncApplier{err: errors.New("temporary storage busy")}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Applier:      applier,
		Crypto:       NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1}),
		RecordFormat: func(context.Context) (RecordFormat, error) { return RecordLegacy, nil },
	})

	c1, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "p1", Key: "k1", Operation: OpUpsert, Timestamp: 100, Value: "v1"}, RecordLegacy)
	require.NoError(t, err)
	c2, err := manager.oplogToChange(ctx, database.Oplog{EntityType: EntityPluginSetting, EntityID: "p2", Key: "k2", Operation: OpUpsert, Timestamp: 100, Value: "v2"}, RecordLegacy)
	require.NoError(t, err)
	require.NoError(t, saveRetries(ctx, []cloudSyncRetryItem{
		{Record: CloudSyncRecord{EntityType: c1.EntityType, PluginID: c1.PluginID, Key: c1.Key, Op: c1.Op, ClientTs: 100, Value: c1.Value}, Reason: CloudSyncRetryReasonTransient},
		{Record: CloudSyncRecord{EntityType: c2.EntityType, PluginID: c2.PluginID, Key: c2.Key, Op: c2.Op, ClientTs: 100, Value: c2.Value}, Reason: CloudSyncRetryReasonTransient},
	}))
	var rows []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Order("id asc").Find(&rows).Error)
	require.Len(t, rows, 2)

	require.NoError(t, database.GetDB().Model(&rows[0]).Update("attempts", maxCloudSyncRetryAttempts-1).Error)
	require.NoError(t, database.GetDB().Model(&rows[1]).Update("attempts", 2).Error)

	before := util.GetSystemTimestamp()
	require.NoError(t, manager.retryPending(ctx))

	var remaining []database.CloudSyncRetry
	require.NoError(t, database.GetDB().Find(&remaining).Error)
	require.Len(t, remaining, 1)
	require.Equal(t, rows[1].ID, remaining[0].ID)
	require.Equal(t, uint(3), remaining[0].Attempts)
	require.GreaterOrEqual(t, remaining[0].RetryAfter, before+(4*time.Minute).Milliseconds()-1000)
}

func TestBeginResetCancelsInFlightPull(t *testing.T) {
	initCloudSyncTestDatabase(t)
	ctx := t.Context()
	client := &blockingPullClient{
		testCloudSyncClient: &testCloudSyncClient{},
		started:             make(chan struct{}),
	}
	manager := NewCloudSyncManager(DefaultCloudSyncConfig(), CloudSyncDependencies{
		Client:         client,
		Applier:        &testCloudSyncApplier{},
		Crypto:         NewAesGcmCrypto(staticKeyProvider{make([]byte, 32), 1}),
		RecordFormat:   func(context.Context) (RecordFormat, error) { return RecordLegacy, nil },
		OplogStore:     NewDefaultOplogStore(),
		DeviceProvider: testCloudSyncDeviceProvider{"device"},
	})

	pullDone := make(chan struct{})
	go func() {
		defer close(pullDone)
		manager.Pull(ctx, "manual")
	}()
	<-client.started

	release, err := manager.beginReset(ctx)
	require.NoError(t, err)
	release()
	<-pullDone
}

func TestNormalizeRecordFormat(t *testing.T) {
	require.Equal(t, RecordLegacy, normalizeRecordFormat(1))
	require.Equal(t, RecordLegacy, normalizeRecordFormat(RecordLegacy))
	require.Equal(t, RecordAuthenticated, normalizeRecordFormat(RecordAuthenticated))
}
