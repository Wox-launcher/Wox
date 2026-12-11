package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	pendingManual bool
	running       bool
	next          time.Time
	failures      int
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
	l.Instances = slices.Clone(l.Instances)
	for n := range l.Instances {
		l.Instances[n].Settings = maps.Clone(l.Instances[n].Settings)
	}
	err := edit(&l)
	presentationOnly := oldLayout.Enabled == l.Enabled && len(oldLayout.Instances) == len(l.Instances)
	if err == nil {
		ids := map[string]bool{}
		if len(l.Instances) > widget.MaxCards {
			err = errors.New("widget row is full")
		}
		columns := 0
		for n, c := range l.Instances {
			columns += c.Width
			if c.Id == "" || ids[c.Id] || c.Width < widget.MinWidth || c.Width > widget.RowColumns {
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
		}
		if len(l.Instances) > 0 && columns != widget.RowColumns {
			err = errors.New("widget widths must add up to 12")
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
		// A divider or reorder changes only presentation; an in-flight snapshot still belongs to the same instance.
		if presentationOnly {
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
			a.pendingManual = false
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

// Refresh claims all currently due instances before launching one call per plugin.
func (h *Widgets) Refresh(reason widget.Reason, id string) {
	h.mu.Lock()
	l := h.Layout()
	if (!l.Enabled && h.previewChanged == nil) || len(l.Instances) == 0 {
		h.mu.Unlock()
		return
	}
	now := time.Now()
	groups := map[*Instance][]widgetJob{}
	manual := reason == widget.Manual
	if !h.visible && h.previewChanged == nil {
		reason = widget.Background
	}
	for _, c := range l.Instances {
		if id != "" && id != c.Id {
			continue
		}
		inst, d, ok := h.declaration(c)
		if !ok || !widgetAvailable(inst) {
			continue
		}
		interval := time.Duration(d.RefreshIntervalSeconds) * time.Second
		if reason == widget.Background && (!c.Background || interval == 0) {
			continue
		}
		if reason == widget.Interval && interval == 0 {
			continue
		}
		attempt, _ := h.attempts.Load(c.Id)
		if attempt.running {
			if manual {
				attempt.pendingManual = true
				h.attempts.Store(c.Id, attempt)
			}
			continue
		}
		if !manual && (now.Before(attempt.next) || interval > 0 && now.Before(c.UpdatedAt.Add(interval))) {
			continue
		}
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
	return widget.Request{InstanceId: c.Id, WidgetId: c.WidgetId, Settings: values}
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
	done, err := h.manager.lifecycle.useWidgetProcess(ctx, i)
	if err == nil {
		defer h.manager.retireIdleSnapshotPlugin(ctx, i)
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
	if err == nil && ctx.Err() == nil {
		for _, snapshot := range result.Snapshots {
			n := slices.IndexFunc(jobs, func(j widgetJob) bool { return j.instance.Id == snapshot.InstanceId })
			if n < 0 || snapshot.Validate(jobs[n].declaration.Template) != nil {
				continue
			}
			if jobs[n].declaration.Template == widget.Charts && slices.ContainsFunc(snapshot.ChartItems(), func(chart widget.Chart) bool {
				return validateChart == nil || validateChart(&chart) != nil
			}) {
				continue
			}
			// In-process providers can reuse their display data between calls.
			snapshot.TitleAccessory = slices.Clone(snapshot.TitleAccessory)
			snapshot.TitleIcon = widgetImage(ctx, snapshot.TitleIcon, i.PluginDirectory)
			snapshot.ChartPages = slices.Clone(snapshot.ChartPages)
			for idx := range snapshot.ChartPages {
				page := &snapshot.ChartPages[idx]
				page.TitleIcon = widgetImage(ctx, page.TitleIcon, i.PluginDirectory)
				page.TitleAccessory = slices.Clone(page.TitleAccessory)
			}
			snapshot.Items = slices.Clone(snapshot.Items)
			for idx := range snapshot.Items {
				snapshot.Items[idx].Icon = widgetImage(ctx, snapshot.Items[idx].Icon, i.PluginDirectory)
			}
			snapshot.Actions = h.manager.translateWidgetActions(ctx, i, snapshot.Actions)
			if snapshot.Media != nil {
				media := *snapshot.Media
				media.Cover = widgetImage(ctx, media.Cover, i.PluginDirectory)
				snapshot.Media = &media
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
	var repeat []string
	canCommit := ctx.Err() == nil && widgetAvailable(i) && h.manager.GetPluginInstanceById(i.Metadata.Id) == i && !pluginInstanceDisabled(i)
	now := time.Now()
	for _, j := range jobs {
		attempt, _ := h.attempts.Load(j.instance.Id)
		attempt.running = false
		if attempt.pendingManual {
			repeat = append(repeat, j.instance.Id)
			h.attempts.Store(j.instance.Id, widgetAttempt{})
			continue
		}
		attempt.failures++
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
	for _, id := range repeat {
		h.Refresh(widget.Manual, id)
	}
}

// RunAction resolves a stable action against the latest snapshot before waking its provider.
func (h *Widgets) RunAction(ctx context.Context, id, action string) error {
	h.mu.Lock()
	revision := h.revision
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
		done, err := h.manager.lifecycle.useWidgetProcess(ctx, i)
		if err != nil {
			return err
		}
		defer h.manager.retireIdleSnapshotPlugin(ctx, i)
		defer done()
		if err = i.WaitInit(ctx); err != nil {
			return err
		}
		h.mu.Lock()
		current := h.revision == revision && h.manager.GetPluginInstanceById(c.PluginId) == i && widgetAvailable(i) && !pluginInstanceDisabled(i)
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
		if !result.Success {
			break
		}
		h.Refresh(widget.Manual, id)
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
