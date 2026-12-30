package launcher

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	woxcomponent "wox/ui/launcher/component"

	"wox/account"
	"wox/cloudsync"
	"wox/common/icons"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// buildCloudSettingsPage maps cloud state into the portable cloud settings view.
func (c *cloudSettingsController) buildCloudSettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	contentWidth := launcherview.SettingsPageContentWidth(width)
	theme := snapshot.palette
	message := snapshot.cloud.Error
	messageColor := theme.Error
	account := c.cloudAccountViewProps(snapshot, imageScale)
	sync := c.cloudSyncViewProps(snapshot, imageScale)
	storage := c.cloudStorageViewProps(snapshot, imageScale)
	backups := c.cloudPluginBackupsViewProps(snapshot, imageScale)
	devices := c.cloudDevicesViewProps(snapshot, imageScale)
	options := c.cloudSyncOptionsViewProps(snapshot, imageScale)
	notes := c.cloudConfigNotesViewProps(snapshot, imageScale)
	// Share the widest translated action, including busy labels, across the sections.
	actionWidth := theme.Scaled(launcherview.CloudActionMinWidth)
	if window := c.settings.settingsNativeWindow(); window != nil {
		for _, label := range []string{sync.ButtonLabel, storage.ManageLabel, storage.RetryLabel, backups.ViewLabel, options.Plugins.AddLabel, notes.ViewLabel} {
			size := woxcomponent.CompactButtonFontSize
			if label == options.Plugins.AddLabel {
				size = woxcomponent.ButtonFontSize
			}
			if metrics, err := window.MeasureText(label, woxui.TextStyle{Size: theme.Scaled(size)}); err == nil {
				actionWidth = max(actionWidth, metrics.Size.Width+theme.Scaled(48))
			}
		}
	}
	actionWidth = min(actionWidth, woxcomponent.SettingsFieldColumnsWidth(contentWidth)/2)
	sync.ActionWidth, storage.ActionWidth, backups.ActionWidth = actionWidth, actionWidth, actionWidth
	options.Plugins.ActionWidth, notes.ActionWidth = actionWidth, actionWidth
	loadingPlaceholder := ""
	if (!snapshot.cloud.Loaded && snapshot.cloud.Loading) || (!snapshot.cloud.Account.LoggedIn && !snapshot.cloud.BillingLoaded && snapshot.cloud.BillingLoading) {
		loadingPlaceholder = c.language.translate("i18n:ui_cloud_sync_loading")
	}
	var messageIcon *woxui.Image
	if message != "" {
		messageIcon = c.imageForTint(fromCoreImage(icons.Get(icons.ControlError)), &messageColor, physicalImageSize(16, imageScale))
	}
	return launcherview.CloudSettingsPage(launcherview.CloudSettingsPageProps{
		Width:              width,
		Height:             height,
		Title:              c.language.translate("i18n:ui_cloud_sync"),
		Description:        c.language.translate("i18n:ui_cloud_sync_description"),
		Intro:              c.cloudIntroViewProps(snapshot, imageScale),
		Account:            account,
		Offers:             c.cloudOffersViewProps(snapshot),
		Sync:               sync,
		Storage:            storage,
		Backups:            backups,
		Devices:            devices,
		Options:            options,
		ConfigNotes:        notes,
		Message:            message,
		MessageColor:       messageColor,
		MessageIcon:        messageIcon,
		LoadingPlaceholder: loadingPlaceholder,
		ActionMenu:         c.cloudActionMenuViewProps(snapshot),
		Theme:              theme,
		OnCloseMenu:        c.closeCloudActionMenu,
	})
}

// cloudIntroViewProps prepares the signed-out product summary. Headline, trial banner and offers come from
// the server so the commercial policy can change without a client release; i18n copy is the offline fallback.
func (c *cloudSettingsController) cloudIntroViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudIntroProps {
	iconTint := snapshot.palette.Text
	policy := snapshot.cloud.BillingPlan.Policy
	banner := policy.TrialBanner
	if banner == "" && policy.TrialDays > 0 {
		banner = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_trial_banner"), "{days}", fmt.Sprint(policy.TrialDays))
	}
	primaryCTA := c.language.translate("i18n:ui_cloud_sync_account_register")
	if policy.TrialDays > 0 {
		primaryCTA = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_start_trial"), "{days}", fmt.Sprint(policy.TrialDays))
	}
	return launcherview.CloudIntroProps{
		SectionLabel:    c.language.translate("i18n:ui_cloud_sync_intro_title"),
		Headline:        cloudFirstNonEmpty(policy.Headline, c.language.translate("i18n:ui_cloud_sync_intro_headline")),
		Description:     cloudFirstNonEmpty(policy.Subheadline, c.language.translate("i18n:ui_cloud_sync_intro_description")),
		HeroIcon:        c.imageForTint(settingNavIconSource("data.cloudsync"), &iconTint, physicalImageSize(24, imageScale)),
		HeroFallback:    "☁",
		PrimaryCTALabel: primaryCTA,
		TrialBanner:     banner,
		Guide: launcherview.CloudSyncGuideProps{
			DriveTitle:       c.language.translate("i18n:ui_cloud_sync_guide_drive_title"),
			DriveBadge:       c.language.translate("i18n:ui_cloud_sync_guide_drive_badge"),
			DriveDescription: c.language.translate("i18n:ui_cloud_sync_guide_drive_description"),
			DriveActionLabel: c.language.translate("i18n:ui_cloud_sync_guide_drive_action"),
			WhenTitle:        c.language.translate("i18n:ui_cloud_sync_guide_when_title"),
			WhenItems: []string{
				c.language.translate("i18n:ui_cloud_sync_guide_when_cross_platform"),
				c.language.translate("i18n:ui_cloud_sync_guide_when_conflict_free"),
				c.language.translate("i18n:ui_cloud_sync_guide_when_encrypted"),
				c.language.translate("i18n:ui_cloud_sync_guide_when_support"),
			},
			OnOpenBackup: func() {
				if c.selectSettingTab != nil {
					c.selectSettingTab("data")
				}
			},
		},
		Offers: c.cloudOfferCardProps(snapshot, false),
	}
}

func cloudFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// cloudOfferCardProps maps server offers to cards. Servers that predate server-driven plans only send a
// Pro price, so that price becomes a single card and old backends stay purchasable.
func (c *cloudSettingsController) cloudOfferCardProps(snapshot settingsSnapshot, purchasable bool) []launcherview.CloudOfferCardProps {
	offers := snapshot.cloud.BillingPlan.Offers
	if len(offers) == 0 {
		price := cloudBillingPriceText(snapshot.cloud.BillingPlan.Pro.Price)
		if price == "" {
			return nil
		}
		offers = []cloudBillingOffer{{
			Title: c.language.translate("i18n:ui_cloud_sync_plan_pro"), PriceFormatted: price,
			BillingCycleLabel: cloudBillingTrialText(c.language, snapshot.cloud.BillingPlan.Pro.Trial), Recommended: true,
		}}
	}
	enabled := snapshot.cloud.Busy == "" && !snapshot.cloud.Account.SessionExpired
	cards := make([]launcherview.CloudOfferCardProps, 0, len(offers))
	for _, offer := range offers {
		offerID := offer.ID
		card := launcherview.CloudOfferCardProps{
			ID: offerID, Title: offer.Title, Badge: offer.Badge, Price: offer.PriceFormatted, PeriodLabel: offer.PeriodLabel,
			Subtitle: offer.BillingCycleLabel, PaymentMethods: offer.PaymentMethods, Features: offer.Features,
			CTALabel: cloudFirstNonEmpty(offer.CTALabel, c.language.translate("i18n:ui_cloud_sync_subscribe")), Recommended: offer.Recommended,
			ShowCTA: purchasable, CTAEnabled: enabled,
		}
		if purchasable {
			card.OnTap = func() { c.openCloudCheckout(offerID) }
		}
		cards = append(cards, card)
	}
	return cards
}

// cloudOffersViewProps shows purchase cards to signed-in accounts that need a pass, or that expanded them to renew early.
func (c *cloudSettingsController) cloudOffersViewProps(snapshot settingsSnapshot) launcherview.CloudOffersProps {
	acct := snapshot.cloud.Account
	if !acct.LoggedIn {
		return launcherview.CloudOffersProps{}
	}
	return launcherview.CloudOffersProps{
		Visible:      !cloudPaidLongActive(acct, util.GetSystemTime()) || snapshot.cloud.OffersExpanded,
		SectionLabel: c.language.translate("i18n:ui_cloud_sync_offers_section"),
		Offers:       c.cloudOfferCardProps(snapshot, true),
	}
}

// cloudRenewalWindow is how close to expiry a pass must be before purchase cards reappear on their own.
const cloudRenewalWindow = 7 * 24 * time.Hour

// cloudPaidLongActive reports an active paid entitlement that needs no purchase prompt yet. Subscriptions renew
// themselves, and servers without entitlements only expose the plan name, so Pro there counts as active.
func cloudPaidLongActive(status cloudAccountStatus, now time.Time) bool {
	entitlement := status.Entitlement
	if entitlement == nil {
		return strings.EqualFold(status.Plan, "pro")
	}
	switch entitlement.Status {
	case account.EntitlementStatusActiveSubscription:
		return true
	case account.EntitlementStatusActivePass:
		return entitlement.ExpiresAt <= 0 || time.UnixMilli(entitlement.ExpiresAt).Sub(now) > cloudRenewalWindow
	default:
		return false
	}
}

