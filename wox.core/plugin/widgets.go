package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"wox/cloudsync"
	"wox/common"
	"wox/common/widget"
	"wox/plugin/scheduler"
	"wox/setting/definition"
	"wox/util"
	"wox/util/diagnostic"
)

type WidgetProvider interface {
	GetWidgetSnapshots(context.Context, widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error)
}
type WidgetActionProvider interface {
	RunWidgetAction(context.Context, widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error)
}

// ValidateWidgets checks declarations without starting the plugin.
func (m *Metadata) ValidateWidgets() error {
	ids := map[string]bool{}
	for _, d := range m.Widgets {
		if d.RefreshIntervalSeconds != 0 && (d.RefreshIntervalSeconds < 10 || int64(d.RefreshIntervalSeconds) > (1<<63-1)/int64(time.Second)) {
			return fmt.Errorf("widget %q has an invalid RefreshIntervalSeconds", d.Id)
		}
		if d.Id == "" || d.Id != strings.TrimSpace(d.Id) || ids[d.Id] || d.Name == "" || !d.Template.Valid() || !IsAllSupportedOS(d.SupportedOS) {
			return fmt.Errorf("invalid widget declaration %q", d.Id)
		}
		for _, os := range d.SupportedOS {
			if len(m.SupportedOS) > 0 && !slices.ContainsFunc(m.SupportedOS, func(name string) bool { return canonicalPluginOS(name) == canonicalPluginOS(os) }) {
				return fmt.Errorf("widget %q declares unsupported plugin OS %q", d.Id, os)
			}
		}
		ids[d.Id] = true
		keys := map[string]bool{}
		for _, field := range d.SettingDefinitions {
			switch field.Type {
			case definition.PluginSettingDefinitionTypeTextBox, definition.PluginSettingDefinitionTypeCheckBox, definition.PluginSettingDefinitionTypeSelect:
			default:
				return fmt.Errorf("widget %s: unsupported setting %s", d.Id, field.Type)
			}
			if field.Value == nil || field.Value.GetKey() == "" || keys[field.Value.GetKey()] {
				return fmt.Errorf("widget %s: invalid setting key", d.Id)
			}
			keys[field.Value.GetKey()] = true
		}
	}
	return nil
}

type widgetSurface uint8

const (
	widgetSurfaceHomepage widgetSurface = iota
	widgetSurfaceDesktop
)

type widgetAttempt struct {
	// The periodic clock is independent of snapshot delivery and network latency.
	periodicAt     time.Time
	lastError      string
	pendingManual  bool
	pendingResize  bool
	manualInFlight bool
	inFlight       context.Context
	next           time.Time
	failures       int
}
type widgetJob struct {
	candidate   bool
	slot        time.Time
	instance    widget.Instance
	declaration widget.Declaration
	surface     widgetSurface
	revision    uint64
}
type widgetRefresh struct {
	parent context.Context
	key    widgetBatchKey
	jobs   []widgetJob
}

type widgetBatchKey struct {
	inst    *Instance
	surface widgetSurface
	reason  widget.Reason
}

// Widgets serializes layout edits with snapshot commits. Published layouts are immutable.
type desktopActionState struct {
	active       int
	changedQuery bool
}

// Homepage and desktop surfaces share the attempt table and validation pipeline while
// keeping independent cancellation contexts and revisions so hiding one never aborts the other.
type Widgets struct {
	manager              *Manager
	store                func() widgetLayoutStore
	desktopStore         func() desktopWidgetLayoutStore
	validateChart        func(*widget.Chart) error
	mu                   sync.Mutex
	visible              bool
	revision             uint64
	batchCtx             context.Context
	cancelBatches        context.CancelFunc
	visibleBatchCtx      context.Context
	cancelVisibleBatches context.CancelFunc
	pendingOpen          *time.Timer
	desktopRevision      uint64
	desktopBatchCtx      context.Context
	cancelDesktopBatches context.CancelFunc
	attempts             *util.HashMap[string, widgetAttempt]
	desktopActions       *util.HashMap[string, desktopActionState]
	changed              func()
	previewChanged       func()
	desktopChanged       func()
}

func (h *Widgets) beginDesktopAction(pluginID string) func() {
	if h == nil || h.desktopActions == nil || pluginID == "" {
		return func() {}
	}
	h.desktopActions.Compute(pluginID, func(v desktopActionState, _ bool) (desktopActionState, bool) {
		v.active++
		return v, true
	})
	return func() {
		h.desktopActions.Compute(pluginID, func(v desktopActionState, exists bool) (desktopActionState, bool) {
			if !exists {
				return v, false
			}
			v.active--
			if v.active <= 0 {
				return desktopActionState{}, false
			}
			return v, true
		})
	}
}

func (h *Widgets) onDesktopActionChangeQuery(pluginID string) bool {
	if h == nil || h.desktopActions == nil || pluginID == "" {
		return false
	}
	matched := false
	h.desktopActions.Compute(pluginID, func(v desktopActionState, exists bool) (desktopActionState, bool) {
		if !exists || v.active <= 0 {
			return v, exists
		}
		v.changedQuery = true
		matched = true
		return v, true
	})
	return matched
}

func (h *Widgets) desktopActionChangedQuery(pluginID string) bool {
	if h == nil || h.desktopActions == nil || pluginID == "" {
		return false
	}
	v, exists := h.desktopActions.Load(pluginID)
	return exists && v.active > 0 && v.changedQuery
}

// SetChartValidator connects the native chart schema at UI initialization.
func (h *Widgets) SetChartValidator(validate func(*widget.Chart) error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.validateChart = validate
}

type widgetLayoutStore interface {
	Get() widget.Layout
	Set(widget.Layout) error
	SetLocal(widget.Layout) error
	DeleteLocal() error
}

type desktopWidgetLayoutStore interface {
	Get() widget.DesktopLayout
	SetLocal(widget.DesktopLayout) error
}

// Failed distinguishes an empty first load from a provider that failed to return data.
func (h *Widgets) Failed(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	attempt, _ := h.attempts.Load(id)
	return attempt.failures > 0
}

// LastError is process-local diagnostic detail. It does not replace the last successful snapshot.
func (h *Widgets) LastError(id string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	attempt, _ := h.attempts.Load(id)
	return attempt.lastError
}

func (h *Widgets) Layout() widget.Layout { return h.store().Get() }

func (h *Widgets) DesktopLayout() widget.DesktopLayout {
	if h.desktopStore == nil {
		return widget.DesktopLayout{}
	}
	return h.desktopStore().Get()
}

// WidgetCandidate pairs a declaration with its installed provider's identity and settings action.
type WidgetCandidate struct {
	PluginId, PluginName, PluginNameEn string
	PluginIcon                         common.WoxImage
	NameEn                             string
	PluginSettingsAction               *QueryResultAction
	widget.Declaration
}

