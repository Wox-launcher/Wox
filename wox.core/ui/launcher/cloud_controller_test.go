package launcher

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/account"
	"wox/cloudsync"
	"wox/common/icons"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// cloudFakeService serves typed cloud operations with optional blocking.
type cloudFakeService struct {
	contract.Services
	mu sync.Mutex

	account account.Status
	sync    cloudsync.ServiceStatus
	devices cloudsync.CloudSyncDeviceListResponse
	plugins []contract.PluginCatalogItem
	plan    account.BillingPlan

	accountErr   error
	syncErr      error
	devicesErr   error
	pluginsErr   error
	planErr      error
	bootstrap    contract.CloudBootstrapStatus
	bootstrapErr error
	startErr     error

	// Blocking: when pathSel matches, entered is closed and the call blocks on release.
	entered chan<- struct{}
	release <-chan struct{}
	pathSel string

	cleanupCalls   int
	cleanupErr     error
	clearErr       error
	blobUsageCalls int
	blobUsage      cloudsync.BlobUsageResponse
	blobStatsErr   error
	blobStats      cloudsync.BlobLocalCacheStats
}

func (f *cloudFakeService) operation(path string) {
	if path == f.pathSel && f.entered != nil && f.release != nil {
		close(f.entered)
		<-f.release
	}
}

func (f *cloudFakeService) AccountStatus(_ context.Context, _ string) (account.Status, error) {
	f.operation("/account/status")
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.account, f.accountErr
}

func (f *cloudFakeService) CloudSyncStatus(_ context.Context, _ string) (cloudsync.ServiceStatus, error) {
	f.operation("/sync/status")
	return f.sync, f.syncErr
}

func (f *cloudFakeService) CloudDevices(_ context.Context, _ string) (cloudsync.CloudSyncDeviceListResponse, error) {
	f.operation("/sync/devices/list")
	return f.devices, f.devicesErr
}

func (f *cloudFakeService) BillingPlan(_ context.Context, _ string) (account.BillingPlan, error) {
	f.operation("/account/billing/plan")
	return f.plan, f.planErr
}

func (f *cloudFakeService) CloudBlobUsage(_ context.Context, _ string, _ bool) (cloudsync.BlobUsageResponse, cloudsync.BlobLocalCacheStats, error) {
	f.mu.Lock()
	f.blobUsageCalls++
	usage := f.blobUsage
	stats := f.blobStats
	err := f.blobStatsErr
	f.mu.Unlock()
	if stats.LimitBytes == 0 {
		stats.LimitBytes = cloudsync.DefaultBlobCacheMaxBytes
	}
	return usage, stats, err
}

func (f *cloudFakeService) CleanupCloudBlobs(_ context.Context, _ string, _ cloudsync.BlobCleanupScope, _ string) (int, error) {
	f.cleanupCalls++
	return 0, f.cleanupErr
}

func (f *cloudFakeService) ClearLocalBlobCache(_ context.Context, _ string) (int64, error) {
	return 0, f.clearErr
}

func (f *cloudFakeService) Plugins(_ context.Context, _ string, _ contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	f.operation("/plugin/installed")
	return append([]contract.PluginCatalogItem(nil), f.plugins...), f.pluginsErr
}

func (f *cloudFakeService) CloudBootstrapStatus(_ context.Context, _ string) (contract.CloudBootstrapStatus, error) {
	return f.bootstrap, f.bootstrapErr
}

func (f *cloudFakeService) StartCloudBootstrap(_ context.Context, _ string, _ string) error {
	return f.startErr
}

func newCloudControllerDeps() (CommonDeps, *int) {
	invalidateCalled := 0
	deps := CommonDeps{
		Invalidate: func() { invalidateCalled++ },
		Translate:  func(s string) string { return s },
	}
	return deps, &invalidateCalled
}

func TestCloudControllerAccount(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	c.SetAccount(cloudAccountStatus{LoggedIn: true, Email: "a@b.com", Plan: "pro"})
	got := c.Account()
	if !got.LoggedIn || got.Email != "a@b.com" || got.Plan != "pro" {
		t.Fatalf("Account = %+v, want LoggedIn/Email/Plan", got)
	}
}