func cloudBillingTrialText(language *languageCatalog, trial *cloudBillingPlanTrial) string {
	if trial == nil {
		return ""
	}
	if strings.EqualFold(trial.Interval, "month") && trial.IntervalCount == 1 {
		return language.translate("i18n:ui_cloud_sync_plan_trial_one_month")
	}
	if strings.EqualFold(trial.Interval, "month") && trial.IntervalCount > 1 {
		return strings.ReplaceAll(language.translate("i18n:ui_cloud_sync_plan_trial_months"), "{count}", fmt.Sprint(trial.IntervalCount))
	}
	if trial.Days > 0 {
		return strings.ReplaceAll(language.translate("i18n:ui_cloud_sync_plan_trial_days"), "{days}", fmt.Sprint(trial.Days))
	}
	return strings.TrimSpace(trial.Formatted)
}

// cloudBillingPriceText preserves server formatting and reconstructs a readable fallback when needed.
func cloudBillingPriceText(price cloudBillingPlanPrice) string {
	if strings.TrimSpace(price.Formatted) != "" {
		return price.Formatted
	}
	if price.UnitAmount == nil || strings.TrimSpace(price.Currency) == "" {
		return ""
	}
	amount := fmt.Sprintf("%.2f", float64(*price.UnitAmount)/100)
	if *price.UnitAmount%100 == 0 {
		amount = fmt.Sprintf("%d", *price.UnitAmount/100)
	}
	interval := ""
	if strings.TrimSpace(price.Interval) != "" {
		interval = "/" + price.Interval
	}
	return strings.ToUpper(price.Currency) + " " + amount + interval
}

// cloudPlanSummary resolves the status label, its color and the detail line from the server entitlement.
// Servers without entitlements only report free or pro, so that plan name is the fallback.
func (c *cloudSettingsController) cloudPlanSummary(snapshot settingsSnapshot) (string, woxui.Color, string) {
	palette := snapshot.palette
	status := snapshot.cloud.Account
	if status.SessionExpired {
		return c.language.translate("i18n:ui_cloud_sync_account_session_expired"), palette.Error, ""
	}
	entitlement := status.Entitlement
	if entitlement == nil {
		if strings.EqualFold(status.Plan, "pro") {
			return c.language.translate("i18n:ui_cloud_sync_plan_pro_status"), palette.Success, c.language.translate("i18n:ui_cloud_sync_plan_status_tips")
		}
		return c.language.translate("i18n:ui_cloud_sync_plan_free_status"), palette.TextSecondary, c.language.translate("i18n:ui_cloud_sync_plan_status_tips")
	}
	label := entitlement.StatusLabel
	color := palette.TextSecondary
	switch entitlement.Status {
	case account.EntitlementStatusTrial:
		color = palette.Success
		label = cloudFirstNonEmpty(label, c.language.translate("i18n:ui_cloud_sync_status_trial"))
	case account.EntitlementStatusActivePass, account.EntitlementStatusActiveSubscription:
		color = palette.Success
		label = cloudFirstNonEmpty(label, c.language.translate("i18n:ui_cloud_sync_plan_pro_status"))
	case account.EntitlementStatusLegacyFree:
		label = cloudFirstNonEmpty(label, c.language.translate("i18n:ui_cloud_sync_status_legacy_free"))
	case account.EntitlementStatusExpired:
		color = palette.Error
		label = cloudFirstNonEmpty(label, c.language.translate("i18n:ui_cloud_sync_status_expired"))
	default:
		label = cloudFirstNonEmpty(label, c.language.translate("i18n:ui_cloud_sync_status_none"))
	}
	// A pass has a fixed end date. Keep server details for renewals, trials and other plan states.
	if entitlement.Status == account.EntitlementStatusActivePass && entitlement.ExpiresAt > 0 {
		expiry := time.UnixMilli(entitlement.ExpiresAt).Format("2006-01-02")
		return label, color, strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_pass_until"), "{date}", expiry)
	}
	return label, color, entitlement.StatusDetail
}

// cloudTrialActionLabel names the trial action with the server's trial length when it is known.
func (c *cloudSettingsController) cloudTrialActionLabel(snapshot settingsSnapshot) string {
	entitlement := snapshot.cloud.Account.Entitlement
	if entitlement == nil || !entitlement.TrialEligible {
		return ""
	}
	days := entitlement.TrialDays
	if days <= 0 {
		days = snapshot.cloud.BillingPlan.Policy.TrialDays
	}
	if days <= 0 {
		return c.language.translate("i18n:ui_cloud_sync_start_trial_plain")
	}
	return strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_start_trial"), "{days}", fmt.Sprint(days))
}

// cloudAccountViewProps prepares translated account state and controller actions.
func (c *cloudSettingsController) cloudAccountViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudAccountProps {
	status, statusColor, tips := c.cloudPlanSummary(snapshot)
	acct := snapshot.cloud.Account
	renewLabel := ""
	if acct.Entitlement != nil && acct.Entitlement.Status == account.EntitlementStatusActivePass && cloudPaidLongActive(acct, util.GetSystemTime()) {
		renewLabel = c.language.translate("i18n:ui_cloud_sync_renew")
		if snapshot.cloud.OffersExpanded {
			renewLabel = c.language.translate("i18n:ui_cloud_sync_offers_hide")
		}
	}

	return launcherview.CloudAccountProps{
		SectionLabel:           c.language.translate("i18n:ui_cloud_sync_account"),
		LoggedIn:               acct.LoggedIn,
		LoginLabel:             c.language.translate("i18n:ui_cloud_sync_account_login"),
		RegisterLabel:          c.language.translate("i18n:ui_cloud_sync_account_register"),
		EmailLabel:             c.language.translate("i18n:ui_cloud_sync_account_email"),
		Email:                  acct.Email,
		PlanLabel:              c.language.translate("i18n:ui_cloud_sync_plan_status"),
		PlanTips:               tips,
		PlanStatus:             status,
		PlanStatusColor:        statusColor,
		BillingLabel:           c.language.translate("i18n:ui_cloud_sync_billing_help"),
		SupportLabel:           cloudBillingEmail,
		SupportIcon:            c.imageForTint(settingControlIconSource("email"), &snapshot.palette.TextSecondary, physicalImageSize(16, imageScale)),
		ActionsEnabled:         snapshot.cloud.Busy == "",
		RedeemLabel:            c.language.translate("i18n:ui_cloud_sync_redeem_code"),
		TrialLabel:             c.cloudTrialActionLabel(snapshot),
		RenewLabel:             renewLabel,
		OnLogin:                func() { c.openCloudAccountForm("login") },
		OnRegister:             func() { c.openCloudAccountForm("register") },
		OnOpenAccountMenu:      func() { c.toggleCloudActionMenu("account") },
		OnOpenSubscriptionMenu: func() { c.toggleCloudActionMenu("subscription") },
		OnRedeem:               c.openCloudRedeemForm,
		OnTrial:                c.startCloudTrial,
		OnRenew:                c.toggleCloudOffers,
		OnSupport:              c.openCloudSupportEmail,
	}
}

// cloudSyncViewProps prepares status text and the sync or join action.
func (c *cloudSettingsController) cloudSyncViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudSyncProps {
	label, detail, color, statusIcon := c.cloudSyncPresentation(snapshot)
	ready := cloudSyncReady(snapshot)
	buttonLabel := c.language.translate("i18n:ui_cloud_sync_sync_now")
	buttonAction := func() {
		if !ready || !snapshot.cloud.Account.SyncEnabled || !snapshot.cloud.Sync.Enabled {
			c.beginCloudBootstrap()
			return
		}
		c.runCloudAction("sync", func(ctx context.Context) error { return c.services.SyncCloud(ctx, c.sessionID) })
	}
	if cloudCurrentDeviceRevoked(snapshot.cloud.Devices) {
		buttonLabel = c.language.translate("i18n:ui_cloud_sync_join")
		buttonAction = func() {
			c.runCloudAction("join", func(ctx context.Context) error {
				return c.services.JoinCloudDevice(ctx, c.sessionID)
			})
		}
	}
	detailColor := snapshot.palette.TextSecondary
	if statusIcon == icons.ControlError {
		detailColor = color
	}
	return launcherview.CloudSyncProps{
		SectionLabel:  c.language.translate("i18n:ui_cloud_sync_sync"),
		StatusIcon:    c.imageForTint(fromCoreImage(icons.Get(statusIcon)), &color, physicalImageSize(24, imageScale)),
		ButtonIcon:    c.imageForTint(fromCoreImage(icons.Get(icons.ControlRefresh)), &snapshot.palette.Text, physicalImageSize(16, imageScale)),
		Label:         label,
		Detail:        detail,
		Color:         detailColor,
		ButtonLabel:   cloudBusyLabel(snapshot, "sync", buttonLabel),
		ButtonEnabled: snapshot.cloud.Busy == "" && !snapshot.cloud.Loading && !snapshot.cloud.Account.SessionExpired && snapshot.cloud.Account.SyncEligible,
		OnSync:        buttonAction,
	}
}

