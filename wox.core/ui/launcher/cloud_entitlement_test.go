package launcher

import (
	"testing"
	"time"

	"wox/account"
	woxui "wox/ui/runtime"
)

func TestCloudAccountStatusFromContractCopiesEntitlement(t *testing.T) {
	expires := int64(1760000000000)
	tier := "free_v1"
	status := cloudAccountStatusFromContract(account.Status{
		LoggedIn: true, AutoSyncAllowed: true,
		Entitlement: &account.Entitlement{Status: account.EntitlementStatusTrial, ExpiresAt: &expires, TrialEligible: true, TrialDays: 7, LegacyTier: &tier, CanManagePortal: true, StatusLabel: "Trial", StatusDetail: "d", DevicesTip: "t"},
	})
	got := status.Entitlement
	if !status.AutoSyncAllowed || got == nil || got.Status != account.EntitlementStatusTrial || got.ExpiresAt != expires || !got.TrialEligible || got.TrialDays != 7 ||
		got.LegacyTier != "free_v1" || !got.CanManagePortal || got.StatusLabel != "Trial" || got.DevicesTip != "t" {
		t.Fatalf("entitlement = %+v", got)
	}
	if legacy := cloudAccountStatusFromContract(account.Status{LoggedIn: true, Plan: "pro"}); legacy.Entitlement != nil {
		t.Fatal("an older server must leave the entitlement empty so the plan-name fallback applies")
	}
}