func TestCloudControllerDevices(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	c.SetDevices(cloudDeviceList{Devices: []cloudDevice{{DeviceID: "d1", DeviceName: "Mac"}}, CurrentDeviceID: "d1"})
	got := c.Devices()
	if len(got.Devices) != 1 || got.Devices[0].DeviceID != "d1" || got.CurrentDeviceID != "d1" {
		t.Fatalf("Devices = %+v, want [d1] with CurrentDeviceID=d1", got)
	}
	// Verify Devices() returns a copy so the controller state is not aliased.
	got.Devices[0].DeviceID = "mutated"
	if c.Devices().Devices[0].DeviceID != "d1" {
		t.Fatalf("Devices() should return a copy, but mutation leaked into controller state")
	}
}

func TestCloudControllerForm(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	form := &cloudFormState{kind: "login", title: "Login"}
	c.SetForm(form)
	if got := c.Form(); got != form {
		t.Fatalf("Form mismatch: got %v, want %v", got, form)
	}
}

func TestCloudControllerPluginDialogCopiesTransientState(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	want := &cloudPluginExclusionDialogState{selected: "plugin-a", choiceOpen: true, choiceAnchor: woxui.Rect{X: 10, Y: 20, Width: 300, Height: 34}}
	c.SetPluginDialog(want)

	got := c.PluginDialog()
	if got == nil || got.selected != "plugin-a" || !got.choiceOpen || got.choiceAnchor != want.choiceAnchor {
		t.Fatalf("PluginDialog = %+v, want copied dialog state", got)
	}
	got.selected = "mutated"
	if c.PluginDialog().selected != "plugin-a" {
		t.Fatal("PluginDialog should return a copy")
	}
	snapshot := c.Snapshot()
	if snapshot.PluginDialog == nil || snapshot.PluginDialog.Selected != "plugin-a" || !snapshot.PluginDialog.ChoiceOpen {
		t.Fatalf("snapshot plugin dialog = %+v, want selected/open state", snapshot.PluginDialog)
	}
	c.SetPluginDialog(nil)
	if c.PluginDialog() != nil || c.Snapshot().PluginDialog != nil {
		t.Fatal("SetPluginDialog(nil) should dismiss the dialog")
	}
}

func TestCloudControllerReloadSuccess(t *testing.T) {
	deps, invalidateCalled := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	service := &cloudFakeService{
		account: account.Status{LoggedIn: true, Email: "u@x.com", SyncEnabled: true, SyncEligible: true},
		sync:    cloudsync.ServiceStatus{Enabled: true},
		devices: cloudsync.CloudSyncDeviceListResponse{Devices: []cloudsync.CloudSyncDevice{{DeviceID: "d1"}}},
		plugins: []contract.PluginCatalogItem{{ID: "p1", Name: "Plugin One"}},
	}
	c.ReloadCloudSync(context.Background(), service, "session", nil, true)
	snap := c.Snapshot()
	if !c.Loaded() {
		t.Fatalf("Loaded should be true after successful reload")
	}
	if snap.Error != "" {
		t.Fatalf("Error should be empty, got %q", snap.Error)
	}
	if snap.Loading {
		t.Fatalf("Loading should be false after reload completes")
	}
	if !snap.Account.LoggedIn || snap.Account.Email != "u@x.com" {
		t.Fatalf("Account = %+v, want LoggedIn/Email", snap.Account)
	}
	if !snap.Sync.Enabled {
		t.Fatalf("Sync should be enabled")
	}
	if len(snap.Devices.Devices) != 1 {
		t.Fatalf("Devices len = %d, want 1", len(snap.Devices.Devices))
	}
	if len(snap.Plugins) != 1 || snap.Plugins[0].ID != "p1" {
		t.Fatalf("Plugins = %+v, want [p1]", snap.Plugins)
	}
	if *invalidateCalled < 2 {
		t.Fatalf("Invalidate should be called at least twice, got %d", *invalidateCalled)
	}
}

func TestCloudControllerReloadError(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	service := &cloudFakeService{accountErr: errors.New("network down")}
	c.ReloadCloudSync(context.Background(), service, "session", nil, true)
	snap := c.Snapshot()
	if c.Loaded() {
		t.Fatalf("Loaded should be false after error")
	}
	if snap.Error == "" {
		t.Fatalf("Error should be recorded, got empty")
	}
	if snap.Loading {
		t.Fatalf("Loading should be false after error")
	}
}