// cloudSyncOptionsViewProps prepares the shortcut options group and the existing exclusion table.
func (c *cloudSettingsController) cloudSyncOptionsViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudSyncOptionsProps {
	canToggle := cloudSyncReady(snapshot) && snapshot.cloud.Account.SyncEnabled && snapshot.cloud.Sync.Enabled &&
		snapshot.cloud.Busy == "" && !snapshot.cloud.Loading && !snapshot.cloud.Account.SessionExpired && !cloudCurrentDeviceRevoked(snapshot.cloud.Devices)
	toggleFor := func(settingKey string) func(bool) {
		if !canToggle {
			return nil
		}
		return func(enabled bool) {
			c.setCrossPlatformHotkeySync(settingKey, enabled)
		}
	}
	return launcherview.CloudSyncOptionsProps{
		SectionLabel: c.language.translate("i18n:ui_cloud_sync_options"),
		Groups: []launcherview.CloudSyncOptionGroupProps{{
			ID:           "cloud-sync-cross-platform-hotkeys",
			Title:        c.language.translate("i18n:ui_cloud_sync_hotkeys"),
			Description:  c.language.translate("i18n:ui_cloud_sync_hotkeys_help"),
			MappingLabel: c.language.translate("i18n:ui_cloud_sync_hotkeys_mapping"),
			MappingHelp:  c.language.translate("i18n:ui_cloud_sync_hotkeys_mapping_help"),
			MappingIcon:  c.imageForTint(fromCoreImage(icons.Get(icons.SettingsAbout)), &snapshot.palette.TextSecondary, physicalImageSize(16, imageScale)),
			Items: []launcherview.CloudSyncOptionToggleProps{
				{
					ID:          "cloud-sync-cross-platform-launch-hotkeys",
					Title:       c.language.translate("i18n:ui_cloud_sync_hotkeys_launch"),
					Description: c.language.translate("i18n:ui_cloud_sync_hotkeys_launch_help"),
					Enabled:     snapshot.general.Data.CloudSyncCrossPlatformLaunchHotkeys,
					OnToggle:    toggleFor(cloudsync.CrossPlatformLaunchHotkeysSetting),
				},
				{
					ID:          "cloud-sync-cross-platform-query-hotkeys",
					Title:       c.language.translate("i18n:ui_cloud_sync_hotkeys_query"),
					Description: c.language.translate("i18n:ui_cloud_sync_hotkeys_query_help"),
					Enabled:     snapshot.general.Data.CloudSyncCrossPlatformQueryHotkeys,
					OnToggle:    toggleFor(cloudsync.CrossPlatformQueryHotkeysSetting),
				},
				{
					ID:          "cloud-sync-cross-platform-launcher-hotkeys",
					Title:       c.language.translate("i18n:ui_cloud_sync_hotkeys_launcher"),
					Description: c.language.translate("i18n:ui_cloud_sync_hotkeys_launcher_help"),
					Enabled:     snapshot.general.Data.CloudSyncCrossPlatformLauncherHotkeys,
					OnToggle:    toggleFor(cloudsync.CrossPlatformLauncherHotkeysSetting),
				},
			},
		}},
		Plugins: c.cloudPluginExclusionsViewProps(snapshot, imageScale),
	}
}

func (c *cloudSettingsController) cloudSyncPresentation(snapshot settingsSnapshot) (string, string, woxui.Color, string) {
	muted := snapshot.palette.TextSecondary
	errorColor := snapshot.palette.Error
	if snapshot.cloud.Loading {
		return c.language.translate("i18n:ui_cloud_sync_loading"), "", muted, icons.ControlHourglassEmpty
	}
	if snapshot.cloud.Account.SessionExpired {
		return c.language.translate("i18n:ui_cloud_sync_sync_error"), c.language.translate("i18n:ui_cloud_sync_account_session_expired"), errorColor, icons.ControlError
	}
	if snapshot.cloud.Error != "" {
		return c.language.translate("i18n:ui_cloud_sync_sync_error"), snapshot.cloud.Error, errorColor, icons.ControlError
	}
	if progress := snapshot.cloud.Sync.Progress; progress != nil && progress.Active {
		return c.language.translate("i18n:ui_cloud_sync_syncing"), c.formatCloudSyncProgress(progress, snapshot.cloud.Busy == "sync"), muted, icons.ControlHourglassEmpty
	}
	if snapshot.cloud.Busy == "sync" {
		return c.language.translate("i18n:ui_cloud_sync_syncing"), c.language.translate("i18n:ui_cloud_sync_progress_starting"), muted, icons.ControlHourglassEmpty
	}
	if state := snapshot.cloud.Sync.State; state != nil && state.LastError != "" {
		return c.language.translate("i18n:ui_cloud_sync_sync_error"), state.LastError, errorColor, icons.ControlError
	}
	if !snapshot.cloud.Account.SyncEligible {
		detail := c.language.translate("i18n:ui_cloud_sync_subscription_required")
		if snapshot.cloud.Account.Entitlement != nil {
			detail = c.language.translate("i18n:ui_cloud_sync_entitlement_required")
		}
		return c.language.translate("i18n:ui_cloud_sync_unsynced"), detail, muted, icons.SettingsDataCloudsync
	}
	if !cloudSyncReady(snapshot) {
		return c.language.translate("i18n:ui_cloud_sync_unsynced"), "", muted, icons.SettingsDataCloudsync
	}
	if !snapshot.cloud.Account.SyncEnabled || !snapshot.cloud.Sync.Enabled {
		return c.language.translate("i18n:ui_cloud_sync_disabled"), "", muted, icons.SettingsDataCloudsync
	}
	lastSync := max(cloudStateTimestamp(snapshot.cloud.Sync.State, true), cloudStateTimestamp(snapshot.cloud.Sync.State, false))
	detail := c.language.translate("i18n:ui_cloud_sync_last_sync_time") + " · " + c.formatCloudActivityTime(lastSync, util.GetSystemTime())
	if snapshot.cloud.Account.AutoSyncAllowed {
		detail += " · " + c.language.translate("i18n:ui_cloud_sync_auto_on")
	}
	return c.language.translate("i18n:ui_cloud_sync_synced"), detail, snapshot.palette.Success, icons.ControlCheckCircle
}

func cloudSyncReady(snapshot settingsSnapshot) bool {
	return snapshot.cloud.Sync.KeyStatus.Available && snapshot.cloud.Sync.State != nil && snapshot.cloud.Sync.State.Bootstrapped
}