func TestCloudBillingPlanFromContractCopiesServerOffers(t *testing.T) {
	plan := cloudBillingPlanFromContract(account.BillingPlan{
		SchemaVersion: 2,
		Policy:        &account.BillingPlanPolicy{TrialDays: 7, Headline: "H", Subheadline: "S", TrialBanner: "B"},
		Offers:        []account.BillingOffer{{ID: "annual_pass", Title: "Year", PriceFormatted: "$18", PaymentMethods: []string{"Alipay"}, Features: []string{"x"}, Recommended: true}},
	})
	if plan.Policy.TrialDays != 7 || plan.Policy.TrialBanner != "B" || len(plan.Offers) != 1 || plan.Offers[0].ID != "annual_pass" || !plan.Offers[0].Recommended || plan.Offers[0].PaymentMethods[0] != "Alipay" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestCloudPaidLongActive(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	pass := func(expires time.Time) cloudAccountStatus {
		return cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusActivePass, ExpiresAt: expires.UnixMilli()}}
	}
	cases := []struct {
		name   string
		status cloudAccountStatus
		want   bool
	}{
		{"pass with a year left", pass(now.AddDate(1, 0, 0)), true},
		{"fresh monthly pass", pass(now.Add(29 * 24 * time.Hour)), true},
		{"pass inside the renewal window", pass(now.AddDate(0, 0, 5)), false},
		{"pass without a known expiry", cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusActivePass}}, true},
		{"subscription renews itself", cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusActiveSubscription, ExpiresAt: now.Add(time.Hour).UnixMilli()}}, true},
		{"trial still needs a purchase prompt", cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusTrial}}, false},
		{"expired", cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusExpired}}, false},
		{"legacy free", cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusLegacyFree}}, false},
		{"older server pro", cloudAccountStatus{Plan: "pro"}, true},
		{"older server free", cloudAccountStatus{Plan: "free"}, false},
	}
	for _, tc := range cases {
		if got := cloudPaidLongActive(tc.status, now); got != tc.want {
			t.Errorf("%s: cloudPaidLongActive = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCloudDeviceLimitPrefersDeviceListThenAccount(t *testing.T) {
	two, five := 2, 5
	if limit, limited := cloudDeviceLimit(cloudSettingsSnapshot{Devices: cloudDeviceList{DeviceLimit: &two}, Account: cloudAccountStatus{SyncLimits: cloudSyncLimits{DeviceLimit: &five}}}); !limited || limit != 2 {
		t.Fatalf("limit = %d limited = %v, want device list value 2", limit, limited)
	}
	if limit, limited := cloudDeviceLimit(cloudSettingsSnapshot{Account: cloudAccountStatus{SyncLimits: cloudSyncLimits{DeviceLimit: &five}}}); !limited || limit != 5 {
		t.Fatalf("limit = %d limited = %v, want account value 5", limit, limited)
	}
	if _, limited := cloudDeviceLimit(cloudSettingsSnapshot{}); limited {
		t.Fatal("no limit anywhere means unlimited devices")
	}
}

func TestCloudOfferCardsFollowServerAndFallBackToLegacyProPrice(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_cloud_sync_subscribe": "Subscribe", "ui_cloud_sync_plan_pro": "Pro"}}})
	c := app.cloudSettings
	c.language = &app.language
	snapshot := settingsSnapshot{cloud: cloudSettingsSnapshot{BillingPlan: cloudBillingPlan{Offers: []cloudBillingOffer{
		{ID: "annual_pass", Title: "Year", PriceFormatted: "$18", CTALabel: "Buy year", Recommended: true},
		{ID: "monthly_pass", Title: "Month", PriceFormatted: "$2.99"},
	}}}}
	cards := c.cloudOfferCardProps(snapshot, true)
	if len(cards) != 2 || !cards[0].ShowCTA || !cards[0].CTAEnabled || cards[0].CTALabel != "Buy year" || cards[1].CTALabel != "Subscribe" {
		t.Fatalf("cards = %+v", cards)
	}
	if signedOut := c.cloudOfferCardProps(snapshot, false); signedOut[0].ShowCTA || signedOut[0].OnTap != nil {
		t.Fatal("signed-out cards must be informational")
	}
	snapshot.cloud.Busy = "billing"
	if busy := c.cloudOfferCardProps(snapshot, true); busy[0].CTAEnabled {
		t.Fatal("purchase buttons must be disabled while another cloud action runs")
	}

	legacy := settingsSnapshot{cloud: cloudSettingsSnapshot{BillingPlan: cloudBillingPlan{Pro: cloudBillingPlanTier{Price: cloudBillingPlanPrice{Formatted: "$1.99/month"}}}}}
	fallback := c.cloudOfferCardProps(legacy, true)
	if len(fallback) != 1 || fallback[0].Price != "$1.99/month" || fallback[0].Title != "Pro" || fallback[0].ID != "" {
		t.Fatalf("legacy fallback = %+v", fallback)
	}
	if none := c.cloudOfferCardProps(settingsSnapshot{}, true); len(none) != 0 {
		t.Fatal("no offers and no legacy price must render no cards")
	}
}

func TestCloudOffersVisibleOnlyWhenAccountNeedsAPassOrExpanded(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{}}})
	c := app.cloudSettings
	c.language = &app.language
	offers := []cloudBillingOffer{{ID: "annual_pass", PriceFormatted: "$18"}}
	snapshotFor := func(status cloudAccountStatus, expanded bool) settingsSnapshot {
		status.LoggedIn = true
		return settingsSnapshot{cloud: cloudSettingsSnapshot{Account: status, BillingPlan: cloudBillingPlan{Offers: offers}, OffersExpanded: expanded}}
	}
	farFuture := time.Now().AddDate(1, 0, 0).UnixMilli()
	paid := cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusActivePass, ExpiresAt: farFuture}}
	if c.cloudOffersViewProps(snapshotFor(paid, false)).Visible {
		t.Fatal("an account with a long-running pass must not see purchase cards")
	}
	if !c.cloudOffersViewProps(snapshotFor(paid, true)).Visible {
		t.Fatal("expanding renewal must show the cards")
	}
	if !c.cloudOffersViewProps(snapshotFor(cloudAccountStatus{Entitlement: &cloudEntitlement{Status: account.EntitlementStatusExpired}}, false)).Visible {
		t.Fatal("an expired account must see purchase cards")
	}
	if c.cloudOffersViewProps(settingsSnapshot{cloud: cloudSettingsSnapshot{BillingPlan: cloudBillingPlan{Offers: offers}}}).Visible {
		t.Fatal("signed-out pages show offers in the intro, not in the account section")
	}
}

func TestCloudTrialActionLabelUsesServerDays(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_cloud_sync_start_trial": "Start {days}-day free trial", "ui_cloud_sync_start_trial_plain": "Start free trial",
	}}})
	c := app.cloudSettings
	c.language = &app.language
	build := func(entitlement *cloudEntitlement, policyDays int) settingsSnapshot {
		return settingsSnapshot{cloud: cloudSettingsSnapshot{Account: cloudAccountStatus{LoggedIn: true, Entitlement: entitlement}, BillingPlan: cloudBillingPlan{Policy: cloudBillingPolicy{TrialDays: policyDays}}}}
	}
	if got := c.cloudTrialActionLabel(build(&cloudEntitlement{TrialEligible: true, TrialDays: 7}, 0)); got != "Start 7-day free trial" {
		t.Fatalf("label = %q", got)
	}
	if got := c.cloudTrialActionLabel(build(&cloudEntitlement{TrialEligible: true}, 3)); got != "Start 3-day free trial" {
		t.Fatalf("policy fallback label = %q", got)
	}
	if got := c.cloudTrialActionLabel(build(&cloudEntitlement{TrialEligible: true}, 0)); got != "Start free trial" {
		t.Fatalf("plain label = %q", got)
	}
	if got := c.cloudTrialActionLabel(build(&cloudEntitlement{}, 7)); got != "" {
		t.Fatalf("ineligible account label = %q, want hidden", got)
	}
	if got := c.cloudTrialActionLabel(build(nil, 7)); got != "" {
		t.Fatalf("older server label = %q, want hidden", got)
	}
}

