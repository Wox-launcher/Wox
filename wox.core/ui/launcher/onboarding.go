package launcher

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin/thirdparty/migrate"
	"wox/setting"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	"wox/ui/omarchytheme"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/keyboard"
	"wox/util/overlay/confettioverlay"
	macospermission "wox/util/overlay/macos_permission"
	"wox/util/permission"
)

const (
	onboardingWindowWidth  = float32(1040)
	onboardingWindowHeight = float32(800)
	onboardingGlassID      = "44a933d5-e6de-4c1f-8ee5-b2305c6abdf3"
)

// Progress and illustrations use a brighter accent; management controls use Settings colors.
var onboardingAccentColor = woxui.Color{R: 20, G: 184, B: 166, A: 255}

type onboardingStepSpec struct {
	id  launcherview.OnboardingStepID
	key string
}

// Keep the short card copy local to onboarding and resolve it in the active language at render time.
type onboardingRecommendation struct {
	ID             string
	Name           string
	DescriptionKey string
	Keyword        string
	Icon           woxImage
	IsInstalled    bool
}

// onboardingPluginState tracks the catalog and the single install operation shown during onboarding.
type onboardingPluginState struct {
	plugins     []onboardingRecommendation
	cancelLoad  context.CancelFunc
	operationID string
	error       string
}

// onboardingThemeState tracks the theme being applied from the onboarding catalog.
type onboardingThemeState struct {
	generation uint64
	catalog    []themeSettingsTheme
	loading    bool
	applying   bool
	error      string
	// defaultThemeSelected remembers that Omarchy Auto was already chosen for a
	// new install, so a later explicit pick of Wox Glass stays selected.
	defaultThemeSelected bool
}

// beginSessionLocked starts a fresh guide session on the first page.
func (c *onboardingController) beginSessionLocked(installations []migrate.Installation) {
	c.open = true
	c.reducedMotion = woxui.PrefersReducedMotion()
	c.finishing = false
	c.mainHotkeyPending = false
	c.mainHotkeyTried = false
	c.firstSearchDone = false
	c.confirmSkip = false
	c.step = 0
	c.setOnboardingChoice("")
	c.pageError = ""
	c.queryHotkey.cancelAvailability()
	c.queryHotkey = nil
	c.stopMainHotkeyRecoveryWatch()
	c.resetOnboardingPlugins()
	c.themes = onboardingThemeState{generation: c.themes.generation + 1}
	c.migration = newOnboardingMigrationState(installations)
}

// leaveLocked ends the guide session and reports whether it was open. Callers close the
// window and notify Core outside the UI lock.
func (c *onboardingController) leaveLocked() bool {
	wasOpen := c.open
	if wasOpen {
		c.releaseOnboardingMigrationSession()
		c.resetOnboardingPlugins()
		c.themes = onboardingThemeState{generation: c.themes.generation + 1}
		if ts := c.themeSettings(); ts != nil {
			ts.releaseDemoWallpaperLocked()
		}
	}
	c.open = false
	c.queryHotkey.cancelAvailability()
	c.queryHotkey = nil
	c.stopMainHotkeyRecoveryWatch()
	c.finishing = false
	c.mainHotkeyPending = false
	c.mainHotkeyTried = false
	c.firstSearchDone = false
	c.confirmSkip = false
	c.setOnboardingChoice("")
	return wasOpen
}

// present shows the welcome page before starting background work for later steps.
func (c *onboardingController) present() error {
	if err := c.notifyOnboardingViewChanged(true); err != nil {
		return err
	}
	onboardingView, err := c.ensureOnboardingWindow()
	if err != nil {
		return err
	}
	window := onboardingView.Window()
	if err := window.SetHideOnBlur(false); err != nil {
		return err
	}
	if err := window.SetTextInputState(woxui.TextInputState{}); err != nil {
		return err
	}
	if err := window.Center(woxui.Size{Width: onboardingWindowWidth, Height: onboardingWindowHeight}); err != nil {
		return err
	}
	if _, err := onboardingView.Show(); err != nil {
		return err
	}
	if err := c.runOnUI("preload onboarding catalogs", func() {
		c.refreshOnboardingPlugins(false)
		c.loadOnboardingThemes()
	}); err != nil {
		return err
	}
	util.Go(c.lifecycleCtx, "load onboarding glance catalog", c.loadGlanceCatalog)
	if runtime.GOOS == "darwin" {
		util.Go(c.lifecycleCtx, "load onboarding permission status", c.loadOnboardingPermissionStatus)
	}
	return window.Invalidate()
}

// finishOnboarding durably dismisses the guide and restores the launcher.
func (c *onboardingController) finishOnboarding() {
	c.completeOnboarding(true)
}

// skipOnboarding dismisses the guide from any step without playing the completion overlay.
func (c *onboardingController) skipOnboarding() {
	if c.confirmSkip || c.completionBlocked() {
		return
	}
	if c.migration.stagedMainHotkey != "" {
		c.setOnboardingChoice("")
		c.stopHotkeyRecording()
		c.stopMainHotkeyRecoveryWatch()
		c.confirmSkip = true
		c.invalidateOnboardingWindow()
		return
	}
	c.completeOnboarding(false)
}

func (c *onboardingController) completionBlocked() bool {
	return !c.open || c.finishing || c.migration.importing || c.mainHotkeyPending || (c.queryHotkey != nil && c.queryHotkey.saving)
}

// completeOnboarding invalidates outstanding checks before persisting the first-run flag.
func (c *onboardingController) completeOnboarding(celebrate bool) {
	if c.completionBlocked() {
		return
	}
	restoreShortcut := c.migration.stagedMainHotkey != ""
	c.confirmSkip = false
	c.finishing = true
	c.queryHotkey.cancelAvailability()
	c.stopMainHotkeyRecoveryWatch()
	c.invalidateOnboardingWindow()
	util.Go(c.lifecycleCtx, "finish onboarding", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := c.services.UpdateGeneralSetting(ctx, c.sessionID, "OnboardingFinished", "true")
		if err != nil {
			cancel()
			_ = c.runOnUI("show onboarding finish error", func() {
				c.finishing = false
				c.pageError = err.Error()
				c.invalidateOnboardingWindow()
			})
			return
		}
		cancel()
		var onboardingView *woxui.ManagedWindow
		_ = c.runOnUI("leave onboarding", func() {
			c.leaveLocked()
			c.stopHotkeyRecording()
			onboardingView = c.view
		})
		if err := c.notifyOnboardingViewChanged(false); err != nil {
			util.GetLogger().Warn(context.Background(), "notify Wox core after onboarding failed: "+diagnostic.ErrorKind(err))
		}
		if onboardingView != nil {
			// The retained widget tree still references the last frame's wallpaper.
			_ = onboardingView.Close()
		}
		// The migration page temporarily overlays the imported chord on the settings snapshot.
		if restoreShortcut {
			if err := c.reloadSettings(); err != nil {
				util.GetLogger().Warn(c.lifecycleCtx, "restore current shortcut after skipping onboarding: "+diagnostic.ErrorKind(err))
			}
		}
		if c.finishHelper != nil {
			defer c.finishHelper()
		}
		if err := c.handoff(); err != nil {
			util.GetLogger().Warn(context.Background(), "finish onboarding handoff: "+err.Error())
			return
		}
		if celebrate {
			// Only the guide's worker waits. The launcher is already interactive.
			if err := confettioverlay.ShowAndWait(c.lifecycleCtx); err != nil {
				util.GetLogger().Warn(c.lifecycleCtx, "show onboarding confetti: "+err.Error())
			}
		}
	})
}

// returnToLauncher always runs in the primary process.
func (c *onboardingController) returnToLauncher() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	show := fromCoreShowOptions(c.services.LauncherShowOptions(ctx, c.sessionID))
	// A tutorial query should never scope the first real search.
	show.LaunchMode = setting.LaunchModeFresh
	return c.showLauncher(show)
}

// tryOnboardingQuery presents real results in the primary launcher without running a result action.
func (c *onboardingController) tryOnboardingQuery(text string) {
	util.Go(c.lifecycleCtx, "prepare onboarding example", func() {
		_ = c.runOnUI("show onboarding example", func() {
			steps := c.onboardingSteps()
			if !c.open || c.finishing || c.confirmSkip || c.step < 0 || c.step >= len(steps) || steps[c.step].ID != launcherview.StepQueryConcept {
				return
			}
			c.pageError = ""
			if err := c.requestExample(text); err != nil {
				c.showPageError(err.Error())
			}
			c.invalidateOnboardingWindow()
		})
	})
}