// formatCloudSyncProgress mirrors the Flutter cloud-sync progress copy so users see the active stage and item count.
func (c *cloudSettingsController) formatCloudSyncProgress(progress *cloudSyncProgress, isBusy bool) string {
	if progress == nil || !progress.Active || strings.TrimSpace(progress.Operation) == "" {
		if isBusy {
			return c.language.translate("i18n:ui_cloud_sync_progress_starting")
		}
		return ""
	}

	countSuffix := ""
	if progress.Current > 0 || progress.Total > 0 {
		countText := fmt.Sprintf("%d", progress.Current)
		if progress.Total > 0 {
			countText = fmt.Sprintf("%d/%d", progress.Current, progress.Total)
		}
		countSuffix = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_progress_count"), "{count}", countText)
	}

	switch progress.Operation {
	case cloudsync.CloudSyncProgressOperationSnapshot:
		return c.language.translate("i18n:ui_cloud_sync_progress_snapshot")
	case cloudsync.CloudSyncProgressOperationPush:
		return strings.ReplaceAll(strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_progress_uploading"), "{target}", c.cloudSyncProgressTarget(progress)), "{count}", countSuffix)
	case cloudsync.CloudSyncProgressOperationPull:
		return strings.ReplaceAll(strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_progress_downloading"), "{target}", c.cloudSyncProgressTarget(progress)), "{count}", countSuffix)
	case cloudsync.CloudSyncProgressOperationRestore:
		return strings.ReplaceAll(strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_progress_restoring"), "{target}", c.cloudSyncProgressTarget(progress)), "{count}", countSuffix)
	default:
		return c.language.translate("i18n:ui_cloud_sync_progress_starting")
	}
}

// cloudSyncProgressTarget resolves the current sync item into a short localized label.
func (c *cloudSettingsController) cloudSyncProgressTarget(progress *cloudSyncProgress) string {
	if progress == nil {
		return c.language.translate("i18n:ui_cloud_sync_progress_data")
	}
	switch progress.EntityType {
	case cloudsync.EntityWoxSetting:
		return c.language.translate("i18n:ui_cloud_sync_progress_wox_setting")
	case cloudsync.EntityPluginSetting, cloudsync.EntityInstalledPlugin:
		pluginName := c.cloudSyncProgressPluginName(progress.PluginID)
		if pluginName == "" {
			pluginName = c.cloudSyncProgressPluginName(progress.Key)
		}
		if pluginName == "" {
			pluginName = c.language.translate("i18n:ui_cloud_sync_progress_data")
		}
		return strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_progress_plugin"), "{plugin}", pluginName)
	default:
		return c.language.translate("i18n:ui_cloud_sync_progress_data")
	}
}

// cloudSyncProgressPluginName prefers installed/store display names over raw plugin IDs.
func (c *cloudSettingsController) cloudSyncProgressPluginName(pluginID string) string {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return ""
	}
	if c.pluginSettings() != nil {
		for _, catalog := range []bool{false, true} {
			plugins, _ := c.pluginSettings().CachedPlugins(catalog)
			for _, item := range plugins {
				if item.ID != pluginID {
					continue
				}
				if name := strings.TrimSpace(item.Name); name != "" {
					return name
				}
			}
		}
	}
	if lookup, ok := c.services.(contract.SettingsLookupServices); ok {
		return lookup.PluginDisplayName(context.Background(), pluginID)
	}
	return pluginID
}

func cloudStateTimestamp(state *cloudSyncState, pull bool) int64 {
	if state == nil {
		return 0
	}
	if pull {
		return state.LastPullTS
	}
	return state.LastPushTS
}

func cloudCurrentDeviceRevoked(devices cloudDeviceList) bool {
	for _, device := range devices.Devices {
		if device.RevokedAt > 0 && (device.Current || (devices.CurrentDeviceID != "" && device.DeviceID == devices.CurrentDeviceID)) {
			return true
		}
	}
	return false
}

func cloudBusyLabel(snapshot settingsSnapshot, operation, label string) string {
	if snapshot.cloud.Busy == operation || (operation == "bootstrap" && snapshot.cloud.Busy == "bootstrap-status") {
		return label + "…"
	}
	return label
}

const cloudDeviceInactiveAfter = 14 * 24 * time.Hour

// cloudDeviceInactive reports whether a device should be omitted from the settings
// list because it has not been seen for more than two weeks. The current device
// stays visible so this machine cannot disappear from the list.
func cloudDeviceInactive(device cloudDevice, now time.Time) bool {
	if device.Current {
		return false
	}
	if device.LastSeenAt <= 0 {
		return false
	}
	return now.Sub(time.UnixMilli(device.LastSeenAt)) > cloudDeviceInactiveAfter
}

// cloudDevicesViewProps prepares device labels and revoke callbacks.
func (c *cloudSettingsController) cloudDevicesViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudDevicesProps {
	items := make([]launcherview.CloudDeviceProps, 0, len(snapshot.cloud.Devices.Devices))
	now := util.GetSystemTime()
	limit, limited := cloudDeviceLimit(snapshot.cloud)
	for index, device := range snapshot.cloud.Devices.Devices {
		if !limited && device.RevokedAt > 0 {
			continue
		}
		if cloudDeviceInactive(device, now) {
			continue
		}
		name := device.DeviceName
		if strings.TrimSpace(name) == "" {
			name = device.DeviceID
		}
		currentLabel := ""
		if device.Current {
			currentLabel = c.language.translate("i18n:ui_cloud_sync_devices_current")
		}
		items = append(items, launcherview.CloudDeviceProps{
			ID:            fmt.Sprintf("cloud-revoke-%d", index),
			Name:          name,
			Detail:        cloudDevicePlatform(c.language, device.Platform),
			LastSeen:      c.formatCloudActivityTime(device.LastSeenAt, now),
			CurrentLabel:  currentLabel,
			Icon:          c.imageForTint(fromCoreImage(icons.Get(cloudDevicePlatformIcon(device.Platform))), &snapshot.palette.TextSecondary, physicalImageSize(24, imageScale)),
			RevokeLabel:   c.language.translate("i18n:ui_cloud_sync_devices_revoke"),
			ShowRevoke:    limited && !device.Current && device.RevokedAt == 0,
			RevokeEnabled: snapshot.cloud.Busy == "",
			OnRevoke: func() {
				c.runCloudAction("revoke", func(ctx context.Context) error {
					_, err := c.services.RevokeCloudDevice(ctx, c.sessionID, device.DeviceID)
					return err
				})
			},
		})
	}
	var tips string
	if entitlement := snapshot.cloud.Account.Entitlement; entitlement != nil && strings.TrimSpace(entitlement.DevicesTip) != "" {
		tips = entitlement.DevicesTip
	} else if !snapshot.cloud.Account.SyncEligible {
		tips = c.language.translate("i18n:ui_cloud_sync_entitlement_required")
	} else if limited {
		tips = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_devices_free_tips"), "{count}", fmt.Sprint(snapshot.cloud.Devices.DeviceCount))
		tips = strings.ReplaceAll(tips, "{limit}", fmt.Sprint(limit))
	}
	return launcherview.CloudDevicesProps{
		SectionLabel:    c.language.translate("i18n:ui_cloud_sync_devices"),
		Tips:            tips,
		LastActiveLabel: c.language.translate("i18n:ui_cloud_sync_devices_last_active"),
		EmptyLabel:      c.language.translate("i18n:ui_cloud_sync_devices_empty"),
		Items:           items,
	}
}

// formatCloudSoftDeletedNote formats the pending-cleanup storage note using the server-provided retention duration.
func (c *cloudSettingsController) formatCloudSoftDeletedNote(softDeletedBytes int64, retentionSeconds int64) string {
	if softDeletedBytes <= 0 {
		return ""
	}
	size := formatCloudByteSize(softDeletedBytes)
	if retentionSeconds <= 0 {
		return strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_soft_deleted_note"), "{size}", size)
	}
	minutes := (retentionSeconds + 59) / 60
	if minutes < 60 {
		if minutes == 1 {
			return strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_soft_deleted_note_minute"), "{size}", size)
		}
		note := strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_soft_deleted_note_minutes"), "{size}", size)
		return strings.ReplaceAll(note, "{minutes}", fmt.Sprint(minutes))
	}
	hours := (retentionSeconds + 3599) / 3600
	if hours == 1 {
		return strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_soft_deleted_note_hour"), "{size}", size)
	}
	note := strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_soft_deleted_note_hours"), "{size}", size)
	return strings.ReplaceAll(note, "{hours}", fmt.Sprint(hours))
}

func formatCloudByteSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	// Compare the rounded values, so 1048575 bytes reads "1.0 MB", not "1024 KB".
	kb := float64(bytes) / 1024
	if math.Round(kb) < 1024 {
		return fmt.Sprintf("%.0f KB", kb)
	}
	mb := kb / 1024
	if math.Round(mb) < 1024 {
		if math.Round(mb*10) >= 100*10 {
			return fmt.Sprintf("%.0f MB", mb)
		}
		return fmt.Sprintf("%.1f MB", mb)
	}
	gb := mb / 1024
	if gb == float64(int64(gb)) {
		return fmt.Sprintf("%d GB", int64(gb))
	}
	return fmt.Sprintf("%.2f GB", gb)
}

func (c *cloudSettingsController) resolveStoragePluginDisplay(snapshot settingsSnapshot, pluginID string, imageScale float32, fallbackColor woxui.Color) (string, *woxui.Image) {
	for _, p := range snapshot.cloud.Plugins {
		if p.ID == pluginID {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				name = pluginID
			}
			var img *woxui.Image
			if p.Icon.ImageData != "" || p.Icon.ImageType != "" {
				img = c.imageForSurface(p.Icon, physicalImageSize(20, imageScale), fallbackColor)
			}
			if img == nil {
				img = c.imageForTint(fromCoreImage(icons.Get(icons.MenuPluginStore)), &fallbackColor, physicalImageSize(20, imageScale))
			}
			return name, img
		}
	}
	shortID := pluginID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	name := strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_uninstalled_plugin"), "{id}", shortID)
	img := c.imageForTint(fromCoreImage(icons.Get(icons.MenuPluginStore)), &fallbackColor, physicalImageSize(20, imageScale))
	return name, img
}