// localizedWidget returns a display copy when the declaration supports this platform.
func (i *Instance) localizedWidget(ctx context.Context, d widget.Declaration) (widget.Declaration, bool) {
	if len(d.SupportedOS) > 0 && !IsAnySupportedInCurrentOS(d.SupportedOS) {
		return widget.Declaration{}, false
	}
	d.Name = common.I18nString(i.TranslateMetadataText(ctx, d.Name))
	d.Description = common.I18nString(i.TranslateMetadataText(ctx, d.Description))
	d.Title = common.I18nString(strings.TrimSpace(i.TranslateMetadataText(ctx, d.Title)))
	if d.TitleIcon = strings.TrimSpace(d.TitleIcon); d.TitleIcon != "" {
		d.TitleIcon = widgetImage(ctx, d.TitleIcon, i.PluginDirectory)
	}
	d.PreviewMetrics = slices.Clone(d.PreviewMetrics)
	for n := range d.PreviewMetrics {
		metric := &d.PreviewMetrics[n]
		metric.Label = i.TranslateMetadataText(ctx, common.I18nString(metric.Label))
		metric.Subtitle = i.TranslateMetadataText(ctx, common.I18nString(metric.Subtitle))
		metric.Tooltip = i.TranslateMetadataText(ctx, common.I18nString(metric.Tooltip))
		metric.Icon = widgetImage(ctx, metric.Icon, i.PluginDirectory)
		metric.Accessories = slices.Clone(metric.Accessories)
		for idx := range metric.Accessories {
			acc := &metric.Accessories[idx]
			acc.Text = i.TranslateMetadataText(ctx, common.I18nString(acc.Text))
			acc.Tooltip = i.TranslateMetadataText(ctx, common.I18nString(acc.Tooltip))
			acc.Icon = widgetImage(ctx, acc.Icon, i.PluginDirectory)
		}
	}
	return d, true
}

// WidgetDeclarations returns this platform's widgets with localized names and descriptions.
func (i *Instance) WidgetDeclarations(ctx context.Context) []widget.Declaration {
	var widgets []widget.Declaration
	for _, d := range i.Metadata.Widgets {
		if localized, ok := i.localizedWidget(ctx, d); ok {
			widgets = append(widgets, localized)
		}
	}
	return widgets
}

// Catalog only inspects installed metadata, so opening Settings cannot activate an interpreter.
func (h *Widgets) Catalog(ctx context.Context) []WidgetCandidate {
	var all []WidgetCandidate
	for _, i := range h.manager.GetPluginInstances() {
		if len(i.Metadata.Widgets) == 0 || pluginInstanceDisabled(i) {
			continue
		}
		settingsAction := h.manager.newOpenPluginSettingAction(ctx, i)
		pluginName, pluginNameEn := i.GetName(ctx), i.Metadata.GetNameEn(ctx)
		pluginIcon := pluginIdentityIcon(i)
		for _, raw := range i.Metadata.Widgets {
			d, ok := i.localizedWidget(ctx, raw)
			if !ok {
				continue
			}
			if d.Icon == "" {
				d.Icon = i.Metadata.Icon
			}
			d.Icon = widgetImage(ctx, d.Icon, i.PluginDirectory)
			d.SettingDefinitions = slices.Clone(d.SettingDefinitions)
			for idx, item := range d.SettingDefinitions {
				item.Value = item.Value.Translate(func(ctx context.Context, key string) string {
					return i.TranslateMetadataText(ctx, common.I18nString(key))
				})
				d.SettingDefinitions[idx] = item
			}
			all = append(all, WidgetCandidate{
				PluginId: i.Metadata.Id, PluginName: pluginName, PluginNameEn: pluginNameEn, PluginIcon: pluginIcon,
				NameEn: i.Metadata.translateEn(ctx, raw.Name), PluginSettingsAction: &settingsAction, Declaration: d,
			})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].PluginName == all[j].PluginName {
			return all[i].Name < all[j].Name
		}
		return all[i].PluginName < all[j].PluginName
	})
	return all
}

// widgetImage resolves plugin-relative artwork while its owning installation is known.
func widgetImage(ctx context.Context, value, dir string) string {
	image, err := common.ParseWoxImage(value)
	if err != nil {
		return value
	}
	return common.ConvertRelativePathToAbsolutePath(ctx, image, dir).String()
}

func (h *Widgets) declaration(c widget.Instance) (*Instance, widget.Declaration, bool) {
	inst := h.manager.GetPluginInstanceById(c.PluginId)
	if inst != nil && !pluginInstanceDisabled(inst) {
		for _, d := range inst.Metadata.Widgets {
			if d.Id == c.WidgetId && (len(d.SupportedOS) == 0 || IsAnySupportedInCurrentOS(d.SupportedOS)) {
				return inst, d, true
			}
		}
	}
	return nil, widget.Declaration{}, false
}

// Edit applies a layout mutation to the newest saved snapshots. Structural and configuration
// changes invalidate outstanding requests so old settings can never overwrite a newer card.
func (h *Widgets) Edit(edit func(*widget.Layout) error) error {
	defer h.manager.lifecycle.wakePeriodic()
	// Remote apply takes the sync lock before the widget lock. Release both
	// before dispatching observers, which may call back into settings.
	var oldLayout, l widget.Layout
	var cb func()
	var presentationOnly bool
	var resizedIDs []string
	err := cloudsync.WithLocalSyncMutation(func() error {
		h.mu.Lock()
		defer h.mu.Unlock()
		oldLayout = h.Layout()
		l = oldLayout
		l.RowBreaks = slices.Clone(oldLayout.RowBreaks)
		l.Instances = slices.Clone(l.Instances)
		for n := range l.Instances {
			l.Instances[n].Settings = maps.Clone(l.Instances[n].Settings)
		}
		err := edit(&l)
		presentationOnly = oldLayout.Enabled == l.Enabled && len(oldLayout.Instances) == len(l.Instances)
		if err == nil {
			err = l.Validate()
		}
		if err == nil {
			for n, c := range l.Instances {
				prev := oldLayout.Index(c.Id)
				if prev < 0 {
					presentationOnly = false
					continue
				}
				old := oldLayout.Instances[prev]
				if !maps.Equal(old.Settings, c.Settings) || old.WidgetId != c.WidgetId || old.PluginId != c.PluginId {
					l.Instances[n].Snapshot = nil
					l.Instances[n].UpdatedAt = time.Time{}
					presentationOnly = false
				}
				if old.Background != c.Background || old.Snapshot != c.Snapshot || !old.UpdatedAt.Equal(c.UpdatedAt) {
					presentationOnly = false
				}
				if old.Width != c.Width && l.Instances[n].Snapshot != nil {
					resizedIDs = append(resizedIDs, c.Id)
				}
			}
		}
		if err == nil {
			err = h.store().Set(l)
		}
		cb = h.notifyObserversLocked()
		if err == nil && !presentationOnly {
			h.invalidateRequestsLocked()
			for _, old := range oldLayout.Instances {
				if l.Index(old.Id) < 0 {
					h.attempts.Delete(old.Id)
				}
			}
			for _, c := range l.Instances {
				if c.Snapshot == nil {
					h.attempts.Delete(c.Id)
				}
			}
		}
		return err
	})
	if err == nil {
		if cb != nil {
			cb()
		}
		// A divider or reorder keeps cached snapshots and in-flight batches alive; resized cards
		// still request a resize refresh while visible so width-aware providers can reformat.
		if presentationOnly {
			h.refreshSurfaceResized(widgetSurfaceHomepage, resizedIDs)
			return nil
		}
		if !oldLayout.Enabled && l.Enabled {
			h.refreshSurface(widgetSurfaceHomepage, widget.Open, nil, "")
		} else {
			h.refreshSurface(widgetSurfaceHomepage, widget.Interval, nil, "")
			for _, c := range l.Instances {
				if c.Snapshot == nil {
					_, d, ok := h.declaration(c)
					if ok && d.RefreshIntervalSeconds == 0 {
						h.refreshSurface(widgetSurfaceHomepage, widget.Open, map[string]bool{c.Id: true}, "")
					}
				}
			}
			h.refreshSurfaceResized(widgetSurfaceHomepage, resizedIDs)
		}
	}
	return err
}