// launchExample keeps launcher history and window placement in Core.
func (c *onboardingController) launchExample(text string) error {
	show := c.services.LauncherShowOptions(c.lifecycleCtx, c.sessionID)
	show.LaunchMode = setting.LaunchModeContinue
	show.SelectAll = false
	return c.openQuery(contract.OpenInstanceOptions{
		Query: common.PlainQuery{QueryType: "input", QueryText: text}, Show: show,
	})
}

// noteLauncherShownOnUI records when the user tries the configured hotkey from the onboarding guide.
func (c *onboardingController) noteLauncherShownOnUI(showSource common.ShowSource, queryText string) {
	if !c.open {
		return
	}
	steps := c.onboardingSteps()
	if c.step < 0 || c.step >= len(steps) {
		return
	}
	switch steps[c.step].ID {
	case launcherview.StepMainHotkey:
		if showSource != common.ShowSourceMainHotkey || c.mainHotkeyPending {
			return
		}
		data := c.generalSettings().Data()
		if data.MainHotkeyRegistrationFailed || (c.mainHotkeyTried && !data.MainHotkeyDeliveryPending) {
			return
		}
		c.mainHotkeyTried = true
		if data.MainHotkeyDeliveryPending {
			c.generalSettings().Update(func(data *settingsData) { data.MainHotkeyDeliveryPending = false })
		}
		c.invalidateOnboardingWindow()
	case launcherview.StepQueryHotkeys:
		if s := c.queryHotkey; s != nil && showSource == common.ShowSourceQueryHotkey {
			for i, example := range s.examples {
				if example.savedHotkey != "" && example.matches(queryText) {
					s.preview = i
					s.examples[i].tried = true
					c.invalidateOnboardingWindow()
					break
				}
			}
		}
	}
}

// noteSearchResults only acknowledges the exercise once a real calculator result is visible.
func (c *onboardingController) noteSearchResults(text string, results []queryResult) {
	if tutorialCalculation(text, results) {
		c.acknowledgeCalculation()
	}
}

// acknowledgeCalculation is shared by the in-process and remote tutorial.
func (c *onboardingController) acknowledgeCalculation() {
	if !c.mainHotkeyTried || c.firstSearchDone {
		return
	}
	steps := c.onboardingSteps()
	if c.step < 0 || c.step >= len(steps) || steps[c.step].ID != launcherview.StepMainHotkey {
		return
	}
	c.firstSearchDone = true
	c.invalidateOnboardingWindow()
}

// refocusIfOpen returns keyboard focus to the onboarding guide after the user dismisses the launcher with Escape.
func (c *onboardingController) refocusIfOpen() {
	var onboardingView *woxui.ManagedWindow
	if c.runOnUI != nil {
		_ = c.runOnUI("resolve visible onboarding window", func() {
			onboardingView = c.visibleWindow()
		})
	} else {
		onboardingView = c.visibleWindow()
	}
	if onboardingView != nil {
		_, _ = onboardingView.Show()
	}
}

