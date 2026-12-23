package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"wox/i18n"
	"wox/setting"
	"wox/updater"
	"wox/util"

	"github.com/Masterminds/semver/v3"
)

type FeatureTipScope string

const (
	FeatureTipScopeHomepage                  FeatureTipScope = "homepage"
	FeatureTipScopeUniversal                 FeatureTipScope = "universal"
	preTrackingFeatureTipUpgradeFrom                         = "0.0.0"
	defaultUpgradeFeatureTipExpiresAfterDays                 = 2
)

// FeatureTip is a built-in hint outside the result list. Only its translated view crosses into the launcher.
type FeatureTip struct {
	ID, NameKey, MessageKey  string
	Scope                    FeatureTipScope
	Priority, MaxImpressions int
	Upgrade                  *FeatureTipUpgrade
	ShouldShow               func(context.Context, FeatureTipContext) bool
	Actions                  []FeatureTipAction
}

type FeatureTipContext struct{ HasAutomaticResult bool }

type FeatureTipUpgrade struct {
	IntroducedInVersion string
	// Zero uses the default upgrade window. Negative values never expire.
	ExpiresAfterDays int
}

type FeatureTipAction struct {
	ID, LabelKey string
	Run          func(context.Context) error
}

type FeatureTipInfo struct{ ID, NameKey string }
type FeatureTipActionView struct{ ID, Label string }
type FeatureTipView struct {
	ID, Message string
	Actions     []FeatureTipActionView
}

type StartPageRequest struct {
	SessionID, QueryID, ShowID string
	Page                       setting.StartPage
}

type StartPageResponse struct {
	Results []QueryResultUI
	Tip     *FeatureTipView
}

type FeatureTipRef struct {
	StartPageRequest
	TipID string
}

// SyncFeatureTipVersion updates persisted version transition state on startup.
func SyncFeatureTipVersion(ctx context.Context, currentVersion string) {
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting == nil || woxSetting.FeatureTipVersion == nil {
		return
	}

	next, changed := evaluateFeatureTipVersion(
		woxSetting.FeatureTipVersion.Get(),
		currentVersion,
		woxSetting.OnboardingFinished != nil && woxSetting.OnboardingFinished.Get(),
		util.GetSystemTimestamp(),
	)
	if !changed {
		return
	}
	if err := woxSetting.FeatureTipVersion.Set(next); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to persist feature tip version state: %s", err.Error()))
	}
}

// ListFeatureTips returns metadata for all built-in feature tips.
func ListFeatureTips() []FeatureTipInfo {
	items := builtinFeatureTips()
	infos := make([]FeatureTipInfo, 0, len(items))
	for _, item := range items {
		infos = append(infos, FeatureTipInfo{
			ID:      item.ID,
			NameKey: item.NameKey,
		})
	}
	return infos
}

// validateFeatureTips checks the built-in registry, including bounded universal tips.
func validateFeatureTips(items []FeatureTip) error {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" || id != item.ID {
			return fmt.Errorf("invalid feature tip id %q", item.ID)
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("duplicate feature tip id %q", id)
		}
		seen[id] = struct{}{}
		if item.NameKey == "" || item.MessageKey == "" || len(item.Actions) > 2 || item.MaxImpressions < 0 {
			return fmt.Errorf("invalid feature tip %q", id)
		}
		if item.Scope != FeatureTipScopeHomepage && (item.Scope != FeatureTipScopeUniversal || item.MaxImpressions == 0) {
			return fmt.Errorf("invalid feature tip scope or limit for %q", id)
		}
		for i, action := range item.Actions {
			if action.ID == "" || action.LabelKey == "" || action.Run == nil || (i > 0 && action.ID == item.Actions[0].ID) {
				return fmt.Errorf("invalid feature tip action for %q", id)
			}
		}
	}
	return nil
}