func (c *cloudSettingsController) cloudStorageViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudStorageProps {
	if !snapshot.cloud.Account.LoggedIn {
		return launcherview.CloudStorageProps{Visible: false}
	}
	theme := snapshot.palette

	isGraceReadonly := snapshot.cloud.BlobLoaded && snapshot.cloud.BlobUsage.Plan == cloudsync.BlobPlanExpiredGrace
	if !cloudAccountHasActiveBlobEntitlement(snapshot.cloud.Account) && !isGraceReadonly {
		return launcherview.CloudStorageProps{Visible: false}
	}

	usage := snapshot.cloud.BlobUsage
	quotaBytes := usage.QuotaBytes
	if quotaBytes <= 0 {
		quotaBytes = 1024 * 1024 * 1024
	}
	maxObjects := usage.MaxObjects
	if maxObjects <= 0 {
		maxObjects = 3000
	}

	var summaryText, objectsText string
	if snapshot.cloud.BlobLoaded {
		summaryText = strings.ReplaceAll(
			strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_summary"), "{used}", formatCloudByteSize(usage.UsedBytes)),
			"{quota}",
			formatCloudByteSize(quotaBytes),
		)
		if usage.Plan == cloudsync.BlobPlanTrial {
			summaryText += " (" + c.language.translate("i18n:ui_cloud_storage_trial_tag") + ")"
		}
		objectsText = strings.ReplaceAll(
			strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_objects"), "{used}", fmt.Sprint(usage.UsedObjects)),
			"{max}",
			fmt.Sprint(maxObjects),
		)
	}

	var statusMsg string
	statusColor := theme.TextSecondary
	usedRatio := float64(usage.UsedBytes) / float64(quotaBytes)
	if usedRatio >= 0.95 || usage.UsedObjects >= maxObjects {
		statusMsg = c.language.translate("i18n:ui_cloud_storage_status_full")
		statusColor = theme.Error
	} else if usedRatio >= 0.80 {
		statusMsg = c.language.translate("i18n:ui_cloud_storage_status_warn")
		statusColor = theme.Warning
	}

	graceBanner := ""
	if usage.Plan == cloudsync.BlobPlanExpiredGrace && usage.GraceExpiresAt != nil {
		daysLeft := max(1, int(time.Until(time.UnixMilli(*usage.GraceExpiresAt)).Hours()/24))
		graceBanner = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_grace_banner"), "{days}", fmt.Sprint(daysLeft))
	}

	softDeletedNote := c.formatCloudSoftDeletedNote(usage.SoftDeletedBytes, usage.SoftDeleteRetentionSeconds)

	segmentColors := []woxui.Color{
		theme.Accent,
		theme.Warning,
		theme.Success,
		theme.TextSecondary,
	}
	segments := make([]launcherview.CloudStorageSegmentProps, 0, 4)
	pluginItems := make([]launcherview.CloudStoragePluginItemProps, 0, len(usage.Plugins))
	var otherBytes int64
	var totalPluginBytes int64

	for idx, p := range usage.Plugins {
		totalPluginBytes += p.QuotaBytes
		name, icon := c.resolveStoragePluginDisplay(snapshot, p.SourcePluginID, imageScale, theme.TextSecondary)
		detail := strings.ReplaceAll(
			strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_plugin_detail"), "{size}", formatCloudByteSize(p.QuotaBytes)),
			"{count}",
			fmt.Sprint(p.FileCount),
		)
		pluginID := p.SourcePluginID
		pluginName := name
		pluginItems = append(pluginItems, launcherview.CloudStoragePluginItemProps{
			PluginID:     pluginID,
			Name:         pluginName,
			Detail:       detail,
			Icon:         icon,
			CleanupLabel: c.language.translate("i18n:ui_cloud_storage_cleanup_action"),
			Enabled:      !snapshot.cloud.BlobLoading && snapshot.cloud.Busy == "" && !isGraceReadonly,
			OnCleanup: func() {
				c.RequestCleanupPluginBlobs(pluginID, pluginName)
			},
		})
		if idx < 3 {
			segments = append(segments, launcherview.CloudStorageSegmentProps{
				Label:    fmt.Sprintf("%s (%s)", pluginName, formatCloudByteSize(p.QuotaBytes)),
				Fraction: float32(p.QuotaBytes) / float32(quotaBytes),
				Color:    segmentColors[idx],
			})
		} else {
			otherBytes += p.QuotaBytes
		}
	}
	if otherBytes > 0 {
		segments = append(segments, launcherview.CloudStorageSegmentProps{
			Label:    fmt.Sprintf("%s (%s)", c.language.translate("i18n:ui_cloud_storage_other_plugins"), formatCloudByteSize(otherBytes)),
			Fraction: float32(otherBytes) / float32(quotaBytes),
			Color:    segmentColors[3],
		})
	}

	dedupNote := ""
	if totalPluginBytes > usage.UsedBytes && usage.UsedBytes > 0 {
		dedupNote = c.language.translate("i18n:ui_cloud_storage_dedup_note")
	}

	confirmMsg := strings.ReplaceAll(c.language.translate("i18n:ui_cloud_storage_cleanup_confirm_message"), "{plugin}", snapshot.cloud.PendingCleanupName)

	var manageIcon *woxui.Image
	if c.imageForTint != nil {
		manageIcon = c.imageForTint(fromCoreImage(icons.Get(icons.ControlInternalDrive)), &theme.Text, physicalImageSize(16, imageScale))
	}

	return launcherview.CloudStorageProps{
		Visible:            true,
		Eligible:           true,
		SectionLabel:       c.language.translate("i18n:ui_cloud_storage_title"),
		Tips:               c.language.translate("i18n:ui_cloud_storage_tips"),
		ManageLabel:        c.language.translate("i18n:ui_cloud_storage_manage"),
		ManageIcon:         manageIcon,
		ManageEnabled:      !snapshot.cloud.BlobLoading && snapshot.cloud.Busy == "",
		CloseLabel:         c.language.translate("i18n:ui_close"),
		Loaded:             snapshot.cloud.BlobLoaded,
		Loading:            snapshot.cloud.BlobLoading && !snapshot.cloud.BlobLoaded,
		LoadingLabel:       c.language.translate("i18n:ui_cloud_sync_loading"),
		Error:              snapshot.cloud.BlobError,
		RetryLabel:         c.language.translate("i18n:ui_cloud_storage_retry"),
		SummaryText:        summaryText,
		ObjectsText:        objectsText,
		StatusMessage:      statusMsg,
		StatusColor:        statusColor,
		GraceBanner:        graceBanner,
		EmptyLabel:         c.language.translate("i18n:ui_cloud_storage_empty"),
		DedupNote:          dedupNote,
		SoftDeletedNote:    softDeletedNote,
		Segments:           segments,
		PluginsTitle:       c.language.translate("i18n:ui_cloud_storage_plugins_title"),
		Plugins:            pluginItems,
		ConfirmTitle:       c.language.translate("i18n:ui_cloud_storage_cleanup_confirm_title"),
		ConfirmMessage:     confirmMsg,
		ConfirmButtonLabel: c.language.translate("i18n:ui_cloud_storage_cleanup_confirm_button"),
		CancelButtonLabel:  c.language.translate("i18n:ui_cloud_sync_cancel"),
		PendingCleanupID:   snapshot.cloud.PendingCleanupPluginID,
		OnManage:           c.openCloudStorageDialog,
		OnRefresh: func() {
			util.Go(c.lifecycleCtx, "refresh cloud blob storage", func() {
				c.RefreshCloudStorage(context.Background(), c.services, c.sessionID)
			})
		},
		OnConfirmCleanup: func() {
			targetPluginID := snapshot.cloud.PendingCleanupPluginID
			targetAccountEmail := snapshot.cloud.Account.Email
			util.Go(c.lifecycleCtx, "cleanup cloud plugin blobs", func() {
				c.ConfirmCleanupPluginBlobs(context.Background(), c.services, c.sessionID, targetPluginID, targetAccountEmail)
			})
		},
		OnCancelCleanup: func() {
			c.CancelCleanupPluginBlobs()
		},
	}
}

// cloudDeviceLimit returns the server-enforced device cap; limited is false when the plan has no cap.
func cloudDeviceLimit(snapshot cloudSettingsSnapshot) (limit int, limited bool) {
	if snapshot.Devices.DeviceLimit != nil && *snapshot.Devices.DeviceLimit > 0 {
		return *snapshot.Devices.DeviceLimit, true
	}
	if snapshot.Account.SyncLimits.DeviceLimit != nil && *snapshot.Account.SyncLimits.DeviceLimit > 0 {
		return *snapshot.Account.SyncLimits.DeviceLimit, true
	}
	return 0, false
}

// cloudDevicePlatformIcon keeps platform aliases consistent with device labels.
func cloudDevicePlatformIcon(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "darwin", "macos", "mac":
		return icons.SystemMacOS
	case "ios", "iphone", "ipad", "ipados":
		return icons.SystemIOS
	case "windows", "win32", "win":
		return icons.SystemWindows
	case "linux":
		return icons.SystemLinux
	default:
		return icons.SystemDevice
	}
}

// cloudDevicePlatform matches the user-facing platform names used by Flutter.
func cloudDevicePlatform(language *languageCatalog, platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "darwin", "macos", "mac":
		return "macOS"
	case "ios", "iphone", "ipad", "ipados":
		return "iOS"
	case "windows", "win32", "win":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return language.translate("i18n:ui_cloud_sync_devices_unknown_platform")
	}
}

// cloudPluginExclusionsViewProps prepares the visible plugin boundary and toggle actions.
func (c *cloudSettingsController) cloudPluginExclusionsViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudPluginExclusionsProps {
	rows := cloudPluginExclusionRows(snapshot.cloud.Plugins, snapshot.general.Data.CloudSyncDisabledPlugins)
	plugins := make(map[string]pluginSettingsPlugin, len(rows))
	for _, plugin := range rows {
		plugins[plugin.ID] = plugin
	}
	items := make([]launcherview.CloudPluginExclusionProps, 0, len(snapshot.general.Data.CloudSyncDisabledPlugins))
	for index, pluginID := range snapshot.general.Data.CloudSyncDisabledPlugins {
		pluginID := strings.TrimSpace(pluginID)
		if pluginID == "" {
			continue
		}
		plugin := plugins[pluginID]
		name := plugin.Name
		if strings.TrimSpace(name) == "" {
			name = pluginID + " (" + c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_uninstalled") + ")"
		}
		var icon *woxui.Image
		if plugin.Icon.ImageType != "" {
			icon = c.imageForSurface(plugin.Icon, physicalImageSize(18, imageScale), settingsPalette().Background)
		}
		items = append(items, launcherview.CloudPluginExclusionProps{
			ID: fmt.Sprintf("cloud-plugin-%d", index), Name: name, PluginID: pluginID, Icon: icon,
			OnDelete: func() { c.toggleCloudPluginExclusion(pluginID) },
		})
	}
	foreground := snapshot.palette.TextSecondary
	return launcherview.CloudPluginExclusionsProps{
		SectionLabel:   c.language.translate("i18n:ui_cloud_sync_plugin_exclusions"),
		Tips:           c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_tips"),
		ColumnLabel:    c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_plugin"),
		Items:          items,
		AddLabel:       c.language.translate("i18n:ui_add"),
		OperationLabel: c.language.translate("i18n:ui_operation"),
		AddIcon:        c.imageForTint(settingControlIconSource("add"), &foreground, physicalImageSize(15, imageScale)),
		DeleteIcon:     c.imageForTint(settingControlIconSource("delete"), &foreground, physicalImageSize(16, imageScale)),
		OnAdd:          c.openCloudPluginExclusionDialog,
	}
}

