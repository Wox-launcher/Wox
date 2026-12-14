package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"wox/cloudsync"
	"wox/database"
	"wox/util"
)

// The v2 plan payload is server-driven; the client must decode every field the Cloud Sync page renders.
func TestBillingPlanDecodesServerDrivenOffers(t *testing.T) {
	payload := `{
		"schema_version": 2,
		"policy": {"free_sync_enabled": false, "trial_days": 7, "trial_requires_card": false, "headline": "H", "subheadline": "S", "trial_banner": "B"},
		"offers": [{"id": "annual_pass", "checkout_mode": "payment", "title": "One-Year Pass", "badge": "Best", "price_formatted": "$18",
			"period_label": "/ 365 days", "billing_cycle_label": "One-time", "payment_methods": ["Alipay", "Card"], "features": ["Unlimited devices"],
			"cta_label": "Buy", "recommended": true, "duration_days": 365, "unit_amount": 1800, "currency": "usd"}],
		"free": {"price": {"currency": "usd", "unit_amount": 0, "interval": "month", "formatted": "$0/month"}},
		"pro": {"price": {"currency": "usd", "unit_amount": 199, "interval": "month", "formatted": "$1.99/month"}}
	}`
	var plan BillingPlan
	if err := json.Unmarshal([]byte(payload), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.SchemaVersion != 2 || plan.Policy == nil || plan.Policy.TrialDays != 7 || plan.Policy.TrialRequiresCard || plan.Policy.TrialBanner != "B" {
		t.Fatalf("policy = %+v", plan.Policy)
	}
	if len(plan.Offers) != 1 {
		t.Fatalf("offers = %d, want 1", len(plan.Offers))
	}
	offer := plan.Offers[0]
	if offer.ID != "annual_pass" || offer.CheckoutMode != BillingCheckoutModePayment || !offer.Recommended || offer.DurationDays != 365 ||
		offer.UnitAmount == nil || *offer.UnitAmount != 1800 || len(offer.PaymentMethods) != 2 || offer.PriceFormatted != "$18" {
		t.Fatalf("offer = %+v", offer)
	}
	// Legacy fields stay populated so older UI paths keep working.
	if plan.Pro.Price.Formatted != "$1.99/month" {
		t.Fatalf("legacy pro price = %q", plan.Pro.Price.Formatted)
	}
}

// Servers that predate entitlements send neither schema_version nor offers.
func TestBillingPlanDecodesLegacyPayloadWithoutOffers(t *testing.T) {
	var plan BillingPlan
	if err := json.Unmarshal([]byte(`{"free":{"price":{"formatted":"$0/month"}},"pro":{"price":{"formatted":"$1.99/month"}}}`), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.SchemaVersion != 0 || plan.Policy != nil || len(plan.Offers) != 0 {
		t.Fatalf("legacy plan = %+v, want no server-driven fields", plan)
	}
}

func TestUserDecodesEntitlement(t *testing.T) {
	var user User
	payload := `{"email":"a@b.c","sync_eligible":true,"plan":"pro","sync_limits":{"device_limit":null},"device_count":1,"auto_sync_allowed":true,
		"entitlement":{"status":"trial","source":"trial","expires_at":1760000000000,"trial_eligible":false,"trial_days":7,"legacy_tier":null,
		"can_manage_portal":false,"status_label":"Trial","status_detail":"detail","devices_tip":"tip"}}`
	if err := json.Unmarshal([]byte(payload), &user); err != nil {
		t.Fatal(err)
	}
	if !user.AutoSyncAllowed || user.Entitlement == nil || user.Entitlement.Status != EntitlementStatusTrial ||
		user.Entitlement.ExpiresAt == nil || *user.Entitlement.ExpiresAt != 1760000000000 || user.Entitlement.LegacyTier != nil {
		t.Fatalf("user = %+v entitlement = %+v", user, user.Entitlement)
	}
}

func TestEntitlementStateRoundTripAndClear(t *testing.T) {
	expires := int64(1760000000000)
	encoded, err := json.Marshal(&Entitlement{Status: EntitlementStatusActivePass, ExpiresAt: &expires, StatusLabel: "Pro", CanManagePortal: true})
	if err != nil {
		t.Fatal(err)
	}
	state := database.AccountState{SyncEligible: true, SyncPlan: "pro", SyncDeviceLimit: 2, DeviceCount: 3, AutoSyncAllowed: true, EntitlementJSON: string(encoded)}
	restored := entitlementFromState(state)
	if restored == nil || restored.Status != EntitlementStatusActivePass || !restored.CanManagePortal || restored.ExpiresAt == nil || *restored.ExpiresAt != expires {
		t.Fatalf("restored entitlement = %+v", restored)
	}
	clearEntitlementState(&state)
	if state.SyncEligible || state.SyncPlan != "" || state.SyncDeviceLimit != 0 || state.DeviceCount != 0 || state.AutoSyncAllowed || state.EntitlementJSON != "" {
		t.Fatalf("state after clear = %+v", state)
	}
	if entitlementFromState(state) != nil {
		t.Fatal("cleared state must not restore an entitlement")
	}
	if entitlementFromState(database.AccountState{EntitlementJSON: "{broken"}) != nil {
		t.Fatal("corrupt cached entitlement must be ignored")
	}
}

func TestAccountRequestsIncludeBillingSchemaAndAppVersionHeaders(t *testing.T) {
	var seen []http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Clone())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"code":"ok","message":"OK","data":{}}`))
	}))
	defer server.Close()

	svc := NewService(server.URL)
	svc.SetAppVersion("2.5.2")
	ctx := context.Background()

	if _, err := svc.GetBillingPlan(ctx, "zh"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResendVerification(ctx, "test@example.com", "zh"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("captured %d requests, want 2", len(seen))
	}
	for i, h := range seen {
		if got := h.Get("X-Wox-Billing-Schema"); got != "2" {
			t.Fatalf("request %d X-Wox-Billing-Schema = %q, want 2", i, got)
		}
		if got := h.Get("X-Wox-App-Version"); got != "2.5.2" {
			t.Fatalf("request %d X-Wox-App-Version = %q, want 2.5.2", i, got)
		}
	}
}

type memoryKeyringStore struct {
	values map[string]string
}

func (m *memoryKeyringStore) Get(_ context.Context, key string) (string, error) {
	if val, ok := m.values[key]; ok {
		return val, nil
	}
	return "", cloudsync.ErrKeyNotFound
}

func (m *memoryKeyringStore) Set(_ context.Context, key string, value string) error {
	if m.values == nil {
		m.values = make(map[string]string)
	}
	m.values[key] = value
	return nil
}

func (m *memoryKeyringStore) Delete(_ context.Context, key string) error {
	delete(m.values, key)
	return nil
}

func TestAccountRequestsIncludeAcceptLanguageFromProvider(t *testing.T) {
	var seenAcceptLang string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAcceptLang = r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"code":"ok","message":"OK","data":{}}`))
	}))
	defer server.Close()

	svc := NewService(server.URL)
	svc.SetLangProvider(func() string { return "zh_CN" })

	if _, err := svc.GetBillingPlan(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if seenAcceptLang != "zh-CN" {
		t.Fatalf("Accept-Language = %q, want %q", seenAcceptLang, "zh-CN")
	}
}

