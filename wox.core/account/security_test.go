package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"wox/cloudsync"
	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func initAccountSecurityTestDB(t *testing.T) {
	t.Helper()
	t.Setenv(util.TestWoxDataDirEnv, filepath.Join(t.TempDir(), "wox"))
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(t.TempDir(), "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init location: %v", err)
	}
	if err := database.Init(context.Background()); err != nil {
		t.Fatalf("init database: %v", err)
	}
}

func TestLoginAccountSwitchResetsSyncEnabledAndState(t *testing.T) {
	initAccountSecurityTestDB(t)
	ctx := context.Background()

	if err := database.GetDB().Create(&database.AccountState{
		ID:          accountStateID,
		LoggedIn:    true,
		Email:       "alice@example.com",
		SyncEnabled: true,
	}).Error; err != nil {
		t.Fatalf("seed account state: %v", err)
	}

	var resetCalled bool
	cloudsync.SetService(&cloudsync.Service{
		KeyManager: cloudsync.NewKeyManager(cloudsync.KeyManagerConfig{Keyring: &memoryKeyringStore{}}),
	})
	t.Cleanup(func() { cloudsync.SetService(nil) })

	if err := database.GetDB().Create(&database.Oplog{
		EntityType: cloudsync.EntityWoxSetting,
		EntityID:   "ThemeId",
		Operation:  cloudsync.OpUpsert,
		Key:        "ThemeId",
		Value:      "alice-theme",
		Timestamp:  100,
	}).Error; err != nil {
		t.Fatalf("seed oplog: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/account/login" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  200,
			"code":    "ok",
			"message": "OK",
			"data": AuthResponse{
				User:             User{Email: "bob@example.com", SyncEligible: true, Plan: "pro"},
				AccessToken:      "bob-access",
				RefreshToken:     "bob-refresh",
				AccessExpiresAt:  9999999999,
				RefreshExpiresAt: 9999999999,
			},
		})
	}))
	defer server.Close()

	svc := NewService(server.URL)
	svc.keyring = &memoryKeyringStore{}

	if _, err := svc.Login(ctx, "bob@example.com", "password123456", "en_US"); err != nil {
		t.Fatalf("login as bob: %v", err)
	}

	status := svc.Status(ctx)
	if status.Email != "bob@example.com" || status.SyncEnabled {
		t.Fatalf("status after account switch = %+v, want bob@example.com with SyncEnabled=false", status)
	}

	var oplog database.Oplog
	if err := database.GetDB().First(&oplog).Error; err != nil {
		t.Fatalf("load oplog: %v", err)
	}
	resetCalled = oplog.CloudSyncDiscarded && oplog.Value == ""
	if !resetCalled {
		t.Fatalf("expected previous account pending oplog to be discarded on account switch, got %+v", oplog)
	}
}

func TestAccountServiceRejectsRedirectsAndOversizedResponse(t *testing.T) {
	redirectServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://attacker.example/steal", http.StatusTemporaryRedirect)
	}))
	defer redirectServer.Close()

	svc := NewService(redirectServer.URL)
	if _, err := svc.GetBillingPlan(context.Background(), "en_US"); err == nil {
		t.Fatal("expected redirect response to fail")
	}

	oversizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(strings.Repeat("a", (1<<20)+10)))
	}))
	defer oversizedServer.Close()

	oversizedSvc := NewService(oversizedServer.URL)
	if _, err := oversizedSvc.GetBillingPlan(context.Background(), "en_US"); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("expected oversized response error, got %v", err)
	}
}

type failingDeleteStore struct {
	memoryKeyringStore
	attempts int
}

func (k *failingDeleteStore) Delete(context.Context, string) error {
	k.attempts++
	return errors.New("keyring locked")
}