// EditDesktop applies a desktop layout mutation against the latest stored layout.
// Position, layer, lock, and auto-page edits stay presentation-only and never cancel or trigger RPCs.
func (h *Widgets) EditDesktop(edit func(*widget.DesktopLayout) error) error {
	defer h.manager.lifecycle.wakePeriodic()
	if h.desktopStore == nil {
		return errors.New("desktop widgets store is unavailable")
	}
	h.mu.Lock()
	oldLayout := h.DesktopLayout()
	l := oldLayout
	l.Instances = slices.Clone(oldLayout.Instances)
	for n := range l.Instances {
		l.Instances[n].Settings = maps.Clone(l.Instances[n].Settings)
		if l.Instances[n].Position != nil {
			pos := *l.Instances[n].Position
			l.Instances[n].Position = &pos
		}
	}
	err := edit(&l)
	presentationOnly := oldLayout.Enabled == l.Enabled && len(oldLayout.Instances) == len(l.Instances)
	var resizedIDs []string
	var needInitial []string
	if err == nil {
		if len(l.Instances) > widget.MaxDesktopCards {
			err = errors.New("desktop widget layout is full")
		}
		ids := map[string]bool{}
		for n := range l.Instances {
			c := &l.Instances[n]
			if c.Id == "" || ids[c.Id] || !c.SizePreset.Valid() || !c.Layer.Valid() || !c.AutoPage.Valid() || c.AutoPage == widget.AutoPageOnOpen {
				err = errors.New("invalid desktop widget layout")
				break
			}
			ids[c.Id] = true
			c.SizePreset = c.SizePreset.Normalized()
			c.Layer = c.Layer.Normalized()
			w, _ := c.SizePreset.Dimensions()
			c.Width = widget.DesktopVirtualWidth(w)
			prev := oldLayout.Index(c.Id)
			if prev < 0 {
				presentationOnly = false
				if c.Snapshot == nil {
					needInitial = append(needInitial, c.Id)
				}
				continue
			}
			old := oldLayout.Instances[prev]
			if !maps.Equal(old.Settings, c.Settings) || old.WidgetId != c.WidgetId || old.PluginId != c.PluginId {
				c.Snapshot = nil
				c.UpdatedAt = time.Time{}
				presentationOnly = false
				needInitial = append(needInitial, c.Id)
			}
			if old.AutoRefresh != c.AutoRefresh || old.Snapshot != c.Snapshot || !old.UpdatedAt.Equal(c.UpdatedAt) {
				presentationOnly = false
			}
			if old.Width != c.Width && c.Snapshot != nil {
				resizedIDs = append(resizedIDs, c.Id)
			}
		}
	}
	if err == nil {
		err = h.desktopStore().SetLocal(l)
	}
	cb := h.desktopChanged
	if err == nil && !presentationOnly {
		h.invalidateDesktopRequestsLocked()
		for _, old := range oldLayout.Instances {
			if l.Index(old.Id) < 0 {
				h.attempts.Delete(old.Id)
			}
		}
		for _, c := range l.Instances {
			if c.Snapshot == nil {
				h.attempts.Delete(c.Id)
				if !slices.Contains(needInitial, c.Id) {
					needInitial = append(needInitial, c.Id)
				}
			}
		}
	}
	desktopActive := l.Enabled && cb != nil
	h.mu.Unlock()
	if err == nil {
		if cb != nil {
			cb()
		}
		if presentationOnly {
			if desktopActive {
				h.refreshSurfaceResized(widgetSurfaceDesktop, resizedIDs)
			}
			return nil
		}
		if !desktopActive {
			return nil
		}
		if !oldLayout.Enabled && l.Enabled {
			h.refreshSurface(widgetSurfaceDesktop, widget.Open, nil, "")
		} else {
			h.refreshSurface(widgetSurfaceDesktop, widget.Interval, nil, "")
			if len(needInitial) > 0 {
				target := make(map[string]bool, len(needInitial))
				for _, id := range needInitial {
					target[id] = true
				}
				h.refreshSurface(widgetSurfaceDesktop, widget.Open, target, "")
			}
			h.refreshSurfaceResized(widgetSurfaceDesktop, resizedIDs)
		}
	}
	return err
}

// Layout and permission changes revoke even work that can run in the background.
func (h *Widgets) invalidateRequestsLocked() {
	if h.cancelBatches != nil {
		h.cancelBatches()
	}
	h.batchCtx, h.cancelBatches = context.WithCancel(util.NewTraceContext())
	h.revision++
	h.cancelVisibleRequestsLocked()
}

// Leaving the homepage only revokes batches that require a visible surface.
// Keep the other claims until their snapshots or failure deadlines are committed.
func (h *Widgets) cancelVisibleRequestsLocked() {
	if h.cancelVisibleBatches != nil {
		h.cancelVisibleBatches()
		h.visibleBatchCtx, h.cancelVisibleBatches = nil, nil
	}
	for _, c := range h.Layout().Instances {
		if a, ok := h.attempts.Load(c.Id); ok && a.inFlight != nil && a.inFlight.Err() != nil {
			a.inFlight = nil
			// A visibility transition can interrupt an explicitly requested refresh.
			a.pendingManual = a.pendingManual || a.manualInFlight
			a.manualInFlight = false
			h.attempts.Store(c.Id, a)
		}
	}
}

// invalidateDesktopRequestsLocked revokes previously claimed desktop work without touching homepage state.
func (h *Widgets) invalidateDesktopRequestsLocked() {
	if h.cancelDesktopBatches != nil {
		h.cancelDesktopBatches()
	}
	h.desktopBatchCtx, h.cancelDesktopBatches = context.WithCancel(util.NewTraceContext())
	h.desktopRevision++
	for _, c := range h.DesktopLayout().Instances {
		if a, ok := h.attempts.Load(c.Id); ok {
			a.inFlight = nil
			a.pendingManual = a.pendingManual || a.manualInFlight
			a.manualInFlight = false
			h.attempts.Store(c.Id, a)
		}
	}
}

