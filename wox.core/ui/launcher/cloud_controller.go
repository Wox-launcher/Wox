package launcher

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"wox/account"
	"wox/cloudsync"
	"wox/common"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/notifier"
)

// cloudSettingsSnapshot is the immutable Cloud tab state consumed by the view layer.
// revision and billingRevision are excluded because they are runtime guards only.
// Loaded and BillingLoading let the view distinguish initial preload from an offline fallback.
type cloudSettingsSnapshot struct {
	Account                cloudAccountStatus
	Sync                   cloudSyncStatus
	BillingPlan            cloudBillingPlan
	BillingLoaded          bool
	BillingLoading         bool
	Devices                cloudDeviceList
	Loading                bool
	Loaded                 bool
	Busy                   string
	Error                  string
	Form                   *cloudFormSnapshot
	ActionMenu             string
	PluginDialog           *cloudPluginExclusionDialogSnapshot
	Plugins                []pluginSettingsPlugin
	BlobUsage              cloudsync.BlobUsageResponse
	BlobCache              cloudsync.BlobLocalCacheStats
	BlobLoaded             bool
	BlobLoading            bool
	BlobError              string
	PendingCleanupPluginID string
	PendingCleanupName     string
	// OffersExpanded keeps the purchase cards visible for an active paid account that chose to renew early.
	OffersExpanded               bool
	ConfigNotesOpen              bool
	StorageDialogOpen            bool
	BackupsDialogOpen            bool
	Backups                      []cloudsync.CloudSyncPluginBackupSummary
	BackupsLoaded                bool
	BackupsLoading               bool
	BackupsError                 string
	BackupsStatusMessage         string
	BackupsStatusIsError         bool
	PendingRestoreBackupPluginID string
	PendingRestoreBackupName     string
	PendingDeleteBackupPluginID  string
	PendingDeleteBackupName      string
	BackupActionBusyPluginID     string
}

// cloudPluginExclusionDialogState keeps selection state separate from the persisted settings value.
type cloudPluginExclusionDialogState struct {
	selected     string
	choiceOpen   bool
	choiceAnchor woxui.Rect
}

// cloudPluginExclusionDialogSnapshot is the immutable copy rendered by the settings overlay.
type cloudPluginExclusionDialogSnapshot struct {
	Selected     string
	ChoiceOpen   bool
	ChoiceAnchor woxui.Rect
}

// cloudSettingsController owns the Cloud settings page: account, sync, billing plan,
// devices, plugin exclusions, the account form and action menu, plus the page's view
// props. The page renders in the Settings window and reads general settings and the
// installed plugin catalog from their owners; those collaborators are injected by
// bindCloudSettings.
type cloudSettingsController struct {
	deps CommonDeps

	services     cloudSettingsServices
	sessionID    string
	lifecycleCtx context.Context
	runOnUI      func(string, func()) error
	language     *languageCatalog
	settings     *settingsWindowController

	generalSettings func() *generalSettingsController
	pluginSettings  func() *pluginSettingsController

	imageForTint            func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface         func(woxImage, int, woxui.Color) *woxui.Image
	updateSettingsText      func(bool)
	setSettingChoiceTooltip func(inside bool, text string, anchor woxui.Rect)
	// reloadSettings refreshes every Settings page after a cloud bootstrap replaces local data.
	reloadSettings   func() error
	selectSettingTab func(string)
	showToast        func(ctx context.Context, message string)

	account         cloudAccountStatus
	sync            cloudSyncStatus
	billingPlan     cloudBillingPlan
	billingLoaded   bool
	billingLoading  bool
	billingRevision uint64
	// billingLang is the language the loaded plan was localized for; a language change triggers a refetch.
	billingLang                  string
	devices                      cloudDeviceList
	loading                      bool
	loaded                       bool
	busy                         string
	errMsg                       string
	revision                     uint64
	form                         *cloudFormState
	actionMenu                   string
	pluginDialog                 *cloudPluginExclusionDialogState
	plugins                      []pluginSettingsPlugin
	blobUsage                    cloudsync.BlobUsageResponse
	blobCache                    cloudsync.BlobLocalCacheStats
	blobLoaded                   bool
	blobLoading                  bool
	blobError                    string
	pendingCleanupPluginID       string
	pendingCleanupName           string
	pendingCleanupAccountEmail   string
	offersExpanded               bool
	configNotesOpen              bool
	storageDialogOpen            bool
	backupsDialogOpen            bool
	backups                      []cloudsync.CloudSyncPluginBackupSummary
	backupsLoaded                bool
	backupsLoading               bool
	backupsError                 string
	backupsStatusMessage         string
	backupsStatusIsError         bool
	pendingRestoreBackupPluginID string
	pendingRestoreBackupName     string
	pendingDeleteBackupPluginID  string
	pendingDeleteBackupName      string
	backupActionBusyPluginID     string
}