func (c *onboardingController) buildOnboarding(frame woxui.FrameInfo) woxwidget.Widget {
	snapshot := c.settingsSnapshot()
	snapshot.palette.DensityScale = c.appearance.densityMetrics.normalized().scale
	steps := c.onboardingSteps()
	active := min(max(0, c.step), len(steps)-1)
	step := steps[active]
	labels := c.onboardingLabels()
	labels["title"] = c.language.translate("i18n:onboarding_title")
	labels["subtitle"] = c.language.translate("i18n:onboarding_subtitle")
	labels["back"] = c.language.translate("i18n:onboarding_back")
	labels["next"] = c.language.translate("i18n:onboarding_next")
	labels["finish"] = c.language.translate("i18n:onboarding_finish")
	labels["skipOnboarding"] = c.language.translate("i18n:onboarding_skip")
	labels["cancel"] = c.language.translate("i18n:ui_cancel")
	labels["skip.title"] = c.language.translate("i18n:onboarding_skip_pending_title")
	labels["skip.message"] = strings.ReplaceAll(c.language.translate("i18n:onboarding_skip_pending_body"), "{hotkey}", c.migration.stagedMainHotkey)
	labels["language"] = c.language.translate("i18n:ui_lang")
	labels["permission.authorize"] = c.language.translate("i18n:onboarding_permission_authorize")
	labels["permission.checking"] = c.language.translate("i18n:onboarding_permission_checking")
	labels["glance.enable"] = c.language.translate("i18n:onboarding_glance_enable")
	labels["glance.enable.body"] = c.language.translate("i18n:onboarding_glance_enable_tips")
	labels["glance.primary"] = c.language.translate("i18n:ui_glance_primary")
	labels["hotkey.available"] = c.language.translate("i18n:onboarding_hotkey_available")
	labels["hotkey.try"] = c.language.translate("i18n:onboarding_hotkey_try")
	labels["hotkey.tried"] = c.language.translate("i18n:onboarding_hotkey_tried")
	labels["hotkey.change"] = c.language.translate("i18n:onboarding_hotkey_change")
	labels["hotkey.exercise"] = c.language.translate("i18n:onboarding_hotkey_exercise")
	labels["queryHotkeys.tried"] = c.language.translate("i18n:onboarding_query_hotkeys_tried")
	labels["queryHotkeys.change"] = c.language.translate("i18n:onboarding_query_hotkeys_change")
	if c.pageError != "" {
		labels[string(step.ID)+".body"] = c.pageError
	}
	if step.ID == launcherview.StepMigrate && c.migration.choosing && len(c.migration.installations) > 1 {
		labels["migrate.body"] = labels["migrate.choose"]
	}

	choices := c.onboardingChoices(snapshot, c.choice, frame.Scale)
	choiceValue := ""
	if c.choice == "language" {
		choiceValue = snapshot.general.Data.LangCode
	}
	language := snapshot.general.Data.LangCode
	for _, choice := range snapshot.general.Languages {
		if choice.value == language {
			language = choice.label
			break
		}
	}
	glanceLabel := c.language.translate("i18n:onboarding_glance_sample_time")
	glanceValue := c.language.translate("i18n:onboarding_glance_sample_value")
	var glanceIcon *woxui.Image
	currentGlance := snapshot.general.Data.PrimaryGlance
	if c.choice == "glance" {
		choiceValue = glanceRefJSON(currentGlance)
	}
	for _, item := range snapshot.appearance.GlanceCatalog {
		if item.Ref == currentGlance {
			glanceLabel = firstNonEmpty(item.Name, item.Ref.GlanceID)
			source := item.Icon
			if item.Preview != nil {
				glanceValue = firstNonEmpty(item.Preview.Text, glanceValue)
				if item.Preview.Icon.ImageData != "" {
					source = item.Preview.Icon
				}
			}
			glanceIcon = c.imageForTint(source, &snapshot.palette.Text, physicalImageSize(int(launcherview.GlanceIconSize), frame.Scale))
			break
		}
	}
	permissions := []launcherview.OnboardingPermission{
		{
			ID: "accessibility", Title: c.language.translate("i18n:onboarding_permission_accessibility_title"),
			Description: c.language.translate("i18n:onboarding_permission_accessibility_body"), Ready: c.permissionStatus.Accessibility == "granted",
		},
		{
			ID: "fullDiskAccess", Title: c.language.translate("i18n:onboarding_permission_disk_title"),
			Description: c.language.translate("i18n:onboarding_permission_disk_body"), Ready: c.permissionStatus.FullDiskAccess == "granted",
		},
	}
	var mainHotkeyLabels, selectionHotkeyLabels []string
	hotkeyStatus := labels["hotkey.available"]
	hotkeyError := snapshot.general.Data.MainHotkeyRegistrationFailed
	hotkeyBlocked := hotkeyError
	hotkeyRecording := false
	if snapshot.hotkey.Form != nil {
		mainHotkey := snapshot.hotkey.Form.values["MainHotkey"]
		presentation := c.hotkeyRecordingFieldStatus("hotkey-settings", 0)
		if presentation.Active {
			mainHotkey = presentation.Value
			hotkeyStatus = presentation.Status
			hotkeyError = presentation.Error
			hotkeyBlocked = presentation.Error || (snapshot.general.Data.MainHotkeyRegistrationFailed && presentation.Value == snapshot.general.Data.MainHotkey)
			hotkeyRecording = true
		} else if hotkeyError {
			registrationError := snapshot.general.Data.MainHotkeyRegistrationError
			switch registrationError {
			case "", "i18n:ui_hotkey_registration_failed":
				registrationError = "i18n:onboarding_hotkey_registration_failed"
			case "i18n:ui_hotkey_conflict_system":
				registrationError = "i18n:onboarding_migrate_hotkey_next"
			}
			hotkeyStatus = c.language.translate(registrationError)
		}
		mainHotkeyLabels = formatHotkeyLabels(mainHotkey)
		selectionHotkeyLabels = formatHotkeyLabels(snapshot.hotkey.Form.values["SelectionHotkey"])
	}
	if step.ID == launcherview.StepMainHotkey && !hotkeyRecording && !hotkeyError {
		if c.firstSearchDone {
			hotkeyStatus = c.language.translate("i18n:onboarding_search_done")
		} else if c.mainHotkeyTried && !snapshot.general.Data.MainHotkeyDeliveryPending && labels["hotkey.tried"] != "" {
			hotkeyStatus = labels["hotkey.tried"]
		} else if len(mainHotkeyLabels) > 0 && labels["hotkey.try"] != "" {
			hotkeyStatus = strings.ReplaceAll(labels["hotkey.try"], "{hotkey}", strings.Join(mainHotkeyLabels, " + "))
		}
	}
	// Shared Carbon listeners can register even when another app receives every press.
	nextDisabled := step.ID == launcherview.StepMainHotkey && (hotkeyBlocked || snapshot.general.Data.MainHotkeyDeliveryPending)
	var clipboardTextIcon *woxui.Image
	var queryHotkeys []launcherview.OnboardingQueryHotkey
	if s := c.queryHotkey; s != nil && (step.ID == launcherview.StepQueryHotkeys || step.ID == launcherview.StepFinish) {
		for i, example := range s.examples {
			item := launcherview.OnboardingQueryHotkey{
				Kind: example.kind, Name: labels["queryHotkeys."+string(example.kind)], Query: strings.TrimSpace(example.query),
				Keys: formatHotkeyLabels(s.form.values[example.query]), Enabled: example.savedHotkey != "", Preview: i == s.preview,
				Busy: s.saving || s.cancelCheck != nil, Checking: i == s.pending && s.cancelCheck != nil,
			}
			if step.ID == launcherview.StepQueryHotkeys {
				if item.Kind == launcherview.OnboardingClipboard && item.Preview {
					clipboardTextIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.ActionText)), physicalImageSize(28, frame.Scale), glassPreviewTheme().Background)
				}
				item.Icon = c.imageForSurface(fromCoreImage(icons.Get(example.icon)), physicalImageSize(int(snapshot.palette.Scaled(34)), frame.Scale), snapshot.palette.Background)
				if rec := c.hotkeyRecordingFieldStatus("onboarding-query-hotkey", i); rec.Active {
					item.Recording = true
					item.Keys = formatHotkeyLabels(rec.Value)
					item.Status, item.Error = rec.Status, rec.Error
				} else if item.Busy && i == s.pending {
					item.Status = labels["queryHotkeys.checking"]
				} else if item.Preview && s.error != "" {
					item.Status, item.Error = s.error, true
				} else if item.Preview && !item.Busy && example.tried {
					item.Status = labels["queryHotkeys.tried"]
				}
				nextDisabled = nextDisabled || item.Busy || item.Recording
			}
			queryHotkeys = append(queryHotkeys, item)
		}
	}
	pluginIconSize := physicalImageSize(int(snapshot.palette.Scaled(launcherview.OnboardingPluginIconSize)), frame.Scale)
	plugins := make([]launcherview.OnboardingPlugin, len(c.plugins.plugins))
	for index, plugin := range c.plugins.plugins {
		plugins[index] = launcherview.OnboardingPlugin{
			ID: plugin.ID, Name: plugin.Name, Description: c.language.translate(plugin.DescriptionKey), Keyword: plugin.Keyword,
			Icon: c.imageForSurface(plugin.Icon, pluginIconSize, snapshot.palette.Background), Installed: plugin.IsInstalled,
			Installing: c.plugins.operationID == plugin.ID,
			Disabled:   c.plugins.operationID != "",
		}
	}
	themes := onboardingThemeItems(c.themes.catalog, snapshot.general.Data.ThemeID)
	previewTexts := []string{
		c.language.translate("i18n:ui_theme_preview_text_1"),
		c.language.translate("i18n:ui_theme_preview_text_2"),
		c.language.translate("i18n:ui_theme_preview_text_3"),
	}
	previewSubtitles := []string{
		strings.ReplaceAll(c.language.translate("i18n:ui_theme_preview_subtitle"), "{index}", "1"),
		strings.ReplaceAll(c.language.translate("i18n:ui_theme_preview_subtitle"), "{index}", "2"),
		strings.ReplaceAll(c.language.translate("i18n:ui_theme_preview_subtitle"), "{index}", "3"),
	}
	if step.ID == launcherview.StepTheme {
		nextDisabled = c.themes.loading || len(themes) == 0
	}
	migrationSources, migrationCategories := c.onboardingMigrationView(frame.Scale, snapshot.palette.Background, labels)
	nextLabel := ""
	skipLabel := ""
	var onSkip func()
	if step.ID == launcherview.StepPermissions {
		for _, permission := range permissions {
			if !permission.Ready {
				nextLabel = c.language.translate("i18n:onboarding_permission_later")
				break
			}
		}
	}
	if step.ID == launcherview.StepMigrate {
		if c.migration.importing || (c.migration.loading && !c.migration.loaded && !c.migration.choosing) {
			nextDisabled = true
		}
		if !c.migration.done && (c.onboardingMigrationCanImport() || c.migration.importing) {
			nextLabel = labels["migrate.import"]
			if c.migration.importing {
				nextLabel = fmt.Sprintf("%s %d/%d", labels["migrate.importing"], c.migration.completed, c.migration.total)
			}
			if !c.migration.importing {
				skipLabel = labels["migrate.skip"]
				onSkip = func() { c.selectOnboardingStep(active + 1) }
			}
		} else if !c.migration.done {
			nextLabel = labels["migrate.skip"]
		}
	}
	if step.ID == launcherview.StepMainHotkey && c.mainHotkeyPending {
		hotkeyStatus = labels["queryHotkeys.checking"]
	}
	if c.finishing || c.mainHotkeyPending {
		nextDisabled = true
	}
	var welcomeAppIcon, calculatorIcon, pluginInstallIcon *woxui.Image
	switch step.ID {
	case launcherview.StepPlugins:
		pluginInstallIcon = c.imageForTint(settingControlIconSource("add"), &snapshot.palette.ControlText, physicalImageSize(int(snapshot.palette.Scaled(launcherview.OnboardingInstallIconSize)), frame.Scale))
	case launcherview.StepWelcome:
		welcomeAppIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.BrandChrome)), physicalImageSize(28, frame.Scale), glassPreviewTheme().Background)
	case launcherview.StepMainHotkey:
		calculatorIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.PluginCalculator)), physicalImageSize(28, frame.Scale), glassPreviewTheme().Background)
	}
	return launcherview.OnboardingView(launcherview.OnboardingProps{
		Width: frame.Size.Width, Height: frame.Size.Height, AppIcon: c.imageFor(appIconImageSource),
		WelcomeAppIcon: welcomeAppIcon, CalculatorIcon: calculatorIcon,
		Wallpaper: snapshot.theme.ThemeWallpaperImage, WallpaperBlurred: snapshot.theme.ThemeWallpaperBlurred,
		Steps: steps, ActiveStep: active, ReducedMotion: c.reducedMotion, Labels: labels, Language: language,
		GlanceEnabled: snapshot.general.Data.EnableGlance, GlanceLabel: glanceLabel, GlanceValue: glanceValue, GlanceIcon: glanceIcon,
		MainHotkeyLabels: mainHotkeyLabels, SelectHotkeyLabels: selectionHotkeyLabels,
		HotkeyStatus: hotkeyStatus, HotkeyError: hotkeyError, HotkeyRecording: hotkeyRecording, MainHotkeyTried: c.mainHotkeyTried, FirstSearchDone: c.firstSearchDone,
		QueryHotkeys: queryHotkeys, ClipboardTextIcon: clipboardTextIcon,
		Plugins: plugins, PluginInstallIcon: pluginInstallIcon, PluginsLoading: c.plugins.cancelLoad != nil, PluginsError: c.plugins.error,
		Themes: themes, ThemesLoading: c.themes.loading, ThemesApplying: c.themes.applying, ThemesError: c.themes.error,
		MigrationChoosing: c.migration.choosing, MigrationSources: migrationSources, MigrationCategories: migrationCategories,
		MigrationLoading: c.migration.loading, MigrationImporting: c.migration.importing, MigrationDone: c.migration.done,
		MigrationActiveID: c.migration.activeID, MigrationError: c.migrationExportMessage(c.migration.error),
		MigrationUnlock:     c.migrationNeedsUnlock() && !c.migration.choosing,
		MigrationExportPath: c.migration.exportPath, MigrationPassphrase: c.migrationPassphraseController(),
		ThemePreviewTitle: c.language.translate("i18n:ui_theme_preview_title"), ThemePreviewTexts: previewTexts,
		ThemePreviewSubs: previewSubtitles, ThemePreviewOpen: c.language.translate("i18n:ui_theme_preview_open"),
		ThemePreviewMore: c.language.translate("i18n:toolbar_more_actions"),
		Permissions:      permissions, PermissionLoading: c.permissionLoading,
		ChoiceKind: c.choice, ChoiceValue: choiceValue, ChoiceAnchor: c.choiceAnchor, Choices: choices,
		Window: c.onboardingNativeWindow(), Theme: snapshot.palette, PreviewTheme: glassPreviewTheme(),
		OnDrag: func() {
			if window := c.onboardingNativeWindow(); window != nil {
				_ = window.StartDragging()
			}
		},
		NextDisabled: nextDisabled, NextLabel: nextLabel, SkipLabel: skipLabel, OnSkip: onSkip,
		SkipOnboardingDisabled: c.completionBlocked(),
		ConfirmSkip:            c.confirmSkip,
		OnCancelSkip:           func() { c.confirmSkip = false; c.syncMainHotkeyRecoveryWatch(false); c.invalidateOnboardingWindow() },
		OnConfirmSkip:          func() { c.completeOnboarding(false) },
		OnStep:                 c.selectOnboardingStep, OnBack: func() { c.selectOnboardingStep(active - 1) }, OnNext: func() {
			if step.ID == launcherview.StepMigrate && !c.migration.done && c.onboardingMigrationCanImport() {
				c.importOnboardingMigration()
				return
			}
			c.selectOnboardingStep(active + 1)
		},
		OnFinish: c.finishOnboarding, OnSkipOnboarding: c.skipOnboarding, OnToggleGlance: c.setOnboardingGlanceEnabled,
		OnRecordHotkey: func() {
			if !c.mainHotkeyPending && !c.finishing {
				c.focusOnboardingHotkey(0)
				c.recordHotkeySettingsField(0)
			}
		},
		OnPreviewQueryHotkey:    c.previewOnboardingQueryHotkey,
		OnRecordQueryHotkey:     c.recordOnboardingQueryHotkey,
		OnToggleQueryHotkey:     c.toggleOnboardingQueryHotkey,
		OnInstallPlugin:         c.installOnboardingPlugin,
		OnSelectTheme:           c.selectOnboardingTheme,
		OnChooseMigration:       c.chooseOnboardingMigration,
		OnToggleMigrationItem:   c.toggleOnboardingMigrationItem,
		OnPickMigrationFile:     c.pickOnboardingMigrationFile,
		OnUnlockMigration:       c.unlockOnboardingMigration,
		OnToggleMigrationOption: c.toggleOnboardingMigrationOption,
		OnOpenChoice:            c.openOnboardingChoice, OnSelectChoice: c.selectOnboardingChoice, OnPermission: c.openOnboardingPermission,
		OnTryQuery: c.tryOnboardingQuery,
	})
}

