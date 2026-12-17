package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"wox/common/icons"
	"wox/setting"
	"wox/updater"
	"wox/util"

	"github.com/Masterminds/semver/v3"
)

// HomepageHighlightTrigger controls when a registered homepage highlight is eligible to appear.
type HomepageHighlightTrigger string

const (
	HomepageHighlightTriggerUpgrade HomepageHighlightTrigger = "upgrade"
	HomepageHighlightTriggerAlways  HomepageHighlightTrigger = "always"
)

const (
	homepageHighlightOwnerPluginID                  = "wox.core.homepage_highlight"
	homepageHighlightResultIDPrefix                 = "homepage-highlight:"
	systemActionDismissHomepageHighlightID          = "__system_dismiss_homepage_highlight__"
	preTrackingHomepageHighlightUpgradeFrom         = "0.0.0"
	defaultUpgradeHomepageHighlightExpiresAfterDays = 2
)

// HomepageHighlight defines a restrained, single-slot homepage recommendation or post-upgrade highlight.
type HomepageHighlight struct {
	ID                  string
	NameKey             string
	Trigger             HomepageHighlightTrigger
	IntroducedInVersion string
	Priority            int
	// ExpiresAfterDays controls automatic expiration after UpgradeDetectedAt.
	// 0 defaults to defaultUpgradeHomepageHighlightExpiresAfterDays for upgrade highlights;
	// positive values override the duration, and negative values disable expiration.
	ExpiresAfterDays int
	ShouldShow       func(ctx context.Context, eval HomepageHighlightContext) bool
	BuildResult      func(ctx context.Context, eval HomepageHighlightContext) QueryResult
}

// HomepageHighlightInfo exposes registered highlight metadata to settings UI.
type HomepageHighlightInfo struct {
	ID      string
	NameKey string
}

// HomepageHighlightContext provides version and settings context for highlight eligibility and rendering.
type HomepageHighlightContext struct {
	CurrentVersion string
	State          setting.HomepageHighlightState
	Settings       *setting.WoxSetting
	Now            time.Time
}

// HasPendingUpgrade reports whether the current app version was reached via a tracked upgrade.
func (c HomepageHighlightContext) HasPendingUpgrade() bool {
	return strings.TrimSpace(c.State.UpgradeFromVersion) != "" &&
		strings.TrimSpace(c.State.UpgradeToVersion) != "" &&
		sameSemverOrRaw(c.State.UpgradeToVersion, c.CurrentVersion)
}

// UpgradedPast reports whether the user upgraded from a version strictly older than introducedVersion.
func (c HomepageHighlightContext) UpgradedPast(introducedVersion string) bool {
	if !c.HasPendingUpgrade() {
		return false
	}
	return compareCoreVersion(c.State.UpgradeFromVersion, introducedVersion) < 0
}

// SyncHomepageHighlightVersionState updates persisted version transition state on startup.
func SyncHomepageHighlightVersionState(ctx context.Context, currentVersion string) {
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting == nil || woxSetting.HomepageHighlightState == nil {
		return
	}

	next, changed := evaluateHomepageHighlightVersionState(
		woxSetting.HomepageHighlightState.Get(),
		currentVersion,
		woxSetting.OnboardingFinished != nil && woxSetting.OnboardingFinished.Get(),
		util.GetSystemTimestamp(),
	)
	if !changed {
		return
	}
	if err := woxSetting.HomepageHighlightState.Set(next); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to persist homepage highlight version state: %s", err.Error()))
	}
}

// ListHomepageHighlights returns metadata for all built-in homepage highlights.
func ListHomepageHighlights() []HomepageHighlightInfo {
	items := builtinHomepageHighlights()
	infos := make([]HomepageHighlightInfo, 0, len(items))
	for _, item := range items {
		infos = append(infos, HomepageHighlightInfo{
			ID:      item.ID,
			NameKey: item.NameKey,
		})
	}
	return infos
}

func validateHomepageHighlights(items []HomepageHighlight) error {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" || id != item.ID {
			return fmt.Errorf("invalid homepage highlight id %q", item.ID)
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("duplicate homepage highlight id %q", id)
		}
		seen[id] = struct{}{}
		if item.BuildResult == nil {
			return fmt.Errorf("homepage highlight %q missing BuildResult", id)
		}
	}
	return nil
}