type cloudReloadServices interface {
	contract.CloudSettingsServices
	contract.PluginCatalogSettingsServices
}

// cloudSettingsServices is the Core surface used by the Cloud settings page.
type cloudSettingsServices interface {
	cloudReloadServices
	contract.CloudAccountOperationSettingsServices
	contract.CloudSyncOperationSettingsServices
	UpdateGeneralSetting(ctx context.Context, sessionID string, key string, value string) error
}

func newCloudSettingsController(deps CommonDeps) *cloudSettingsController {
	return &cloudSettingsController{deps: deps}
}

// bindCloudSettings wires the Cloud page to Core, the Settings window and the
// settings pages it reads from.
func (a *App) bindCloudSettings() {
	c := a.cloudSettings
	if c == nil {
		return
	}
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.language = &a.language
	c.settings = &a.settingsWindow

	c.generalSettings = func() *generalSettingsController { return a.generalSettings }
	c.pluginSettings = func() *pluginSettingsController { return a.pluginSettings }

	c.imageForTint = a.imageForTint
	c.imageForSurface = a.imageForSurface
	c.updateSettingsText = a.updateSettingsTextInput
	c.setSettingChoiceTooltip = a.settingsWindow.setSettingChoiceTooltip
	c.reloadSettings = a.reloadSettings
	c.selectSettingTab = a.selectSettingTab
	c.showToast = func(ctx context.Context, message string) {
		notifier.ShowToastAsync(ctx, notifier.Toast{Status: common.ToastStatusSuccess, Message: message, DisplaySeconds: 4})
	}
}

func (c *cloudSettingsController) Account() cloudAccountStatus {
	return c.account
}

func (c *cloudSettingsController) SetAccount(account cloudAccountStatus) {
	c.deps.OnUI("set cloud account", func() {
		c.account = account
	})
}

func (c *cloudSettingsController) Sync() cloudSyncStatus {
	return c.sync
}

func (c *cloudSettingsController) SetSync(sync cloudSyncStatus) {
	c.deps.OnUI("set cloud sync status", func() {
		c.sync = sync
	})
}

// SetSyncProgress updates only the Progress field on the sync status. Used by the
// contract adapter to apply transient sync progress pushed by core.
func (c *cloudSettingsController) SetSyncProgress(progress *cloudSyncProgress) {
	c.deps.OnUI("set cloud sync progress", func() {
		c.sync.Progress = progress
	})
}

func (c *cloudSettingsController) BillingPlan() cloudBillingPlan {
	return c.billingPlan
}

func (c *cloudSettingsController) SetBillingPlan(plan cloudBillingPlan) {
	c.deps.OnUI("set cloud billing plan", func() {
		c.billingPlan = plan
	})
}

// BillingCurrent reports a loaded plan that was localized for the active language.
func (c *cloudSettingsController) BillingCurrent() bool {
	return c.billingLoaded && c.billingLang == c.currentBillingLang()
}

func (c *cloudSettingsController) BillingLoaded() bool {
	return c.billingLoaded
}

func (c *cloudSettingsController) BillingLoading() bool {
	return c.billingLoading
}

func (c *cloudSettingsController) SetBillingLoaded(loaded bool) {
	c.deps.OnUI("set cloud billing loaded", func() {
		c.billingLoaded = loaded
	})
}

func (c *cloudSettingsController) Devices() cloudDeviceList {
	return cloneCloudDeviceList(c.devices)
}

func (c *cloudSettingsController) SetDevices(devices cloudDeviceList) {
	c.deps.OnUI("set cloud devices", func() {
		c.devices = devices
	})
}

func (c *cloudSettingsController) Loading() bool {
	return c.loading
}

func (c *cloudSettingsController) SetLoading(loading bool) {
	c.deps.OnUI("set cloud loading", func() {
		c.loading = loading
	})
}

func (c *cloudSettingsController) Loaded() bool {
	return c.loaded
}

func (c *cloudSettingsController) SetLoaded(loaded bool) {
	c.deps.OnUI("set cloud loaded", func() {
		c.loaded = loaded
	})
}

func (c *cloudSettingsController) Busy() string {
	return c.busy
}

func (c *cloudSettingsController) SetBusy(busy string) {
	c.deps.OnUI("set cloud busy", func() {
		c.busy = busy
	})
}

func (c *cloudSettingsController) Error() string {
	return c.errMsg
}

func (c *cloudSettingsController) SetError(msg string) {
	c.deps.OnUI("set cloud error", func() {
		c.errMsg = msg
	})
}

// Revision returns the current reload revision. Used by tests to verify the
// revision guard discards stale responses.
func (c *cloudSettingsController) Revision() uint64 {
	return c.revision
}

// Form returns the live cloud form pointer for UI-thread mutation.
func (c *cloudSettingsController) Form() *cloudFormState {
	return c.form
}

func (c *cloudSettingsController) SetForm(form *cloudFormState) {
	c.deps.OnUI("set cloud form", func() {
		c.form = form
	})
}