func (c *onboardingController) onboardingSteps() []launcherview.OnboardingStep {
	// Recording the main hotkey needs Accessibility. On macOS that permission
	// step comes first, otherwise a denied recording disables Continue.
	specs := []onboardingStepSpec{{launcherview.StepWelcome, "onboarding_welcome_title"}}
	if runtime.GOOS == "darwin" {
		specs = append(specs, onboardingStepSpec{launcherview.StepPermissions, "onboarding_permissions_title"})
	}
	if len(c.migration.installations) > 0 {
		specs = append(specs, onboardingStepSpec{launcherview.StepMigrate, "onboarding_migrate_title"})
	}
	specs = append(specs,
		onboardingStepSpec{launcherview.StepMainHotkey, "onboarding_main_hotkey_title"},
		onboardingStepSpec{launcherview.StepQueryConcept, "onboarding_query_concept_page_title"},
		onboardingStepSpec{launcherview.StepQueryHotkeys, "onboarding_query_hotkeys_title"},
	)
	// Keep Glance available without offering to replace an imported theme.
	if c.migration.themeImported {
		specs = append(specs, onboardingStepSpec{launcherview.StepGlance, "onboarding_glance_title"})
	} else {
		specs = append(specs, onboardingStepSpec{launcherview.StepTheme, "onboarding_theme_install_title"})
	}
	specs = append(specs,
		onboardingStepSpec{launcherview.StepPlugins, "onboarding_wpm_install_title"},
		onboardingStepSpec{launcherview.StepFinish, "onboarding_finish_title"},
	)
	steps := make([]launcherview.OnboardingStep, len(specs))
	for index, spec := range specs {
		steps[index] = launcherview.OnboardingStep{ID: spec.id, Title: c.language.translate("i18n:" + spec.key), Accent: onboardingAccentColor}
	}
	return steps
}

