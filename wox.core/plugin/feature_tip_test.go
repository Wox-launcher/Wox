package plugin

import (
	"context"
	"testing"
	"time"
	"wox/common"
	"wox/common/widget"
	"wox/database"
	"wox/setting"
	"wox/updater"

	"github.com/stretchr/testify/require"
)

type featureTipTestUI struct {
	presentationTestUI
	activeWindowCalls int
}

func (ui *featureTipTestUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	ui.activeWindowCalls++
	return common.ActiveWindowSnapshot{}
}

func bindTestFeatureTipSettings(t *testing.T, ctx context.Context) *setting.WoxSetting {
	t.Helper()
	db := database.GetDB()
	store := setting.NewWoxSettingStore(db)
	fresh := setting.NewWoxSetting(store)
	settings := setting.GetSettingManager().GetWoxSetting(ctx)

	prevOnboarding := settings.OnboardingFinished
	prevShowHomepage := settings.ShowHomepageResults
	prevWidgetLayout := settings.HomepageWidgetLayout
	prevUsage := settings.FeatureTipUsage
	prevState := settings.FeatureTipVersion
	prevDismissed := settings.DismissedHomepageHighlights
	prevDebug := settings.DebugHomepageHighlight
	prevActioned := settings.ActionedResults

	settings.OnboardingFinished = fresh.OnboardingFinished
	settings.ShowHomepageResults = fresh.ShowHomepageResults
	settings.HomepageWidgetLayout = fresh.HomepageWidgetLayout
	settings.FeatureTipUsage = fresh.FeatureTipUsage
	settings.FeatureTipVersion = fresh.FeatureTipVersion
	settings.DismissedHomepageHighlights = fresh.DismissedHomepageHighlights
	settings.DebugHomepageHighlight = fresh.DebugHomepageHighlight
	settings.ActionedResults = fresh.ActionedResults

	t.Cleanup(func() {
		settings.OnboardingFinished = prevOnboarding
		settings.ShowHomepageResults = prevShowHomepage
		settings.HomepageWidgetLayout = prevWidgetLayout
		settings.FeatureTipUsage = prevUsage
		settings.FeatureTipVersion = prevState
		settings.DismissedHomepageHighlights = prevDismissed
		settings.DebugHomepageHighlight = prevDebug
		settings.ActionedResults = prevActioned
	})

	return settings
}

func TestBuiltinFeatureTipsValid(t *testing.T) {
	items := builtinFeatureTips()
	require.NotEmpty(t, items)
	require.NoError(t, validateFeatureTips(items))

	for _, item := range items {
		require.NotEmpty(t, item.NameKey)
	}
}

func TestEvaluateFeatureTipVersion(t *testing.T) {
	const nowMs int64 = 1_700_000_000_000

	// Fresh install records current version without surfacing a post-upgrade prompt.
	state, changed := evaluateFeatureTipVersion(setting.FeatureTipVersion{}, "2.5.3", false, nowMs)
	require.True(t, changed)
	require.Equal(t, setting.FeatureTipVersion{LastSeenVersion: "2.5.3"}, state)

	// Existing user upgrading from a build prior to version tracking gets an upgrade marker.
	state, changed = evaluateFeatureTipVersion(setting.FeatureTipVersion{}, "2.5.3", true, nowMs)
	require.True(t, changed)
	require.Equal(t, "2.5.3", state.LastSeenVersion)
	require.Equal(t, preTrackingFeatureTipUpgradeFrom, state.UpgradeFromVersion)
	require.Equal(t, "2.5.3", state.UpgradeToVersion)
	require.Equal(t, nowMs, state.UpgradeDetectedAt)

	// Same-version restart preserves pending upgrade state.
	sameState, changed := evaluateFeatureTipVersion(state, "2.5.3", true, nowMs+1000)
	require.False(t, changed)
	require.Equal(t, state, sameState)

	// Semver upgrade from 2.5.2 -> 2.5.3-beta.1 records the upgrade transition.
	betaState, changed := evaluateFeatureTipVersion(
		setting.FeatureTipVersion{LastSeenVersion: "2.5.2"},
		"2.5.3-beta.1",
		true,
		nowMs,
	)
	require.True(t, changed)
	require.Equal(t, "2.5.2", betaState.UpgradeFromVersion)
	require.Equal(t, "2.5.3-beta.1", betaState.UpgradeToVersion)

	// Downgrade clears stale upgrade state.
	downState, changed := evaluateFeatureTipVersion(
		setting.FeatureTipVersion{
			LastSeenVersion:    "2.6.0",
			UpgradeFromVersion: "2.5.2",
			UpgradeToVersion:   "2.6.0",
			UpgradeDetectedAt:  nowMs,
		},
		"2.5.2",
		true,
		nowMs+5000,
	)
	require.True(t, changed)
	require.Equal(t, setting.FeatureTipVersion{LastSeenVersion: "2.5.2"}, downState)
}