func (c *cloudSettingsController) ActionMenu() string {
	return c.actionMenu
}

func (c *cloudSettingsController) SetActionMenu(menu string) {
	c.deps.OnUI("set cloud action menu", func() {
		c.actionMenu = menu
	})
}

// PluginDialog returns the transient add-exclusion dialog state.
func (c *cloudSettingsController) PluginDialog() *cloudPluginExclusionDialogState {
	if c.pluginDialog == nil {
		return nil
	}
	copy := *c.pluginDialog
	return &copy
}

// SetPluginDialog updates the transient add-exclusion dialog state on the UI thread.
func (c *cloudSettingsController) SetPluginDialog(state *cloudPluginExclusionDialogState) {
	c.deps.OnUI("set cloud plugin exclusion dialog", func() {
		if state == nil {
			c.pluginDialog = nil
			return
		}
		copy := *state
		c.pluginDialog = &copy
	})
}

func (c *cloudSettingsController) OffersExpanded() bool {
	return c.offersExpanded
}

func (c *cloudSettingsController) SetOffersExpanded(expanded bool) {
	c.deps.OnUI("set cloud offers expanded", func() {
		c.offersExpanded = expanded
	})
}

func (c *cloudSettingsController) ConfigNotesOpen() bool {
	return c.configNotesOpen
}

func (c *cloudSettingsController) SetConfigNotesOpen(open bool) {
	c.deps.OnUI("set cloud config notes open", func() {
		c.configNotesOpen = open
	})
}

func (c *cloudSettingsController) StorageDialogOpen() bool {
	return c.storageDialogOpen
}

func (c *cloudSettingsController) SetStorageDialogOpen(open bool) {
	c.deps.OnUI("set cloud storage dialog open", func() {
		c.storageDialogOpen = open
		if !open {
			c.pendingCleanupPluginID = ""
			c.pendingCleanupName = ""
			c.pendingCleanupAccountEmail = ""
		}
	})
}

func (c *cloudSettingsController) BackupsDialogOpen() bool {
	return c.backupsDialogOpen
}

func (c *cloudSettingsController) SetBackupsDialogOpen(open bool) {
	c.deps.OnUI("set cloud plugin backups dialog open", func() {
		c.backupsDialogOpen = open
		if !open {
			c.pendingRestoreBackupPluginID = ""
			c.pendingRestoreBackupName = ""
			c.pendingDeleteBackupPluginID = ""
			c.pendingDeleteBackupName = ""
			c.backupsStatusMessage = ""
			c.backupsStatusIsError = false
		}
	})
}

func (c *cloudSettingsController) Plugins() []pluginSettingsPlugin {
	return append([]pluginSettingsPlugin(nil), c.plugins...)
}

func (c *cloudSettingsController) SetPlugins(plugins []pluginSettingsPlugin) {
	c.deps.OnUI("set cloud plugins", func() {
		c.plugins = append([]pluginSettingsPlugin(nil), plugins...)
	})
}

