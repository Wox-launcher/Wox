package plugin

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
	"wox/setting"
	"wox/util"
	"wox/util/processmemory"
)

// ProcessPool exposes runtime diagnostics and keeps connected, empty interpreters for reuse.
// Only a dedicated host can load code, and a process is never returned to standby.
type ProcessPool struct {
	reclaimed bool
	Host
	newHost      func() Host
	standbyCount func(context.Context) int
	warmCancel   context.CancelFunc
	warmDone     chan struct{}
	active       *util.HashMap[Host, bool]
	lastAttempt  Host
	mu           sync.Mutex
	standby      []Host
	generation   uint64
	hiddenSince  time.Time
	// disableStandby is for embedded runtimes: creating an instance costs microseconds
	// and no OS process exists, so a pre-warmed empty instance would only waste memory.
	disableStandby bool
}

// InProcessResourceHost is implemented by runtimes that execute inside Core's own process.
// Their footprint cannot be sampled by PID, so they report it directly.
type InProcessResourceHost interface {
	InProcessMemoryBytes() uint64
	InProcessCPUTime() time.Duration
}

// NewProcessPoolWithoutStandby registers an embedded runtime with the same per-plugin
// lifecycle as external hosts but without a warm standby instance.
func NewProcessPoolWithoutStandby(factory func() Host) *ProcessPool {
	pool := NewProcessPool(factory)
	pool.disableStandby = true
	return pool
}

func NewProcessPool(factory func() Host) *ProcessPool {
	return NewProcessPoolWithStandbyLimit(factory, func(context.Context) int { return setting.DefaultPluginStandbyCount })
}

// NewProcessPoolWithStandbyLimit reads the configured capacity when reconciling the pool.
func NewProcessPoolWithStandbyLimit(factory func() Host, limit func(context.Context) int) *ProcessPool {
	return &ProcessPool{Host: factory(), newHost: factory, standbyCount: limit, active: util.NewHashMap[Host, bool]()}
}

func (p *ProcessPool) standbyLimit(ctx context.Context) int {
	return setting.NormalizePluginStandbyCount(p.standbyCount(ctx))
}

// Start checks that the runtime can launch even when standby is disabled.
func (p *ProcessPool) Start(ctx context.Context) error {
	if p.disableStandby {
		return nil
	}
	p.mu.Lock()
	generation := p.generation
	p.reclaimed = false
	p.mu.Unlock()
	return p.warm(ctx, generation, true)
}

// warm serializes empty-host creation separately from handoff and status reads.
// Preflight only needs one successful start and discards that host at a limit of zero.
func (p *ProcessPool) warm(ctx context.Context, generation uint64, preflight bool) error {
	p.mu.Lock()
	for p.warmDone != nil {
		done := p.warmDone
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
		}
		p.mu.Lock()
	}
	if generation != p.generation || p.reclaimed {
		p.mu.Unlock()
		return nil
	}
	limit := p.standbyLimit(ctx)
	removed := p.trimStandbyLocked(ctx, limit)
	required := limit
	if preflight {
		required = 1
	}
	if len(p.standby) >= required {
		p.mu.Unlock()
		stopHosts(ctx, removed)
		return nil
	}
	warmCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	p.warmCancel, p.warmDone = cancel, done
	defer func() {
		cancel()
		p.mu.Lock()
		p.warmCancel, p.warmDone = nil, nil
		close(done)
		p.mu.Unlock()
	}()
	p.mu.Unlock()
	stopHosts(ctx, removed)
	for {
		p.mu.Lock()
		limit := p.standbyLimit(ctx)
		if warmCtx.Err() != nil || generation != p.generation || p.reclaimed || (!preflight && len(p.standby) >= limit) {
			p.mu.Unlock()
			return warmCtx.Err()
		}
		p.mu.Unlock()

		host := p.newHost()
		err := host.Start(warmCtx)
		p.mu.Lock()
		current := warmCtx.Err() == nil && generation == p.generation && !p.reclaimed
		limit = p.standbyLimit(ctx)
		keep := current && err == nil && len(p.standby) < limit
		if current {
			p.lastAttempt = host
		}
		if keep {
			p.standby = append(p.standby, host)
		}
		p.mu.Unlock()
		if !keep {
			host.Stop(ctx)
		}
		if err != nil {
			return err
		}
		if preflight || !current {
			return warmCtx.Err()
		}
	}
}