func (c *onboardingController) onboardingLabels() map[string]string {
	labels := map[string]string{
		"migrate.pending":                    c.language.translate("i18n:onboarding_migrate_status_pending"),
		"welcome.body":                       c.language.translate("i18n:onboarding_welcome_description"),
		"welcome.app":                        c.language.translate("i18n:plugin_websearch_browser_google_chrome"),
		"welcome.appType":                    c.language.translate("i18n:ui_theme_preview_application"),
		"hotkey.copy":                        c.language.translate("i18n:plugin_calculator_copy_result_with_thousands_separator"),
		"welcome.hint":                       c.language.translate("i18n:onboarding_welcome_hint"),
		"permissions.body":                   c.language.translate("i18n:onboarding_permissions_description"),
		"mainHotkey.body":                    c.language.translate("i18n:onboarding_main_hotkey_description"),
		"queryConcept.body":                  c.language.translate("i18n:onboarding_query_concept_description"),
		"queryConcept.trigger":               c.language.translate("i18n:onboarding_query_concept_trigger_keyword"),
		"queryConcept.command":               c.language.translate("i18n:onboarding_query_concept_command"),
		"queryConcept.search":                c.language.translate("i18n:onboarding_query_concept_search_term"),
		"queryConcept.optional":              c.language.translate("i18n:onboarding_query_concept_optional"),
		"queryConcept.example.global.title":  c.language.translate("i18n:onboarding_query_concept_example_global_title"),
		"queryConcept.example.global.desc":   c.language.translate("i18n:onboarding_query_concept_example_global_desc"),
		"queryConcept.example.trigger.title": c.language.translate("i18n:onboarding_query_concept_example_trigger_title"),
		"queryConcept.example.trigger.desc":  c.language.translate("i18n:onboarding_query_concept_example_trigger_desc"),
		"queryConcept.example.command.title": c.language.translate("i18n:onboarding_query_concept_example_command_title"),
		"queryConcept.example.command.desc":  c.language.translate("i18n:onboarding_query_concept_example_command_desc"),
		"queryConcept.try":                   c.language.translate("i18n:onboarding_query_concept_try"),
		"selectionHotkey.body":               c.language.translate("i18n:onboarding_selection_hotkey_description"),
		"glance.body":                        c.language.translate("i18n:onboarding_glance_description"),
		"queryHotkeys.body":                  c.language.translate("i18n:onboarding_query_hotkeys_body"),
		"queryHotkeys.checking":              c.language.translate("i18n:onboarding_query_hotkeys_checking"),
		"queryHotkeys.today":                 c.language.translate("i18n:plugin_clipboard_group_today"),
		"queryHotkeys.notInstalled":          c.language.translate("i18n:plugin_wpm_refinement_status_not_installed"),
		"queryHotkeys.uninstall":             c.language.translate("i18n:plugin_wpm_uninstall"),
		"queryHotkeys.emoji":                 c.language.translate("i18n:onboarding_query_hotkeys_emoji"),
		"queryHotkeys.plugins":               c.language.translate("i18n:onboarding_query_hotkeys_plugins"),
		"queryHotkeys.travel":                c.language.translate("i18n:onboarding_query_hotkeys_travel"),
		"queryHotkeys.awake":                 c.language.translate("i18n:onboarding_query_hotkeys_awake"),
		"queryHotkeys.ai":                    c.language.translate("i18n:plugin_emoji_ai_group"),
		"queryHotkeys.paste":                 c.language.translate("i18n:onboarding_migrate_value_emoji_paste"),
		"queryHotkeys.clipboard":             c.language.translate("i18n:onboarding_query_hotkeys_clipboard"),
		"plugins.loading":                    c.language.translate("i18n:onboarding_plugins_loading"),
		"plugins.install":                    c.language.translate("i18n:ui_plugin_install"),
		"plugins.installing":                 c.language.translate("i18n:ui_plugin_installing"),
		"plugins.installed":                  c.language.translate("i18n:onboarding_plugin_installed"),
		"plugins.more":                       c.language.translate("i18n:onboarding_plugins_more"),
		"theme.loading":                      c.language.translate("i18n:onboarding_theme_loading"),
		"queryAliases.body":                  c.language.translate("i18n:onboarding_query_shortcuts_body"),
		"queryAliases.title":                 c.language.translate("i18n:ui_query_shortcuts"),
		"trayQueries.body":                   c.language.translate("i18n:onboarding_tray_queries_body"),
		"wpmInstall.body":                    c.language.translate("i18n:onboarding_wpm_install_body"),
		"themeInstall.body":                  c.language.translate("i18n:onboarding_theme_install_body"),
		"migrate.body":                       c.language.translate("i18n:onboarding_migrate_body"),
		"migrate.choose":                     c.language.translate("i18n:onboarding_migrate_choose_body"),
		"migrate.import":                     c.language.translate("i18n:onboarding_migrate_import"),
		"migrate.importing":                  c.language.translate("i18n:onboarding_migrate_importing"),
		"migrate.skip":                       c.language.translate("i18n:onboarding_migrate_skip"),
		"migrate.empty":                      c.language.translate("i18n:onboarding_migrate_empty"),
		"migrate.loading":                    c.language.translate("i18n:onboarding_migrate_loading"),
		"migrate.imported":                   c.language.translate("i18n:onboarding_migrate_status_imported"),
		"migrate.unsupported":                c.language.translate("i18n:onboarding_migrate_status_unsupported"),
		"migrate.copying":                    c.language.translate("i18n:onboarding_migrate_status_importing"),
		"migrate.copied":                     c.language.translate("i18n:onboarding_migrate_status_done"),
		"migrate.failed":                     c.language.translate("i18n:onboarding_migrate_status_failed"),
		"migrate.conflict":                   c.language.translate("i18n:onboarding_migrate_status_conflict"),
		"migrate.cancelled":                  c.language.translate("i18n:onboarding_migrate_status_cancelled"),
		"migrate.help":                       c.language.translate("i18n:onboarding_migrate_raycast_help"),
		"migrate.file":                       c.language.translate("i18n:onboarding_migrate_raycast_file"),
		"migrate.passphrase":                 c.language.translate("i18n:onboarding_migrate_raycast_passphrase"),
		"migrate.continue":                   c.language.translate("i18n:onboarding_migrate_raycast_continue"),
		"migrate.unlocking":                  c.language.translate("i18n:onboarding_migrate_raycast_unlocking"),
		"migrate.python":                     c.language.translate("i18n:onboarding_migrate_python"),
		"finish.body":                        c.language.translate("i18n:onboarding_finish_card_body"),
		"finish.hotkey":                      c.language.translate("i18n:onboarding_finish_summary_hotkey"),
		"finish.glance":                      c.language.translate("i18n:onboarding_finish_summary_glance"),
		"finish.plugins":                     c.language.translate("i18n:onboarding_finish_summary_plugins"),
		"finish.hint":                        c.language.translate("i18n:onboarding_finish_summary_hint"),
		"welcome.query":                      "store install everything",
		"permissions.query":                  "permissions",
		"mainHotkey.query":                   "apps",
		"selectionHotkey.query":              "Roadmap.md",
		"glance.query":                       "wox",

		"trayQueries.query":             "weather",
		"wpmInstall.query":              "store install",
		"themeInstall.query":            "theme",
		"finish.query":                  "setting",
		"preview.more":                  c.language.translate("i18n:onboarding_action_panel_title"),
		"demo.concept.title":            c.language.translate("i18n:onboarding_query_concept_title"),
		"demo.concept.trigger":          c.language.translate("i18n:onboarding_query_concept_trigger_keyword"),
		"demo.concept.command":          c.language.translate("i18n:onboarding_query_concept_command"),
		"demo.concept.search":           c.language.translate("i18n:onboarding_query_concept_search_term"),
		"demo.concept.optional":         c.language.translate("i18n:onboarding_query_concept_optional"),
		"demo.concept.result1.subtitle": c.language.translate("i18n:onboarding_query_concept_result1_subtitle"),
		"demo.concept.result2.subtitle": c.language.translate("i18n:onboarding_query_concept_result2_subtitle"),
		"demo.concept.result3.subtitle": c.language.translate("i18n:onboarding_query_concept_result3_subtitle"),
		"demo.install":                  c.language.translate("i18n:plugin_wpm_install"),
		"demo.installing":               c.language.translate("i18n:plugin_wpm_installing"),
		"demo.installed":                c.language.translate("i18n:plugin_wpm_start_using"),
		"demo.apply":                    c.language.translate("i18n:ui_setting_theme_apply"),
		"demo.actions":                  c.language.translate("i18n:onboarding_action_panel_title"),
		"demo.action.header":            c.language.translate("i18n:ui_actions"),
		"demo.action.search":            c.language.translate("i18n:ui_action_panel_search"),
		"demo.action.select":            c.language.translate("i18n:ui_select"),
		"demo.action.close":             c.language.translate("i18n:ui_close"),
		"demo.action.copy":              c.language.translate("i18n:onboarding_action_panel_copy"),
		"demo.action.more":              c.language.translate("i18n:onboarding_action_panel_more"),
		"demo.selection.preview":        c.language.translate("i18n:selection_preview"),
		"demo.selection.copy_path":      c.language.translate("i18n:selection_copy_path"),
		"demo.selection.open_folder":    c.language.translate("i18n:selection_open_containing_folder"),
		"demo.glance.provider":          c.language.translate("i18n:onboarding_glance_sample_provider"),
		"demo.glance.value":             c.language.translate("i18n:onboarding_glance_sample_time"),
		"demo.permission.ready":         c.language.translate("i18n:onboarding_permission_ready"),
		"demo.finish.title":             c.language.translate("i18n:onboarding_finish_card_title"),
		"demo.finish.badge":             c.language.translate("i18n:onboarding_finish_badge"),
		"demo.finish.settings":          c.language.translate("i18n:plugin_sys_open_wox_settings"),
		"demo.finish.system_settings":   c.language.translate("i18n:plugin_sys_open_system_settings"),
	}
	for _, step := range []string{"welcome", "permissions", "mainHotkey", "queryConcept", "selectionHotkey", "glance", "queryHotkeys", "trayQueries", "wpmInstall", "themeInstall", "migrate", "finish"} {
		labels[step+".preview"] = labels[step+".body"]
	}
	return labels
}