func TestCloudControllerSilentReloadDoesNotShowLoading(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	service := &cloudFakeService{entered: entered, release: release, pathSel: "/account/status"}

	go func() {
		c.ReloadCloudSync(context.Background(), service, "session", nil, false)
		close(done)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for silent reload")
	}
	if c.Snapshot().Loading {
		t.Fatal("silent reload should keep loading hidden")
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for silent reload to finish")
	}
}

// TestCloudControllerRevisionGuard verifies that a response from a superseded
// reload is discarded. The first reload blocks on /account/status; while it is
// blocked, a second reload increments the revision. When the first reload is
// released, its response must be ignored because revision no longer matches.
func TestCloudControllerRevisionGuard(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}

	enteredAccount := make(chan struct{})
	releaseAccount := make(chan struct{})
	blockingService := &cloudFakeService{
		account: account.Status{LoggedIn: true, Email: "stale@x.com"},
		sync:    cloudsync.ServiceStatus{Enabled: true},
		entered: enteredAccount,
		release: releaseAccount,
		pathSel: "/account/status",
	}

	// First reload blocks inside AccountStatus.
	go c.ReloadCloudSync(context.Background(), blockingService, "session", nil, true)

	// Wait until the first reload has entered Post and is blocked.
	select {
	case <-enteredAccount:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first reload to enter Post")
	}

	// Second reload runs on a non-blocking client and completes immediately,
	// bumping the revision past the first reload's.
	secondService := &cloudFakeService{
		account: account.Status{LoggedIn: false, Email: "fresh@x.com"},
		sync:    cloudsync.ServiceStatus{Enabled: false},
	}
	c.ReloadCloudSync(context.Background(), secondService, "session", nil, true)

	// After the second reload, Loaded must be true (both account and sync succeeded),
	// and the account must be the second client's (fresh), not the first's (stale).
	if !c.Loaded() {
		t.Fatalf("Loaded should be true after second reload")
	}
	if got := c.Account().Email; got != "fresh@x.com" {
		t.Fatalf("Account.Email = %q after second reload, want fresh@x.com (stale response leaked)", got)
	}
	if got := c.Sync().Enabled; got {
		t.Fatalf("Sync.Enabled = true after second reload, want false (stale response leaked)")
	}

	// Release the first reload's blocked Post. Its response must be discarded.
	close(releaseAccount)

	// Give the first reload's goroutine a moment to run its post-Post commit path.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if c.Account().Email != "fresh@x.com" || c.Sync().Enabled {
			t.Fatalf("stale response from first reload overwrote fresh state: Account=%q Sync=%v", c.Account().Email, c.Sync().Enabled)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCloudControllerSilentReloadStillRequestsMissingBilling(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	service := &cloudFakeService{
		account: account.Status{LoggedIn: true, Email: "u@x.com"},
		sync:    cloudsync.ServiceStatus{Enabled: true},
	}
	c.ReloadCloudSync(context.Background(), service, "session", nil, false)
	if !c.Loaded() {
		t.Fatal("silent reload should mark cloud status loaded")
	}
	if c.BillingLoaded() {
		t.Fatal("silent reload without billing callback should leave prices unloaded")
	}

	requested := false
	c.ReloadCloudSync(context.Background(), service, "session", func() { requested = true }, false)
	if !requested {
		t.Fatal("already-loaded cloud status should still request missing billing prices")
	}
}

