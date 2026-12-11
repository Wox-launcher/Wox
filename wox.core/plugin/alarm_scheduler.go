package plugin

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"wox/database"
	"wox/network"
	"wox/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type scheduledPluginAlarm struct {
	PluginID    string
	Name        string
	ScheduledAt int64
	PeriodMs    int64
	Data        string
	CreatedAt   int64
	Persist     bool
}

func (a *scheduledPluginAlarm) toPublic(missed bool) PluginAlarm {
	return PluginAlarm{
		Name:        a.Name,
		ScheduledAt: a.ScheduledAt,
		PeriodMs:    a.PeriodMs,
		Data:        a.Data,
		Missed:      missed,
	}
}

// pluginAlarmScheduler manages per-plugin one-shot and repeating alarms,
// persisting cross-session alarms in SQLite and waking on-demand plugins when due.
type pluginAlarmScheduler struct {
	mu          sync.Mutex
	started     bool
	db          *gorm.DB
	lifecycle   *pluginLifecycle
	alarms      *util.HashMap[string, *scheduledPluginAlarm]
	dispatching *util.HashMap[*scheduledPluginAlarm, bool]
	wake        chan struct{}
	stop        chan struct{}
	done        chan struct{}
	now         func() time.Time
}

func newPluginAlarmScheduler() *pluginAlarmScheduler {
	return &pluginAlarmScheduler{
		alarms:      util.NewHashMap[string, *scheduledPluginAlarm](),
		dispatching: util.NewHashMap[*scheduledPluginAlarm, bool](),
		wake:        make(chan struct{}, 1),
		now:         time.Now,
	}
}

func alarmMapKey(pluginID, name string) string {
	return pluginID + "\x00" + name
}

// Start loads persisted alarms from SQLite, prunes uninstalled plugins, and starts the timer loop.
func (s *pluginAlarmScheduler) Start(ctx context.Context, db *gorm.DB, lifecycle *pluginLifecycle) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.db = db
	s.lifecycle = lifecycle
	s.stop = make(chan struct{})
	s.done = make(chan struct{})
	s.started = true
	stopCh := s.stop
	doneCh := s.done
	s.mu.Unlock()

	s.loadPersistedAlarms(ctx, db, lifecycle)

	util.Go(ctx, "plugin alarm scheduler", func() {
		defer close(doneCh)
		s.runLoop(ctx, stopCh)
	})
}

// Stop halts the alarm scheduler loop idempotently.
func (s *pluginAlarmScheduler) Stop() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	stopCh := s.stop
	doneCh := s.done
	s.started = false
	s.mu.Unlock()

	close(stopCh)
	<-doneCh
}

// Wake nudges the scheduler loop to recompute the next timer deadline.
func (s *pluginAlarmScheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *pluginAlarmScheduler) loadPersistedAlarms(ctx context.Context, db *gorm.DB, lifecycle *pluginLifecycle) {
	if db == nil {
		return
	}
	var rows []database.PluginAlarm
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to load plugin alarms: %v", err))
		return
	}

	installed := map[string]bool{}
	if lifecycle != nil {
		for _, inst := range lifecycle.pluginInstancesSnapshot() {
			installed[inst.Metadata.Id] = true
		}
	}

	var staleIDs []string
	seenStale := map[string]bool{}
	for _, row := range rows {
		if lifecycle != nil && !installed[row.PluginID] {
			if !seenStale[row.PluginID] {
				seenStale[row.PluginID] = true
				staleIDs = append(staleIDs, row.PluginID)
			}
			continue
		}
		entry := &scheduledPluginAlarm{
			PluginID:    row.PluginID,
			Name:        row.Name,
			ScheduledAt: row.ScheduledAt,
			PeriodMs:    row.PeriodMs,
			Data:        row.Data,
			CreatedAt:   row.CreatedAt,
			Persist:     true,
		}
		s.alarms.Store(alarmMapKey(row.PluginID, row.Name), entry)
	}

	if len(staleIDs) > 0 {
		if err := db.WithContext(ctx).Where("plugin_id IN ?", staleIDs).Delete(&database.PluginAlarm{}).Error; err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to prune stale plugin alarms: %v", err))
		}
	}
}