func (c *onboardingController) selectOnboardingStep(index int) {
	steps := c.onboardingSteps()
	if index < 0 || index >= len(steps) || c.confirmSkip || c.finishing || c.mainHotkeyPending || (c.queryHotkey != nil && c.queryHotkey.saving) {
		return
	}
	// A progress-dot jump must not bypass review of a staged shortcut.
	if c.migration.stagedMainHotkey != "" && index > c.step {
		for i := c.step + 1; i < index; i++ {
			if steps[i].ID == launcherview.StepMainHotkey {
				index = i
				break
			}
		}
	}
	if c.step >= 0 && c.step < len(steps) && steps[c.step].ID == launcherview.StepMigrate && index != c.step {
		if c.migration.importing {
			return
		}
		if index == c.step-1 && c.retreatOnboardingMigration() {
			return
		}
		c.releaseOnboardingMigrationSession()
	}
	if index > c.step && steps[c.step].ID == launcherview.StepMainHotkey {
		data := c.generalSettings().Data()
		presentation := c.hotkeyRecordingFieldStatus("hotkey-settings", 0)
		if data.MainHotkeyDeliveryPending || (presentation.Active && presentation.Error) || (data.MainHotkeyRegistrationFailed && (!presentation.Active || presentation.Value == data.MainHotkey)) {
			return
		}
	}
	if index > c.step && steps[c.step].ID == launcherview.StepQueryHotkeys && (c.queryHotkey == nil || c.queryHotkey.cancelCheck != nil) {
		return
	}
	if index != c.step {
		c.queryHotkey.cancelAvailability()
		c.stopHotkeyRecording()
	}
	c.step = index
	c.setOnboardingChoice("")
	if form := c.hotkeySettings().Form(); form != nil {
		form.active = true
		if steps[index].ID == launcherview.StepMainHotkey {
			setFormFieldsFocusLocked(form, 0)
		} else if steps[index].ID == "selectionHotkey" && len(form.definitions) > 1 {
			setFormFieldsFocusLocked(form, 1)
		}
	}
	switch steps[index].ID {
	case launcherview.StepMainHotkey:
		c.applyStagedMigrationHotkey()
	case launcherview.StepPermissions:
		util.Go(c.lifecycleCtx, "refresh onboarding permission status", c.loadOnboardingPermissionStatus)
	case launcherview.StepQueryHotkeys:
		c.prepareOnboardingQueryHotkey()
	case launcherview.StepPlugins:
		c.loadOnboardingPlugins()
	case launcherview.StepTheme:
		c.loadOnboardingThemes()
	case launcherview.StepMigrate:
		c.prepareOnboardingMigration()
	}
	c.syncMainHotkeyRecoveryWatch(steps[index].ID == launcherview.StepMainHotkey)
	c.invalidateOnboardingWindow()
}

// onboardingPluginCards defines platform availability, presentation order and localized copy.
func onboardingPluginCards(goos string) []onboardingRecommendation {
	cards := []onboardingRecommendation{
		{ID: launcherview.OnboardingAwakeID, DescriptionKey: "i18n:onboarding_plugin_awake_description"},
	}
	if goos == "windows" {
		cards = append(cards, onboardingRecommendation{ID: "6987b7b1-89da-41ef-bab3-d1ba2e3daba0", DescriptionKey: "i18n:onboarding_plugin_everything_description"})
	}
	return append(cards,
		onboardingRecommendation{ID: "0057ebd4-1a85-4653-8bfa-d51557c0c7a1", DescriptionKey: "i18n:onboarding_plugin_unsplash_description"},
		onboardingRecommendation{ID: "8b8a1b35-3d9e-4d7d-9f2e-3b1d0b7f9e10", DescriptionKey: "i18n:onboarding_plugin_ip_description"},
	)
}

// Only show recommendations present in the current catalog or installed locally.
func onboardingRecommendedPlugins(plugins []contract.OnboardingPlugin, cards []onboardingRecommendation) []onboardingRecommendation {
	result := make([]onboardingRecommendation, 0, len(cards))
	for _, card := range cards {
		for _, item := range plugins {
			if item.ID != card.ID {
				continue
			}
			card.Name = item.Name
			card.Icon = fromCoreImage(item.Icon)
			card.Keyword = primaryPluginTriggerKeyword(item.TriggerKeywords)
			card.IsInstalled = item.IsInstalled
			result = append(result, card)
			break
		}
	}
	return result
}

// Discard late replies when the guide closes or reopens.
func (c *onboardingController) resetOnboardingPlugins() {
	if c.plugins.cancelLoad != nil {
		c.plugins.cancelLoad()
	}
	c.plugins = onboardingPluginState{}
}

// Step navigation joins the welcome-page preload and can retry an unavailable catalog.
func (c *onboardingController) loadOnboardingPlugins() {
	if c.plugins.cancelLoad == nil && len(c.plugins.plugins) == 0 {
		c.refreshOnboardingPlugins(true)
	}
}

// Keep existing cards visible while localized metadata or installation state changes.
func (c *onboardingController) refreshOnboardingPlugins(fetchIfMissing bool) {
	if !c.open || c.finishing || c.plugins.operationID != "" {
		return
	}
	if c.plugins.cancelLoad != nil {
		c.plugins.cancelLoad()
	}
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	c.plugins.cancelLoad = cancel
	c.plugins.error = ""
	util.Go(ctx, "preload onboarding plugins", func() {
		cards := onboardingPluginCards(runtime.GOOS)
		ids := make([]string, len(cards))
		for i, card := range cards {
			ids[i] = card.ID
		}
		request, stop := context.WithTimeout(ctx, 15*time.Second)
		items, err := c.services.OnboardingPlugins(request, c.sessionID, ids, fetchIfMissing)
		stop()
		plugins := onboardingRecommendedPlugins(items, cards)
		_ = c.runOnUI("apply onboarding plugins", func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			c.plugins.cancelLoad = nil
			if err != nil {
				c.plugins.error = err.Error()
			} else if len(plugins) > 0 {
				c.plugins.plugins = plugins
			}
			// The next welcome-page frame requests the same DPI-specific icons used by the cards.
			c.invalidateOnboardingWindow()
		})
	})
}

// installOnboardingPlugin installs one recommendation through the shared plugin operation service.
func (c *onboardingController) installOnboardingPlugin(pluginID string) {
	if c.plugins.operationID != "" {
		return
	}
	found := false
	for _, plugin := range c.plugins.plugins {
		if plugin.ID == pluginID && !plugin.IsInstalled {
			found = true
			break
		}
	}
	if !found {
		return
	}
	c.plugins.operationID = pluginID
	c.plugins.error = ""
	c.invalidateOnboardingWindow()
	c.runSave(c.lifecycleCtx, "install onboarding plugin", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		operationErr := c.services.OperatePlugin(ctx, c.sessionID, pluginID, contract.PluginOperationInstall)
		cancel()
		_ = c.runOnUI("apply onboarding plugin install", func() {
			if c.plugins.operationID != pluginID {
				return
			}
			c.plugins.operationID = ""
			if operationErr != nil {
				c.plugins.error = operationErr.Error()
			} else {
				for i := range c.plugins.plugins {
					if c.plugins.plugins[i].ID == pluginID {
						c.plugins.plugins[i].IsInstalled = true
					}
				}
				c.refreshOnboardingPlugins(false)
				c.pluginSettings().invalidateCachedPlugins(true)
				c.pluginSettings().invalidateCachedPlugins(false)
				c.settingsSearch().SetLoaded(false)
			}
			c.invalidateOnboardingWindow()
		})
	})
}

// onboardingSystemThemes keeps the four bundled themes in the onboarding presentation order.
// On Omarchy, Omarchy Auto takes the fourth slot.
func onboardingSystemThemes(themes []themeSettingsTheme) []themeSettingsTheme {
	fourthID := "00bd6884-bd4c-49c7-9053-1af14f00fe36" // Wox Jade
	if omarchytheme.Available() {
		for _, theme := range themes {
			if theme.ID == omarchytheme.ThemeID {
				fourthID = omarchytheme.ThemeID
				break
			}
		}
	}
	ids := []string{
		onboardingGlassID,
		"53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03",
		"92dc0ea7-a52f-4b0a-9f0d-7cb36a634860",
		fourthID,
	}
	byID := make(map[string]themeSettingsTheme, len(themes))
	for _, theme := range themes {
		byID[theme.ID] = theme
	}
	result := make([]themeSettingsTheme, 0, len(ids))
	for _, id := range ids {
		if theme, ok := byID[id]; ok {
			result = append(result, theme)
		}
	}
	return result
}