// ReloadCloudSync refreshes account, sync, devices, and plugins as one revisioned
// settings snapshot. onNeedBilling is called (outside the controller lock) when the
// billing plan has not been loaded yet, so the caller can start a billing reload.
// Responses from
// superseded refreshes are discarded via the revision guard.
func (c *cloudSettingsController) ReloadCloudSync(ctx context.Context, service cloudReloadServices, sessionID string, onNeedBilling func(), showLoading bool) {
	if service == nil {
		return
	}
	var revision uint64
	if !c.deps.OnUI("start loading cloud sync", func() {
		c.revision++
		revision = c.revision
		needBilling := !c.BillingCurrent()
		c.loading = showLoading
		c.errMsg = ""
		c.deps.Invalidate()
		if needBilling && onNeedBilling != nil {
			onNeedBilling()
		}
	}) {
		return
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var accountStatus cloudAccountStatus
	var syncStatus cloudSyncStatus
	var deviceList cloudDeviceList
	var plugins []pluginSettingsPlugin
	var blobUsage cloudsync.BlobUsageResponse
	var blobCache cloudsync.BlobLocalCacheStats
	loadedAccount, accountErr := service.AccountStatus(timeoutCtx, sessionID)
	if accountErr == nil {
		accountStatus = cloudAccountStatusFromContract(loadedAccount)
	}
	var statusErr error
	var devicesErr error
	var pluginsErr error
	var blobErr error
	if accountErr == nil {
		loadedStatus, err := service.CloudSyncStatus(timeoutCtx, sessionID)
		statusErr = err
		if err == nil {
			syncStatus = cloudSyncStatusFromContract(loadedStatus)
		}
		if accountStatus.LoggedIn && !accountStatus.SessionExpired {
			if accountStatus.SyncEligible {
				loadedDevices, err := service.CloudDevices(timeoutCtx, sessionID)
				devicesErr = err
				if err == nil {
					deviceList = cloudDeviceListFromContract(loadedDevices)
				}
			}
			// Probe blob usage only for active blob entitlements or expired accounts (which may be in read-only expired_grace).
			if cloudAccountShouldFetchBlobUsage(accountStatus) {
				loadedUsage, loadedCache, err := service.CloudBlobUsage(timeoutCtx, sessionID, false)
				blobErr = err
				blobCache = loadedCache
				if err == nil {
					blobUsage = loadedUsage
				}
			}
			loadedPlugins, err := service.Plugins(timeoutCtx, sessionID, contract.PluginCatalogInstalled)
			pluginsErr = err
			if err == nil {
				plugins, pluginsErr = pluginSettingsPluginsFromContract(loadedPlugins)
			}
		}
	}
	sort.SliceStable(plugins, func(i, j int) bool {
		left := strings.ToLower(plugins[i].Name)
		right := strings.ToLower(plugins[j].Name)
		if left == right {
			return plugins[i].ID < plugins[j].ID
		}
		return left < right
	})

	errors := make([]string, 0, 3)
	if accountErr != nil {
		errors = append(errors, "account: "+accountErr.Error())
	}
	if statusErr != nil {
		errors = append(errors, "sync: "+statusErr.Error())
	}
	if devicesErr != nil {
		errors = append(errors, "devices: "+devicesErr.Error())
	}
	if pluginsErr != nil {
		errors = append(errors, "plugins: "+pluginsErr.Error())
	}
	c.deps.OnUI("apply cloud sync", func() {
		if revision != c.revision {
			return
		}
		prevEmail := c.account.Email
		c.loading = false
		if accountErr == nil {
			c.account = accountStatus
		}
		if statusErr == nil {
			c.sync = syncStatus
		}
		if !accountStatus.LoggedIn || accountStatus.SessionExpired || (prevEmail != "" && accountStatus.Email != prevEmail) {
			c.storageDialogOpen = false
			c.pendingCleanupPluginID = ""
			c.pendingCleanupName = ""
			c.pendingCleanupAccountEmail = ""
		}
		if !accountStatus.LoggedIn || accountStatus.SessionExpired {
			c.devices = cloudDeviceList{}
			c.plugins = nil
			c.blobUsage = cloudsync.BlobUsageResponse{}
			c.blobLoaded = false
			c.blobError = ""
		} else {
			if accountStatus.SyncEligible {
				if devicesErr == nil {
					c.devices = deviceList
				}
			} else {
				c.devices = cloudDeviceList{}
			}
			hasActiveBlob := cloudAccountHasActiveBlobEntitlement(accountStatus)
			isGraceReadonly := !hasActiveBlob && accountStatus.Entitlement != nil && accountStatus.Entitlement.Status == account.EntitlementStatusExpired && blobErr == nil && blobUsage.Plan == cloudsync.BlobPlanExpiredGrace
			if !hasActiveBlob && !isGraceReadonly {
				c.blobUsage = cloudsync.BlobUsageResponse{}
				c.blobLoaded = false
				c.blobError = ""
				c.storageDialogOpen = false
				c.pendingCleanupPluginID = ""
				c.pendingCleanupName = ""
				c.pendingCleanupAccountEmail = ""
			} else {
				c.blobCache = blobCache
				if blobErr == nil {
					c.blobUsage = blobUsage
					c.blobLoaded = true
					c.blobError = ""
				} else {
					util.GetLogger().Warn(ctx, "failed to load cloud blob usage: "+blobErr.Error())
					c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_load")
				}
			}
		}
		if accountStatus.LoggedIn && !accountStatus.SessionExpired && pluginsErr == nil {
			c.plugins = plugins
		}
		c.loaded = accountErr == nil && statusErr == nil
		c.errMsg = strings.Join(errors, " · ")
		c.deps.Invalidate()
	})
}

// ReloadBillingPlan fetches display pricing independently so it cannot delay local
// sync status. BillingLoaded becomes true after the attempt so the comparison
// table can leave the loading placeholder even when the server has no price.
func (c *cloudSettingsController) ReloadBillingPlan(ctx context.Context, service contract.CloudSettingsServices, sessionID string) error {
	if service == nil {
		return nil
	}
	var revision uint64
	if !c.deps.OnUI("start loading cloud billing plan", func() {
		c.billingRevision++
		revision = c.billingRevision
		c.billingLoading = true
		c.deps.Invalidate()
	}) {
		return nil
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	lang := c.currentBillingLang()
	loaded, err := service.BillingPlan(timeoutCtx, sessionID)
	plan := cloudBillingPlanFromContract(loaded)
	c.deps.OnUI("apply cloud billing plan", func() {
		if revision != c.billingRevision {
			return
		}
		c.billingLoading = false
		c.billingLoaded = true
		c.billingLang = lang
		if err == nil {
			c.billingPlan = plan
		}
		c.deps.Invalidate()
	})
	return err
}

// currentBillingLang is the language family the server localizes plan copy for.
func (c *cloudSettingsController) currentBillingLang() string {
	if c.generalSettings == nil || c.generalSettings() == nil {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(c.generalSettings().Data().LangCode), "zh") {
		return "zh"
	}
	return "en"
}

// cloudAccountStatusFromContract adapts core account state to launcher-owned view state.
func cloudAccountStatusFromContract(status account.Status) cloudAccountStatus {
	result := cloudAccountStatus{
		LoggedIn: status.LoggedIn, Email: status.Email, SyncEligible: status.SyncEligible, Plan: status.Plan,
		SyncLimits: cloudSyncLimits{DeviceLimit: status.SyncLimits.DeviceLimit}, DeviceCount: status.DeviceCount,
		SyncEnabled: status.SyncEnabled, SessionExpired: status.SessionExpired, AutoSyncAllowed: status.AutoSyncAllowed,
	}
	if status.Entitlement != nil {
		entitlement := cloudEntitlement{
			Status: status.Entitlement.Status, TrialEligible: status.Entitlement.TrialEligible, TrialDays: status.Entitlement.TrialDays,
			CanManagePortal: status.Entitlement.CanManagePortal, StatusLabel: status.Entitlement.StatusLabel,
			StatusDetail: status.Entitlement.StatusDetail, DevicesTip: status.Entitlement.DevicesTip,
		}
		if status.Entitlement.ExpiresAt != nil {
			entitlement.ExpiresAt = *status.Entitlement.ExpiresAt
		}
		if status.Entitlement.LegacyTier != nil {
			entitlement.LegacyTier = *status.Entitlement.LegacyTier
		}
		result.Entitlement = &entitlement
	}
	return result
}

// cloudSyncStatusFromContract deep-copies optional sync state and progress.
func cloudSyncStatusFromContract(status cloudsync.ServiceStatus) cloudSyncStatus {
	result := cloudSyncStatus{
		Enabled: status.Enabled, DeviceID: status.DeviceID,
		KeyStatus: cloudSyncKeyStatus{Available: status.KeyStatus.Available, Version: status.KeyStatus.Version},
	}
	if status.State != nil {
		result.State = &cloudSyncState{
			Cursor: status.State.Cursor, LastPullTS: status.State.LastPullTs, LastPushTS: status.State.LastPushTs,
			BackoffUntil: status.State.BackoffUntil, RetryCount: status.State.RetryCount, LastError: status.State.LastError, Bootstrapped: status.State.Bootstrapped,
		}
	}
	if status.Progress != nil {
		result.Progress = &cloudSyncProgress{
			Active: status.Progress.Active, Operation: status.Progress.Operation, EntityType: status.Progress.EntityType,
			PluginID: status.Progress.PluginID, Key: status.Progress.Key, Current: status.Progress.Current, Total: status.Progress.Total,
		}
	}
	return result
}

// cloudDeviceListFromContract isolates launcher device state from core response slices.
func cloudDeviceListFromContract(source cloudsync.CloudSyncDeviceListResponse) cloudDeviceList {
	result := cloudDeviceList{
		Devices: make([]cloudDevice, len(source.Devices)), CurrentDeviceID: source.CurrentDeviceID,
		DeviceLimit: source.DeviceLimit, DeviceCount: source.DeviceCount,
	}
	for index, device := range source.Devices {
		result.Devices[index] = cloudDevice{
			DeviceID: device.DeviceID, DeviceName: device.DeviceName, Platform: device.Platform,
			CreatedAt: device.CreatedAt, UpdatedAt: device.UpdatedAt, LastSeenAt: device.LastSeenAt,
			RevokedAt: device.RevokedAt, Current: device.Current,
		}
	}
	return result
}

func cloudBillingTrialFromContract(trial *account.BillingPlanTrial) *cloudBillingPlanTrial {
	if trial == nil || (trial.Days <= 0 && strings.TrimSpace(trial.Formatted) == "") {
		return nil
	}
	copied := cloudBillingPlanTrial{
		Days: trial.Days, Interval: trial.Interval, IntervalCount: trial.IntervalCount, Formatted: trial.Formatted,
	}
	return &copied
}

// cloudBillingPlanFromContract adapts display pricing to launcher-owned state.
func cloudBillingPlanFromContract(plan account.BillingPlan) cloudBillingPlan {
	result := cloudBillingPlan{
		Free: cloudBillingPlanTier{Price: cloudBillingPlanPrice{
			Currency: plan.Free.Price.Currency, UnitAmount: plan.Free.Price.UnitAmount, Interval: plan.Free.Price.Interval, Formatted: plan.Free.Price.Formatted,
		}},
		Pro: cloudBillingPlanTier{
			Price: cloudBillingPlanPrice{
				Currency: plan.Pro.Price.Currency, UnitAmount: plan.Pro.Price.UnitAmount, Interval: plan.Pro.Price.Interval, Formatted: plan.Pro.Price.Formatted,
			},
			Trial: cloudBillingTrialFromContract(plan.Pro.Trial),
		},
	}
	if plan.Policy != nil {
		result.Policy = cloudBillingPolicy{
			TrialDays: plan.Policy.TrialDays, Headline: plan.Policy.Headline,
			Subheadline: plan.Policy.Subheadline, TrialBanner: plan.Policy.TrialBanner,
		}
	}
	for _, offer := range plan.Offers {
		result.Offers = append(result.Offers, cloudBillingOffer{
			ID: offer.ID, Title: offer.Title, Badge: offer.Badge, PriceFormatted: offer.PriceFormatted,
			PeriodLabel: offer.PeriodLabel, BillingCycleLabel: offer.BillingCycleLabel,
			PaymentMethods: append([]string(nil), offer.PaymentMethods...), Features: append([]string(nil), offer.Features...),
			CTALabel: offer.CTALabel, Recommended: offer.Recommended,
		})
	}
	return result
}

// Snapshot returns a copy of the Cloud state for the view layer. Form is deep-copied
// via snapshotCloudFormLocked so the snapshot is safe to read outside the lock;
// all other fields are value types or copied slices.
func (c *cloudSettingsController) Snapshot() cloudSettingsSnapshot {
	return cloudSettingsSnapshot{
		Account:        c.account,
		Sync:           c.sync,
		BillingPlan:    c.billingPlan,
		BillingLoaded:  c.billingLoaded,
		BillingLoading: c.billingLoading,
		Devices:        cloneCloudDeviceList(c.devices),
		Loading:        c.loading,
		Loaded:         c.loaded,
		Busy:           c.busy,
		Error:          c.errMsg,
		Form:           snapshotCloudFormLocked(c.form),
		ActionMenu:     c.actionMenu,
		PluginDialog: func() *cloudPluginExclusionDialogSnapshot {
			if c.pluginDialog == nil {
				return nil
			}
			return &cloudPluginExclusionDialogSnapshot{Selected: c.pluginDialog.selected, ChoiceOpen: c.pluginDialog.choiceOpen, ChoiceAnchor: c.pluginDialog.choiceAnchor}
		}(),
		Plugins:                      append([]pluginSettingsPlugin(nil), c.plugins...),
		BlobUsage:                    c.blobUsage,
		BlobCache:                    c.blobCache,
		BlobLoaded:                   c.blobLoaded,
		BlobLoading:                  c.blobLoading,
		BlobError:                    c.blobError,
		PendingCleanupPluginID:       c.pendingCleanupPluginID,
		PendingCleanupName:           c.pendingCleanupName,
		OffersExpanded:               c.offersExpanded,
		ConfigNotesOpen:              c.configNotesOpen,
		StorageDialogOpen:            c.storageDialogOpen,
		BackupsDialogOpen:            c.backupsDialogOpen,
		Backups:                      append([]cloudsync.CloudSyncPluginBackupSummary(nil), c.backups...),
		BackupsLoaded:                c.backupsLoaded,
		BackupsLoading:               c.backupsLoading,
		BackupsError:                 c.backupsError,
		BackupsStatusMessage:         c.backupsStatusMessage,
		BackupsStatusIsError:         c.backupsStatusIsError,
		PendingRestoreBackupPluginID: c.pendingRestoreBackupPluginID,
		PendingRestoreBackupName:     c.pendingRestoreBackupName,
		PendingDeleteBackupPluginID:  c.pendingDeleteBackupPluginID,
		PendingDeleteBackupName:      c.pendingDeleteBackupName,
		BackupActionBusyPluginID:     c.backupActionBusyPluginID,
	}
}

func (c *cloudSettingsController) translateBlobError(key string) string {
	if c.language != nil {
		return c.language.translate(key)
	}
	return key
}

func (c *cloudSettingsController) RefreshCloudStorage(ctx context.Context, service contract.CloudSettingsServices, sessionID string) {
	if c == nil || service == nil {
		return
	}
	c.deps.OnUI("start loading cloud blob usage", func() {
		c.blobLoading = true
		c.blobError = ""
		c.deps.Invalidate()
	})
	timeoutCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	usage, cacheStats, err := service.CloudBlobUsage(timeoutCtx, sessionID, true)
	c.deps.OnUI("apply cloud blob usage", func() {
		c.blobLoading = false
		c.blobCache = cacheStats
		if err != nil {
			util.GetLogger().Warn(ctx, "failed to refresh cloud blob usage: "+err.Error())
			c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_load")
		} else {
			c.blobUsage = usage
			c.blobLoaded = true
			c.blobError = ""
		}
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) RequestCleanupPluginBlobs(pluginID string, name string) {
	c.deps.OnUI("request cleanup plugin blobs", func() {
		if !c.account.LoggedIn {
			return
		}
		c.pendingCleanupPluginID = pluginID
		c.pendingCleanupName = name
		c.pendingCleanupAccountEmail = c.account.Email
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) CancelCleanupPluginBlobs() {
	c.deps.OnUI("cancel cleanup plugin blobs", func() {
		c.pendingCleanupPluginID = ""
		c.pendingCleanupName = ""
		c.pendingCleanupAccountEmail = ""
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) ConfirmCleanupPluginBlobs(ctx context.Context, service contract.CloudSettingsServices, sessionID string, pluginID string, expectedAccountEmail string) {
	if pluginID == "" || service == nil {
		return
	}
	proceed := true
	c.deps.OnUI("start cleanup plugin blobs", func() {
		if !c.account.LoggedIn || (expectedAccountEmail != "" && c.account.Email != expectedAccountEmail) {
			proceed = false
			c.pendingCleanupPluginID = ""
			c.pendingCleanupName = ""
			c.pendingCleanupAccountEmail = ""
			c.deps.Invalidate()
			return
		}
		c.pendingCleanupPluginID = ""
		c.pendingCleanupName = ""
		c.pendingCleanupAccountEmail = ""
		c.blobLoading = true
		c.deps.Invalidate()
	})
	if !proceed {
		return
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if expectedAccountEmail != "" {
		loadedAccount, accErr := service.AccountStatus(timeoutCtx, sessionID)
		if accErr != nil {
			util.GetLogger().Warn(ctx, "failed to verify account before cloud blob cleanup: "+accErr.Error())
			c.deps.OnUI("abort cleanup on account verification error", func() {
				c.blobLoading = false
				c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_cleanup")
				c.deps.Invalidate()
			})
			return
		}
		if !loadedAccount.LoggedIn || loadedAccount.Email != expectedAccountEmail {
			c.deps.OnUI("abort cleanup on account mismatch", func() {
				c.blobLoading = false
				c.deps.Invalidate()
			})
			return
		}
	}
	_, err := service.CleanupCloudBlobs(timeoutCtx, sessionID, cloudsync.BlobCleanupScopePlugin, pluginID)
	usage, cacheStats, usageErr := service.CloudBlobUsage(timeoutCtx, sessionID, true)
	c.deps.OnUI("finish cleanup plugin blobs", func() {
		c.blobLoading = false
		c.blobCache = cacheStats
		if err != nil {
			util.GetLogger().Warn(ctx, "failed to cleanup cloud plugin blobs: "+err.Error())
			c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_cleanup")
		} else if usageErr != nil {
			util.GetLogger().Warn(ctx, "failed to refresh cloud blob usage after cleanup: "+usageErr.Error())
			c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_load")
		} else {
			c.blobUsage = usage
			c.blobLoaded = true
			c.blobError = ""
		}
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) ClearLocalBlobCache(ctx context.Context, service contract.CloudSettingsServices, sessionID string) {
	if service == nil {
		return
	}
	_, clearErr := service.ClearLocalBlobCache(ctx, sessionID)
	_, cacheStats, statsErr := service.CloudBlobUsage(ctx, sessionID, false)
	c.deps.OnUI("update local blob cache stats", func() {
		if statsErr == nil {
			c.blobCache = cacheStats
		}
		if clearErr != nil {
			util.GetLogger().Warn(ctx, "failed to clear local blob cache: "+clearErr.Error())
			c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_clear_cache")
		} else if statsErr != nil {
			util.GetLogger().Warn(ctx, "failed to refresh local blob cache stats: "+statsErr.Error())
			c.blobError = c.translateBlobError("i18n:ui_cloud_storage_error_load")
		} else {
			c.blobError = ""
		}
		c.deps.Invalidate()
	})
}

func isCloudPluginBackupsUnsupportedErr(err error) bool {
	var reqErr *cloudsync.CloudSyncRequestError
	return errors.As(err, &reqErr) && reqErr.StatusCode == 404
}

func (c *cloudSettingsController) RefreshCloudPluginBackups(ctx context.Context, service contract.CloudSyncOperationSettingsServices, sessionID string) {
	if c == nil || service == nil {
		return
	}
	c.deps.OnUI("start loading cloud plugin backups", func() {
		c.backupsLoading = true
		c.backupsError = ""
		c.deps.Invalidate()
	})
	timeoutCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	backups, err := service.ListCloudPluginBackups(timeoutCtx, sessionID)
	c.deps.OnUI("apply cloud plugin backups", func() {
		c.backupsLoading = false
		if err != nil {
			util.GetLogger().Warn(ctx, "failed to load cloud plugin backups: "+err.Error())
			if isCloudPluginBackupsUnsupportedErr(err) {
				c.backupsError = c.translateBlobError("i18n:ui_cloud_sync_backups_unsupported")
			} else {
				c.backupsError = c.translateBlobError("i18n:ui_cloud_sync_backups_error_load")
			}
		} else {
			c.backups = backups
			c.backupsLoaded = true
			c.backupsError = ""
		}
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) RequestRestorePluginBackup(pluginID string, name string) {
	c.deps.OnUI("request restore cloud plugin backup", func() {
		if !c.account.LoggedIn || c.backupActionBusyPluginID != "" {
			return
		}
		c.pendingDeleteBackupPluginID = ""
		c.pendingDeleteBackupName = ""
		c.pendingRestoreBackupPluginID = pluginID
		c.pendingRestoreBackupName = name
		c.backupsStatusMessage = ""
		c.backupsStatusIsError = false
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) RequestDeletePluginBackup(pluginID string, name string) {
	c.deps.OnUI("request delete cloud plugin backup", func() {
		if !c.account.LoggedIn || c.backupActionBusyPluginID != "" {
			return
		}
		c.pendingRestoreBackupPluginID = ""
		c.pendingRestoreBackupName = ""
		c.pendingDeleteBackupPluginID = pluginID
		c.pendingDeleteBackupName = name
		c.backupsStatusMessage = ""
		c.backupsStatusIsError = false
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) CancelBackupConfirm() {
	c.deps.OnUI("cancel cloud plugin backup confirm", func() {
		c.pendingRestoreBackupPluginID = ""
		c.pendingRestoreBackupName = ""
		c.pendingDeleteBackupPluginID = ""
		c.pendingDeleteBackupName = ""
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) ConfirmRestorePluginBackup(ctx context.Context, service contract.CloudSyncOperationSettingsServices, sessionID string, pluginID string, name string) {
	if c == nil || service == nil || pluginID == "" {
		return
	}
	proceed := true
	c.deps.OnUI("start restore cloud plugin backup", func() {
		if !c.account.LoggedIn || c.backupActionBusyPluginID != "" {
			proceed = false
			return
		}
		c.pendingRestoreBackupPluginID = ""
		c.pendingRestoreBackupName = ""
		c.backupActionBusyPluginID = pluginID
		c.backupsStatusMessage = ""
		c.backupsStatusIsError = false
		c.deps.Invalidate()
	})
	if !proceed {
		return
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := service.RestoreCloudPluginBackup(timeoutCtx, sessionID, pluginID)
	if err == nil && c.reloadSettings != nil {
		_ = c.reloadSettings()
	}
	c.deps.OnUI("finish restore cloud plugin backup", func() {
		c.backupActionBusyPluginID = ""
		if err != nil {
			util.GetLogger().Warn(ctx, "failed to restore cloud plugin backup: "+err.Error())
			c.backupsStatusMessage = c.translateBlobError("i18n:ui_cloud_sync_backups_error_restore")
			c.backupsStatusIsError = true
		} else {
			msg := c.translateBlobError("i18n:ui_cloud_sync_backups_restored")
			msg = strings.ReplaceAll(msg, "{name}", name)
			msg = strings.ReplaceAll(msg, "{count}", fmt.Sprint(res.Applied))
			c.backupsStatusMessage = ""
			c.backupsStatusIsError = false
			if c.showToast != nil {
				c.showToast(ctx, msg)
			}
		}
		c.deps.Invalidate()
	})
}

func (c *cloudSettingsController) ConfirmDeletePluginBackup(ctx context.Context, service contract.CloudSyncOperationSettingsServices, sessionID string, pluginID string) {
	if c == nil || service == nil || pluginID == "" {
		return
	}
	proceed := true
	c.deps.OnUI("start delete cloud plugin backup", func() {
		if !c.account.LoggedIn || c.backupActionBusyPluginID != "" {
			proceed = false
			return
		}
		c.pendingDeleteBackupPluginID = ""
		c.pendingDeleteBackupName = ""
		c.backupActionBusyPluginID = pluginID
		c.backupsStatusMessage = ""
		c.backupsStatusIsError = false
		c.deps.Invalidate()
	})
	if !proceed {
		return
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	err := service.DeleteCloudPluginBackup(timeoutCtx, sessionID, pluginID)
	var backups []cloudsync.CloudSyncPluginBackupSummary
	var listErr error
	if err == nil {
		backups, listErr = service.ListCloudPluginBackups(timeoutCtx, sessionID)
	}
	c.deps.OnUI("finish delete cloud plugin backup", func() {
		c.backupActionBusyPluginID = ""
		if err != nil {
			util.GetLogger().Warn(ctx, "failed to delete cloud plugin backup: "+err.Error())
			c.backupsStatusMessage = c.translateBlobError("i18n:ui_cloud_sync_backups_error_delete")
			c.backupsStatusIsError = true
		} else {
			if listErr == nil {
				c.backups = backups
				c.backupsLoaded = true
			}
			c.backupsStatusMessage = ""
			c.backupsStatusIsError = false
			if c.showToast != nil {
				c.showToast(ctx, c.translateBlobError("i18n:ui_cloud_sync_backups_deleted"))
			}
		}
		c.deps.Invalidate()
	})
}