func (p *ProcessPool) Stop(ctx context.Context) {
	p.mu.Lock()
	p.generation++
	hosts, done := p.releaseStandbyLocked()
	p.mu.Unlock()
	stopHosts(ctx, hosts)
	if done != nil {
		<-done
	}
}

// releaseStandbyLocked cancels only empty interpreters. Idle reclamation must
// leave the pool generation intact so an in-flight dedicated start can finish.
func (p *ProcessPool) releaseStandbyLocked() ([]Host, <-chan struct{}) {
	hosts := p.standby
	p.standby = nil
	p.lastAttempt = nil
	if p.warmCancel != nil {
		p.warmCancel()
	}
	return hosts, p.warmDone
}

// trimStandbyLocked detaches excess and exited hosts so they can be stopped outside the lock.
func (p *ProcessPool) trimStandbyLocked(ctx context.Context, limit int) []Host {
	var removed []Host
	kept := p.standby[:0]
	for _, host := range p.standby {
		if len(kept) < limit && host.IsStarted(ctx) {
			kept = append(kept, host)
		} else {
			removed = append(removed, host)
		}
	}
	clear(p.standby[len(kept):])
	p.standby = kept
	return removed
}

func stopHosts(ctx context.Context, hosts []Host) {
	for _, host := range hosts {
		host.Stop(ctx)
	}
}

func (p *ProcessPool) IsStarted(ctx context.Context) bool {
	if p.disableStandby {
		return true
	}
	p.mu.Lock()
	ready := slices.ContainsFunc(p.standby, func(h Host) bool { return h.IsStarted(ctx) })
	p.mu.Unlock()
	if ready {
		return true
	}
	return slices.ContainsFunc(p.active.Keys(), func(h Host) bool { return h.IsStarted(ctx) })
}

func (p *ProcessPool) RuntimeStatus(ctx context.Context) RuntimeHostStatus {
	p.mu.Lock()
	source := p.lastAttempt
	for _, host := range p.standby {
		if host.IsStarted(ctx) {
			source = host
			break
		}
	}
	p.mu.Unlock()
	for _, h := range p.active.Keys() {
		if h.IsStarted(ctx) {
			return h.RuntimeStatus(ctx)
		}
	}
	if source != nil {
		return source.RuntimeStatus(ctx)
	}
	return p.Host.RuntimeStatus(ctx)
}

// StandbyPIDs snapshots every empty interpreter for resource accounting.
func (p *ProcessPool) StandbyPIDs() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	pids := make([]int, 0, len(p.standby))
	for _, host := range p.standby {
		if pid := hostPID(host); pid > 0 {
			pids = append(pids, pid)
		}
	}
	return pids
}

// StandbyMembers reads only the sampled standby generation. It may be handed off between samples.
func (p *ProcessPool) StandbyMembers(pid int) []processmemory.DescendantProcess {
	p.mu.Lock()
	index := slices.IndexFunc(p.standby, func(host Host) bool { return hostPID(host) == pid })
	var host Host
	if index >= 0 {
		host = p.standby[index]
	}
	p.mu.Unlock()
	if source, ok := host.(interface {
		ProcessMembers() ([]processmemory.DescendantProcess, error)
	}); ok {
		members, _ := source.ProcessMembers()
		return members
	}
	return nil
}

func hostPID(host Host) int {
	if process, ok := host.(interface{ ProcessID() int }); ok {
		return process.ProcessID()
	}
	return 0
}

func (p *ProcessPool) LoadPlugin(context.Context, Metadata, string) (Plugin, error) {
	return nil, fmt.Errorf("standby cannot load plugin code")
}

