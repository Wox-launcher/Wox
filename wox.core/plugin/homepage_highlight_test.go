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

type homepageHighlightTestUI struct {
	presentationTestUI
	activeWindowCalls int
	removed           []RemoveResultOption
}

func (ui *homepageHighlightTestUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	ui.activeWindowCalls++
	return common.ActiveWindowSnapshot{}
}

func (ui *homepageHighlightTestUI) RemoveResult(_ context.Context, option interface{}) bool {
	if opt, ok := option.(RemoveResultOption); ok {
		ui.removed = append(ui.removed, opt)
	}
	return true
}

func bindTestHomepageHighlightSettings(t *testing.T, ctx context.Context) *setting.WoxSetting {
	t.Helper()
	db := database.GetDB()
	store := setting.NewWoxSettingStore(db)
	fresh := setting.NewWoxSetting(store)
	settings := setting.GetSettingManager().GetWoxSetting(ctx)

	prevOnboarding := settings.OnboardingFinished
	prevShowHomepage := settings.ShowHomepageResults
	prevWidgetLayout := settings.HomepageWidgetLayout
	prevHighlightState := settings.HomepageHighlightState
	prevDismissed := settings.DismissedHomepageHighlights
	prevDebug := settings.DebugHomepageHighlight
	prevActioned := settings.ActionedResults

	settings.OnboardingFinished = fresh.OnboardingFinished
	settings.ShowHomepageResults = fresh.ShowHomepageResults
	settings.HomepageWidgetLayout = fresh.HomepageWidgetLayout
	settings.HomepageHighlightState = fresh.HomepageHighlightState
	settings.DismissedHomepageHighlights = fresh.DismissedHomepageHighlights
	settings.DebugHomepageHighlight = fresh.DebugHomepageHighlight
	settings.ActionedResults = fresh.ActionedResults

	t.Cleanup(func() {
		settings.OnboardingFinished = prevOnboarding
		settings.ShowHomepageResults = prevShowHomepage
		settings.HomepageWidgetLayout = prevWidgetLayout
		settings.HomepageHighlightState = prevHighlightState
		settings.DismissedHomepageHighlights = prevDismissed
		settings.DebugHomepageHighlight = prevDebug
		settings.ActionedResults = prevActioned
	})

	return settings
}

func TestBuiltinHomepageHighlightsValid(t *testing.T) {
	items := builtinHomepageHighlights()
	require.NotEmpty(t, items)
	require.NoError(t, validateHomepageHighlights(items))

	for _, item := range items {
		require.NotEmpty(t, item.NameKey)
	}
}