// onboardingThemeItems derives the checked card from the active setting so imports
// and failed theme changes cannot leave a separate onboarding selection stale.
func onboardingThemeItems(catalog []themeSettingsTheme, currentID string) []launcherview.OnboardingTheme {
	systemThemes := onboardingSystemThemes(catalog)
	themes := make([]launcherview.OnboardingTheme, len(systemThemes))
	for index, theme := range systemThemes {
		preview := paletteForTheme(theme.previewTheme).componentTheme()
		lightPreview := preview
		darkPreview := preview
		if theme.IsAuto {
			lightPreview = themeVariantPreview(catalog, theme.LightThemeID, true)
			darkPreview = themeVariantPreview(catalog, theme.DarkThemeID, false)
		}
		themes[index] = launcherview.OnboardingTheme{
			ID: theme.ID, Name: theme.Name, Selected: theme.ID == currentID, IsAuto: theme.IsAuto,
			PreviewTheme: preview, LightPreviewTheme: lightPreview, DarkPreviewTheme: darkPreview,
		}
	}
	return themes
}

// loadOnboardingThemes keeps preview data scoped to this guide session, independent of Settings.
func (c *onboardingController) loadOnboardingThemes() {
	if c.themeSettings != nil {
		if ts := c.themeSettings(); ts != nil {
			ts.preloadDemoWallpaper(true)
		}
	}
	if c.themes.loading || len(onboardingSystemThemes(c.themes.catalog)) == 4 {
		c.selectDefaultOnboardingTheme()
		return
	}
	c.themes.loading = true
	c.themes.error = ""
	generation := c.themes.generation
	c.invalidateOnboardingWindow()
	util.Go(c.lifecycleCtx, "load onboarding themes", func() {
		util.GetLogger().Info(c.lifecycleCtx, "loading onboarding system themes")
		ctx, cancel := context.WithTimeout(c.lifecycleCtx, 15*time.Second)
		defer cancel()
		items, err := c.services.Themes(ctx, c.sessionID, contract.ThemeCatalogSystem)
		catalog := make([]themeSettingsTheme, 0, len(items))
		for _, item := range items {
			source := item.Theme
			catalog = append(catalog, themeSettingsTheme{
				ID: source.ThemeId, Name: source.GetName(ctx), IsAuto: source.IsAutoAppearance,
				DarkThemeID: source.DarkThemeId, LightThemeID: source.LightThemeId,
				previewTheme: fromCoreTheme(source),
			})
		}
		if applyErr := c.runOnUI("apply onboarding themes", func() {
			// A slow load may finish after closing or reopening the guide.
			if c.themes.generation != generation {
				return
			}
			c.themes.catalog = catalog
			c.themes.loading = false
			if err != nil {
				c.themes.error = err.Error()
			} else {
				c.themes.error = ""
			}
			util.GetLogger().Info(c.lifecycleCtx, fmt.Sprintf("onboarding system themes loaded: count=%d error=%v", len(onboardingSystemThemes(c.themes.catalog)), err))
			c.selectDefaultOnboardingTheme()
			c.invalidateOnboardingWindow()
		}); applyErr != nil {
			util.GetLogger().Error(c.lifecycleCtx, applyErr.Error())
		}
	})
}

// selectDefaultOnboardingTheme selects Omarchy Auto when a new install is still on Wox Glass.
func (c *onboardingController) selectDefaultOnboardingTheme() {
	if c.themes.defaultThemeSelected || c.themes.loading || c.themes.applying || c.currentThemeID == nil {
		return
	}
	currentID := c.currentThemeID()
	if currentID != "" && currentID != onboardingGlassID {
		return
	}
	for _, theme := range onboardingSystemThemes(c.themes.catalog) {
		if theme.ID != omarchytheme.ThemeID {
			continue
		}
		c.themes.defaultThemeSelected = true
		if currentID != omarchytheme.ThemeID {
			c.selectOnboardingTheme(omarchytheme.ThemeID)
		}
		return
	}
}

// selectOnboardingTheme applies one of the themes shown on this step without changing the step.
func (c *onboardingController) selectOnboardingTheme(themeID string) {
	if c.themes.loading || c.themes.applying {
		return
	}
	found := false
	for _, theme := range onboardingSystemThemes(c.themes.catalog) {
		if theme.ID == themeID {
			found = true
			break
		}
	}
	if !found {
		return
	}
	c.themes.error = ""
	if c.currentThemeID() == themeID {
		c.invalidateOnboardingWindow()
		return
	}
	c.themes.applying = true
	c.themes.error = ""
	c.invalidateOnboardingWindow()
	c.runSave(c.lifecycleCtx, "apply onboarding theme", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := c.services.OperateTheme(ctx, c.sessionID, themeID, contract.ThemeOperationApply)
		cancel()
		if err == nil {
			err = c.appearance.reloadTheme()
		}
		_ = c.runOnUI("apply onboarding theme result", func() {
			c.themes.applying = false
			if err != nil {
				c.themes.error = err.Error()
			} else {
				c.generalSettings().Update(func(data *settingsData) { data.ThemeID = themeID })
				c.themes.error = ""
			}
			c.invalidateOnboardingWindow()
		})
	})
}

func (c *onboardingController) focusOnboardingHotkey(index int) {
	form := c.hotkeySettings().Form()
	if form == nil || index < 0 || index >= len(form.definitions) {
		return
	}
	form.active = true
	setFormFieldsFocusLocked(form, index)
	c.hotkeySettings().SetFocused(true)
	c.invalidateOnboardingWindow()
}

func (c *onboardingController) openOnboardingChoice(kind string) {
	if kind != "language" && kind != "glance" {
		return
	}
	if c.choice == kind {
		c.setOnboardingChoice("")
	} else {
		c.setOnboardingChoice(kind)
		id := "onboarding-language"
		if kind == "glance" {
			id = "onboarding-glance-choice"
		}
		if c.host != nil {
			c.choiceAnchor, _ = c.host.BoundsForKey(woxwidget.Key(id))
		}
	}
	c.invalidateOnboardingWindow()
}

func (c *onboardingController) languagePicker() *languagePickerController {
	if c.generalSettings != nil {
		if general := c.generalSettings(); general != nil {
			return general.languagePicker
		}
	}
	return nil
}

func (c *onboardingController) setOnboardingChoice(kind string) {
	if kind != "language" {
		c.languagePicker().dismiss(onboardingLanguagePicker)
	}
	c.choice = kind
	c.choiceAnchor = woxui.Rect{}
}

func (c *onboardingController) onboardingChoices(snapshot settingsSnapshot, kind string, imageScale float32) []launcherview.SettingsChoice {
	if kind == "language" {
		choices := make([]launcherview.SettingsChoice, len(snapshot.general.Languages))
		picker := c.languagePicker()
		for index, choice := range snapshot.general.Languages {
			code := i18n.LangCode(choice.value)
			choices[index] = picker.row(choice, snapshot.palette, imageScale, func() {
				picker.start(onboardingLanguagePicker, code, true, nil)
			})
		}
		return choices
	}
	if kind == "glance" {
		choices := make([]launcherview.SettingsChoice, 0, len(snapshot.appearance.GlanceCatalog))
		for _, item := range snapshot.appearance.GlanceCatalog {
			label := firstNonEmpty(item.Name, item.Ref.GlanceID)
			source := item.Icon
			trailing := ""
			if item.Preview != nil {
				trailing = item.Preview.Text
				if item.Preview.Icon.ImageData != "" {
					source = item.Preview.Icon
				}
			}
			choices = append(choices, launcherview.SettingsChoice{
				Value: glanceRefJSON(item.Ref), Label: label, Leading: c.imageForTint(source, &snapshot.palette.Text, physicalImageSize(18, imageScale)), Trailing: trailing,
			})
		}
		return choices
	}
	return nil
}

func (c *onboardingController) selectOnboardingChoice(value string) {
	kind := c.choice
	if picker := c.languagePicker(); kind == "language" && picker != nil && picker.services != nil {
		picker.start(onboardingLanguagePicker, i18n.LangCode(value), false, func() { c.setOnboardingChoice("") })
		return
	}
	c.setOnboardingChoice("")
	key := ""
	switch kind {
	case "language":
		key = "LangCode"
	case "glance":
		key = "PrimaryGlance"
	default:
		return
	}
	c.saveOnboardingSetting(key, value)
}

func (c *onboardingController) setOnboardingGlanceEnabled(enabled bool) {
	c.saveOnboardingSetting("EnableGlance", strconv.FormatBool(enabled))
}