// take transfers exclusive ownership and replenishes asynchronously. A stop
// between handoff and replenishment invalidates the pending refill.
func (p *ProcessPool) take(ctx context.Context) (Host, error) {
	p.mu.Lock()
	generation := p.generation
	var host Host
	var removed []Host
	replenish := false
	if !p.disableStandby {
		limit := p.standbyLimit(ctx)
		removed = p.trimStandbyLocked(ctx, limit)
		if last := len(p.standby) - 1; last >= 0 {
			host = p.standby[last]
			p.standby[last] = nil
			p.standby = p.standby[:last]
		}
		replenish = limit > 0 && !p.reclaimed && (p.hiddenSince.IsZero() || time.Since(p.hiddenSince) < pluginIdleTimeoutDuration(ctx))
	}
	p.mu.Unlock()
	stopHosts(ctx, removed)
	if host == nil {
		host = p.newHost()
		if err := host.Start(ctx); err != nil {
			p.mu.Lock()
			if !p.disableStandby && generation == p.generation {
				p.lastAttempt = host
			}
			p.mu.Unlock()
			host.Stop(ctx)
			return nil, err
		}
	}
	p.mu.Lock()
	if generation != p.generation {
		p.mu.Unlock()
		host.Stop(ctx)
		return nil, fmt.Errorf("plugin pool stopped during startup")
	}
	p.active.Store(host, true)
	p.mu.Unlock()
	if replenish {
		util.Go(ctx, "replenish plugin standby", func() {
			if err := p.warm(context.WithoutCancel(ctx), generation, false); err != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("plugin standby unavailable: %v", err))
			}
		})
	}
	return host, nil
}

// dedicatedHost stays with the installed instance while each wake obtains a fresh process.
type dedicatedHost struct {
	*ProcessPool
	id      string
	mu      sync.RWMutex
	process Host
}

func (h *dedicatedHost) current() Host {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.process
}

func (h *dedicatedHost) Start(ctx context.Context) error {
	// The instance transition lock serializes Start and Stop. Status reads must remain available during startup.
	if process := h.current(); process != nil {
		if process.IsStarted(ctx) {
			return nil
		}
		h.Stop(ctx)
	}
	process, err := h.take(ctx)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.process = process
	h.mu.Unlock()
	return nil
}

func (h *dedicatedHost) Stop(ctx context.Context) {
	h.mu.Lock()
	process := h.process
	h.process = nil
	h.mu.Unlock()
	if process != nil {
		h.active.Delete(process)
		process.Stop(ctx)
	}
}

func (h *dedicatedHost) IsStarted(ctx context.Context) bool {
	process := h.current()
	return process != nil && process.IsStarted(ctx)
}

func (h *dedicatedHost) ProcessID() int { return hostPID(h.current()) }

// InProcessMemoryBytes reports the embedded runtime footprint, or zero for process-backed hosts.
func (h *dedicatedHost) InProcessMemoryBytes() uint64 {
	if source, ok := h.current().(InProcessResourceHost); ok {
		return source.InProcessMemoryBytes()
	}
	return 0
}

func (h *dedicatedHost) InProcessCPUTime() time.Duration {
	if source, ok := h.current().(InProcessResourceHost); ok {
		return source.InProcessCPUTime()
	}
	return 0
}

// isInProcess reports whether the current generation runs inside Core.
func (h *dedicatedHost) isInProcess() bool {
	_, ok := h.current().(InProcessResourceHost)
	return ok
}

func (h *dedicatedHost) LoadPlugin(ctx context.Context, m Metadata, dir string) (Plugin, error) {
	process := h.current()
	if m.Id != h.id || process == nil {
		return nil, fmt.Errorf("plugin process is unavailable")
	}
	return process.LoadPlugin(ctx, m, dir)
}

func (h *dedicatedHost) UnloadPlugin(ctx context.Context, m Metadata) {
	process := h.current()
	if m.Id == h.id && process != nil {
		process.UnloadPlugin(ctx, m)
	}
}

// OwnsProcess rejects requests from standby and obsolete process generations.
func (i *Instance) OwnsProcess(host Host) bool {
	h, ok := i.Host.(*dedicatedHost)
	return ok && h.current() == host
}

// ProcessMembers exposes the same OS ownership boundary to the watchdog and doctor memory.
func (h *dedicatedHost) ProcessMembers() ([]processmemory.DescendantProcess, error) {
	if process, ok := h.current().(interface {
		ProcessMembers() ([]processmemory.DescendantProcess, error)
	}); ok {
		return process.ProcessMembers()
	}
	return nil, nil
}
