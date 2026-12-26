package plugin

import (
	"context"
	"errors"
	"time"

	"wox/common/widget"
	"wox/util"
	"wox/util/diagnostic"
)

// RefreshProvider is opt-in. A legacy manifest can already name a handler "refresh".
type RefreshProvider interface {
	Refresh(context.Context, RefreshOption) (RefreshResult, error)
}

type RefreshSurface string

const (
	RefreshHomepage RefreshSurface = "homepage"
	RefreshDesktop  RefreshSurface = "desktop"
)

type RefreshWidget struct {
	widget.Request
	Surface RefreshSurface
	Reason  widget.Reason
}

// Only Scheduled and Widgets authorize work. Candidates may reuse its results.
type RefreshOption struct {
	Scheduled  bool `json:",omitempty"`
	Widgets    []RefreshWidget
	Candidates []RefreshWidget
}

type RefreshResult struct {
	Snapshots []widget.Snapshot
}

// Candidates never wake a plugin. Claim them with the required cards so a
// manual request during the call cannot be overwritten by an older response.
func (h *Widgets) addRefreshCandidatesLocked(groups map[widgetBatchKey][]widgetJob, owner *Instance, now time.Time) {
	owners := make(map[string]*Instance)
	claimed := make(map[string]bool)
	if owner != nil && owner.process != nil && owner.process.scheduled.Load() && owner.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
		owners[owner.Metadata.Id] = owner
	}
	for key, jobs := range groups {
		if key.inst.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
			owners[key.inst.Metadata.Id] = key.inst
			for _, job := range jobs {
				claimed[job.instance.Id] = true
			}
		}
	}
	if len(owners) == 0 {
		return
	}
	add := func(c widget.Instance, surface widgetSurface, reason widget.Reason, revision uint64) {
		i := owners[c.PluginId]
		if i == nil || claimed[c.Id] {
			return
		}
		inst, d, ok := h.declaration(c)
		if !ok || inst != i || !widgetAvailable(i) || d.RefreshIntervalSeconds == 0 {
			return
		}
		a, _ := h.attempts.Load(c.Id)
		due, eligible := a.refreshDeadline(c, d.RefreshIntervalSeconds, reason)
		if !eligible || !due.After(now) || a.inFlight != nil || a.failures > 0 || a.pendingManual || a.pendingResize {
			return
		}
		key := widgetBatchKey{inst: i, surface: surface, reason: reason}
		groups[key] = append(groups[key], widgetJob{candidate: true, instance: c, declaration: d, surface: surface, revision: revision})
	}
	if home := h.Layout(); home.Enabled || h.previewChanged != nil {
		reason := h.refreshReasonLocked(widget.Interval)
		for _, c := range home.Instances {
			add(c, widgetSurfaceHomepage, reason, h.revision)
		}
	}
	if desk := h.DesktopLayout(); desk.Enabled && h.desktopChanged != nil {
		for _, c := range desk.Instances {
			if c.AutoRefresh {
				add(c.Instance, widgetSurfaceDesktop, widget.Interval, h.desktopRevision)
			}
		}
	}
}

// One guest call may serve both surfaces. Retain each surface's original
// context and revision for commit, even when a card expires during the call.
func (h *Widgets) refreshUnified(i *Instance, groups []widgetRefresh, scheduled bool) {
	l := &h.manager.lifecycle
	defer l.wakePeriodic()
	timeout := h.manager.dynamicSnapshotRefreshTimeout(i)
	if scheduled {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(util.NewTraceContext(), timeout)
	defer cancel()
	if l.stopCtx != nil {
		stop := context.AfterFunc(l.stopCtx, cancel)
		defer stop()
	}
	var result RefreshResult
	invoke := func(runCtx context.Context, implementation Plugin) error {
		if err := i.WaitInit(runCtx); err != nil {
			return err
		}
		p, ok := implementation.(RefreshProvider)
		if !ok {
			return errors.New("missing unified refresh provider")
		}
		option := RefreshOption{Scheduled: scheduled, Widgets: []RefreshWidget{}, Candidates: []RefreshWidget{}}
		for _, g := range groups {
			if g.parent.Err() != nil {
				continue
			}
			surface := RefreshHomepage
			if g.key.surface == widgetSurfaceDesktop {
				surface = RefreshDesktop
			}
			for _, j := range g.jobs {
				item := RefreshWidget{Request: widgetRequest(j.instance, j.declaration), Surface: surface, Reason: g.key.reason}
				if j.candidate {
					option.Candidates = append(option.Candidates, item)
				} else {
					option.Widgets = append(option.Widgets, item)
				}
			}
		}
		if !scheduled && len(option.Widgets) == 0 {
			return context.Canceled
		}
		if err := runCtx.Err(); err != nil {
			return err
		}
		var err error
		result, err = p.Refresh(runCtx, option)
		return err
	}
	var err error
	if scheduled {
		err = l.runScheduleTask(ctx, i, invoke)
	} else {
		// A candidate does not own the call. Cancel a widget-only request
		// when its last required surface loses authorization.
		cancelIfUnused := func() {
			for _, g := range groups {
				if g.parent.Err() == nil {
					for _, job := range g.jobs {
						if !job.candidate {
							return
						}
					}
				}
			}
			cancel()
		}
		for _, g := range groups {
			stop := context.AfterFunc(g.parent, cancelIfUnused)
			defer stop()
		}
		cancelIfUnused()
		var done func()
		if done, err = l.useSelectedSurfaceProcess(ctx, i); err == nil {
			defer h.manager.retireIdleOnDemandPlugin(ctx, i)
			defer done()
			err = invoke(ctx, i.Implementation())
		}
	}
	if err != nil && scheduled {
		util.GetLogger().Warn(ctx, "scheduled refresh failed: "+diagnostic.ErrorKind(err))
	}
	for _, g := range groups {
		h.finishRefresh(ctx, g.parent, i, g.key.surface, g.jobs, result.Snapshots, err)
	}
}