// ObserveDesktop registers the desktop widget host callback independently of the launcher homepage.
func (h *Widgets) ObserveDesktop(changed func()) {
	h.mu.Lock()
	if (changed != nil) != (h.desktopChanged != nil) {
		defer h.manager.lifecycle.wakePeriodic()
	}
	opened := changed != nil && h.desktopChanged == nil && h.DesktopLayout().Enabled
	if changed == nil && h.desktopChanged != nil {
		h.invalidateDesktopRequestsLocked()
	}
	h.desktopChanged = changed
	h.mu.Unlock()
	if opened {
		h.refreshSurface(widgetSurfaceDesktop, widget.Open, nil, "")
	}
}

// Observe records when the primary launcher actually presents the homepage.
func (h *Widgets) Observe(visible bool, changed func()) {
	h.mu.Lock()
	if visible != h.visible {
		defer h.manager.lifecycle.wakePeriodic()
	}
	opened := visible && !h.visible && h.previewChanged == nil
	if !visible && h.visible && h.previewChanged == nil && h.cancelVisibleBatches != nil {
		h.cancelVisibleRequestsLocked()
	}
	h.visible = visible
	h.changed = changed
	if !visible && h.pendingOpen != nil {
		h.pendingOpen.Stop()
		h.pendingOpen = nil
	}
	if opened {
		opened = !h.deferOpenAfterQueryLocked()
	}
	h.mu.Unlock()
	if opened {
		h.refreshSurface(widgetSurfaceHomepage, widget.Open, nil, "")
	}
}

// A clear between keystrokes briefly exposes cached cards. Delay automatic open
// work until the existing query quiet period ends, without delaying manual actions.
func (h *Widgets) deferOpenAfterQueryLocked() bool {
	lastQuery := time.UnixMilli(h.manager.lastInteractiveQuery.Load())
	wait := time.Until(lastQuery.Add(queryQuietPeriod))
	if wait <= 0 || wait > queryQuietPeriod {
		return false
	}

	var timer *time.Timer
	timer = time.AfterFunc(wait, func() {
		h.mu.Lock()
		if h.pendingOpen != timer {
			h.mu.Unlock()
			return
		}
		h.pendingOpen = nil
		h.mu.Unlock()
		h.refreshSurfaceFiltered(true, false, widget.Open, nil, "", true)
		h.manager.lifecycle.wakePeriodic()
	})
	h.pendingOpen = timer
	return true
}

// ObservePreview keeps pinned cards live while their Settings editor is visible,
// including when the user has turned off the homepage strip.
func (h *Widgets) ObservePreview(changed func()) {
	h.mu.Lock()
	if (changed != nil) != (h.previewChanged != nil) {
		defer h.manager.lifecycle.wakePeriodic()
	}
	opened := changed != nil && h.previewChanged == nil && (!h.visible || !h.Layout().Enabled)
	if changed == nil && h.previewChanged != nil {
		if !h.Layout().Enabled {
			h.invalidateRequestsLocked()
		} else if !h.visible {
			h.cancelVisibleRequestsLocked()
		}
	}
	h.previewChanged = changed
	h.mu.Unlock()
	if opened {
		h.refreshSurface(widgetSurfaceHomepage, widget.Open, nil, "")
	}
}

// Capture both callbacks under the lock and deliver after releasing it.
func (h *Widgets) notifyObserversLocked() func() {
	home, preview := h.changed, h.previewChanged
	if home == nil {
		return preview
	}
	if preview == nil {
		return home
	}
	return func() { home(); preview() }
}

// Hidden widgets only run through the per-instance background grant.
func (h *Widgets) refreshReasonLocked(reason widget.Reason) widget.Reason {
	if h.previewChanged == nil && (!h.visible || (reason == widget.Interval && h.pendingOpen != nil)) {
		return widget.Background
	}
	return reason
}

// Both dispatch and process inspection use the later of the refresh interval and failure backoff.
func (a widgetAttempt) refreshDeadline(c widget.Instance, intervalSeconds int, reason widget.Reason) (time.Time, bool) {
	if reason == widget.Background && !c.Background {
		return time.Time{}, false
	}
	if intervalSeconds == 0 && (reason == widget.Interval || reason == widget.Background) {
		return time.Time{}, false
	}
	at := a.next
	due := a.periodicAt
	if due.IsZero() {
		due = c.UpdatedAt.Add(time.Duration(intervalSeconds) * time.Second)
	}
	if intervalSeconds > 0 && due.After(at) {
		at = due
	}
	return at, true
}

type periodicCard struct {
	id          string
	declaration widget.Declaration
	window      scheduler.Window
}

// Compute eligibility and alignment from one layout revision for planning,
// inspection and dispatch. Only regular refreshes can move or anchor a peer.
func (h *Widgets) periodicCardsLocked(owner *Instance) map[*Instance][]periodicCard {
	cards := make(map[*Instance][]periodicCard)
	add := func(c widget.Instance, reason widget.Reason, slack time.Duration) {
		if owner != nil && c.PluginId != owner.Metadata.Id {
			return
		}
		i, d, ok := h.declaration(c)
		if !ok || (owner != nil && i != owner) || !widgetAvailable(i) || d.RefreshIntervalSeconds == 0 {
			return
		}
		attempt, _ := h.attempts.Load(c.Id)
		at, eligible := attempt.refreshDeadline(c, d.RefreshIntervalSeconds, reason)
		if !eligible || attempt.inFlight != nil {
			return
		}
		if attempt.failures > 0 || c.UpdatedAt.IsZero() || attempt.pendingManual || attempt.pendingResize {
			slack = 0
		}
		cards[i] = append(cards[i], periodicCard{id: c.Id, declaration: d, window: scheduler.Window{Due: at, Latest: at.Add(slack)}})
	}
	layout := h.Layout()
	if layout.Enabled || h.previewChanged != nil {
		reason := h.refreshReasonLocked(widget.Interval)
		slack := time.Second
		if reason == widget.Background {
			slack = 5 * time.Second
		}
		for _, c := range layout.Instances {
			add(c, reason, slack)
		}
	}
	desktop := h.DesktopLayout()
	if desktop.Enabled && h.desktopChanged != nil {
		for _, c := range desktop.Instances {
			if c.AutoRefresh {
				add(c.Instance, widget.Interval, 2*time.Second)
			}
		}
	}
	for i, group := range cards {
		anchor := i.scheduledCadence()
		if i.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
			// A same-period schedule can cover the next regular refresh early.
			// Keep an earlier fallback intact, including when the grant disappears.
			if anchor.Period == 0 {
				continue
			}
			if owner != nil {
				// claimSchedule advanced the clock before dispatch. A widget-only
				// wakeup must never pull work from a still-unclaimed schedule.
				if !i.process.scheduled.Load() {
					continue
				}
				anchor.Slot = anchor.Slot.Add(-anchor.Period)
			}
			for n, card := range group {
				if card.period() == anchor.Period && anchor.Slot.Before(card.window.Due) {
					group[n].window = scheduler.Window{Due: anchor.Slot, Latest: anchor.Slot}
				}
			}
			continue
		}
		// A non-divisible Scheduled interval must not prevent two cards
		// of the same period from sharing their own clock.
		clocks := make(map[time.Duration]scheduler.Cadence)
		for _, card := range group {
			period := card.period()
			if period == 0 || clocks[period].Period != 0 {
				continue
			}
			if anchor.Compatible(period) {
				clocks[period] = anchor
			} else {
				clocks[period] = widgetCadence(group, period, anchor)
			}
		}
		for n, card := range group {
			period := card.period()
			if period == 0 {
				continue
			}
			w := card.window
			due := clocks[period].Align(w.Due, period)
			group[n].window = scheduler.Window{Due: due, Latest: due.Add(w.Latest.Sub(w.Due))}
		}
	}
	return cards
}

