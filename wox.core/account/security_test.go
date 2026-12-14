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
	svc := NewService("")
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