func TestCloudControllerReloadBillingPlan(t *testing.T) {
	deps, invalidateCalled := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	amount := 300
	service := &cloudFakeService{plan: account.BillingPlan{
		Pro: account.BillingPlanTier{
			Price: account.BillingPlanPrice{Formatted: "$1.99/month", Currency: "usd", UnitAmount: &amount, Interval: "month"},
			Trial: &account.BillingPlanTrial{Days: 30, Interval: "month", IntervalCount: 1, Formatted: "1 month free"},
		},
	}}
	c.ReloadBillingPlan(context.Background(), service, "session")
	if !c.BillingLoaded() {
		t.Fatal("BillingLoaded should be true after a successful plan fetch")
	}
	if got := c.BillingPlan().Pro.Price.Formatted; got != "$1.99/month" {
		t.Fatalf("Pro price = %q, want $1.99/month", got)
	}
	if trial := c.BillingPlan().Pro.Trial; trial == nil || trial.Formatted != "1 month free" || trial.IntervalCount != 1 {
		t.Fatalf("Pro trial = %#v, want 1 month free", trial)
	}
	if *invalidateCalled < 1 {
		t.Fatalf("Invalidate should be called after billing reload, got %d", *invalidateCalled)
	}

	c = newCloudSettingsController(deps)
	service = &cloudFakeService{planErr: errors.New("plan unavailable")}
	c.ReloadBillingPlan(context.Background(), service, "session")
	if !c.BillingLoaded() {
		t.Fatal("BillingLoaded should be true after a failed plan fetch so the UI can leave loading")
	}
	if got := c.BillingPlan().Pro.Price.Formatted; got != "" {
		t.Fatalf("failed plan fetch should keep empty price, got %q", got)
	}
}

func TestCloudControllerPreloadAndBillingRevisionGuard(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}

	// Cold preload marks Loading while in flight and warms both account/sync and billing plan.
	c.services = &cloudFakeService{
		account: account.Status{LoggedIn: false},
		sync:    cloudsync.ServiceStatus{Enabled: false},
		plan:    account.BillingPlan{SchemaVersion: 2, Policy: &account.BillingPlanPolicy{Headline: "Server Headline"}},
	}
	c.lifecycleCtx = context.Background()
	c.preloadCloudSync()
	if !c.Loaded() || c.Loading() {
		t.Fatalf("cold preload should mark Loaded=true Loading=false, got Loaded=%v Loading=%v", c.Loaded(), c.Loading())
	}
	deadline := time.Now().Add(2 * time.Second)
	for !c.BillingLoaded() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !c.BillingLoaded() || c.BillingPlan().Policy.Headline != "Server Headline" {
		t.Fatalf("preload should fetch billing plan, got loaded=%v headline=%q", c.BillingLoaded(), c.BillingPlan().Policy.Headline)
	}

	// Warm preload keeps Loading=false and refreshes silently.
	c.services = &cloudFakeService{
		account: account.Status{LoggedIn: true, Email: "warm@x.com"},
		sync:    cloudsync.ServiceStatus{Enabled: true},
	}
	c.preloadCloudSync()
	if c.Loading() || c.Account().Email != "warm@x.com" {
		t.Fatalf("warm preload should refresh silently, got Loading=%v Email=%q", c.Loading(), c.Account().Email)
	}
}

func TestCloudControllerSkipsDevicesWhenNotSyncEligible(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	service := &cloudFakeService{
		account:    account.Status{LoggedIn: true, Email: "new@x.com", SyncEligible: false},
		sync:       cloudsync.ServiceStatus{Enabled: false},
		devicesErr: errors.New("subscription_required"),
	}
	c.ReloadCloudSync(context.Background(), service, "session", nil, true)
	snap := c.Snapshot()
	if !c.Loaded() {
		t.Fatal("Loaded should be true when account and sync status succeed")
	}
	if snap.Error != "" {
		t.Fatalf("Error = %q, want empty because devices list should not be fetched without entitlement", snap.Error)
	}
}

func TestCloudBootstrapOpensRecoveryFormWithoutRemoteKeyAndKeepsError(t *testing.T) {
	service := &cloudFakeService{
		account:   account.Status{LoggedIn: true, SyncEligible: true},
		bootstrap: contract.CloudBootstrapStatus{HasRemoteKey: false, HasRemoteData: false},
		startErr:  errors.New("cloud sync key is missing"),
	}
	deps, _ := newCloudControllerDeps()
	app := bindTestApp(&App{services: service, cloudSettings: newCloudSettingsController(deps)})
	t.Cleanup(app.stopDecorationTimer)
	c := app.cloudSettings
	c.SetSync(cloudSyncStatus{KeyStatus: cloudSyncKeyStatus{Available: true}})

	// Even when a stale local key is present, missing remote key must open the recovery-code form.
	c.beginCloudBootstrap()
	deadline := time.Now().Add(2 * time.Second)
	for c.Form() == nil && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if c.Form() == nil || c.Form().kind != "bootstrap" {
		t.Fatalf("Form = %+v, want bootstrap recovery form", c.Form())
	}

	// runCloudBootstrap must keep its error visible after reloadCloudSync clears previous errors.
	c.SetForm(nil)
	c.runCloudBootstrap("secret")
	deadline = time.Now().Add(2 * time.Second)
	for (c.Busy() != "" || c.Error() == "") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(c.Error(), "cloud sync key is missing") {
		t.Fatalf("Error = %q, want bootstrap error preserved after reload", c.Error())
	}
}