// Exact requests cannot be used as recurring anchors.
func (c periodicCard) period() time.Duration {
	if c.window.Due.Equal(c.window.Latest) {
		return 0
	}
	return time.Duration(c.declaration.RefreshIntervalSeconds) * time.Second
}

// Only an armed and still authorized handler may shift widget deadlines.
func (i *Instance) scheduledCadence() scheduler.Cadence {
	p, d := i.process, i.Metadata.Lifecycle
	if p == nil || d == nil || d.Mode != LifecycleScheduled || !processPermissionAllowed(p.scheduledPermission) {
		return scheduler.Cadence{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.nextRun.IsZero() {
		return scheduler.Cadence{}
	}
	return scheduler.Cadence{Slot: p.nextRun, Period: time.Duration(d.IntervalSeconds) * time.Second}
}

// Prefer the shortest compatible active interval and a stable reference across reorders.
func widgetCadence(cards []periodicCard, target time.Duration, scheduled scheduler.Cadence) scheduler.Cadence {
	var clock scheduler.Cadence
	var id string
	for _, c := range cards {
		period := c.period()
		if period == 0 || target%period != 0 || scheduled.Compatible(period) {
			continue
		}
		if clock.Period == 0 || period < clock.Period || (period == clock.Period && c.id < id) {
			clock = scheduler.Cadence{Slot: c.window.Due, Period: period}
			id = c.id
		}
	}
	// Prefer a slightly later peer over wrapping by almost a full period
	// when snapshots finished just milliseconds apart.
	limit := clock.Slot.Add(min(clock.Period/2, 30*time.Second))
	for _, c := range cards {
		if c.period() == clock.Period && c.window.Due.After(clock.Slot) && !c.window.Due.After(limit) {
			clock.Slot = c.window.Due
		}
	}
	return clock
}

// Drop the layout lock before inspecting translated names or building the plan.
func (h *Widgets) visitPeriodic(visit func(*Instance, widget.Declaration, scheduler.Window)) {
	h.mu.Lock()
	cards := h.periodicCardsLocked(nil)
	h.mu.Unlock()
	for i, group := range cards {
		for _, card := range group {
			visit(i, card.declaration, card.window)
		}
	}
}

func (h *Widgets) appendProcessWakeups(ctx context.Context, runs map[string][]ProcessWakeup) {
	h.visitPeriodic(func(i *Instance, d widget.Declaration, w scheduler.Window) {
		id := i.Metadata.Id
		if _, ok := runs[id]; ok {
			runs[id] = append(runs[id], ProcessWakeup{Kind: ProcessWakeupWidget, Name: i.TranslateMetadataText(ctx, d.Name), At: w.Due})
		}
	})
}

// Refresh claims all currently due instances before launching one call per plugin.
func (h *Widgets) Refresh(reason widget.Reason, id string) {
	var ids map[string]bool
	if id != "" {
		ids = map[string]bool{id: true}
	}
	h.refreshFiltered(reason, ids, "", false)
}

// RefreshPluginVisible refreshes every pinned instance of one plugin while the
// homepage or Settings preview is open, so async state transitions (such as
// audio connecting -> playing) update cards without waking hidden plugins.
func (h *Widgets) RefreshPluginVisible(pluginID string) {
	if pluginID == "" {
		return
	}
	h.refreshFiltered(widget.Manual, nil, pluginID, true)
}

// refreshResized batches width-changed cards into one resize request per plugin while visible.
func (h *Widgets) refreshResized(ids []string) {
	if len(ids) == 0 {
		return
	}
	target := make(map[string]bool, len(ids))
	for _, id := range ids {
		target[id] = true
	}
	h.refreshFiltered(widget.Resize, target, "", true)
}

func (h *Widgets) refreshSurfaceResized(surface widgetSurface, ids []string) {
	if len(ids) == 0 {
		return
	}
	target := make(map[string]bool, len(ids))
	for _, id := range ids {
		target[id] = true
	}
	h.refreshSurfaceFiltered(surface == widgetSurfaceHomepage, surface == widgetSurfaceDesktop, widget.Resize, target, "", surface == widgetSurfaceHomepage)
}

func (h *Widgets) refreshFiltered(reason widget.Reason, ids map[string]bool, pluginID string, visibleOnly bool) {
	h.refreshSurfaceFiltered(true, true, reason, ids, pluginID, visibleOnly)
}

func (h *Widgets) refreshSurface(surface widgetSurface, reason widget.Reason, ids map[string]bool, pluginID string) {
	h.refreshSurfaceFiltered(surface == widgetSurfaceHomepage, surface == widgetSurfaceDesktop, reason, ids, pluginID, false)
}

func (h *Widgets) refreshSurfaceFiltered(includeHome, includeDesktop bool, reason widget.Reason, ids map[string]bool, pluginID string, visibleOnly bool) {
	unified := make(map[*Instance][]widgetRefresh)
	for _, group := range h.claimRefreshes(includeHome, includeDesktop, reason, ids, pluginID, visibleOnly, nil) {
		if i := group.key.inst; i.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
			unified[i] = append(unified[i], group)
			continue
		}
		util.Go(util.NewTraceContext(), "refresh widgets", func() { h.refreshGroup(group.parent, group.key.inst, group.key.surface, group.jobs, group.key.reason) })
	}
	for i, groups := range unified {
		util.Go(util.NewTraceContext(), "unified widget refresh", func() { h.refreshUnified(i, groups, false) })
	}
}

// Periodic work is bound to the original instance so a replacement cannot
// inherit a queued wakeup. Interactive requests use the current layout directly.
func (h *Widgets) claimRefreshes(includeHome, includeDesktop bool, reason widget.Reason, ids map[string]bool, pluginID string, visibleOnly bool, owner *Instance) []widgetRefresh {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	groups := map[widgetBatchKey][]widgetJob{}
	var aligned map[string]time.Time
	if owner != nil {
		aligned = make(map[string]time.Time)
		for _, card := range h.periodicCardsLocked(owner)[owner] {
			aligned[card.id] = card.window.Due
		}
	}
	manual := reason == widget.Manual
	resize := reason == widget.Resize
	immediate := manual || resize

	schedule := func(surface widgetSurface, c widget.Instance, jobReason widget.Reason, rev uint64) {
		if len(ids) > 0 && !ids[c.Id] {
			return
		}
		if pluginID != "" && c.PluginId != pluginID {
			return
		}
		inst, d, ok := h.declaration(c)
		if !ok || !widgetAvailable(inst) || (owner != nil && inst != owner) {
			return
		}
		attempt, _ := h.attempts.Load(c.Id)
		deadline, eligible := attempt.refreshDeadline(c, d.RefreshIntervalSeconds, jobReason)
		if !eligible {
			if manual {
				attempt.pendingManual = true
				h.attempts.Store(c.Id, attempt)
			}
			return
		}
		if attempt.inFlight != nil {
			if manual {
				attempt.pendingManual = true
				h.attempts.Store(c.Id, attempt)
			} else if resize {
				attempt.pendingResize = true
				h.attempts.Store(c.Id, attempt)
			}
			return
		}
		var slot time.Time
		if !immediate && !attempt.pendingManual && !attempt.pendingResize {
			if owner != nil {
				var planned bool
				deadline, planned = aligned[c.Id]
				if !planned {
					return
				}
			}
			if now.Before(deadline) {
				return
			}
			if owner != nil && !c.UpdatedAt.IsZero() && attempt.failures == 0 {
				slot = deadline
			}
		}
		if inst.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
			slot = time.Time{}
			if attempt.pendingManual {
				jobReason = widget.Manual
			} else if !manual && attempt.pendingResize {
				jobReason = widget.Resize
			}
		}
		key := widgetBatchKey{inst: inst, surface: surface, reason: jobReason}
		groups[key] = append(groups[key], widgetJob{instance: c, declaration: d, surface: surface, revision: rev, slot: slot})
	}

	if includeHome {
		// A fired timer can race with another clear after releasing the observer lock.
		if visibleOnly && reason == widget.Open && h.pendingOpen != nil {
			return nil
		}
		l := h.Layout()
		if (l.Enabled || h.previewChanged != nil) && len(l.Instances) > 0 && (!visibleOnly || h.visible || h.previewChanged != nil) {
			homeReason := h.refreshReasonLocked(reason)
			for _, c := range l.Instances {
				schedule(widgetSurfaceHomepage, c, homeReason, h.revision)
			}
		}
	}
	if includeDesktop {
		dl := h.DesktopLayout()
		if dl.Enabled && h.desktopChanged != nil && len(dl.Instances) > 0 {
			for _, c := range dl.Instances {
				if reason == widget.Interval && !c.AutoRefresh {
					continue
				}
				schedule(widgetSurfaceDesktop, c.Instance, reason, h.desktopRevision)
			}
		}
	}

	h.addRefreshCandidatesLocked(groups, owner, now)
	if len(groups) == 0 {
		return nil
	}
	if h.batchCtx == nil {
		h.batchCtx, h.cancelBatches = context.WithCancel(util.NewTraceContext())
	}
	if h.desktopBatchCtx == nil {
		h.desktopBatchCtx, h.cancelDesktopBatches = context.WithCancel(util.NewTraceContext())
	}
	refreshes := make([]widgetRefresh, 0, len(groups))
	for key, jobs := range groups {
		parent := h.batchCtx
		if key.surface == widgetSurfaceDesktop {
			parent = h.desktopBatchCtx
		} else if (immediate && !jobs[0].candidate) || key.reason == widget.Manual || key.reason == widget.Resize || slices.ContainsFunc(jobs, func(j widgetJob) bool {
			return !j.instance.Background || j.declaration.RefreshIntervalSeconds == 0
		}) {
			// A single provider call cannot outlive the strictest grant in the batch.
			if h.visibleBatchCtx == nil {
				h.visibleBatchCtx, h.cancelVisibleBatches = context.WithCancel(h.batchCtx)
			}
			parent = h.visibleBatchCtx
		}
		for _, job := range jobs {
			attempt, _ := h.attempts.Load(job.instance.Id)
			attempt.manualInFlight = (manual && !job.candidate) || attempt.pendingManual
			attempt.pendingManual = false
			attempt.pendingResize = false
			attempt.inFlight = parent
			h.attempts.Store(job.instance.Id, attempt)
		}
		refreshes = append(refreshes, widgetRefresh{parent: parent, key: key, jobs: jobs})
	}
	return refreshes
}