// buildCloudPluginExclusionOverlay maps the transient row editor onto the Flutter-style dialog shell.
func (c *cloudSettingsController) buildCloudPluginExclusionOverlay(dialog *cloudPluginExclusionDialogSnapshot, palette woxcomponent.ControlTheme, width, height, imageScale float32) woxwidget.Widget {
	plugins := c.cloudPluginExclusionPlugins()
	choices := make([]launcherview.SettingsChoice, 0, len(plugins))
	selectedName := dialog.Selected
	var selectedIcon *woxui.Image
	for _, plugin := range plugins {
		label := plugin.Name
		if strings.TrimSpace(label) == "" {
			label = plugin.ID
		}
		leading := (*woxui.Image)(nil)
		if plugin.Icon.ImageType != "" {
			leading = c.imageForSurface(plugin.Icon, physicalImageSize(18, imageScale), settingsPalette().Background)
		}
		choices = append(choices, launcherview.SettingsChoice{Value: plugin.ID, Label: label, Leading: leading})
		if plugin.ID == dialog.Selected {
			selectedName = label
			selectedIcon = leading
		}
	}
	return launcherview.CloudPluginExclusionDialog(launcherview.CloudPluginExclusionDialogProps{
		Width: width, Height: height, PanelWidth: 648, PanelHeight: launcherview.CloudPluginExclusionDialogHeight,
		FieldLabel: c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_plugin"), Description: c.language.translate("i18n:ui_cloud_sync_plugin_exclusions_plugin_tips"),
		Selected: dialog.Selected, SelectedName: selectedName, SelectedIcon: selectedIcon, Choices: choices, ChoiceAnchor: dialog.ChoiceAnchor, ChoiceOpen: dialog.ChoiceOpen,
		CancelLabel: c.language.translate("i18n:ui_cancel"), SaveLabel: c.language.translate("i18n:ui_save"), Window: c.settings.settingsNativeWindow(), Theme: palette,
		OnChoiceTap: c.openCloudPluginExclusionChoice, OnChoose: c.chooseCloudPluginExclusion, OnCancel: c.closeCloudPluginExclusionDialog, OnSave: c.saveCloudPluginExclusion,
	})
}

// cloudConfigNotesViewProps translates platform-aware sync caveats for the view.
func (c *cloudSettingsController) cloudConfigNotesViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudConfigNotesProps {
	notes := [][3]string{
		{"clipboard", "partial", "clipboard"}, {"notes", "partial", "notes"}, {"query_hotkeys", "platform", "query_hotkeys"}, {"launch_hotkeys", "platform", "launch_hotkeys"}, {"launcher_hotkeys", "platform", "launcher_hotkeys"},
		{"ignored_hotkey_apps", "platform", "ignored_hotkey_apps"}, {"autostart", "platform", "autostart"}, {"http_proxy", "platform", "http_proxy"},
		{"runtime_paths", "platform", "runtime_paths"}, {"app_font", "platform", "app_font"}, {"app_indexing", "platform", "app_indexing"},
		{"file_search", "platform", "file_search"}, {"quickjump", "platform", "quickjump"},
		{"folder_favorites", "platform", "folder_favorites"}, {"shell", "platform", "shell"}, {"browser_bookmarks", "platform", "browser_bookmarks"},
		{"space_quick_look", "platform", "space_quick_look"}, {"plugin_install_state", "reproducible", "plugin_install_state"}, {"custom_themes", "synced", "custom_themes"},
	}
	items := make([]launcherview.CloudConfigNoteProps, 0, len(notes))
	for _, note := range notes {
		mode := note[1]
		tooltip := "ui_cloud_sync_config_note_" + note[2] + "_tips"
		synced := (note[0] == "query_hotkeys" && snapshot.general.Data.CloudSyncCrossPlatformQueryHotkeys) ||
			(note[0] == "launch_hotkeys" && snapshot.general.Data.CloudSyncCrossPlatformLaunchHotkeys) ||
			(note[0] == "launcher_hotkeys" && snapshot.general.Data.CloudSyncCrossPlatformLauncherHotkeys)
		if synced {
			mode = "synced"
			tooltip = "ui_cloud_sync_hotkeys_mapping_help"
		}
		items = append(items, launcherview.CloudConfigNoteProps{
			Item:    c.language.translate("i18n:ui_cloud_sync_config_note_" + note[0]),
			Mode:    c.language.translate("i18n:ui_cloud_sync_config_notes_mode_" + mode),
			Tooltip: c.language.translate("i18n:" + tooltip),
		})
	}
	countLabel := ""
	if len(items) > 0 {
		countLabel = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_config_notes_count"), "{count}", fmt.Sprint(len(items)))
	}
	return launcherview.CloudConfigNotesProps{
		SectionLabel: c.language.translate("i18n:ui_cloud_sync_config_notes"),
		CountLabel:   countLabel,
		Tips:         c.language.translate("i18n:ui_cloud_sync_config_notes_tips"),
		ViewLabel:    c.language.translate("i18n:ui_cloud_sync_config_notes_view"),
		ViewIcon:     c.imageForTint(fromCoreImage(icons.Get(icons.ControlList)), &snapshot.palette.Text, physicalImageSize(16, imageScale)),
		Summary:      c.language.translate("i18n:ui_cloud_sync_config_notes_summary"),
		CloseLabel:   c.language.translate("i18n:ui_close"),
		ItemLabel:    c.language.translate("i18n:ui_cloud_sync_config_notes_item"),
		ModeLabel:    c.language.translate("i18n:ui_cloud_sync_config_notes_mode"),
		InfoIcon:     c.imageForTint(settingNavIconSource("about"), &snapshot.palette.TextSecondary, physicalImageSize(14, imageScale)),
		Items:        items,
		OnTooltip:    c.setSettingChoiceTooltip,
		OnOpen:       c.openCloudConfigNotesDialog,
		OnClose:      c.closeCloudConfigNotesDialog,
	}
}

// buildCloudConfigNotesOverlay maps the sync config notes table into a modal dialog.
func (c *cloudSettingsController) buildCloudConfigNotesOverlay(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	return launcherview.CloudConfigNotesDialog(launcherview.CloudConfigNotesDialogProps{
		Width:  width,
		Height: height,
		Notes:  c.cloudConfigNotesViewProps(snapshot, imageScale),
		Theme:  snapshot.palette,
	})
}

// buildCloudStorageOverlay maps the per-plugin cloud storage breakdown into a modal dialog.
func (c *cloudSettingsController) buildCloudStorageOverlay(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	return launcherview.CloudStorageDetailsDialog(launcherview.CloudStorageDetailsDialogProps{
		Width:   width,
		Height:  height,
		Storage: c.cloudStorageViewProps(snapshot, imageScale),
		OnClose: c.closeCloudStorageDialog,
		Theme:   snapshot.palette,
	})
}