func TestCloudControllerStorageRefreshCleanupAndClearCache(t *testing.T) {
	service := &cloudFakeService{
		account: account.Status{LoggedIn: true, SyncEligible: true},
	}
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}

	c.RefreshCloudStorage(context.Background(), service, "session")
	snap := c.Snapshot()
	if !snap.BlobLoaded || snap.BlobError != "" {
		t.Fatalf("expected BlobLoaded=true and empty BlobError, got loaded=%v err=%q", snap.BlobLoaded, snap.BlobError)
	}

	c.RequestCleanupPluginBlobs("notes-id", "Notes")
	snap = c.Snapshot()
	if snap.PendingCleanupPluginID != "notes-id" || snap.PendingCleanupName != "Notes" {
		t.Fatalf("unexpected pending cleanup state: %+v", snap)
	}

	c.ConfirmCleanupPluginBlobs(context.Background(), service, "session", "notes-id", "")
	snap = c.Snapshot()
	if snap.PendingCleanupPluginID != "" || snap.BlobError != "" {
		t.Fatalf("expected cleared pending cleanup and no error, got id=%q err=%q", snap.PendingCleanupPluginID, snap.BlobError)
	}

	c.ClearLocalBlobCache(context.Background(), service, "session")
}

func TestCloudStorageViewPropsHidesSummaryUntilLoaded(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}
	expectedManageImg := &woxui.Image{Width: 32, Height: 32}
	var gotIcon woxImage
	var gotSize int
	c.imageForTint = func(img woxImage, _ *woxui.Color, size int) *woxui.Image {
		gotIcon = img
		gotSize = size
		return expectedManageImg
	}

	snap := settingsSnapshot{
		cloud: cloudSettingsSnapshot{
			Account:    cloudAccountStatus{LoggedIn: true, SyncEligible: true},
			BlobLoaded: false,
			BlobError:  "network timeout",
		},
	}
	props := c.cloudStorageViewProps(snap, 2)
	if props.ManageIcon != expectedManageImg || gotIcon != fromCoreImage(icons.Get(icons.ControlInternalDrive)) || gotSize != 32 {
		t.Fatalf("expected ControlInternalDrive manage icon at physical size 32, got icon=%v size=%d ptr=%v", gotIcon, gotSize, props.ManageIcon)
	}
	if props.Loaded {
		t.Fatalf("expected Loaded=false")
	}
	if props.SummaryText != "" || props.ObjectsText != "" {
		t.Fatalf("expected empty summary/objects before initial load, got summary=%q objects=%q", props.SummaryText, props.ObjectsText)
	}
	if props.Error != "network timeout" {
		t.Fatalf("expected error preserved, got %q", props.Error)
	}

	// Standards #1: expired_grace accounts remain eligible to view storage card, with cleanup disabled
	graceExp := time.Now().Add(10 * 24 * time.Hour).UnixMilli()
	graceSnap := settingsSnapshot{
		cloud: cloudSettingsSnapshot{
			Account:    cloudAccountStatus{LoggedIn: true, SyncEligible: false, Entitlement: &cloudEntitlement{Status: account.EntitlementStatusExpired}},
			BlobLoaded: true,
			BlobUsage: cloudsync.BlobUsageResponse{
				Plan:           cloudsync.BlobPlanExpiredGrace,
				GraceExpiresAt: &graceExp,
				QuotaBytes:     1024 * 1024 * 1024,
				UsedBytes:      512 * 1024,
				MaxObjects:     3000,
				UsedObjects:    2,
				Plugins:        []cloudsync.BlobPluginUsage{{SourcePluginID: "notes", QuotaBytes: 512 * 1024, FileCount: 2}},
			},
		},
	}
	graceProps := c.cloudStorageViewProps(graceSnap, 1)
	if !graceProps.Eligible || graceProps.GraceBanner == "" || len(graceProps.Plugins) != 1 || graceProps.Plugins[0].Enabled {
		t.Fatalf("expected eligible read-only expired_grace props with disabled cleanup, got %+v", graceProps)
	}
}