// widgetRequest overlays instance settings on today's defaults so a plugin upgrade
// can add a setting without rewriting the local layout.
func widgetRequest(c widget.Instance, d widget.Declaration) widget.Request {
	values := map[string]string{}
	for _, def := range d.SettingDefinitions {
		values[def.Value.GetKey()] = def.Value.GetDefaultValue()
	}
	maps.Copy(values, c.Settings)
	return widget.Request{InstanceId: c.Id, WidgetId: c.WidgetId, Width: c.Width, Settings: values}
}
func widgetAvailable(i *Instance) bool {
	return (i.Host == nil || !i.IsOfflineSuspended() && !util.IsThirdPartyPluginsDisabled()) && (i.process == nil || !i.process.manualStop.Load() && !i.process.suspended.Load())
}

// Resolve both labels from the provider's catalog before caching the snapshot.
// Providers may reuse the same actions across instances or refreshes.
func (m *Manager) translateWidgetActions(ctx context.Context, inst *Instance, actions []widget.Action) []widget.Action {
	translated := slices.Clone(actions)
	for idx := range translated {
		action := &translated[idx]
		action.SearchAliases = appendActionEnglishAlias(ctx, inst, action.Title, slices.Clone(action.SearchAliases))
		action.Title = m.translatePlugin(ctx, inst, action.Title)
		action.ToolbarTitle = m.translatePlugin(ctx, inst, action.ToolbarTitle)
	}
	return translated
}