func TestSwitchRequiresSuccessfulCleanup(t *testing.T) {
	initAccountSecurityTestDB(t)
	ctx := t.Context()
	previous := cloudsync.GetService()
	t.Cleanup(func() { cloudsync.SetService(previous) })
	ring := &failingDeleteStore{}
	cloudsync.SetService(&cloudsync.Service{KeyManager: cloudsync.NewKeyManager(cloudsync.KeyManagerConfig{Keyring: ring})})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/account/me" || r.Header.Get("Authorization") != "Bearer original" {
			http.Error(w, "unexpected session", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]User{"user": {Email: "a@example.com"}})
	}))
	defer server.Close()
	svc := NewService(server.URL)
	svc.keyring = &memoryKeyringStore{}
	require.NoError(t, svc.saveState(ctx, User{Email: "a@example.com"}, true, false))
	require.NoError(t, svc.keyring.Set(ctx, accessTokenKey, "original"))
	_, err := svc.finishLogin(ctx, AuthResponse{User: User{Email: "b@example.com"}, AccessToken: "replacement"}, responseEnvelope{})
	require.Error(t, err)
	require.Equal(t, "a@example.com", svc.Status(ctx).Email)
	token, err := svc.AccessToken(ctx)
	require.NoError(t, err)
	require.Equal(t, "original", token)
	require.Equal(t, 1, ring.attempts)
	require.Error(t, clearCredentials(ctx, ring))
	require.Equal(t, 5, ring.attempts)
}

// TestRestoredProfileRejectsForeignCredentials simulates swapping the SQLite profile independently of the OS keyring.
func TestRestoredProfileRejectsForeignCredentials(t *testing.T) {
	initAccountSecurityTestDB(t)
	ctx := t.Context()
	var lookups int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/account/me":
			lookups++
			switch r.Header.Get("Authorization") {
			case "Bearer alice":
				_ = json.NewEncoder(w).Encode(map[string]User{"user": {Email: "ALICE@example.com"}})
			case "Bearer bob":
				_ = json.NewEncoder(w).Encode(map[string]User{"user": {Email: "bob@example.com"}})
			case "Bearer expired":
				w.WriteHeader(http.StatusUnauthorized)
			default:
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/v1/account/refresh":
			_ = json.NewEncoder(w).Encode(AuthResponse{User: User{Email: "bob@example.com"}, AccessToken: "replacement"})
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := NewService(server.URL)
	ring := &memoryKeyringStore{values: map[string]string{accessTokenKey: "alice", refreshTokenKey: "bob-refresh"}}
	svc.keyring = ring
	alice := User{Email: "alice@example.com"}
	require.NoError(t, svc.saveState(ctx, alice, true, false))
	for range 2 {
		token, err := svc.AccessToken(ctx)
		require.NoError(t, err)
		require.Equal(t, "alice", token)
	}
	require.Equal(t, 1, lookups)
	client, err := cloudsync.NewCloudSyncHTTPClient(cloudsync.CloudSyncHTTPClientConfig{BaseURL: server.URL, AuthProvider: svc})
	require.NoError(t, err)
	ring.values[accessTokenKey] = "unavailable"
	_, err = client.Pull(ctx, cloudsync.CloudSyncPullRequest{})
	require.Error(t, err)
	require.False(t, svc.Status(ctx).SessionExpired)

	ring.values[accessTokenKey] = "bob"
	_, err = client.Push(ctx, cloudsync.CloudSyncPushRequest{})
	require.ErrorContains(t, err, "owner mismatch")
	require.True(t, svc.Status(ctx).SessionExpired)
	require.Empty(t, svc.SyncIdentity(ctx))
	_, err = client.ListDevices(ctx, cloudsync.CloudSyncDeviceListRequest{})
	require.Error(t, err)
	_, err = client.FetchBlobToken(ctx, "local-device")
	require.Error(t, err)
	require.Equal(t, 3, lookups)
	require.Equal(t, "bob", ring.values[accessTokenKey])

	require.NoError(t, svc.saveState(ctx, alice, true, false))
	ring.values[accessTokenKey] = "expired"
	token, err := svc.AccessToken(ctx)
	require.ErrorContains(t, err, "owner mismatch")
	require.Empty(t, token)
	require.Equal(t, "expired", ring.values[accessTokenKey])
	require.True(t, svc.Status(ctx).SessionExpired)

	// Restoring a different profile must invalidate even a previously verified, unchanged token.
	require.NoError(t, svc.saveState(ctx, User{Email: "bob@example.com"}, true, false))
	ring.values[accessTokenKey] = "alice"
	_, err = svc.AccessToken(ctx)
	require.ErrorContains(t, err, "owner mismatch")
	require.Equal(t, "bob@example.com", svc.Status(ctx).Email)
}