func (c *cloudSettingsController) cloudPluginBackupsViewProps(snapshot settingsSnapshot, imageScale float32) launcherview.CloudPluginBackupsProps {
	acct := snapshot.cloud.Account
	if !acct.LoggedIn {
		return launcherview.CloudPluginBackupsProps{Visible: false}
	}

	installedByID := make(map[string]pluginSettingsPlugin, len(snapshot.cloud.Plugins))
	for _, p := range snapshot.cloud.Plugins {
		installedByID[strings.ToLower(p.ID)] = p
	}
	var fallbackIcon *woxui.Image
	iconSize := physicalImageSize(24, imageScale)
	if c.imageForSurface != nil {
		fallbackIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.PluginWPM)), iconSize, snapshot.palette.Surface)
	}

	now := time.Now()
	installedItems := make([]launcherview.CloudPluginBackupItemProps, 0, len(snapshot.cloud.Backups))
	uninstalledNamed := make([]launcherview.CloudPluginBackupItemProps, 0)
	uninstalledUnknown := make([]launcherview.CloudPluginBackupItemProps, 0)
	for _, b := range snapshot.cloud.Backups {
		lowerID := strings.ToLower(b.PluginID)
		displayName := b.PluginID
		icon := fallbackIcon
		installed := false
		nameResolved := false
		if inst, ok := installedByID[lowerID]; ok {
			installed = true
			if strings.TrimSpace(inst.Name) != "" {
				displayName = inst.Name
				nameResolved = true
			}
			if inst.Icon.ImageData != "" && c.imageForSurface != nil {
				icon = c.imageForSurface(inst.Icon, iconSize, snapshot.palette.Surface)
			}
		} else if lookup, ok := c.services.(contract.SettingsLookupServices); ok {
			displayName = lookup.PluginDisplayName(context.Background(), b.PluginID)
			nameResolved = displayName != b.PluginID
		}

		updatedText, detailTooltip := c.formatCloudBackupTime(b.UpdatedAt, now)
		detail := strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_backups_item_detail"), "{count}", fmt.Sprint(b.RecordCount))
		detail = strings.ReplaceAll(detail, "{time}", updatedText)

		restoreEnabled := installed && snapshot.cloud.BackupActionBusyPluginID == ""
		restoreTooltip := ""
		if !installed {
			restoreTooltip = c.language.translate("i18n:ui_cloud_sync_backups_install_required")
		} else if snapshot.cloud.Sync.KeyStatus.Available && snapshot.cloud.Sync.KeyStatus.Version > 0 && b.KeyVersion != snapshot.cloud.Sync.KeyStatus.Version {
			restoreEnabled = false
			restoreTooltip = c.language.translate("i18n:ui_cloud_sync_backups_key_mismatch")
		}

		pluginID := b.PluginID
		pluginName := displayName
		deleteEnabled := snapshot.cloud.BackupActionBusyPluginID == ""
		item := launcherview.CloudPluginBackupItemProps{
			PluginID:       pluginID,
			Name:           pluginName,
			Detail:         detail,
			DetailTooltip:  detailTooltip,
			Icon:           icon,
			Installed:      installed,
			RestoreLabel:   c.language.translate("i18n:ui_cloud_sync_backups_restore"),
			RestoreEnabled: restoreEnabled,
			RestoreTooltip: restoreTooltip,
			DeleteLabel:    c.language.translate("i18n:ui_cloud_sync_backups_delete"),
			DeleteEnabled:  deleteEnabled,
			OnRestore:      func() { c.RequestRestorePluginBackup(pluginID, pluginName) },
			OnDelete:       func() { c.RequestDeletePluginBackup(pluginID, pluginName) },
		}
		switch {
		case installed:
			installedItems = append(installedItems, item)
		case nameResolved:
			uninstalledNamed = append(uninstalledNamed, item)
		default:
			uninstalledUnknown = append(uninstalledUnknown, item)
		}
	}
	items := make([]launcherview.CloudPluginBackupItemProps, 0, len(snapshot.cloud.Backups))
	items = append(items, installedItems...)
	items = append(items, uninstalledNamed...)
	items = append(items, uninstalledUnknown...)

	uninstalledSectionLabel := ""
	uninstalledSectionTips := ""
	if len(uninstalledNamed)+len(uninstalledUnknown) > 0 {
		uninstalledSectionLabel = c.language.translate("i18n:ui_cloud_sync_backups_uninstalled")
		if len(uninstalledUnknown) > 0 {
			uninstalledSectionTips = c.language.translate("i18n:ui_cloud_sync_backups_uninstalled_tips_unknown_id")
		} else {
			uninstalledSectionTips = c.language.translate("i18n:ui_cloud_sync_backups_uninstalled_tips")
		}
	}

	confirmTitle := ""
	confirmMessage := ""
	confirmButtonLabel := ""
	var onConfirm func()
	if snapshot.cloud.PendingRestoreBackupPluginID != "" {
		pluginID := snapshot.cloud.PendingRestoreBackupPluginID
		pluginName := snapshot.cloud.PendingRestoreBackupName
		confirmTitle = c.language.translate("i18n:ui_cloud_sync_backups_restore_confirm_title")
		confirmMessage = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_backups_restore_confirm_message"), "{name}", pluginName)
		confirmButtonLabel = c.language.translate("i18n:ui_cloud_sync_backups_restore")
		onConfirm = func() {
			util.Go(c.lifecycleCtx, "restore cloud plugin backup", func() {
				c.ConfirmRestorePluginBackup(context.Background(), c.services, c.sessionID, pluginID, pluginName)
			})
		}
	} else if snapshot.cloud.PendingDeleteBackupPluginID != "" {
		pluginID := snapshot.cloud.PendingDeleteBackupPluginID
		pluginName := snapshot.cloud.PendingDeleteBackupName
		confirmTitle = c.language.translate("i18n:ui_cloud_sync_backups_delete_confirm_title")
		confirmMessage = strings.ReplaceAll(c.language.translate("i18n:ui_cloud_sync_backups_delete_confirm_message"), "{name}", pluginName)
		confirmButtonLabel = c.language.translate("i18n:ui_cloud_sync_backups_delete")
		onConfirm = func() {
			util.Go(c.lifecycleCtx, "delete cloud plugin backup", func() {
				c.ConfirmDeletePluginBackup(context.Background(), c.services, c.sessionID, pluginID)
			})
		}
	}

	statusColor := snapshot.palette.Success
	if snapshot.cloud.BackupsStatusIsError {
		statusColor = snapshot.palette.Error
	}

	var viewIcon *woxui.Image
	if c.imageForTint != nil {
		viewIcon = c.imageForTint(fromCoreImage(icons.Get(icons.SettingsDataBackup)), &snapshot.palette.Text, physicalImageSize(16, imageScale))
	}

	viewEnabled := cloudSyncReady(snapshot) && cloudAccountHasPaidPro(acct) && !snapshot.cloud.Account.SessionExpired && snapshot.cloud.Busy == ""
	return launcherview.CloudPluginBackupsProps{
		Visible:                 cloudAccountHasPaidPro(acct) && cloudSyncReady(snapshot),
		SectionLabel:            c.language.translate("i18n:ui_cloud_sync_backups_title"),
		Tips:                    c.language.translate("i18n:ui_cloud_sync_backups_tips"),
		ViewLabel:               c.language.translate("i18n:ui_cloud_sync_backups_view"),
		ViewIcon:                viewIcon,
		ViewEnabled:             viewEnabled,
		CloseLabel:              c.language.translate("i18n:ui_close"),
		Loaded:                  snapshot.cloud.BackupsLoaded,
		Loading:                 snapshot.cloud.BackupsLoading,
		LoadingLabel:            c.language.translate("i18n:ui_cloud_sync_backups_loading"),
		Error:                   snapshot.cloud.BackupsError,
		RetryLabel:              c.language.translate("i18n:ui_cloud_storage_retry"),
		EmptyLabel:              c.language.translate("i18n:ui_cloud_sync_backups_empty"),
		StatusMessage:           snapshot.cloud.BackupsStatusMessage,
		StatusColor:             statusColor,
		UninstalledSectionLabel: uninstalledSectionLabel,
		UninstalledSectionTips:  uninstalledSectionTips,
		Items:                   items,
		ConfirmTitle:            confirmTitle,
		ConfirmMessage:          confirmMessage,
		ConfirmButtonLabel:      confirmButtonLabel,
		CancelButtonLabel:       c.language.translate("i18n:ui_cancel"),
		OnOpen:                  c.openCloudPluginBackupsDialog,
		OnRefresh: func() {
			util.Go(c.lifecycleCtx, "retry cloud plugin backups", func() {
				c.RefreshCloudPluginBackups(context.Background(), c.services, c.sessionID)
			})
		},
		OnConfirm: onConfirm,
		OnCancel:  c.CancelBackupConfirm,
	}
}

// cloudAccountHasPaidPro returns true only for paid/Pro entitlements (active Pass or active subscription),
// excluding trial, legacy free, expired, and free accounts.
func cloudAccountHasPaidPro(status cloudAccountStatus) bool {
	if !status.SyncEligible {
		return false
	}
	if status.Entitlement == nil {
		return strings.EqualFold(status.Plan, "pro")
	}
	switch status.Entitlement.Status {
	case account.EntitlementStatusActivePass, account.EntitlementStatusActiveSubscription:
		return true
	default:
		return false
	}
}

// buildCloudPluginBackupsOverlay maps the daily plugin backup list into a modal dialog.
func (c *cloudSettingsController) buildCloudPluginBackupsOverlay(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	return launcherview.CloudPluginBackupsDialog(launcherview.CloudPluginBackupsDialogProps{
		Width:   width,
		Height:  height,
		Backups: c.cloudPluginBackupsViewProps(snapshot, imageScale),
		OnClose: c.closeCloudPluginBackupsDialog,
		Theme:   snapshot.palette,
	})
}

// cloudActionMenuViewProps prepares the active account or subscription menu.
func (c *cloudSettingsController) cloudActionMenuViewProps(snapshot settingsSnapshot) *launcherview.CloudActionMenuProps {
	if snapshot.cloud.ActionMenu == "" {
		return nil
	}
	type menuAction struct {
		id     string
		label  string
		action string
	}
	actions := []menuAction{
		{id: "change-password", label: c.language.translate("i18n:ui_cloud_sync_account_change_password"), action: "change-password"},
		{id: "logout", label: c.language.translate("i18n:ui_cloud_sync_account_logout"), action: "logout"},
	}
	anchorKey := woxwidget.Key("cloud-account-action")
	if snapshot.cloud.ActionMenu == "subscription" {
		actions = []menuAction{{id: "refresh", label: c.language.translate("i18n:ui_cloud_sync_refresh_status"), action: "refresh"}}
		// The portal only exists once the account has paid through Stripe. Servers without entitlements
		// have no purchase cards, so the menu keeps its subscribe entry there.
		if cloudCanManageBilling(snapshot.cloud.Account) {
			actions = append(actions, menuAction{id: "billing", label: c.language.translate("i18n:ui_cloud_sync_manage_subscription"), action: "billing"})
		} else if snapshot.cloud.Account.Entitlement == nil {
			actions = append(actions, menuAction{id: "billing", label: c.language.translate("i18n:ui_cloud_sync_subscribe"), action: "billing"})
		}
		anchorKey = "cloud-plan-action"
	}
	if snapshot.cloud.ActionMenu == "plugins" {
		excluded := make(map[string]bool, len(snapshot.general.Data.CloudSyncDisabledPlugins))
		for _, pluginID := range snapshot.general.Data.CloudSyncDisabledPlugins {
			excluded[strings.TrimSpace(pluginID)] = true
		}
		actions = actions[:0]
		for _, plugin := range snapshot.cloud.Plugins {
			if strings.TrimSpace(plugin.ID) == "" || excluded[plugin.ID] {
				continue
			}
			label := plugin.Name
			if strings.TrimSpace(label) == "" {
				label = plugin.ID
			}
			actions = append(actions, menuAction{id: plugin.ID, label: label, action: "plugin:" + plugin.ID})
		}
		sort.Slice(actions, func(i, j int) bool { return strings.ToLower(actions[i].label) < strings.ToLower(actions[j].label) })
	}
	items := make([]launcherview.CloudActionMenuItemProps, 0, len(actions))
	for _, entry := range actions {
		onTap := func() { c.runCloudMenuAction(entry.action) }
		if strings.HasPrefix(entry.action, "plugin:") {
			pluginID := strings.TrimPrefix(entry.action, "plugin:")
			onTap = func() {
				c.closeCloudActionMenu()
				c.toggleCloudPluginExclusion(pluginID)
			}
		}
		items = append(items, launcherview.CloudActionMenuItemProps{ID: "cloud-menu-" + entry.id, Label: entry.label, OnTap: onTap})
	}
	menu := &launcherview.CloudActionMenuProps{Modal: snapshot.cloud.ActionMenu == "plugins", Items: items}
	// Use the trigger in the last rendered frame, including scrolling and wrapped help above it.
	if host := c.settings.host; host != nil && !menu.Modal {
		if anchor, ok := host.BoundsForKey(anchorKey); ok {
			page, _ := host.BoundsForKey("settings-page-key")
			anchor.X -= page.X
			anchor.Y -= page.Y
			menu.Anchor = anchor
		}
	}
	return menu
}