// evaluateFeatureTipVersion preserves the upgrade date across same-version restarts.
func evaluateFeatureTipVersion(current setting.FeatureTipVersion, currentVersion string, onboardingFinished bool, nowMs int64) (setting.FeatureTipVersion, bool) {
	cur := strings.TrimSpace(currentVersion)
	if cur == "" {
		return current, false
	}

	last := strings.TrimSpace(current.LastSeenVersion)
	if last == "" {
		if !onboardingFinished {
			return setting.FeatureTipVersion{LastSeenVersion: cur}, true
		}
		// Existing users upgrading from a build before version tracking was added.
		return setting.FeatureTipVersion{
			LastSeenVersion:    cur,
			UpgradeFromVersion: preTrackingFeatureTipUpgradeFrom,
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
			return setting.FeatureTipVersion{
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
		// Downgrades clear stale upgrade state so old tips do not resurface.
		return setting.FeatureTipVersion{LastSeenVersion: cur}, true
	}

	return setting.FeatureTipVersion{LastSeenVersion: cur}, true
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

// eligible retains the historical upgrade semantics, including prerelease comparisons.
func (u *FeatureTipUpgrade) eligible(state setting.FeatureTipVersion, version string, now time.Time) bool {
	if strings.TrimSpace(state.UpgradeFromVersion) == "" || !sameSemverOrRaw(state.UpgradeToVersion, version) {
		return false
	}
	if u.IntroducedInVersion != "" && compareCoreVersion(state.UpgradeFromVersion, u.IntroducedInVersion) >= 0 {
		return false
	}
	days := u.ExpiresAfterDays
	if days == 0 {
		days = defaultUpgradeFeatureTipExpiresAfterDays
	}
	return days < 0 || state.UpgradeDetectedAt <= 0 || now.Sub(time.UnixMilli(state.UpgradeDetectedAt)) <= time.Duration(days)*24*time.Hour
}

// Only the primary launcher has a tip slot. Serialize selection with acknowledgements
// so a new wake cannot reuse an impression while the previous write is pending.
type featureTipSession struct {
	mu     sync.Mutex
	active FeatureTipRef
	tip    FeatureTip
	debug  bool
	showID string
	shown  []string
	closed bool
}

// selectTip runs under the session lock. Refreshes during the last eligible wake
// can still show the same tip after the counter reaches its limit.
func (f *featureTipSession) selectTip(ctx context.Context, req StartPageRequest, items []FeatureTip, eval FeatureTipContext, settings *setting.WoxSetting, dev bool, now time.Time) *FeatureTipView {
	if f.showID != req.ShowID {
		f.showID, f.shown, f.closed = req.ShowID, nil, false
	}
	f.active = FeatureTipRef{}
	if f.closed || req.ShowID == "" {
		return nil
	}
	debugID := ""
	if dev {
		debugID = settings.DebugHomepageHighlight.Get()
	}
	usage := settings.FeatureTipUsage.Get()
	dismissed := settings.DismissedHomepageHighlights.Get()
	var best *FeatureTip
	for i := range items {
		item := &items[i]
		switch item.Scope {
		case FeatureTipScopeHomepage:
			if req.Page != setting.StartPageHomepage {
				continue
			}
		case FeatureTipScopeUniversal:
			if item.MaxImpressions <= 0 {
				continue
			}
		default:
			continue
		}
		if debugID != "" && debugID == item.ID {
			best = item
			break
		}
		if !settings.OnboardingFinished.Get() || slices.Contains(dismissed, item.ID) || (best != nil && best.Priority >= item.Priority) {
			continue
		}
		if item.Upgrade != nil && !item.Upgrade.eligible(settings.FeatureTipVersion.Get(), updater.CURRENT_VERSION, now) {
			continue
		}
		if item.MaxImpressions > 0 && !slices.Contains(f.shown, item.ID) && slices.ContainsFunc(usage.Impressions, func(v setting.FeatureTipImpression) bool {
			return v.ID == item.ID && v.Count >= item.MaxImpressions
		}) {
			continue
		}
		if item.ShouldShow == nil || item.ShouldShow(ctx, eval) {
			best = item
		}
	}
	if best == nil {
		return nil
	}
	f.active = FeatureTipRef{StartPageRequest: req, TipID: best.ID}
	f.tip, f.debug = *best, best.ID == debugID
	lang := i18n.GetI18nManager()
	view := &FeatureTipView{ID: best.ID, Message: lang.TranslateWox(ctx, best.MessageKey)}
	for _, action := range best.Actions {
		view.Actions = append(view.Actions, FeatureTipActionView{ID: action.ID, Label: lang.TranslateWox(ctx, action.LabelKey)})
	}
	return view
}

// QueryStartPage avoids touching homepage history and plugin restoration on a blank page.
func (m *Manager) QueryStartPage(ctx context.Context, req StartPageRequest) StartPageResponse {
	var response StartPageResponse
	if ctx.Err() != nil {
		return response
	}
	var eval FeatureTipContext
	if req.Page == setting.StartPageHomepage {
		response.Results = m.queryHomepage(ctx, req.SessionID, req.QueryID, &eval)
	} else {
		m.HandleQueryLifecycle(ctx, Query{Id: req.QueryID, SessionId: req.SessionID, Type: QueryTypeInput}, nil)
	}
	if req.ShowID == "" || util.IsHeadlessSession(req.SessionID) || ctx.Err() != nil {
		return response
	}
	items := m.featureTipsOverride
	if items == nil {
		items = builtinFeatureTips()
	}
	f := &m.featureTips
	f.mu.Lock()
	defer f.mu.Unlock()
	if !m.currentTipQuery(req) || ctx.Err() != nil {
		return response
	}
	response.Tip = f.selectTip(ctx, req, items, eval, setting.GetSettingManager().GetWoxSetting(ctx), util.IsDev(), time.Now())
	return response
}

func (m *Manager) currentTipQuery(req StartPageRequest) bool {
	latest, ok := m.presentation.latestSessionQueries.Load(req.SessionID)
	return ok && latest == req.QueryID
}

// FeatureTipPresented consumes a limited impression only after native presentation.
func (m *Manager) FeatureTipPresented(ctx context.Context, ref FeatureTipRef) error {
	f := &m.featureTips
	f.mu.Lock()
	defer f.mu.Unlock()
	if ref.TipID == "" || f.active != ref || f.debug || f.tip.MaxImpressions == 0 || slices.Contains(f.shown, ref.TipID) || !m.currentTipQuery(ref.StartPageRequest) {
		return nil
	}
	store := setting.GetSettingManager().GetWoxSetting(ctx).FeatureTipUsage
	usage := store.Get()
	usage.Impressions = slices.Clone(usage.Impressions)
	index := slices.IndexFunc(usage.Impressions, func(v setting.FeatureTipImpression) bool { return v.ID == ref.TipID })
	if index < 0 {
		usage.Impressions = append(usage.Impressions, setting.FeatureTipImpression{ID: ref.TipID, Count: 1})
	} else {
		usage.Impressions[index].Count++
	}
	if err := store.Set(usage); err != nil {
		return err
	}
	f.shown = append(f.shown, ref.TipID)
	return nil
}

// FinishFeatureTip treats the close control and every valid link as an explicit
// dismissal. Never invoke application actions while holding the session lock.
func (m *Manager) FinishFeatureTip(ctx context.Context, ref FeatureTipRef, actionID string) error {
	f := &m.featureTips
	f.mu.Lock()
	if ref.TipID == "" || f.active != ref || !m.currentTipQuery(ref.StartPageRequest) {
		f.mu.Unlock()
		return context.Canceled
	}
	var run func(context.Context) error
	if actionID != "" {
		for _, action := range f.tip.Actions {
			if action.ID == actionID {
				run = action.Run
				break
			}
		}
		if run == nil {
			f.mu.Unlock()
			return fmt.Errorf("unknown feature tip action %q", actionID)
		}
	}
	f.active = FeatureTipRef{}
	f.closed = true
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	var err error
	if f.debug {
		err = settings.DebugHomepageHighlight.Set("")
	} else if ids := settings.DismissedHomepageHighlights.Get(); !slices.Contains(ids, ref.TipID) {
		err = settings.DismissedHomepageHighlights.Set(append(slices.Clone(ids), ref.TipID))
	}
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if run != nil {
		return run(ctx)
	}
	return nil
}