func TestCloudControllerCleanupAccountBindingAndClearCacheErrorPreservation(t *testing.T) {
	service := &cloudFakeService{
		account:   account.Status{LoggedIn: true, Email: "alice@example.com", SyncEligible: true},
		blobStats: cloudsync.BlobLocalCacheStats{UsedBytes: 2048, FileCount: 2, LimitBytes: cloudsync.DefaultBlobCacheMaxBytes},
	}
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}

	// Load initial state as alice@example.com
	c.ReloadCloudSync(context.Background(), service, "session", nil, false)
	deadline := time.Now().Add(2 * time.Second)
	for c.Snapshot().Loading && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	c.RequestCleanupPluginBlobs("notes-id", "Notes")
	if c.Snapshot().PendingCleanupPluginID != "notes-id" {
		t.Fatalf("expected pending cleanup for notes-id")
	}

	// Switching account clears pending cleanup state and aborts stale confirmation
	service.account = account.Status{LoggedIn: true, Email: "bob@example.com", SyncEligible: true}
	c.ConfirmCleanupPluginBlobs(context.Background(), service, "session", "notes-id", "alice@example.com")
	if service.cleanupCalls != 0 {
		t.Fatalf("expected CleanupCloudBlobs not called on account mismatch, got %d", service.cleanupCalls)
	}

	// Reload as bob, verify pendingCleanup cleared, then test ClearLocalBlobCache failure preserves existing cache stats
	c.RequestCleanupPluginBlobs("notes-id", "Notes")
	c.ReloadCloudSync(context.Background(), service, "session", nil, false)
	deadline = time.Now().Add(2 * time.Second)
	for (c.Snapshot().Loading || c.Snapshot().PendingCleanupPluginID != "") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if c.Snapshot().PendingCleanupPluginID != "" {
		t.Fatalf("expected pending cleanup cleared on account switch, got %q", c.Snapshot().PendingCleanupPluginID)
	}

	service.clearErr = errors.New("disk permission denied")
	service.blobStatsErr = errors.New("stats unavailable")
	c.ClearLocalBlobCache(context.Background(), service, "session")
	snap := c.Snapshot()
	if snap.BlobCache.UsedBytes != 2048 {
		t.Fatalf("expected previous cache stats preserved on error, got %d", snap.BlobCache.UsedBytes)
	}
	if snap.BlobError == "" || strings.Contains(snap.BlobError, "disk permission denied") {
		t.Fatalf("expected localized BlobError without raw error string, got %q", snap.BlobError)
	}

	// Standards #2: fail closed when AccountStatus verification fails before cleanup
	service.accountErr = errors.New("network offline")
	c.ConfirmCleanupPluginBlobs(context.Background(), service, "session", "notes-id", "bob@example.com")
	if service.cleanupCalls != 0 {
		t.Fatalf("expected CleanupCloudBlobs not called when AccountStatus fails, got %d", service.cleanupCalls)
	}
	snap = c.Snapshot()
	if snap.BlobLoading || snap.BlobError == "" {
		t.Fatalf("expected BlobLoading=false and localized BlobError on AccountStatus error, got loading=%v err=%q", snap.BlobLoading, snap.BlobError)
	}
}