func TestFeatureTipUpgradeWindow(t *testing.T) {
	now := time.Now()
	u := FeatureTipUpgrade{IntroducedInVersion: "2.5.3"}
	state := setting.FeatureTipVersion{UpgradeFromVersion: "2.5.2", UpgradeToVersion: "2.5.3", UpgradeDetectedAt: now.Add(-47 * time.Hour).UnixMilli()}
	require.True(t, u.eligible(state, "2.5.3", now))
	require.False(t, u.eligible(state, "2.5.3", now.Add(2*time.Hour)))
	u.ExpiresAfterDays = 7
	require.True(t, u.eligible(state, "2.5.3", now.Add(2*time.Hour)))
	require.False(t, u.eligible(state, "2.5.3", now.Add(8*24*time.Hour)))
	u.ExpiresAfterDays = -1
	require.True(t, u.eligible(state, "2.5.3", now.Add(8*24*time.Hour)))
	state.UpgradeFromVersion = "2.5.3-beta.1"
	require.False(t, u.eligible(state, "2.5.3", now))
}

func TestQueryFeatureTipOrderingAndDismissal(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	db := database.GetDB()
	manager := newPresentationTestManager()
	ui := &featureTipTestUI{}
	manager.AttachUI(ui)

	inst := newInitTestInstance(&inProcessQueryResultRestorerPlugin{})
	inst.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(db, inst.Metadata.Id), nil)
	manager.lifecycle.appendPluginInstance(inst)

	settingManager := setting.GetSettingManager()
	settings := bindTestFeatureTipSettings(t, ctx)
	require.NoError(t, settings.OnboardingFinished.Set(true))
	require.NoError(t, settings.ShowHomepageResults.Set(true))
	require.NoError(t, settings.FeatureTipVersion.Set(setting.FeatureTipVersion{
		LastSeenVersion:    updater.CURRENT_VERSION,
		UpgradeFromVersion: "0.0.0",
		UpgradeToVersion:   updater.CURRENT_VERSION,
		UpgradeDetectedAt:  time.Now().UnixMilli(),
	}))
	require.NoError(t, settingManager.AddHomepageItem(ctx, setting.HomepageItem{
		Hash:        "frequent-1",
		PluginID:    inst.Metadata.Id,
		Title:       "Frequent 1",
		IdentityKey: "frequent-1",
	}))

	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true}))
	require.NoError(t, settings.FeatureTipUsage.SetLocal(setting.FeatureTipUsage{HomepageGuideEligible: true}))
	req := StartPageRequest{SessionID: "main", Page: setting.StartPageHomepage}
	load := func(show, query string) StartPageResponse {
		req.ShowID, req.QueryID = show, query
		manager.BeginSessionQuery(req.SessionID, query)
		return manager.QueryStartPage(ctx, req)
	}
	page := load("wake", "manual")
	require.Len(t, page.Results, 1)
	require.Equal(t, "feature.homepage_widgets", page.Tip.ID)
	for range setting.HomepageMinUseCount {
		require.NoError(t, settingManager.RecordHomepageItem(ctx, setting.HomepageItem{Hash: "missing", PluginID: "missing", Title: "Missing"}))
	}
	require.Equal(t, "feature.homepage_widgets", load("wake", "unrestorable").Tip.ID)
	for range setting.HomepageMinUseCount {
		require.NoError(t, settingManager.RecordHomepageItem(ctx, setting.HomepageItem{Hash: "auto", PluginID: inst.Metadata.Id, Title: "Automatic", IdentityKey: "auto"}))
	}
	require.NoError(t, settings.FeatureTipUsage.SetLocal(setting.FeatureTipUsage{}))
	require.Equal(t, "feature.homepage_widgets", load("wake", "existing").Tip.ID)
	require.NoError(t, settings.FeatureTipUsage.SetLocal(setting.FeatureTipUsage{HomepageGuideEligible: true}))
	require.NoError(t, settings.ShowHomepageResults.Set(false))
	require.Equal(t, "feature.homepage_widgets", load("wake", "disabled").Tip.ID)
	require.NoError(t, settings.ShowHomepageResults.Set(true))
	for i, show := range []string{"first", "second", "third"} {
		page = load(show, show)
		require.Len(t, page.Results, 2)
		require.Equal(t, "feature.homepage_frequent_results", page.Tip.ID)
		require.Equal(t, "manage_homepage", page.Tip.Actions[0].ID)
		ref := FeatureTipRef{req, page.Tip.ID}
		require.NoError(t, manager.FeatureTipPresented(ctx, ref))
		require.NoError(t, manager.FeatureTipPresented(ctx, ref))
		require.Equal(t, ref.TipID, load(show, show+"-refresh").Tip.ID)
		require.NoError(t, manager.FeatureTipPresented(ctx, FeatureTipRef{req, ref.TipID}))
		require.Equal(t, i+1, settings.FeatureTipUsage.Get().Impressions[0].Count)
	}
	require.Equal(t, "feature.homepage_widgets", load("fourth", "fourth").Tip.ID)
	reloaded := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	require.Equal(t, 3, reloaded.FeatureTipUsage.Get().Impressions[0].Count)
	require.Equal(t, "HomepageHighlightState", reloaded.FeatureTipVersion.Key())
	require.Equal(t, "DismissedHomepageHighlights", reloaded.DismissedHomepageHighlights.Key())
	require.Equal(t, "DebugHomepageHighlight", reloaded.DebugHomepageHighlight.Key())
	require.Empty(t, settings.DismissedHomepageHighlights.Get())
}