// prepareWidgetSnapshot resolves provider-relative assets and translations on private copies before caching.
func (m *Manager) prepareWidgetSnapshot(ctx context.Context, inst *Instance, s widget.Snapshot) widget.Snapshot {
	image := func(src string) string { return widgetImage(ctx, src, inst.PluginDirectory) }
	tr := func(value string) string {
		if !strings.HasPrefix(value, "i18n:") {
			return value
		}
		return m.translatePlugin(ctx, inst, value)
	}
	spans := func(in []widget.TextSpan) []widget.TextSpan {
		out := slices.Clone(in)
		for i := range out {
			v := &out[i]
			v.Icon = image(v.Icon)
			v.Text = tr(v.Text)
			v.Tooltip = tr(v.Tooltip)
		}
		return out
	}
	chart := func(c widget.Chart) widget.Chart {
		c.ActionIds = slices.Clone(c.ActionIds)
		c.Props = slices.Clone(c.Props)
		c.Title = tr(c.Title)
		c.Accessories = spans(c.Accessories)
		if c.Series != nil {
			series := c.Series.Normalized()
			c.Series = &series
		}
		return c
	}
	metrics := func(in []widget.Metric) []widget.Metric {
		out := slices.Clone(in)
		for i := range out {
			v := &out[i]
			v.Icon = image(v.Icon)
			v.ActionIds = slices.Clone(v.ActionIds)
			v.Label = tr(v.Label)
			v.Subtitle = tr(v.Subtitle)
			v.Tooltip = tr(v.Tooltip)
			v.Accessories = spans(v.Accessories)
			if v.Fraction != nil {
				n := min(1, max(0, *v.Fraction))
				if math.IsNaN(n) {
					v.Fraction = nil
				} else {
					v.Fraction = &n
				}
			}
		}
		return out
	}
	s.CardActionIds = slices.Clone(s.CardActionIds)
	s.Title = tr(s.Title)
	s.TitleIcon = image(s.TitleIcon)
	s.TitleAccessory = spans(s.TitleAccessory)
	if s.EmptyState != nil {
		state := *s.EmptyState
		state.Title = tr(state.Title)
		state.Subtitle = tr(state.Subtitle)
		state.Icon = image(state.Icon)
		s.EmptyState = &state
	}
	if s.Status != nil {
		status := *s.Status
		status.Title = tr(status.Title)
		status.Description = tr(status.Description)
		s.Status = &status
	}
	if s.Timer != nil {
		clock := *s.Timer
		clock.Subtitle = tr(clock.Subtitle)
		s.Timer = &clock
	}
	s.Stats, s.Gauges = metrics(s.Stats), metrics(s.Gauges)
	if s.Chart != nil {
		c := chart(*s.Chart)
		s.Chart = &c
	}
	s.Charts = slices.Clone(s.Charts)
	for i := range s.Charts {
		s.Charts[i] = chart(s.Charts[i])
	}
	s.ChartPages = slices.Clone(s.ChartPages)
	for i := range s.ChartPages {
		p := &s.ChartPages[i]
		p.Chart = chart(p.Chart)
		p.Title = tr(p.Title)
		p.TitleIcon = image(p.TitleIcon)
		p.TitleAccessory = spans(p.TitleAccessory)
	}
	s.Items = slices.Clone(s.Items)
	for i := range s.Items {
		v := &s.Items[i]
		v.Icon = image(v.Icon)
		v.Title = tr(v.Title)
		v.Subtitle = tr(v.Subtitle)
		v.ActionIds = slices.Clone(v.ActionIds)
		v.IconTooltip = tr(v.IconTooltip)
		v.Accessories = spans(v.Accessories)
	}
	s.Actions = m.translateWidgetActions(ctx, inst, s.Actions)
	if s.Media != nil {
		media := *s.Media
		media.AppIcon = image(media.AppIcon)
		media.Cover = image(media.Cover)
		s.Media = &media
	}
	return s
}

// refreshGroup acquires one process lease for every due instance owned by this plugin and surface.
func (h *Widgets) refreshGroup(parent context.Context, i *Instance, surface widgetSurface, jobs []widgetJob, reason widget.Reason) {
	defer h.manager.lifecycle.wakePeriodic()
	ctx, cancel := context.WithTimeout(parent, h.manager.dynamicSnapshotRefreshTimeout(i))
	defer cancel()
	if h.manager.lifecycle.stopCtx != nil {
		detach := context.AfterFunc(h.manager.lifecycle.stopCtx, cancel)
		defer detach()
	}
	if ctx.Err() != nil {
		return
	}
	option := widget.GetWidgetSnapshotsOption{Reason: reason}
	for _, j := range jobs {
		c := j.instance
		option.Instances = append(option.Instances, widgetRequest(c, j.declaration))
	}
	var result widget.GetWidgetSnapshotsResult
	done, err := h.manager.lifecycle.useSelectedSurfaceProcess(ctx, i)
	if err == nil {
		defer h.manager.retireIdleOnDemandPlugin(ctx, i)
		defer done()
		if err = i.WaitInit(ctx); err == nil && ctx.Err() == nil {
			if p, ok := i.Implementation().(WidgetProvider); ok {
				result, err = p.GetWidgetSnapshots(ctx, option)
			} else {
				err = errors.New("missing widget provider")
			}
		}
	}
	h.finishRefresh(ctx, parent, i, surface, jobs, result.Snapshots, err)
}

// Validate and commit each surface independently, including the legacy provider path.
func (h *Widgets) finishRefresh(ctx, parent context.Context, i *Instance, surface widgetSurface, jobs []widgetJob, snapshots []widget.Snapshot, err error) {
	// Decode and validate provider payloads before taking the layout lock. A slow
	// chart must not block a settings edit that revokes this batch's permission.
	h.mu.Lock()
	validateChart := h.validateChart
	h.mu.Unlock()
	accepted := map[string]*widget.Snapshot{}
	failures := map[string]string{}
	if err == nil && ctx.Err() == nil {
		for _, snapshot := range snapshots {
			n := slices.IndexFunc(jobs, func(j widgetJob) bool { return j.instance.Id == snapshot.InstanceId })
			if n < 0 {
				continue
			}
			if snapshot.Error != "" {
				failures[snapshot.InstanceId] = snapshot.Error
				continue
			}
			snapshot = h.manager.prepareWidgetSnapshot(ctx, i, snapshot)
			if validationErr := snapshot.Validate(jobs[n].declaration.Template); validationErr != nil {
				failures[snapshot.InstanceId] = validationErr.Error()
				continue
			}
			if jobs[n].declaration.Template == widget.Charts {
				for _, chart := range snapshot.ChartItems() {
					if validateChart == nil {
						failures[snapshot.InstanceId] = "i18n:ui_widget_unavailable"
						break
					}
					if validationErr := validateChart(&chart); validationErr != nil {
						failures[snapshot.InstanceId] = validationErr.Error()
						break
					}
				}
				if failures[snapshot.InstanceId] != "" {
					continue
				}
			}
			accepted[snapshot.InstanceId] = &snapshot
		}
	}
	h.mu.Lock()
	expectedRev := h.revision
	if surface == widgetSurfaceDesktop {
		expectedRev = h.desktopRevision
	}
	if jobs[0].revision != expectedRev || parent.Err() != nil {
		h.mu.Unlock()
		return
	}
	var homeLayout widget.Layout
	var desktopLayout widget.DesktopLayout
	if surface == widgetSurfaceDesktop {
		desktopLayout = h.DesktopLayout()
		desktopLayout.Instances = slices.Clone(desktopLayout.Instances)
	} else {
		homeLayout = h.Layout()
		homeLayout.Instances = slices.Clone(homeLayout.Instances)
	}
	updated := false
	var repeatManual []string
	var repeatResize []string
	canCommit := ctx.Err() == nil && widgetAvailable(i) && h.manager.GetPluginInstanceById(i.Metadata.Id) == i && !pluginInstanceDisabled(i)
	now := time.Now()
	for _, j := range jobs {
		attempt, _ := h.attempts.Load(j.instance.Id)
		attempt.inFlight = nil
		attempt.manualInFlight = false
		if attempt.pendingManual {
			repeatManual = append(repeatManual, j.instance.Id)
		} else if attempt.pendingResize {
			repeatResize = append(repeatResize, j.instance.Id)
		}
		// An omitted candidate makes no promise about freshness. Release the
		// claim without changing its previous fallback deadline or retry state.
		if j.candidate && (!canCommit || accepted[j.instance.Id] == nil) {
			h.attempts.Store(j.instance.Id, attempt)
			continue
		}
		attempt.failures++
		attempt.lastError = failures[j.instance.Id]
		if err != nil {
			attempt.lastError = err.Error()
		}
		if attempt.lastError == "" {
			attempt.lastError = "i18n:ui_widget_unavailable"
		}
		attempt.next = now.Add(min(time.Minute*5, time.Second*10<<min(attempt.failures-1, 5)))
		fresh := accepted[j.instance.Id]
		if canCommit && fresh != nil {
			var next time.Time
			if !j.slot.IsZero() {
				next = scheduler.Next(j.slot, time.Duration(j.declaration.RefreshIntervalSeconds)*time.Second, now)
			}
			if surface == widgetSurfaceDesktop {
				n := slices.IndexFunc(desktopLayout.Instances, func(c widget.DesktopInstance) bool { return c.Id == j.instance.Id })
				if n >= 0 {
					desktopLayout.Instances[n].Snapshot = fresh
					desktopLayout.Instances[n].UpdatedAt = now
					updated = true
					attempt = widgetAttempt{periodicAt: next}
				}
			} else {
				n := slices.IndexFunc(homeLayout.Instances, func(c widget.Instance) bool { return c.Id == j.instance.Id })
				if n >= 0 {
					homeLayout.Instances[n].Snapshot = fresh
					homeLayout.Instances[n].UpdatedAt = now
					updated = true
					attempt = widgetAttempt{periodicAt: next}
				}
			}
		}
		h.attempts.Store(j.instance.Id, attempt)
	}
	var cb func()
	visible := false
	if surface == widgetSurfaceDesktop {
		if updated && h.desktopStore != nil {
			err = h.desktopStore().SetLocal(desktopLayout)
		}
		cb = h.desktopChanged
		visible = desktopLayout.Enabled && cb != nil
	} else {
		if updated {
			err = h.store().SetLocal(homeLayout)
		}
		cb = h.notifyObserversLocked()
		visible = h.visible || h.previewChanged != nil
	}
	h.mu.Unlock()
	if err != nil {
		util.GetLogger().Warn(ctx, "widget refresh failed: "+diagnostic.ErrorKind(err))
	}
	if cb != nil && visible {
		cb()
	}
	for _, id := range repeatManual {
		h.refreshSurface(surface, widget.Manual, map[string]bool{id: true}, "")
	}
	if len(repeatResize) > 0 {
		target := make(map[string]bool, len(repeatResize))
		for _, id := range repeatResize {
			target[id] = true
		}
		h.refreshSurface(surface, widget.Resize, target, "")
	}
}