func TestCloudControllerStorageDialogLifecycle(t *testing.T) {
	deps, _ := newCloudControllerDeps()
	c := newCloudSettingsController(deps)
	c.language = &languageCatalog{}
	c.account = cloudAccountStatus{LoggedIn: true, Email: "alice@example.com", SyncEligible: true}

	c.SetStorageDialogOpen(true)
	c.RequestCleanupPluginBlobs("notes-id", "Notes")
	snap := c.Snapshot()
	if !snap.StorageDialogOpen || snap.PendingCleanupPluginID != "notes-id" {
		t.Fatalf("expected StorageDialogOpen=true and pending cleanup set, got open=%v id=%q", snap.StorageDialogOpen, snap.PendingCleanupPluginID)
	}

	c.SetStorageDialogOpen(false)
	snap = c.Snapshot()
	if snap.StorageDialogOpen || snap.PendingCleanupPluginID != "" {
		t.Fatalf("expected StorageDialogOpen=false and pending cleanup cleared, got open=%v id=%q", snap.StorageDialogOpen, snap.PendingCleanupPluginID)
	}

	c.language = &languageCatalog{
		translations: map[string]string{
			"ui_close": "Close",
		},
	}
	storageProps := c.cloudStorageViewProps(settingsSnapshot{cloud: snap}, 1)
	if storageProps.CloseLabel != "Close" {
		t.Fatalf("expected CloseLabel from ui_close, got %q", storageProps.CloseLabel)
	}
}