func (c *cloudSettingsController) formatCloudTime(timestamp int64) string {
	if timestamp <= 0 {
		return c.language.translate("i18n:ui_cloud_sync_never")
	}
	return time.UnixMilli(timestamp).Local().Format("2006-01-02 15:04:05")
}

// formatCloudActivityTime keeps recent activity compact while retaining the year for older dates.
func (c *cloudSettingsController) formatCloudActivityTime(timestamp int64, now time.Time) string {
	if timestamp <= 0 {
		return c.language.translate("i18n:ui_cloud_sync_never")
	}
	date := time.UnixMilli(timestamp).In(now.Location())
	if date.Format("2006-01-02") == now.Format("2006-01-02") {
		return c.language.translate("i18n:ui_cloud_sync_today") + " " + date.Format("15:04")
	}
	if date.Year() == now.Year() {
		return date.Format("01-02 15:04")
	}
	return date.Format("2006-01-02 15:04")
}

// formatCloudBackupTime prioritizes relative age for recent backups and exposes the exact timestamp for tooltip display.
func (c *cloudSettingsController) formatCloudBackupTime(timestamp int64, now time.Time) (display, exact string) {
	if timestamp <= 0 {
		return "-", ""
	}
	updatedAt := time.UnixMilli(timestamp).In(now.Location())
	exact = updatedAt.Format("2006-01-02 15:04")
	age := now.Sub(updatedAt)
	if age < -time.Minute {
		return exact, ""
	}
	switch {
	case age < time.Minute:
		if label := c.language.translate("i18n:snapshot_age_now"); label != "snapshot_age_now" {
			return label, exact
		}
	case age < time.Hour:
		if tmpl := c.language.translate("i18n:snapshot_age_minutes"); strings.Contains(tmpl, "%d") {
			return fmt.Sprintf(tmpl, int(age/time.Minute)), exact
		}
	case age < 24*time.Hour:
		if tmpl := c.language.translate("i18n:snapshot_age_hours"); strings.Contains(tmpl, "%d") {
			return fmt.Sprintf(tmpl, int(age/time.Hour)), exact
		}
	case age < 7*24*time.Hour:
		if tmpl := c.language.translate("i18n:snapshot_age_days"); strings.Contains(tmpl, "%d") {
			return fmt.Sprintf(tmpl, int(age/(24*time.Hour))), exact
		}
	}
	if updatedAt.Year() == now.Year() {
		return updatedAt.Format("01-02 15:04"), exact
	}
	return exact, ""
}

// buildCloudFormOverlay maps account form state into typed view props.
func (c *cloudSettingsController) buildCloudFormOverlay(snapshot *cloudFormSnapshot, palette woxcomponent.ControlTheme, width, height float32) woxwidget.Widget {
	panelWidth := min(float32(408), max(float32(320), width-64))
	fields := make([]launcherview.CloudFormFieldProps, 0, len(snapshot.definitions))
	window := c.settings.settingsNativeWindow()
	for index, definition := range snapshot.definitions {
		focused := snapshot.active && snapshot.focused == index
		state := snapshot.editing
		if !focused {
			state = woxui.TextEditingState{Text: snapshot.values[definition.Value.Key]}
		}
		var controller *woxwidget.TextEditingController
		if index < len(snapshot.controllers) {
			controller = snapshot.controllers[index]
		}
		var focusNode *woxwidget.FocusNode
		if index < len(snapshot.focusNodes) {
			focusNode = snapshot.focusNodes[index]
		}
		field := launcherview.CloudFormFieldProps{
			ID:            fmt.Sprintf("cloud-form-field-%d", index),
			Kind:          definition.Type,
			Label:         c.language.translate(definition.Value.Label),
			State:         state,
			Focused:       focused,
			Autofocus:     focused,
			Protected:     definition.Type == "password",
			Window:        window,
			Controller:    controller,
			FocusNode:     focusNode,
			OnChanged:     func(value string) { c.setCloudFormText(index, value) },
			OnFocusChange: func(focused bool) { c.setCloudFormFieldFocused(index, focused) },
		}
		if definition.Type == "checkbox" {
			field.Checked = snapshot.values[definition.Value.Key] == "true"
			field.OnTap = func() {
				c.focusCloudFormField(index)
				c.changeCloudFormField(index, 1)
			}
		}
		fields = append(fields, field)
	}

	linkPrefix := ""
	linkSeparator := ""
	links := []launcherview.CloudFormLinkProps{}
	var fieldLink *launcherview.CloudFormLinkProps
	switch snapshot.kind {
	case "register":
		linkPrefix = c.language.translate("i18n:ui_cloud_sync_account_accept_prefix")
		linkSeparator = c.language.translate("i18n:ui_cloud_sync_account_accept_and")
		links = append(links,
			launcherview.CloudFormLinkProps{ID: "cloud-terms", Label: c.language.translate("i18n:ui_cloud_sync_account_terms"), Width: 112, OnTap: func() { c.openCloudLegalPage("/terms") }},
			launcherview.CloudFormLinkProps{ID: "cloud-privacy", Label: c.language.translate("i18n:ui_cloud_sync_account_privacy"), Width: 112, OnTap: func() { c.openCloudLegalPage("/privacy") }},
		)
	case "login":
		fieldLink = &launcherview.CloudFormLinkProps{ID: "cloud-forgot-password", Label: c.language.translate("i18n:ui_cloud_sync_account_reset_request"), Width: 96, OnTap: func() { c.openCloudAccountForm("reset-request") }}
	case "verify":
		links = append(links, launcherview.CloudFormLinkProps{ID: "cloud-resend-code", Label: c.language.translate("i18n:ui_cloud_sync_account_resend"), Width: 112, OnTap: c.resendCloudVerification})
	}

	feedback := c.language.translate(snapshot.notice)
	feedbackColor := palette.TextSecondary
	theme := palette
	if snapshot.error != "" {
		feedback = c.language.translate(snapshot.error)
		feedbackColor = theme.Error
	}
	submitLabel := c.language.translate("i18n:ui_cloud_sync_confirm")
	if snapshot.saving {
		submitLabel = c.language.translate("i18n:ui_cloud_sync_loading")
	}
	submitEnabled := !snapshot.saving
	if snapshot.kind == "register" && snapshot.values["AcceptedLegal"] != "true" {
		submitEnabled = false
	}
	description := strings.ReplaceAll(c.language.translate(cloudFormDescription(snapshot)), "{0}", snapshot.email)
	return launcherview.CloudFormOverlay(launcherview.CloudFormOverlayProps{
		Width:         width,
		Height:        height,
		PanelWidth:    panelWidth,
		Title:         c.language.translate(snapshot.title),
		Description:   description,
		Fields:        fields,
		LinkPrefix:    linkPrefix,
		LinkSeparator: linkSeparator,
		Links:         links,
		FieldLink:     fieldLink,
		Feedback:      feedback,
		FeedbackColor: feedbackColor,
		CancelLabel:   c.language.translate("i18n:ui_cloud_sync_cancel"),
		SubmitLabel:   submitLabel,
		SubmitEnabled: submitEnabled,
		Saving:        snapshot.saving,
		Theme:         theme,
		OnCancel:      c.closeCloudForm,
		OnSubmit:      c.submitCloudForm,
	})
}

func cloudFormDescription(snapshot *cloudFormSnapshot) string {
	switch snapshot.kind {
	case "login", "register":
		return ""
	case "verify":
		return "i18n:ui_cloud_sync_account_verify_message"
	case "reset-request":
		return "i18n:ui_cloud_sync_account_reset_request_description"
	case "reset-confirm":
		return "i18n:ui_cloud_sync_account_reset_confirm_description"
	case "change-password":
		return "i18n:ui_cloud_sync_account_change_password_description"
	case "redeem":
		return "i18n:ui_cloud_sync_redeem_code_description"
	case "bootstrap":
		if snapshot.hasRemoteKey || snapshot.hasRemoteData {
			return "i18n:ui_cloud_sync_bootstrap_restore_description"
		}
		return "i18n:ui_cloud_sync_bootstrap_start_description"
	default:
		return "Use your Wox account credentials to continue."
	}
}