func TestFeatureTipBlankPageActionsAndPreview(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	manager := newPresentationTestManager()
	ui := &featureTipTestUI{}
	manager.AttachUI(ui)
	settings := bindTestFeatureTipSettings(t, ctx)
	require.NoError(t, settings.OnboardingFinished.Set(true))
	require.NoError(t, settings.ShowHomepageResults.Set(true))
	req := StartPageRequest{SessionID: "main", QueryID: "one", ShowID: "wake", Page: setting.StartPageBlank}
	manager.BeginSessionQuery(req.SessionID, req.QueryID)
	require.Nil(t, manager.QueryStartPage(ctx, req).Tip)
	ran := 0
	tip := FeatureTip{ID: "universal", NameKey: "tip", MessageKey: "message", Scope: FeatureTipScopeUniversal, Actions: []FeatureTipAction{
		{ID: "open", LabelKey: "Open", Run: func(context.Context) error { ran++; return nil }},
	}}
	require.Error(t, validateFeatureTips([]FeatureTip{tip}))
	tip.MaxImpressions = 2
	manager.featureTipsOverride = []FeatureTip{tip}
	page := manager.QueryStartPage(ctx, req)
	require.Empty(t, page.Results)
	require.Zero(t, ui.activeWindowCalls)
	require.Equal(t, tip.ID, page.Tip.ID)
	ref := FeatureTipRef{req, tip.ID}
	require.Error(t, manager.FinishFeatureTip(ctx, ref, "invalid"))
	manager.BeginSessionQuery(req.SessionID, "two")
	require.Error(t, manager.FinishFeatureTip(ctx, ref, "open"))
	require.NoError(t, manager.FeatureTipPresented(ctx, ref))
	require.Empty(t, settings.FeatureTipUsage.Get().Impressions)
	req.QueryID = "two"
	require.NotNil(t, manager.QueryStartPage(ctx, req).Tip)
	ref.StartPageRequest = req
	require.NoError(t, manager.FinishFeatureTip(ctx, ref, "open"))
	require.Error(t, manager.FinishFeatureTip(ctx, ref, "open"))
	require.Equal(t, 1, ran)
	require.Contains(t, settings.DismissedHomepageHighlights.Get(), tip.ID)
	require.Zero(t, settings.ActionedResults.Get().Len())
	req.ShowID = "next"
	require.Nil(t, manager.QueryStartPage(ctx, req).Tip)
	require.NoError(t, settings.DebugHomepageHighlight.Set(tip.ID))
	require.NotNil(t, manager.featureTips.selectTip(ctx, req, manager.featureTipsOverride, FeatureTipContext{}, settings, true, time.Now()))
	ref.StartPageRequest = req
	require.NoError(t, manager.FeatureTipPresented(ctx, ref))
	require.Empty(t, settings.FeatureTipUsage.Get().Impressions)
	require.NoError(t, manager.FinishFeatureTip(ctx, ref, ""))
	require.Empty(t, settings.DebugHomepageHighlight.Get())
	require.NoError(t, settings.DismissedHomepageHighlights.Set([]string{"previous"}))
	req.ShowID = "third"
	require.NotNil(t, manager.QueryStartPage(ctx, req).Tip)
	ref.StartPageRequest = req
	require.NoError(t, manager.FinishFeatureTip(ctx, ref, ""))
	require.Equal(t, []string{"previous", tip.ID}, settings.DismissedHomepageHighlights.Get())
	require.Equal(t, 1, ran)
	require.True(t, settings.ShowHomepageResults.Get())
	require.Nil(t, manager.QueryStartPage(ctx, req).Tip)
}