func TestCloudRedeemFormRequiresCode(t *testing.T) {
	if got := validateCloudForm("redeem", map[string]string{"RedeemCode": ""}, false); got != "i18n:ui_cloud_sync_redeem_code_required" {
		t.Fatalf("empty redeem code validation = %q", got)
	}
	if got := validateCloudForm("redeem", map[string]string{"RedeemCode": "WOX-AAAA-BBBB"}, false); got != "" {
		t.Fatalf("valid redeem code validation = %q", got)
	}
}

func TestCloudCanManageBilling(t *testing.T) {
	if !cloudCanManageBilling(cloudAccountStatus{Entitlement: &cloudEntitlement{CanManagePortal: true}}) {
		t.Fatal("portal access comes from the entitlement")
	}
	if cloudCanManageBilling(cloudAccountStatus{Plan: "pro", Entitlement: &cloudEntitlement{}}) {
		t.Fatal("a trial or redeemed account has no billing portal even when the plan is pro")
	}
	if !cloudCanManageBilling(cloudAccountStatus{Plan: "pro"}) || cloudCanManageBilling(cloudAccountStatus{Plan: "free"}) {
		t.Fatal("older servers expose only the plan name")
	}
}

func TestCloudDevicesTipUsesEntitlementCopyWhenIneligible(t *testing.T) {
	c := &cloudSettingsController{
		language: &languageCatalog{translations: map[string]string{
			"ui_cloud_sync_entitlement_required": "Start a free trial or get a Pass to use cloud sync",
			"ui_cloud_sync_devices_pro_tips":     "Your plan supports unlimited devices",
		}},
		imageForTint: func(woxImage, *woxui.Color, int) *woxui.Image { return nil },
	}
	props := c.cloudDevicesViewProps(settingsSnapshot{
		cloud: cloudSettingsSnapshot{
			Account: cloudAccountStatus{LoggedIn: true, SyncEligible: false, Entitlement: &cloudEntitlement{Status: "none"}},
		},
	}, 1)
	if props.Tips != "Start a free trial or get a Pass to use cloud sync" {
		t.Fatalf("ineligible devices tip = %q", props.Tips)
	}
	unlimited := c.cloudDevicesViewProps(settingsSnapshot{
		cloud: cloudSettingsSnapshot{
			Account: cloudAccountStatus{LoggedIn: true, SyncEligible: true, Entitlement: &cloudEntitlement{Status: "active_pass"}},
		},
	}, 1)
	if unlimited.Tips != "" {
		t.Fatalf("unlimited devices tip = %q, want empty", unlimited.Tips)
	}
}

// Only enabled, eligible accounts should advertise automatic sync in the status row.
func TestCloudPassAndAutomaticSyncDetails(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_cloud_sync_pass_until": "Valid until {date}", "ui_cloud_sync_auto_on": "Automatic sync is on",
		"ui_cloud_sync_last_sync_time": "Last sync", "ui_cloud_sync_never": "Never",
	}}})
	c := app.cloudSettings
	c.language = &app.language
	entitlement := &cloudEntitlement{Status: account.EntitlementStatusActivePass, ExpiresAt: time.Date(2027, 12, 18, 12, 0, 0, 0, time.Local).UnixMilli(), StatusDetail: "Server detail"}
	snapshot := settingsSnapshot{cloud: cloudSettingsSnapshot{
		Account: cloudAccountStatus{SyncEligible: true, SyncEnabled: true, AutoSyncAllowed: true, Entitlement: entitlement},
		Sync:    cloudSyncStatus{Enabled: true, KeyStatus: cloudSyncKeyStatus{Available: true}, State: &cloudSyncState{Bootstrapped: true}},
	}}
	if _, _, detail := c.cloudPlanSummary(snapshot); detail != "Valid until 2027-12-18" {
		t.Fatalf("pass detail = %q", detail)
	}
	entitlement.Status = account.EntitlementStatusActiveSubscription
	if _, _, detail := c.cloudPlanSummary(snapshot); detail != entitlement.StatusDetail {
		t.Fatalf("subscription detail = %q", detail)
	}
	if _, detail, _, _ := c.cloudSyncPresentation(snapshot); detail != "Last sync · Never · Automatic sync is on" {
		t.Fatalf("auto detail = %q", detail)
	}
	snapshot.cloud.Account.AutoSyncAllowed = false
	if _, detail, _, _ := c.cloudSyncPresentation(snapshot); detail != "Last sync · Never" {
		t.Fatalf("manual detail = %q", detail)
	}
}