// Create schedules or replaces an alarm for pluginID, persisting it when PersistAcrossSessions is true.
func (s *pluginAlarmScheduler) Create(pluginID string, option CreateAlarmOption) (PluginAlarm, error) {
	now := s.now()
	scheduledAt, periodMs, persist, name, err := normalizeCreateAlarm(option, now)
	if err != nil {
		return PluginAlarm{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	key := alarmMapKey(pluginID, name)
	_, exists := s.alarms.Load(key)
	if !exists && s.countForPlugin(pluginID) >= maxAlarmsPerPlugin {
		return PluginAlarm{}, fmt.Errorf("plugin alarm quota exceeded (max %d)", maxAlarmsPerPlugin)
	}

	entry := &scheduledPluginAlarm{
		PluginID:    pluginID,
		Name:        name,
		ScheduledAt: scheduledAt,
		PeriodMs:    periodMs,
		Data:        option.Data,
		CreatedAt:   now.UnixMilli(),
		Persist:     persist,
	}

	db := s.db

	if db != nil {
		if persist {
			row := database.PluginAlarm{
				PluginID:    entry.PluginID,
				Name:        entry.Name,
				ScheduledAt: entry.ScheduledAt,
				PeriodMs:    entry.PeriodMs,
				Data:        entry.Data,
				CreatedAt:   entry.CreatedAt,
			}
			if dbErr := db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; dbErr != nil {
				return PluginAlarm{}, fmt.Errorf("failed to persist alarm: %w", dbErr)
			}
		} else {
			_ = db.Where("plugin_id = ? AND name = ?", pluginID, name).Delete(&database.PluginAlarm{}).Error
		}
	}

	s.alarms.Store(key, entry)
	s.Wake()
	return entry.toPublic(false), nil
}

// Clear removes a single alarm by name for pluginID.
func (s *pluginAlarmScheduler) Clear(pluginID, rawName string) (bool, error) {
	name, err := validateAlarmName(rawName)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := alarmMapKey(pluginID, name)
	_, existed := s.alarms.LoadAndDelete(key)

	db := s.db
	if db != nil {
		res := db.Where("plugin_id = ? AND name = ?", pluginID, name).Delete(&database.PluginAlarm{})
		if res.Error != nil {
			return existed, res.Error
		}
		if res.RowsAffected > 0 {
			existed = true
		}
	}

	if existed {
		s.Wake()
	}
	return existed, nil
}

// ClearAll removes all alarms owned by pluginID.
func (s *pluginAlarmScheduler) ClearAll(pluginID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	var keys []string
	s.alarms.Range(func(k string, entry *scheduledPluginAlarm) bool {
		if entry.PluginID == pluginID {
			keys = append(keys, k)
		}
		return true
	})
	for _, k := range keys {
		if _, ok := s.alarms.LoadAndDelete(k); ok {
			removed++
		}
	}

	db := s.db
	if db != nil {
		res := db.Where("plugin_id = ?", pluginID).Delete(&database.PluginAlarm{})
		if res.Error != nil {
			return removed, res.Error
		}
		if int(res.RowsAffected) > removed {
			removed = int(res.RowsAffected)
		}
	}

	if removed > 0 {
		s.Wake()
	}
	return removed, nil
}

// Get returns a scheduled alarm by name for pluginID.
func (s *pluginAlarmScheduler) Get(pluginID, rawName string) (PluginAlarm, bool, error) {
	name, err := validateAlarmName(rawName)
	if err != nil {
		return PluginAlarm{}, false, err
	}
	entry, ok := s.alarms.Load(alarmMapKey(pluginID, name))
	if !ok {
		return PluginAlarm{}, false, nil
	}
	return entry.toPublic(false), true, nil
}

// List returns all scheduled alarms for pluginID sorted by ScheduledAt ascending.
func (s *pluginAlarmScheduler) List(pluginID string) []PluginAlarm {
	var out []PluginAlarm
	s.alarms.Range(func(_ string, entry *scheduledPluginAlarm) bool {
		if entry.PluginID == pluginID {
			out = append(out, entry.toPublic(false))
		}
		return true
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].ScheduledAt != out[j].ScheduledAt {
			return out[i].ScheduledAt < out[j].ScheduledAt
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ClearEphemeralForPlugin removes non-persisted alarms when a plugin deactivates.
func (s *pluginAlarmScheduler) ClearEphemeralForPlugin(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	s.alarms.Range(func(k string, entry *scheduledPluginAlarm) bool {
		if entry.PluginID == pluginID && !entry.Persist {
			keys = append(keys, k)
		}
		return true
	})
	for _, k := range keys {
		s.alarms.LoadAndDelete(k)
	}
	if len(keys) > 0 {
		s.Wake()
	}
}

// DeleteAllForPlugin removes all persisted and ephemeral alarms when a plugin is uninstalled.
func (s *pluginAlarmScheduler) DeleteAllForPlugin(pluginID string) {
	_, _ = s.ClearAll(pluginID)
}

func (s *pluginAlarmScheduler) countForPlugin(pluginID string) int {
	count := 0
	s.alarms.Range(func(_ string, entry *scheduledPluginAlarm) bool {
		if entry.PluginID == pluginID {
			count++
		}
		return true
	})
	return count
}

// Ephemeral alarms disappear on idle exit and cannot wake their owner.
func (s *pluginAlarmScheduler) appendProcessWakeups(runs map[string][]ProcessWakeup) {
	s.alarms.Range(func(_ string, a *scheduledPluginAlarm) bool {
		if _, eligible := runs[a.PluginID]; eligible && a.Persist {
			runs[a.PluginID] = append(runs[a.PluginID], ProcessWakeup{Kind: ProcessWakeupAlarm, Name: a.Name, At: time.UnixMilli(a.ScheduledAt)})
		}
		return true
	})
}

func (s *pluginAlarmScheduler) runLoop(ctx context.Context, stopCh <-chan struct{}) {
	var timer *time.Timer
	var timerCh <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerCh = nil
		}
	}
	defer stopTimer()

	for {
		s.fireDueAlarms(ctx)

		stopTimer()
		if nextAt, ok := s.nextRunnableDeadline(); ok {
			delay := time.Duration(nextAt-s.now().UnixMilli()) * time.Millisecond
			if delay < time.Millisecond {
				delay = time.Millisecond
			}
			timer = time.NewTimer(delay)
			timerCh = timer.C
		}

		select {
		case <-stopCh:
			return
		case <-s.wake:
		case <-timerCh:
		}
	}
}

func (s *pluginAlarmScheduler) isRunnableInstance(lifecycle *pluginLifecycle, entry *scheduledPluginAlarm) (*Instance, bool) {
	if lifecycle == nil || s.dispatching.Exist(entry) {
		return nil, false
	}
	inst := lifecycle.GetPluginInstanceById(entry.PluginID)
	if inst == nil || pluginInstanceDisabled(inst) {
		return nil, false
	}
	if p := inst.process; p != nil && (p.manualStop.Load() || p.suspended.Load() || !entry.Persist && inst.Implementation() == nil) {
		return nil, false
	}
	return inst, true
}

func (s *pluginAlarmScheduler) nextRunnableDeadline() (int64, bool) {
	s.mu.Lock()
	lifecycle := s.lifecycle
	s.mu.Unlock()
	if network.IsOffline() || lifecycle == nil || lifecycle.stopping.Load() {
		return 0, false
	}
	var earliest int64
	found := false
	s.alarms.Range(func(_ string, entry *scheduledPluginAlarm) bool {
		if _, ok := s.isRunnableInstance(lifecycle, entry); !ok {
			return true
		}
		if !found || entry.ScheduledAt < earliest {
			earliest = entry.ScheduledAt
			found = true
		}
		return true
	})
	return earliest, found
}

func (s *pluginAlarmScheduler) fireDueAlarms(ctx context.Context) {
	if network.IsOffline() {
		return
	}
	s.mu.Lock()
	lifecycle := s.lifecycle
	s.mu.Unlock()
	if lifecycle == nil || lifecycle.stopping.Load() {
		return
	}

	nowMs := s.now().UnixMilli()
	var dueKeys []string
	s.alarms.Range(func(k string, entry *scheduledPluginAlarm) bool {
		if entry.ScheduledAt <= nowMs {
			if _, ok := s.isRunnableInstance(lifecycle, entry); ok {
				dueKeys = append(dueKeys, k)
			}
		}
		return true
	})
	if len(dueKeys) == 0 {
		return
	}
	sort.Strings(dueKeys)

	for _, key := range dueKeys {
		entry, ok := s.alarms.Load(key)
		if !ok || entry.ScheduledAt > nowMs {
			continue
		}
		inst, runnable := s.isRunnableInstance(lifecycle, entry)
		if !runnable {
			continue
		}
		if _, claimed := s.dispatching.LoadOrStore(entry, true); claimed {
			continue
		}
		util.Go(ctx, "plugin alarm dispatch", func() {
			defer func() {
				s.dispatching.Delete(entry)
				s.Wake()
			}()
			s.dispatchAlarm(ctx, lifecycle, inst, entry)
		})
	}
}

// consumeDue advances the exact scheduled entry before invoking its handler. The
// process admission lock decides whether a stopped owner can consume a persistent alarm.
func (s *pluginAlarmScheduler) consumeDue(entry *scheduledPluginAlarm) (PluginAlarm, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := alarmMapKey(entry.PluginID, entry.Name)
	current, _ := s.alarms.Load(key)
	nowMs := s.now().UnixMilli()
	if current != entry || entry.ScheduledAt > nowMs {
		return PluginAlarm{}, false
	}
	if entry.PeriodMs <= 0 {
		s.alarms.Delete(key)
		if entry.Persist && s.db != nil {
			_ = s.db.Where("plugin_id = ? AND name = ?", entry.PluginID, entry.Name).Delete(&database.PluginAlarm{}).Error
		}
	} else {
		next := *entry
		next.ScheduledAt = nowMs + entry.PeriodMs
		s.alarms.Store(key, &next)
		if entry.Persist && s.db != nil {
			_ = s.db.Model(&database.PluginAlarm{}).Where("plugin_id = ? AND name = ?", entry.PluginID, entry.Name).Update("scheduled_at", next.ScheduledAt).Error
		}
	}
	s.Wake()
	return entry.toPublic(nowMs-entry.ScheduledAt > missedAlarmThresholdMs), true
}

func (s *pluginAlarmScheduler) dispatchAlarm(ctx context.Context, lifecycle *pluginLifecycle, inst *Instance, entry *scheduledPluginAlarm) {
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()

	if inst.process == nil {
		alarm, ok := s.consumeDue(entry)
		if !ok {
			return
		}
		if dispatcher, ok := inst.Implementation().(alarmDispatcher); ok {
			if err := dispatcher.RunAlarm(runCtx, alarm); err != nil {
				util.GetLogger().Warn(runCtx, fmt.Sprintf("plugin alarm failed (%s/%s): %v", inst.Metadata.Id, alarm.Name, err))
			}
		}
		return
	}

	if !entry.Persist {
		lifecycle.offlineLifecycle.RLock()
		defer lifecycle.offlineLifecycle.RUnlock()
		if network.IsOffline() || lifecycle.stopping.Load() || pluginInstanceDisabled(inst) || inst.Implementation() == nil || lifecycle.GetPluginInstanceById(inst.Metadata.Id) != inst {
			return
		}
		done := inst.TrackProcessActivityWithReason(ProcessPinRunningAlarm)
		if done == nil {
			return
		}
		defer done()
		alarm, ok := s.consumeDue(entry)
		if !ok {
			return
		}
		if dispatcher, ok := inst.Implementation().(alarmDispatcher); ok {
			if err := dispatcher.RunAlarm(runCtx, alarm); err != nil && runCtx.Err() == nil && !strings.Contains(err.Error(), "context canceled") {
				util.GetLogger().Warn(runCtx, fmt.Sprintf("ephemeral plugin alarm failed (%s/%s): %v", inst.Metadata.Id, alarm.Name, err))
			}
		}
		return
	}

	p := inst.process
	lifecycle.offlineLifecycle.RLock()
	p.transition.Lock()
	if network.IsOffline() || lifecycle.stopping.Load() || p.manualStop.Load() || p.suspended.Load() || pluginInstanceDisabled(inst) || lifecycle.GetPluginInstanceById(inst.Metadata.Id) != inst {
		p.transition.Unlock()
		lifecycle.offlineLifecycle.RUnlock()
		return
	}
	alarm, ok := s.consumeDue(entry)
	if !ok {
		p.transition.Unlock()
		lifecycle.offlineLifecycle.RUnlock()
		return
	}
	err := lifecycle.activatePluginOnline(runCtx, inst)
	host := inst.Host.(*dedicatedHost)
	generation := host.current()
	dispatcher, _ := inst.Implementation().(alarmDispatcher)
	p.transition.Unlock()
	lifecycle.offlineLifecycle.RUnlock()

	defer func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancelCleanup()
		lifecycle.offlineLifecycle.RLock()
		defer lifecycle.offlineLifecycle.RUnlock()
		p.transition.Lock()
		defer p.transition.Unlock()
		if generation != nil && host.current() == generation && lifecycle.GetPluginInstanceById(inst.Metadata.Id) == inst {
			if runCtx.Err() != nil {
				host.Stop(cleanupCtx)
			}
			p.mu.Lock()
			pinned := p.active > 0 || p.leases.Len() > 0
			retire := !pinned && !inst.backgroundAllowed() && (lifecycle.pinnedOwners == nil || !lifecycle.pinnedOwners(cleanupCtx)[inst.Metadata.Id])
			if retire {
				p.closing = true
			}
			p.mu.Unlock()
			if runCtx.Err() != nil || dispatcher == nil || retire {
				lifecycle.deactivatePluginLocked(cleanupCtx, inst)
				if !network.IsOffline() && !p.manualStop.Load() && !pluginInstanceDisabled(inst) && !lifecycle.stopping.Load() {
					inst.armProcessHotkeys(cleanupCtx)
				}
			}
		}
	}()

	if err == nil && dispatcher != nil {
		err = dispatcher.RunAlarm(runCtx, alarm)
	}
	if err != nil {
		util.GetLogger().Warn(runCtx, fmt.Sprintf("persisted plugin alarm failed (%s/%s): %v", inst.Metadata.Id, alarm.Name, err))
	}
}
