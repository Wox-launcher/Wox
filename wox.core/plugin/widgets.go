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

	"wox/common"
	"wox/common/widget"
	"wox/network"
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

type widgetAttempt struct {
	lastError      string
	pendingManual  bool
	pendingResize  bool
	manualInFlight bool
	running        bool
	next           time.Time
	failures       int
}
type widgetJob struct {
	instance    widget.Instance
	declaration widget.Declaration
	revision    uint64
}

// Widgets serializes layout edits with snapshot commits. Published layouts are immutable.
type Widgets struct {
	manager        *Manager
	store          func() widgetLayoutStore
	validateChart  func(*widget.Chart) error
	mu             sync.Mutex
	visible        bool
	revision       uint64
	batchCtx       context.Context
	cancelBatches  context.CancelFunc
	attempts       *util.HashMap[string, widgetAttempt]
	changed        func()
	previewChanged func()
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
	h.mu.Lock()
	oldLayout := h.Layout()
	l := oldLayout
	l.RowBreaks = slices.Clone(oldLayout.RowBreaks)
	l.Instances = slices.Clone(l.Instances)
	for n := range l.Instances {
		l.Instances[n].Settings = maps.Clone(l.Instances[n].Settings)
	}
	err := edit(&l)
	presentationOnly := oldLayout.Enabled == l.Enabled && len(oldLayout.Instances) == len(l.Instances)
	var resizedIDs []string
	if err == nil {
		ids := map[string]bool{}
		if len(l.Instances) > widget.MaxCards {
			err = errors.New("widget layout is full")
		}
		start := 0
		for _, end := range l.RowBreaks {
			if end <= start || end >= len(l.Instances) || end-start > widget.CardsPerRow {
				err = errors.New("invalid widget row breaks")
				break
			}
			start = end
		}
		if l.RowCount() > widget.MaxRows || len(l.RowBreaks) > 0 && len(l.Instances)-start > widget.CardsPerRow {
			err = errors.New("invalid widget row breaks")
		}
		columns := 0
		for n, c := range l.Instances {
			columns += c.Width
			_, end := l.RowBounds(n)
			if n+1 == end {
				if columns != widget.RowColumns {
					err = errors.New("widget widths in each row must add up to 12")
					break
				}
				columns = 0
			}
			if c.Id == "" || ids[c.Id] || c.Width < widget.MinWidth || c.Width > widget.RowColumns || !c.AutoPage.Valid() {
				err = errors.New("invalid widget layout")
				break
			}
			ids[c.Id] = true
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
	cb := h.notifyObserversLocked()
	if err == nil && !presentationOnly {
		h.invalidateRequestsLocked()
		for _, c := range l.Instances {
			if c.Snapshot == nil {
				h.attempts.Delete(c.Id)
			}
		}
	}
	h.mu.Unlock()
	if err == nil {
		if cb != nil {
			cb()
		}
		// A divider or reorder keeps cached snapshots and in-flight batches alive; resized cards
		// still request a resize refresh while visible so width-aware providers can reformat.
		if presentationOnly {
			h.refreshResized(resizedIDs)
			return nil
		}
		if !oldLayout.Enabled && l.Enabled {
			h.Refresh(widget.Open, "")
		} else {
			h.Refresh(widget.Interval, "")
			for _, c := range l.Instances {
				if c.Snapshot == nil {
					_, d, ok := h.declaration(c)
					if ok && d.RefreshIntervalSeconds == 0 {
						h.Refresh(widget.Open, c.Id)
					}
				}
			}
			h.refreshResized(resizedIDs)
		}
	}
	return err
}

// invalidateRequestsLocked revokes previously claimed work before a new layout or visibility
// policy takes effect. Generation checks also discard replies from uncooperative providers.
func (h *Widgets) invalidateRequestsLocked() {
	if h.cancelBatches != nil {
		h.cancelBatches()
	}
	h.batchCtx, h.cancelBatches = context.WithCancel(util.NewTraceContext())
	h.revision++
	old := h.attempts
	h.attempts = util.NewHashMap[string, widgetAttempt]()
	for _, c := range h.Layout().Instances {
		if a, ok := old.Load(c.Id); ok {
			a.running = false
			// A visibility transition can interrupt an explicitly requested refresh.
			a.pendingManual = a.pendingManual || a.manualInFlight
			a.manualInFlight = false
			h.attempts.Store(c.Id, a)
		}
	}
}

// Observe records when the primary launcher actually presents the homepage.
func (h *Widgets) Observe(visible bool, changed func()) {
	h.mu.Lock()
	opened := visible && !h.visible && h.previewChanged == nil
	if !visible && h.visible && h.previewChanged == nil {
		h.invalidateRequestsLocked()
	}
	h.visible = visible
	h.changed = changed
	h.mu.Unlock()
	if opened {
		h.Refresh(widget.Open, "")
	}
}

// ObservePreview keeps pinned cards live while their Settings editor is visible,
// including when the user has turned off the homepage strip.
func (h *Widgets) ObservePreview(changed func()) {
	h.mu.Lock()
	opened := changed != nil && h.previewChanged == nil && (!h.visible || !h.Layout().Enabled)
	if changed == nil && h.previewChanged != nil && (!h.visible || !h.Layout().Enabled) {
		h.invalidateRequestsLocked()
	}
	h.previewChanged = changed
	h.mu.Unlock()
	if opened {
		h.Refresh(widget.Open, "")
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
	if !h.visible && h.previewChanged == nil {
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
	if due := c.UpdatedAt.Add(time.Duration(intervalSeconds) * time.Second); intervalSeconds > 0 && due.After(at) {
		at = due
	}
	return at, true
}

// appendProcessWakeups reports only pinned instances eligible for the next periodic refresh.
func (h *Widgets) appendProcessWakeups(ctx context.Context, runs map[string][]ProcessWakeup) {
	h.mu.Lock()
	defer h.mu.Unlock()
	layout := h.Layout()
	if !layout.Enabled && h.previewChanged == nil {
		return
	}
	reason := h.refreshReasonLocked(widget.Interval)
	for _, c := range layout.Instances {
		i, d, ok := h.declaration(c)
		if !ok {
			continue
		}
		id := i.Metadata.Id
		attempt, _ := h.attempts.Load(c.Id)
		if _, eligible := runs[id]; !eligible || attempt.running {
			continue
		}
		if at, ok := attempt.refreshDeadline(c, d.RefreshIntervalSeconds, reason); ok {
			runs[id] = append(runs[id], ProcessWakeup{Kind: ProcessWakeupWidget, Name: i.TranslateMetadataText(ctx, d.Name), At: at})
		}
	}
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

func (h *Widgets) refreshFiltered(reason widget.Reason, ids map[string]bool, pluginID string, visibleOnly bool) {
	h.mu.Lock()
	l := h.Layout()
	if (!l.Enabled && h.previewChanged == nil) || len(l.Instances) == 0 {
		h.mu.Unlock()
		return
	}
	if visibleOnly && !h.visible && h.previewChanged == nil {
		h.mu.Unlock()
		return
	}
	now := time.Now()
	groups := map[*Instance][]widgetJob{}
	manual := reason == widget.Manual
	resize := reason == widget.Resize
	immediate := manual || resize
	reason = h.refreshReasonLocked(reason)
	for _, c := range l.Instances {
		if len(ids) > 0 && !ids[c.Id] {
			continue
		}
		if pluginID != "" && c.PluginId != pluginID {
			continue
		}
		inst, d, ok := h.declaration(c)
		if !ok || !widgetAvailable(inst) {
			continue
		}
		attempt, _ := h.attempts.Load(c.Id)
		deadline, eligible := attempt.refreshDeadline(c, d.RefreshIntervalSeconds, reason)
		if !eligible {
			if manual {
				attempt.pendingManual = true
				h.attempts.Store(c.Id, attempt)
			}
			continue
		}
		if attempt.running {
			if manual {
				attempt.pendingManual = true
				h.attempts.Store(c.Id, attempt)
			} else if resize {
				attempt.pendingResize = true
				h.attempts.Store(c.Id, attempt)
			}
			continue
		}
		if !immediate && !attempt.pendingManual && !attempt.pendingResize && now.Before(deadline) {
			continue
		}
		attempt.manualInFlight = manual || attempt.pendingManual
		attempt.pendingManual = false
		attempt.pendingResize = false
		attempt.running = true
		h.attempts.Store(c.Id, attempt)
		groups[inst] = append(groups[inst], widgetJob{c, d, h.revision})
	}
	if h.batchCtx == nil {
		h.batchCtx, h.cancelBatches = context.WithCancel(util.NewTraceContext())
	}
	parent := h.batchCtx
	h.mu.Unlock()
	for inst, jobs := range groups {
		util.Go(util.NewTraceContext(), "refresh widgets", func() { h.refreshGroup(parent, inst, jobs, reason) })
	}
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
	return (i.Host == nil || !network.IsOffline() && !util.IsThirdPartyPluginsDisabled()) && (i.process == nil || !i.process.manualStop.Load() && !i.process.suspended.Load())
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
		out := slices.Clone(in[:min(len(in), widget.MaxPageItems)])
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
	s.Charts = slices.Clone(s.Charts[:min(len(s.Charts), widget.MaxPageItems)])
	for i := range s.Charts {
		s.Charts[i] = chart(s.Charts[i])
	}
	s.ChartPages = slices.Clone(s.ChartPages[:min(len(s.ChartPages), widget.MaxPageItems)])
	for i := range s.ChartPages {
		p := &s.ChartPages[i]
		p.Chart = chart(p.Chart)
		p.Title = tr(p.Title)
		p.TitleIcon = image(p.TitleIcon)
		p.TitleAccessory = spans(p.TitleAccessory)
	}
	s.Items = slices.Clone(s.Items[:min(len(s.Items), widget.MaxPageItems)])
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

// refreshGroup acquires one process lease for every due instance owned by this plugin.
func (h *Widgets) refreshGroup(parent context.Context, i *Instance, jobs []widgetJob, reason widget.Reason) {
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
	// Decode and validate provider payloads before taking the layout lock. A slow
	// chart must not block a settings edit that revokes this batch's permission.
	h.mu.Lock()
	validateChart := h.validateChart
	h.mu.Unlock()
	accepted := map[string]*widget.Snapshot{}
	failures := map[string]string{}
	if err == nil && ctx.Err() == nil {
		for _, snapshot := range result.Snapshots {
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
	if jobs[0].revision != h.revision {
		h.mu.Unlock()
		return
	}
	l := h.Layout()
	l.Instances = slices.Clone(l.Instances)
	updated := false
	var repeatManual []string
	var repeatResize []string
	canCommit := ctx.Err() == nil && widgetAvailable(i) && h.manager.GetPluginInstanceById(i.Metadata.Id) == i && !pluginInstanceDisabled(i)
	now := time.Now()
	for _, j := range jobs {
		attempt, _ := h.attempts.Load(j.instance.Id)
		attempt.running = false
		attempt.manualInFlight = false
		if attempt.pendingManual {
			repeatManual = append(repeatManual, j.instance.Id)
		} else if attempt.pendingResize {
			repeatResize = append(repeatResize, j.instance.Id)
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
			n := slices.IndexFunc(l.Instances, func(c widget.Instance) bool { return c.Id == j.instance.Id })
			if n >= 0 {
				l.Instances[n].Snapshot = fresh
				l.Instances[n].UpdatedAt = now
				updated = true
				attempt = widgetAttempt{}
			}
		}
		h.attempts.Store(j.instance.Id, attempt)
	}
	if updated {
		err = h.store().Set(l)
	}
	cb := h.notifyObserversLocked()
	visible := h.visible || h.previewChanged != nil
	h.mu.Unlock()
	if err != nil {
		util.GetLogger().Warn(ctx, "widget refresh failed: "+diagnostic.ErrorKind(err))
	}
	if cb != nil && visible {
		cb()
	}
	for _, id := range repeatManual {
		h.Refresh(widget.Manual, id)
	}
	h.refreshResized(repeatResize)
}

// RunAction resolves a stable action against the latest snapshot before waking its provider.
func (h *Widgets) RunAction(ctx context.Context, id, action string) error {
	h.mu.Lock()
	l := h.Layout()
	h.mu.Unlock()
	if !l.Enabled {
		return errors.New("widgets are disabled")
	}
	for _, c := range l.Instances {
		if c.Id != id || c.Snapshot == nil || !slices.ContainsFunc(c.Snapshot.Actions, func(a widget.Action) bool { return a.Id == action }) {
			continue
		}
		i, d, ok := h.declaration(c)
		if !ok || !widgetAvailable(i) {
			break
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
		latest := h.Layout()
		index := latest.Index(id)
		current := latest.Enabled && index >= 0 && h.manager.GetPluginInstanceById(c.PluginId) == i && widgetAvailable(i) && !pluginInstanceDisabled(i)
		if current {
			target := latest.Instances[index]
			current = target.PluginId == c.PluginId && target.WidgetId == c.WidgetId && maps.Equal(target.Settings, c.Settings) &&
				target.Snapshot != nil && slices.ContainsFunc(target.Snapshot.Actions, func(a widget.Action) bool { return a.Id == action })
		}
		h.mu.Unlock()
		if !current {
			break
		}
		p, ok := i.Implementation().(WidgetActionProvider)
		if !ok {
			break
		}
		result, err := p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: widgetRequest(c, d), ActionId: action})
		if err != nil {
			return err
		}
		// A provider can reject a cached action when the session it referred to has already ended.
		// Refresh all pinned cards owned by this plugin so sibling cards (e.g. a media card and a
		// favorites list) stay consistent after an action.
		h.refreshFiltered(widget.Manual, nil, c.PluginId, false)
		if !result.Success {
			break
		}
		return nil
	}
	return errors.New("widget action is unavailable")
}

// widgetCatalogChanged removes disabled or uninstalled cards from an already open homepage.
func (m *Manager) widgetCatalogChanged(pluginID string) {
	h := m.Widgets
	if h == nil {
		return
	}
	h.mu.Lock()
	cb := h.previewChanged
	if cb == nil && h.changed == nil {
		h.mu.Unlock()
		return
	}
	pinned := slices.ContainsFunc(h.Layout().Instances, func(c widget.Instance) bool { return c.PluginId == pluginID })
	if pinned {
		cb = h.notifyObserversLocked()
	}
	h.mu.Unlock()
	if cb != nil {
		cb()
		if pinned {
			h.Refresh(widget.Open, "")
		}
	}
}