func TestEvaluateHomepageHighlightVersionState(t *testing.T) {
	const nowMs int64 = 1_700_000_000_000

	// Fresh install records current version without surfacing a post-upgrade prompt.
	state, changed := evaluateHomepageHighlightVersionState(setting.HomepageHighlightState{}, "2.5.3", false, nowMs)
	require.True(t, changed)
	require.Equal(t, setting.HomepageHighlightState{LastSeenVersion: "2.5.3"}, state)

	// Existing user upgrading from a build prior to version tracking gets an upgrade marker.
	state, changed = evaluateHomepageHighlightVersionState(setting.HomepageHighlightState{}, "2.5.3", true, nowMs)
	require.True(t, changed)
	require.Equal(t, "2.5.3", state.LastSeenVersion)
	require.Equal(t, preTrackingHomepageHighlightUpgradeFrom, state.UpgradeFromVersion)
	require.Equal(t, "2.5.3", state.UpgradeToVersion)
	require.Equal(t, nowMs, state.UpgradeDetectedAt)

	// Same-version restart preserves pending upgrade state.
	sameState, changed := evaluateHomepageHighlightVersionState(state, "2.5.3", true, nowMs+1000)
	require.False(t, changed)
	require.Equal(t, state, sameState)

	// Semver upgrade from 2.5.2 -> 2.5.3-beta.1 records the upgrade transition.
	betaState, changed := evaluateHomepageHighlightVersionState(
		setting.HomepageHighlightState{LastSeenVersion: "2.5.2"},
		"2.5.3-beta.1",
		true,
		nowMs,
	)
	require.True(t, changed)
	require.Equal(t, "2.5.2", betaState.UpgradeFromVersion)
	require.Equal(t, "2.5.3-beta.1", betaState.UpgradeToVersion)

	// Downgrade clears stale upgrade state.
	downState, changed := evaluateHomepageHighlightVersionState(
		setting.HomepageHighlightState{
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
	require.Equal(t, setting.HomepageHighlightState{LastSeenVersion: "2.5.2"}, downState)
}

func TestResolveActiveHomepageHighlight(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	settings := bindTestHomepageHighlightSettings(t, ctx)
	now := time.Unix(1_700_000_000, 0)

	require.NoError(t, settings.OnboardingFinished.Set(true))
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.Add(-24 * time.Hour).UnixMilli(),
	}))

	// Restraint: only the highest-priority eligible highlight is selected.
	candidates := []HomepageHighlight{
		{
			ID:                  "low",
			NameKey:             "low",
			Trigger:             HomepageHighlightTriggerUpgrade,
			IntroducedInVersion: "2.5.3",
			Priority:            10,
			BuildResult:         func(context.Context, HomepageHighlightContext) QueryResult { return QueryResult{Title: "low"} },
		},
		{
			ID:                  "high",
			NameKey:             "high",
			Trigger:             HomepageHighlightTriggerUpgrade,
			IntroducedInVersion: "2.5.3",
			Priority:            200,
			BuildResult:         func(context.Context, HomepageHighlightContext) QueryResult { return QueryResult{Title: "high"} },
		},
	}
	chosen, _, isDebug, ok := resolveActiveHomepageHighlight(ctx, candidates, settings, "2.5.3", false, now)
	require.True(t, ok)
	require.False(t, isDebug)
	require.Equal(t, "high", chosen.ID)

	// Dismissing the top item reveals nothing if the next one is dismissed or ineligible, or falls back to the next eligible one.
	require.NoError(t, settings.DismissedHomepageHighlights.Set([]string{"high"}))
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, candidates, settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "low", chosen.ID)

	// Upgrades past IntroducedInVersion (e.g. 2.6.0 -> 2.6.1) do not re-trigger 2.5.3 highlights.
	require.NoError(t, settings.DismissedHomepageHighlights.Set(nil))
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.6.1",
		UpgradeFromVersion: "2.6.0",
		UpgradeToVersion:   "2.6.1",
		UpgradeDetectedAt:  now.UnixMilli(),
	}))
	_, _, _, ok = resolveActiveHomepageHighlight(ctx, candidates, settings, "2.6.1", false, now)
	require.False(t, ok)

	// ExpiresAfterDays defaults to 2 days for upgrade highlights when unset (0).
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true}))
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.Add(-47 * time.Hour).UnixMilli(),
	}))
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "feature.homepage_widgets", chosen.ID)

	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.Add(-49 * time.Hour).UnixMilli(),
	}))
	_, _, _, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", false, now)
	require.False(t, ok)

	// Explicit positive ExpiresAfterDays overrides the 2-day default.
	expiring := []HomepageHighlight{{
		ID:                  "expiring",
		NameKey:             "expiring",
		Trigger:             HomepageHighlightTriggerUpgrade,
		IntroducedInVersion: "2.5.3",
		ExpiresAfterDays:    7,
		BuildResult:         func(context.Context, HomepageHighlightContext) QueryResult { return QueryResult{Title: "expiring"} },
	}}
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.Add(-3 * 24 * time.Hour).UnixMilli(),
	}))
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, expiring, settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "expiring", chosen.ID)

	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.Add(-15 * 24 * time.Hour).UnixMilli(),
	}))
	_, _, _, ok = resolveActiveHomepageHighlight(ctx, expiring, settings, "2.5.3", false, now)
	require.False(t, ok)

	// Negative ExpiresAfterDays disables automatic expiration.
	nonExpiring := []HomepageHighlight{{
		ID:                  "non-expiring",
		NameKey:             "non-expiring",
		Trigger:             HomepageHighlightTriggerUpgrade,
		IntroducedInVersion: "2.5.3",
		ExpiresAfterDays:    -1,
		BuildResult:         func(context.Context, HomepageHighlightContext) QueryResult { return QueryResult{Title: "non-expiring"} },
	}}
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, nonExpiring, settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "non-expiring", chosen.ID)

	// TriggerAlways with ExpiresAfterDays=0 is not expired by an old UpgradeDetectedAt.
	always := []HomepageHighlight{{
		ID:          "always",
		NameKey:     "always",
		Trigger:     HomepageHighlightTriggerAlways,
		BuildResult: func(context.Context, HomepageHighlightContext) QueryResult { return QueryResult{Title: "always"} },
	}}
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, always, settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "always", chosen.ID)

	// Built-in widgets highlight is suppressed if widgets are disabled or already configured.
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
		LastSeenVersion:    "2.5.3",
		UpgradeFromVersion: "2.5.2",
		UpgradeToVersion:   "2.5.3",
		UpgradeDetectedAt:  now.UnixMilli(),
	}))
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true}))
	chosen, _, _, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", false, now)
	require.True(t, ok)
	require.Equal(t, "feature.homepage_widgets", chosen.ID)

	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{
		Enabled:   true,
		Instances: []widget.Instance{{Id: "w1", PluginId: common.GlancePluginID, WidgetId: "memory"}},
	}))
	_, _, _, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", false, now)
	require.False(t, ok)

	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: false}))
	_, _, _, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", false, now)
	require.False(t, ok)

	// Dev debug preview overrides eligibility and dismissal.
	require.NoError(t, settings.DebugHomepageHighlight.Set("feature.homepage_widgets"))
	chosen, _, isDebug, ok = resolveActiveHomepageHighlight(ctx, builtinHomepageHighlights(), settings, "2.5.3", true, now)
	require.True(t, ok)
	require.True(t, isDebug)
	require.Equal(t, "feature.homepage_widgets", chosen.ID)
}