func TestRefreshAccountUpdatesCachedEntitlementCopy(t *testing.T) {
	woxDataDir, err := os.MkdirTemp("", "wox-account-refresh-test-*")
	if err != nil {
		t.Fatalf("create wox data directory: %v", err)
	}
	userDataDir, err := os.MkdirTemp("", "wox-account-refresh-user-test-*")
	if err != nil {
		t.Fatalf("create user data directory: %v", err)
	}
	t.Setenv(util.TestWoxDataDirEnv, filepath.Join(woxDataDir, "wox"))
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(userDataDir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init location: %v", err)
	}
	if err := database.Init(context.Background()); err != nil {
		t.Fatalf("init database: %v", err)
	}

	staleEncoded, err := json.Marshal(&Entitlement{
		Status:       EntitlementStatusActivePass,
		StatusLabel:  "会员有效 · 剩余 37 天",
		StatusDetail: "有效期至 2027-01-20 · 不限设备 · 后台自动同步已开启",
		DevicesTip:   "当前套餐不限设备数量",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveAccountState(context.Background(), database.AccountState{
		ID:              accountStateID,
		LoggedIn:        true,
		Email:           "a@b.c",
		SyncEligible:    true,
		SyncPlan:        "pro",
		AutoSyncAllowed: true,
		EntitlementJSON: string(staleEncoded),
	}); err != nil {
		t.Fatal(err)
	}

	var seenPath string
	var seenAcceptLang string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAcceptLang = r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"code":"ok","message":"OK","data":{"user":{"email":"a@b.c","sync_eligible":true,"plan":"pro","sync_limits":{"device_limit":null},"device_count":1,"auto_sync_allowed":true,"entitlement":{"status":"active_pass","source":"pass","expires_at":1800403200000,"trial_eligible":false,"trial_days":7,"legacy_tier":null,"can_manage_portal":false,"status_label":"会员有效 · 剩余 37 天","status_detail":"有效期至 2027-01-20 · 后台自动同步已开启","devices_tip":""}}}}`))
	}))
	defer server.Close()

	svc := NewService(server.URL)
	svc.keyring = &memoryKeyringStore{values: map[string]string{accessTokenKey: "tok-123"}}
	svc.SetLangProvider(func() string { return "zh_CN" })

	if err := svc.RefreshAccount(context.Background()); err != nil {
		t.Fatalf("RefreshAccount failed: %v", err)
	}
	if seenPath != "/v1/account/me" {
		t.Fatalf("request path = %q, want /v1/account/me", seenPath)
	}
	if seenAcceptLang != "zh-CN" {
		t.Fatalf("Accept-Language = %q, want zh-CN", seenAcceptLang)
	}

	status := svc.Status(context.Background())
	if status.Entitlement == nil {
		t.Fatal("expected non-nil entitlement after RefreshAccount")
	}
	if status.Entitlement.StatusDetail != "有效期至 2027-01-20 · 后台自动同步已开启" {
		t.Fatalf("StatusDetail = %q", status.Entitlement.StatusDetail)
	}
	if status.Entitlement.DevicesTip != "" {
		t.Fatalf("DevicesTip = %q, want empty", status.Entitlement.DevicesTip)
	}
}
