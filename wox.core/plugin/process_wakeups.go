package plugin

import (
	"cmp"
	"context"
	"slices"
	"time"

	"wox/common"
	"wox/network"
	"wox/util"
)

type ProcessWakeupKind string

const (
	ProcessWakeupScheduled ProcessWakeupKind = "scheduled"
	ProcessWakeupWidget    ProcessWakeupKind = "widget"
	ProcessWakeupAlarm     ProcessWakeupKind = "alarm"
	ProcessWakeupRestart   ProcessWakeupKind = "restart"
)

// ProcessWakeup describes a pending host task that can start a sleeping plugin.
type ProcessWakeup struct {
	Kind ProcessWakeupKind
	Name string
	At   time.Time
}

// ProcessWakeups samples scheduler-owned deadlines without loading a plugin or claiming work.
func (m *Manager) ProcessWakeups(ctx context.Context, instances []*Instance) map[string][]ProcessWakeup {
	if m.lifecycle.stopping.Load() || network.IsOffline() || util.IsThirdPartyPluginsDisabled() {
		return nil
	}
	now := time.Now()
	runs := make(map[string][]ProcessWakeup)
	for _, i := range instances {
		p := i.process
		if p == nil || p.manualStop.Load() || p.suspended.Load() || pluginInstanceDisabled(i) {
			continue
		}
		id := i.Metadata.Id
		// Membership limits every source to the same eligible process rows.
		runs[id] = nil
		if p.scheduled.Load() {
			continue
		}
		if at := i.nextScheduledRun(now); !at.IsZero() {
			name := i.TranslateMetadataText(ctx, common.I18nString(i.Metadata.Lifecycle.Reason))
			runs[id] = append(runs[id], ProcessWakeup{Kind: ProcessWakeupScheduled, At: at, Name: name})
		}
		if i.backgroundAllowed() && p.implementation.Load() == nil && !p.starting.Load() {
			at := p.backgroundRetryAt()
			if at.IsZero() {
				at = now
			}
			runs[id] = append(runs[id], ProcessWakeup{Kind: ProcessWakeupRestart, At: at})
		}
	}
	if len(runs) == 0 {
		return runs
	}
	m.Widgets.appendProcessWakeups(ctx, runs)
	m.lifecycle.alarms.appendProcessWakeups(runs)
	for _, tasks := range runs {
		slices.SortFunc(tasks, func(a, b ProcessWakeup) int {
			return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
		})
	}
	return runs
}

// Before the first watchdog tick, an approved schedule is one full interval away.
func (i *Instance) nextScheduledRun(now time.Time) time.Time {
	d := i.Metadata.Lifecycle
	if d == nil || d.Mode != LifecycleScheduled || !processPermissionAllowed(i.process.scheduledPermission) {
		return time.Time{}
	}
	p := i.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.nextRun.IsZero() {
		return now.Add(time.Duration(d.IntervalSeconds) * time.Second)
	}
	return p.nextRun
}