func TestQueryHomepageHighlightOrderingAndDismissal(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	db := database.GetDB()
	manager := newPresentationTestManager()
	ui := &homepageHighlightTestUI{}
	manager.AttachUI(ui)

	inst := newInitTestInstance(&inProcessQueryResultRestorerPlugin{})
	inst.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(db, inst.Metadata.Id), nil)
	manager.lifecycle.appendPluginInstance(inst)

	settingManager := setting.GetSettingManager()
	settings := bindTestHomepageHighlightSettings(t, ctx)
	require.NoError(t, settings.OnboardingFinished.Set(true))
	require.NoError(t, settings.ShowHomepageResults.Set(true))
	require.NoError(t, settings.HomepageHighlightState.Set(setting.HomepageHighlightState{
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

	actionRan := false
	manager.homepageHighlightsOverride = []HomepageHighlight{{
		ID:      "test.custom_highlight",
		NameKey: "Custom",
		Trigger: HomepageHighlightTriggerUpgrade,
		BuildResult: func(context.Context, HomepageHighlightContext) QueryResult {
			return QueryResult{
				Title:    "Custom Highlight",
				SubTitle: "Custom Subtitle",
				Preview:  WoxPreview{PreviewType: WoxPreviewTypeMarkdown, PreviewData: "# Details"},
				Actions: []QueryResultAction{{
					Id:        "custom-open",
					Name:      "Open",
					IsDefault: true,
					Action: func(context.Context, ActionContext) {
						actionRan = true
					},
				}},
			}
		},
	}}

	manager.BeginSessionQuery("main", "q1")
	results := manager.QueryHomepage(ctx, "main", "q1")
	require.Len(t, results, 2)
	require.Equal(t, homepageHighlightResultIDPrefix+"test.custom_highlight", results[0].Id)
	require.True(t, results[0].SkipDefaultSelection)
	require.Equal(t, "Custom Highlight", results[0].Title)
	require.False(t, results[1].SkipDefaultSelection)

	// Custom preview must be preserved rather than stripped as a global query.
	preview, err := manager.GetResultPreview(ctx, "main", "q1", results[0].Id)
	require.NoError(t, err)
	require.Equal(t, WoxPreviewTypeMarkdown, preview.PreviewType)
	require.Equal(t, "# Details", preview.PreviewData)

	// Executing the primary action runs it, marks dismissed, removes the row, and does not pollute ActionedResults.
	require.NoError(t, manager.ExecuteAction(ctx, "main", "q1", results[0].Id, "custom-open"))
	require.True(t, actionRan)
	require.Contains(t, settings.DismissedHomepageHighlights.Get(), "test.custom_highlight")
	require.Equal(t, []RemoveResultOption{{ResultId: results[0].Id}}, ui.removed)
	require.Zero(t, settings.ActionedResults.Get().Len())

	// Subsequent homepage queries no longer include the dismissed highlight.
	manager.BeginSessionQuery("main", "q2")
	results = manager.QueryHomepage(ctx, "main", "q2")
	require.Len(t, results, 1)
	require.Equal(t, "restored:Frequent 1", results[0].Title)

	// Reset dismissal and test built-in Dismiss action + ShowHomepageResults=false (no GetActiveWindowSnapshot call).
	require.NoError(t, settings.DismissedHomepageHighlights.Set(nil))
	require.NoError(t, settings.ShowHomepageResults.Set(false))
	ui.activeWindowCalls = 0
	ui.removed = nil

	manager.BeginSessionQuery("main", "q3")
	results = manager.QueryHomepage(ctx, "main", "q3")
	require.Len(t, results, 1)
	require.Zero(t, ui.activeWindowCalls)

	require.NoError(t, manager.ExecuteAction(ctx, "main", "q3", results[0].Id, systemActionDismissHomepageHighlightID))
	require.Contains(t, settings.DismissedHomepageHighlights.Get(), "test.custom_highlight")
	require.Equal(t, []RemoveResultOption{{ResultId: results[0].Id}}, ui.removed)

	manager.BeginSessionQuery("main", "q4")
	require.Empty(t, manager.QueryHomepage(ctx, "main", "q4"))
}