func TestCloudStorageHiddenForIneligibleAndLegacyFreeAccounts(t *testing.T) {
	t.Run("legacy_free skips blob usage fetch, keeps devices, clears stale blob state, and hides section", func(t *testing.T) {
		deps, _ := newCloudControllerDeps()
		c := newCloudSettingsController(deps)
		c.language = &languageCatalog{}
		c.blobLoaded = true
		c.blobError = "stale error"
		c.storageDialogOpen = true

		service := &cloudFakeService{
			account: account.Status{
				LoggedIn:     true,
				Email:        "legacy@example.com",
				SyncEligible: true,
				Plan:         "free",
				Entitlement:  &account.Entitlement{Status: account.EntitlementStatusLegacyFree},
			},
			devices: cloudsync.CloudSyncDeviceListResponse{
				DeviceCount: 1,
				Devices:     []cloudsync.CloudSyncDevice{{DeviceID: "dev-1", DeviceName: "Mac"}},
			},
			blobStatsErr: errors.New("blob_not_eligible"),
		}

		c.ReloadCloudSync(context.Background(), service, "session", nil, true)
		snap := c.Snapshot()
		if service.blobUsageCalls != 0 {
			t.Fatalf("expected CloudBlobUsage not called for legacy_free, got %d", service.blobUsageCalls)
		}
		if len(snap.Devices.Devices) != 1 || snap.Devices.DeviceCount != 1 {
			t.Fatalf("expected devices preserved for legacy_free, got %+v", snap.Devices)
		}
		if snap.BlobLoaded || snap.BlobError != "" || snap.StorageDialogOpen {
			t.Fatalf("expected stale blob state cleared, got loaded=%v err=%q dialog=%v", snap.BlobLoaded, snap.BlobError, snap.StorageDialogOpen)
		}

		props := c.cloudStorageViewProps(settingsSnapshot{cloud: snap}, 1)
		if props.Visible {
			t.Fatalf("expected Cloud Storage hidden for legacy_free, got %+v", props)
		}
	})

	t.Run("none skips blob usage fetch and hides section", func(t *testing.T) {
		deps, _ := newCloudControllerDeps()
		c := newCloudSettingsController(deps)
		c.language = &languageCatalog{}

		service := &cloudFakeService{
			account: account.Status{
				LoggedIn:     true,
				Email:        "none@example.com",
				SyncEligible: false,
				Plan:         "free",
				Entitlement:  &account.Entitlement{Status: account.EntitlementStatusNone},
			},
		}

		c.ReloadCloudSync(context.Background(), service, "session", nil, true)
		snap := c.Snapshot()
		if service.blobUsageCalls != 0 {
			t.Fatalf("expected CloudBlobUsage not called for none, got %d", service.blobUsageCalls)
		}
		props := c.cloudStorageViewProps(settingsSnapshot{cloud: snap}, 1)
		if props.Visible {
			t.Fatalf("expected Cloud Storage hidden for none, got %+v", props)
		}
	})

	t.Run("expired outside grace probes blob usage, ignores error, and hides section", func(t *testing.T) {
		deps, _ := newCloudControllerDeps()
		c := newCloudSettingsController(deps)
		c.language = &languageCatalog{}

		service := &cloudFakeService{
			account: account.Status{
				LoggedIn:     true,
				Email:        "expired@example.com",
				SyncEligible: false,
				Plan:         "free",
				Entitlement:  &account.Entitlement{Status: account.EntitlementStatusExpired},
			},
			blobStatsErr: errors.New("blob_not_eligible"),
		}

		c.ReloadCloudSync(context.Background(), service, "session", nil, true)
		snap := c.Snapshot()
		if service.blobUsageCalls != 1 {
			t.Fatalf("expected CloudBlobUsage probed once for expired, got %d", service.blobUsageCalls)
		}
		if snap.BlobLoaded || snap.BlobError != "" {
			t.Fatalf("expected no BlobLoaded/BlobError for expired outside grace, got loaded=%v err=%q", snap.BlobLoaded, snap.BlobError)
		}
		props := c.cloudStorageViewProps(settingsSnapshot{cloud: snap}, 1)
		if props.Visible {
			t.Fatalf("expected Cloud Storage hidden for expired outside grace, got %+v", props)
		}
	})

	t.Run("expired inside grace loads read-only storage with grace banner", func(t *testing.T) {
		deps, _ := newCloudControllerDeps()
		c := newCloudSettingsController(deps)
		c.language = &languageCatalog{
			translations: map[string]string{
				"ui_cloud_storage_grace_banner": "Grace {days} days",
			},
		}
		graceExp := time.Now().Add(10 * 24 * time.Hour).UnixMilli()
		service := &cloudFakeService{
			account: account.Status{
				LoggedIn:     true,
				Email:        "grace@example.com",
				SyncEligible: false,
				Plan:         "free",
				Entitlement:  &account.Entitlement{Status: account.EntitlementStatusExpired},
			},
			blobUsage: cloudsync.BlobUsageResponse{
				Plan:           cloudsync.BlobPlanExpiredGrace,
				GraceExpiresAt: &graceExp,
				QuotaBytes:     1024 * 1024 * 1024,
				MaxObjects:     3000,
			},
		}

		c.ReloadCloudSync(context.Background(), service, "session", nil, true)
		snap := c.Snapshot()
		if !snap.BlobLoaded || snap.BlobError != "" {
			t.Fatalf("expected BlobLoaded=true and empty BlobError for expired_grace, got loaded=%v err=%q", snap.BlobLoaded, snap.BlobError)
		}
		props := c.cloudStorageViewProps(settingsSnapshot{cloud: snap}, 1)
		if !props.Visible || !props.Eligible || props.GraceBanner == "" {
			t.Fatalf("expected visible eligible Cloud Storage with grace banner, got %+v", props)
		}
	})

	t.Run("active_pass, active_subscription, trial visible; legacy server free plan hidden", func(t *testing.T) {
		deps, _ := newCloudControllerDeps()
		c := newCloudSettingsController(deps)
		c.language = &languageCatalog{}

		for _, status := range []account.EntitlementStatusKind{
			account.EntitlementStatusActivePass,
			account.EntitlementStatusActiveSubscription,
			account.EntitlementStatusTrial,
		} {
			snap := settingsSnapshot{
				cloud: cloudSettingsSnapshot{
					Account: cloudAccountStatus{
						LoggedIn:     true,
						SyncEligible: true,
						Plan:         "pro",
						Entitlement:  &cloudEntitlement{Status: status},
					},
				},
			}
			props := c.cloudStorageViewProps(snap, 1)
			if !props.Visible || !props.Eligible {
				t.Fatalf("expected visible eligible Cloud Storage for %q, got %+v", status, props)
			}
		}

		legacyServerFree := settingsSnapshot{
			cloud: cloudSettingsSnapshot{
				Account: cloudAccountStatus{
					LoggedIn:     true,
					SyncEligible: true,
					Plan:         "free",
					Entitlement:  nil,
				},
			},
		}
		props := c.cloudStorageViewProps(legacyServerFree, 1)
		if props.Visible {
			t.Fatalf("expected Cloud Storage hidden when Entitlement is nil and Plan is free, got %+v", props)
		}
	})
}