func (h *Widgets) findActionTargetLocked(id, action string) (widgetSurface, widget.Instance, bool) {
	home := h.Layout()
	if home.Enabled {
		for _, c := range home.Instances {
			if c.Id == id && c.Snapshot != nil && slices.ContainsFunc(c.Snapshot.Actions, func(a widget.Action) bool { return a.Id == action }) {
				return widgetSurfaceHomepage, c, true
			}
		}
	}
	desktop := h.DesktopLayout()
	if desktop.Enabled {
		for _, c := range desktop.Instances {
			if c.Id == id && c.Snapshot != nil && slices.ContainsFunc(c.Snapshot.Actions, func(a widget.Action) bool { return a.Id == action }) {
				return widgetSurfaceDesktop, c.Instance, true
			}
		}
	}
	return widgetSurfaceHomepage, widget.Instance{}, false
}

// RunAction resolves a stable action against either enabled surface before waking its provider.
func (h *Widgets) RunAction(ctx context.Context, id, action string) error {
	h.mu.Lock()
	surface, c, found := h.findActionTargetLocked(id, action)
	homeEnabled := h.Layout().Enabled
	desktopEnabled := h.DesktopLayout().Enabled
	h.mu.Unlock()
	if !found {
		if !homeEnabled && !desktopEnabled {
			return errors.New("widgets are disabled")
		}
		return errors.New("widget action is unavailable")
	}
	i, d, ok := h.declaration(c)
	if !ok || !widgetAvailable(i) {
		return errors.New("widget action is unavailable")
	}
	done, err := h.manager.lifecycle.useSelectedSurfaceProcess(ctx, i)
	if err != nil {
		return err
	}
	defer h.manager.retireIdleOnDemandPlugin(ctx, i)
	defer done()
	if err = i.WaitInit(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	h.mu.Lock()
	// Hiding the homepage revokes snapshot work, but the user's action still belongs to this instance.
	var target widget.Instance
	current := false
	if surface == widgetSurfaceDesktop {
		latest := h.DesktopLayout()
		if index := latest.Index(id); latest.Enabled && index >= 0 {
			target = latest.Instances[index].Instance
			current = true
		}
	} else {
		latest := h.Layout()
		if index := latest.Index(id); latest.Enabled && index >= 0 {
			target = latest.Instances[index]
			current = true
		}
	}
	current = current && h.manager.GetPluginInstanceById(c.PluginId) == i && widgetAvailable(i) && !pluginInstanceDisabled(i) &&
		target.PluginId == c.PluginId && target.WidgetId == c.WidgetId && maps.Equal(target.Settings, c.Settings) &&
		target.Snapshot != nil && slices.ContainsFunc(target.Snapshot.Actions, func(a widget.Action) bool { return a.Id == action })
	h.mu.Unlock()
	if !current {
		return errors.New("widget action is unavailable")
	}
	p, ok := i.Implementation().(WidgetActionProvider)
	if !ok {
		return errors.New("widget action is unavailable")
	}
	if surface == widgetSurfaceDesktop {
		endDesktopAction := h.beginDesktopAction(c.PluginId)
		defer endDesktopAction()
	}
	result, err := p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: widgetRequest(c, d), ActionId: action})
	if err != nil {
		return err
	}
	// A provider can reject a cached action when the session it referred to has already ended.
	// Refresh eligible pinned cards owned by this plugin on both surfaces so sibling cards stay consistent.
	h.refreshFiltered(widget.Manual, nil, c.PluginId, false)
	if !result.Success {
		return errors.New("widget action is unavailable")
	}
	return nil
}

// widgetCatalogChanged removes disabled or uninstalled cards from open homepage and desktop surfaces.
func (m *Manager) widgetCatalogChanged(pluginID string) {
	h := m.Widgets
	if h == nil {
		return
	}
	h.mu.Lock()
	cb := h.previewChanged
	desktopCB := h.desktopChanged
	homePinned := (h.changed != nil || h.previewChanged != nil) && slices.ContainsFunc(h.Layout().Instances, func(c widget.Instance) bool { return c.PluginId == pluginID })
	desktopPinned := desktopCB != nil && slices.ContainsFunc(h.DesktopLayout().Instances, func(c widget.DesktopInstance) bool { return c.PluginId == pluginID })
	if homePinned {
		cb = h.notifyObserversLocked()
	}
	h.mu.Unlock()
	if cb != nil {
		cb()
		if homePinned {
			h.refreshSurface(widgetSurfaceHomepage, widget.Open, nil, "")
		}
	}
	if desktopPinned && desktopCB != nil {
		desktopCB()
		h.refreshSurface(widgetSurfaceDesktop, widget.Open, nil, "")
	}
}