func (c *onboardingController) saveOnboardingSetting(key, value string) {
	c.runSave(c.lifecycleCtx, "save onboarding setting", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := c.services.UpdateGeneralSetting(ctx, c.sessionID, key, value)
		cancel()
		if err == nil {
			err = c.reloadSettings()
		}
		if err == nil && key == "LangCode" {
			err = c.reloadTranslations()
		}
		_ = c.runOnUI("apply onboarding setting", func() {
			if err != nil {
				c.pageError = err.Error()
			} else {
				c.pageError = ""
			}
			if form := c.hotkeySettings().Form(); form != nil {
				form.active = true
			}
			c.invalidateOnboardingWindow()
		})
	})
}

func (c *onboardingController) loadOnboardingPermissionStatus() {
	c.loadOnboardingPermissionStatusWithLoading(true)
}

// loadOnboardingPermissionStatusWithLoading probes TCC without flashing the authorize button on background refreshes.
func (c *onboardingController) loadOnboardingPermissionStatusWithLoading(showLoading bool) {
	if showLoading {
		_ = c.runOnUI("start onboarding permission check", func() {
			c.permissionLoading = true
			c.invalidateOnboardingWindow()
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	status, err := c.services.MacOSPermissionStatus(ctx, c.sessionID)
	cancel()
	if err == nil {
		if reconcileErr := keyboard.ReconcileRawKeyListenerAccessWithPermissionStatus(status.Accessibility == "granted"); reconcileErr != nil {
			util.GetLogger().Warn(context.Background(), "failed to reconcile macOS raw keyboard access: "+reconcileErr.Error())
		}
	}
	var completedPermissionFlow permission.MacOSPermissionType
	_ = c.runOnUI("apply onboarding permission status", func() {
		c.permissionLoading = false
		if err != nil {
			c.pageError = err.Error()
		} else {
			c.permissionStatus = status
			c.pageError = ""
			if permissionType := c.permissionFlowTarget(); permissionType != "" && macOSPermissionGranted(permissionType, status) {
				completedPermissionFlow = permissionType
			}
		}
		c.invalidateOnboardingWindow()
	})
	if completedPermissionFlow != "" {
		macospermission.Complete(completedPermissionFlow)
	}
}

func (c *onboardingController) openOnboardingPermission(permissionType string) {
	util.Go(c.lifecycleCtx, "open onboarding permission", func() {
		if err := c.openMacOSPermissionFlow(permissionType); err != nil {
			_ = c.runOnUI("show onboarding permission error", func() {
				c.pageError = err.Error()
				c.invalidateOnboardingWindow()
			})
		}
	})
}

func (c *onboardingController) notifyOnboardingViewChanged(inOnboardingView bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return c.services.OnboardingViewChanged(ctx, c.sessionID, inOnboardingView)
}

func (c *onboardingController) onOnboardingKey(event woxui.KeyEvent) bool {
	if !c.open {
		return false
	}
	if c.confirmSkip {
		if event.Key == woxui.KeyEscape {
			c.confirmSkip = false
			c.syncMainHotkeyRecoveryWatch(false)
			c.invalidateOnboardingWindow()
		}
		return true
	}
	switch event.Key {
	case woxui.KeyEscape:
		c.setOnboardingChoice("")
		c.invalidateOnboardingWindow()
	case woxui.KeyArrowLeft:
		c.selectOnboardingStep(c.step - 1)
	case woxui.KeyArrowRight:
		c.selectOnboardingStep(c.step + 1)
	default:
		return false
	}
	return true
}

func (c *onboardingController) onOnboardingWindowFocus(event woxui.FocusEvent) {
	if !event.Active || !c.open {
		return
	}
	if runtime.GOOS == "darwin" {
		util.Go(c.lifecycleCtx, "refresh focused onboarding permission status", c.loadOnboardingPermissionStatus)
	}
	c.syncMainHotkeyRecoveryWatch(true)
}

// onboardingMainHotkeyToRecover returns the main shortcut that should be polled while
// the user stays on the main hotkey step after a recoverable registration failure.
func (c *onboardingController) onboardingMainHotkeyToRecover() contract.MainHotkeyRecovery {
	if c.services == nil || c.lifecycleCtx == nil || c.runOnUI == nil || c.generalSettings == nil {
		return contract.MainHotkeyRecovery{}
	}
	general := c.generalSettings()
	if general == nil || !c.open || c.finishing || c.confirmSkip || c.mainHotkeyPending {
		return contract.MainHotkeyRecovery{}
	}
	steps := c.onboardingSteps()
	if c.step < 0 || c.step >= len(steps) || steps[c.step].ID != launcherview.StepMainHotkey {
		return contract.MainHotkeyRecovery{}
	}
	if c.hotkeyRecordingFieldStatus != nil && c.hotkeyRecordingFieldStatus("hotkey-settings", 0).Active {
		return contract.MainHotkeyRecovery{}
	}
	data := general.Data()
	if !data.MainHotkeyRegistrationFailed || data.MainHotkeyRegistrationError == "i18n:ui_hotkey_registration_unsupported" {
		return contract.MainHotkeyRecovery{}
	}
	if staged := strings.TrimSpace(c.migration.stagedMainHotkey); staged != "" {
		return contract.MainHotkeyRecovery{Expected: c.migration.previousMainHotkey, Hotkey: staged}
	}
	return contract.MainHotkeyRecovery{Expected: data.MainHotkey, Hotkey: strings.TrimSpace(data.MainHotkey)}
}

func (c *onboardingController) stopMainHotkeyRecoveryWatch() {
	if c.mainHotkeyRecoveryCancel != nil {
		c.mainHotkeyRecoveryCancel()
		c.mainHotkeyRecoveryCancel = nil
	}
	c.mainHotkeyRecoveryTrigger = nil
	c.mainHotkeyRecovery = contract.MainHotkeyRecovery{}
}

// Coalesce focus events into one pending check while the same shortcut is being probed.
func (c *onboardingController) syncMainHotkeyRecoveryWatch(checkImmediately bool) {
	request := c.onboardingMainHotkeyToRecover()
	if request.Hotkey == "" {
		c.stopMainHotkeyRecoveryWatch()
		return
	}
	if c.mainHotkeyRecoveryCancel != nil && c.mainHotkeyRecovery == request {
		if checkImmediately && c.mainHotkeyRecoveryTrigger != nil {
			select {
			case c.mainHotkeyRecoveryTrigger <- struct{}{}:
			default:
			}
		}
		return
	}
	c.stopMainHotkeyRecoveryWatch()
	watchCtx, cancel := context.WithCancel(c.lifecycleCtx)
	trigger := make(chan struct{}, 1)
	if checkImmediately {
		trigger <- struct{}{}
	}
	c.mainHotkeyRecoveryCancel = cancel
	c.mainHotkeyRecoveryTrigger = trigger
	c.mainHotkeyRecovery = request
	interval := c.mainHotkeyRecoveryInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	util.Go(watchCtx, "watch onboarding main hotkey recovery", func() {
		c.watchMainHotkeyRecovery(watchCtx, request, trigger, interval)
	})
}

// A canceled watcher can still have a result queued on the UI thread. Verify
// the live draft again before clearing its error or replacing the form value.
func (c *onboardingController) watchMainHotkeyRecovery(ctx context.Context, request contract.MainHotkeyRecovery, trigger <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-trigger:
			ticker.Reset(interval)
		case <-ticker.C:
		}
		if ctx.Err() != nil {
			return
		}
		reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		status, err := c.services.TryRecoverMainHotkey(reqCtx, c.sessionID, request)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			_ = c.runOnUI("stop onboarding main hotkey recovery", func() {
				if ctx.Err() == nil && c.mainHotkeyRecovery == request {
					c.stopMainHotkeyRecoveryWatch()
				}
			})
			return
		}
		if status == contract.MainHotkeyUnavailable {
			continue
		}
		_ = c.runOnUI("apply recovered onboarding main hotkey", func() {
			if ctx.Err() != nil {
				return
			}
			if c.onboardingMainHotkeyToRecover() != request {
				c.syncMainHotkeyRecoveryWatch(false)
				return
			}
			c.generalSettings().Update(func(data *settingsData) {
				data.MainHotkey = request.Hotkey
				data.MainHotkeyDeliveryPending = status == contract.MainHotkeyAwaitingPress
				data.MainHotkeyRegistrationFailed = false
				data.MainHotkeyRegistrationError = ""
			})
			c.clearStagedMainHotkey()
			c.pageError = ""
			c.presentMainHotkey(request.Hotkey)
			c.stopMainHotkeyRecoveryWatch()
			c.invalidateOnboardingWindow()
		})
		return
	}
}