func evaluateHomepageHighlightVersionState(current setting.HomepageHighlightState, currentVersion string, onboardingFinished bool, nowMs int64) (setting.HomepageHighlightState, bool) {
	cur := strings.TrimSpace(currentVersion)
	if cur == "" {
		return current, false
	}

	last := strings.TrimSpace(current.LastSeenVersion)
	if last == "" {
		if !onboardingFinished {
			return setting.HomepageHighlightState{LastSeenVersion: cur}, true
		}
		// Existing users upgrading from a build before version tracking was added.
		return setting.HomepageHighlightState{
			LastSeenVersion:    cur,
			UpgradeFromVersion: preTrackingHomepageHighlightUpgradeFrom,
			UpgradeToVersion:   cur,
			UpgradeDetectedAt:  nowMs,
		}, true
	}

	if last == cur {
		return current, false
	}

	lastVer, lastErr := semver.NewVersion(last)
	curVer, curErr := semver.NewVersion(cur)
	if lastErr == nil && curErr == nil {
		if lastVer.LessThan(curVer) {
			return setting.HomepageHighlightState{
				LastSeenVersion:    cur,
				UpgradeFromVersion: last,
				UpgradeToVersion:   cur,
				UpgradeDetectedAt:  nowMs,
			}, true
		}
		if lastVer.Equal(curVer) {
			next := current
			next.LastSeenVersion = cur
			return next, next != current
		}
		// Downgrades clear stale upgrade state so old highlights do not resurface.
		return setting.HomepageHighlightState{LastSeenVersion: cur}, true
	}

	return setting.HomepageHighlightState{LastSeenVersion: cur}, true
}

func sameSemverOrRaw(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return a != ""
	}
	va, errA := semver.NewVersion(a)
	vb, errB := semver.NewVersion(b)
	if errA == nil && errB == nil {
		return va.Equal(vb)
	}
	return false
}

func compareCoreVersion(a, b string) int {
	va, errA := semver.NewVersion(strings.TrimSpace(a))
	vb, errB := semver.NewVersion(strings.TrimSpace(b))
	if errA != nil || errB != nil {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	coreA := semver.New(va.Major(), va.Minor(), va.Patch(), "", "")
	coreB := semver.New(vb.Major(), vb.Minor(), vb.Patch(), "", "")
	return coreA.Compare(coreB)
}

func resolveActiveHomepageHighlight(
	ctx context.Context,
	items []HomepageHighlight,
	woxSetting *setting.WoxSetting,
	currentVersion string,
	isDev bool,
	now time.Time,
) (HomepageHighlight, HomepageHighlightContext, bool, bool) {
	var state setting.HomepageHighlightState
	if woxSetting != nil && woxSetting.HomepageHighlightState != nil {
		state = woxSetting.HomepageHighlightState.Get()
	}
	eval := HomepageHighlightContext{
		CurrentVersion: currentVersion,
		State:          state,
		Settings:       woxSetting,
		Now:            now,
	}

	if isDev && woxSetting != nil && woxSetting.DebugHomepageHighlight != nil {
		if debugID := strings.TrimSpace(woxSetting.DebugHomepageHighlight.Get()); debugID != "" {
			for _, item := range items {
				if item.ID == debugID && item.BuildResult != nil {
					return item, eval, true, true
				}
			}
		}
	}

	if woxSetting == nil || woxSetting.OnboardingFinished == nil || !woxSetting.OnboardingFinished.Get() {
		return HomepageHighlight{}, eval, false, false
	}

	dismissed := make(map[string]struct{})
	if woxSetting.DismissedHomepageHighlights != nil {
		for _, id := range woxSetting.DismissedHomepageHighlights.Get() {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				dismissed[trimmed] = struct{}{}
			}
		}
	}

	var best HomepageHighlight
	found := false
	for _, item := range items {
		if strings.TrimSpace(item.ID) == "" || item.BuildResult == nil {
			continue
		}
		if _, isDismissed := dismissed[item.ID]; isDismissed {
			continue
		}
		switch item.Trigger {
		case HomepageHighlightTriggerUpgrade:
			if !eval.HasPendingUpgrade() {
				continue
			}
			if strings.TrimSpace(item.IntroducedInVersion) != "" && !eval.UpgradedPast(item.IntroducedInVersion) {
				continue
			}
		case HomepageHighlightTriggerAlways:
		default:
			continue
		}
		expiresAfterDays := item.ExpiresAfterDays
		if expiresAfterDays == 0 && item.Trigger == HomepageHighlightTriggerUpgrade {
			expiresAfterDays = defaultUpgradeHomepageHighlightExpiresAfterDays
		}
		if expiresAfterDays > 0 && eval.State.UpgradeDetectedAt > 0 {
			maxAge := time.Duration(expiresAfterDays) * 24 * time.Hour
			if now.Sub(time.UnixMilli(eval.State.UpgradeDetectedAt)) > maxAge {
				continue
			}
		}
		if item.ShouldShow != nil && !item.ShouldShow(ctx, eval) {
			continue
		}
		if !found || item.Priority > best.Priority {
			best = item
			found = true
		}
	}
	return best, eval, false, found
}

func (m *Manager) registeredHomepageHighlights() []HomepageHighlight {
	if m.homepageHighlightsOverride != nil {
		return m.homepageHighlightsOverride
	}
	return builtinHomepageHighlights()
}

func (m *Manager) homepageHighlightOwnerInstance() *Instance {
	m.homepageHighlightOwnerOnce.Do(func() {
		m.homepageHighlightOwner = &Instance{
			IsSystemPlugin: true,
			Metadata: Metadata{
				Id:   homepageHighlightOwnerPluginID,
				Name: "Wox",
			},
		}
	})
	return m.homepageHighlightOwner
}

func (m *Manager) buildHomepageHighlightResult(ctx context.Context, query Query) (QueryResult, bool) {
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	highlight, eval, isDebugPreview, ok := resolveActiveHomepageHighlight(
		ctx,
		m.registeredHomepageHighlights(),
		woxSetting,
		updater.CURRENT_VERSION,
		util.IsDev(),
		time.Now(),
	)
	if !ok {
		return QueryResult{}, false
	}

	result := highlight.BuildResult(ctx, eval)
	result.Id = homepageHighlightResultIDPrefix + highlight.ID
	result.IdentityKey = highlight.ID
	result.isHomepageHighlight = true
	result.skipDefaultSelection = true

	dismissAndRemove := func(actionCtx context.Context, resultID string) {
		m.dismissHomepageHighlight(actionCtx, highlight.ID, isDebugPreview)
		if resultID == "" {
			resultID = result.Id
		}
		m.removeHomepageHighlightRow(actionCtx, resultID)
	}

	hasDismissAction := false
	for idx := range result.Actions {
		if result.Actions[idx].Id == systemActionDismissHomepageHighlightID {
			hasDismissAction = true
		}
		origAction := result.Actions[idx].Action
		if origAction != nil {
			result.Actions[idx].Action = func(actionCtx context.Context, ac ActionContext) {
				m.dismissHomepageHighlight(actionCtx, highlight.ID, isDebugPreview)
				origAction(actionCtx, ac)
				resultID := ac.ResultId
				if resultID == "" {
					resultID = result.Id
				}
				m.removeHomepageHighlightRow(actionCtx, resultID)
			}
		}
		origSubmit := result.Actions[idx].OnSubmit
		if origSubmit != nil {
			result.Actions[idx].OnSubmit = func(actionCtx context.Context, fac FormActionContext) {
				m.dismissHomepageHighlight(actionCtx, highlight.ID, isDebugPreview)
				origSubmit(actionCtx, fac)
				resultID := fac.ResultId
				if resultID == "" {
					resultID = result.Id
				}
				m.removeHomepageHighlightRow(actionCtx, resultID)
			}
		}
	}

	if !hasDismissAction {
		result.Actions = append(result.Actions, QueryResultAction{
			Id:                     systemActionDismissHomepageHighlightID,
			Name:                   "i18n:homepage_highlight_action_dismiss",
			Icon:                   icons.Get(icons.ActionHide),
			IsSystemAction:         true,
			PreventHideAfterAction: true,
			Action: func(actionCtx context.Context, ac ActionContext) {
				dismissAndRemove(actionCtx, ac.ResultId)
			},
		})
	}

	return result, true
}

func (m *Manager) dismissHomepageHighlight(ctx context.Context, id string, isDebugPreview bool) {
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting == nil {
		return
	}
	if isDebugPreview {
		if woxSetting.DebugHomepageHighlight != nil {
			if err := woxSetting.DebugHomepageHighlight.Set(""); err != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("failed to clear debug homepage highlight: %s", err.Error()))
			}
		}
		return
	}
	if woxSetting.DismissedHomepageHighlights == nil {
		return
	}
	existing := woxSetting.DismissedHomepageHighlights.Get()
	if slices.Contains(existing, id) {
		return
	}
	updated := append(slices.Clone(existing), id)
	if err := woxSetting.DismissedHomepageHighlights.Set(updated); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to persist dismissed homepage highlight %s: %s", id, err.Error()))
	}
}

func (m *Manager) removeHomepageHighlightRow(ctx context.Context, resultID string) {
	if m == nil || m.resultStore == nil || resultID == "" {
		return
	}
	sessionID, queryID := util.GetContextSessionId(ctx), util.GetContextQueryId(ctx)
	var cache *QueryResultCache
	var found bool
	if sessionID != "" {
		cache, found = m.resultStore.findInSession(sessionID, queryID, resultID)
	} else if queryID == "" {
		cache, found = m.resultStore.findByID(resultID)
	}
	if !found || cache == nil {
		return
	}
	removeCtx := util.WithQueryIdContext(util.WithSessionContext(ctx, cache.Query.SessionId), cache.Query.Id)
	if ui := m.GetUI(); ui != nil {
		ui.RemoveResult(removeCtx, RemoveResultOption{ResultId: resultID})
	}
	if set, ok := m.resultStore.getQuery(cache.Query.SessionId, cache.Query.Id); ok {
		set.Results.Compute(resultID, func(current *QueryResultCache, exists bool) (*QueryResultCache, bool) {
			return current, exists && current != cache
		})
	}
}
