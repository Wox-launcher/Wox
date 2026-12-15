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

// ProcessPool exposes runtime diagnostics and keeps one connected, empty interpreter when standby is enabled.
// Only a dedicated host can load code, and a process is never returned to standby.
type ProcessPool struct {
	reclaimed bool
	Host
	newHost        func() Host
	standbyEnabled func() bool
	warmCancel     context.CancelFunc
	warmDone       chan struct{}
	warmPreflight  bool
	active         *util.HashMap[Host, bool]
	lastAttempt    Host
	mu             sync.Mutex
	standby        Host
	generation     uint64
	hiddenSince    time.Time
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
	return &ProcessPool{Host: factory(), newHost: factory, standbyEnabled: pluginStandbyEnabled, active: util.NewHashMap[Host, bool]()}
}

// The enabled default applies before settings initialization, including in isolated tests.
func pluginStandbyEnabled() bool {
	settings := setting.CurrentWoxSetting()
	return settings == nil || settings.EnablePluginStandby.Get()
}

// Start checks that the runtime can launch even when standby is disabled or reclaimed.
func (p *ProcessPool) Start(ctx context.Context) error {
	if p.disableStandby {
		return nil
	}
	p.mu.Lock()
	generation := p.generation
	p.mu.Unlock()
	return p.warm(ctx, generation, true)
}

// warm serializes empty-host creation separately from handoff and status reads.
// A preflight start still validates the runtime when standby is disabled or reclaimed,
// and is only canceled by pool Stop rather than idle/no-plugin standby reclamation.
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
	if generation != p.generation {
		p.mu.Unlock()
		if preflight {
			return context.Canceled
		}
		return nil
	}
	if !preflight && p.reclaimed {
		p.mu.Unlock()
		return nil
	}
	enabled := p.standbyEnabled()
	if (!enabled && !preflight) || (enabled && p.standby != nil && p.standby.IsStarted(ctx)) {
		p.mu.Unlock()
		return nil
	}
	warmCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	p.warmCancel, p.warmDone, p.warmPreflight = cancel, done, preflight
	previous := p.standby
	p.standby = nil
	p.mu.Unlock()
	defer func() {
		cancel()
		p.mu.Lock()
		p.warmCancel, p.warmDone, p.warmPreflight = nil, nil, false
		close(done)
		p.mu.Unlock()
	}()
	if previous != nil {
		previous.Stop(ctx)
	}
	host := p.newHost()
	err := host.Start(warmCtx)
	p.mu.Lock()
	stopped := generation != p.generation
	if warmCtx.Err() == nil && !stopped {
		p.lastAttempt = host
		if err == nil && !p.reclaimed && p.standbyEnabled() {
			p.standby = host
			p.mu.Unlock()
			return nil
		}
	}
	p.mu.Unlock()
	host.Stop(ctx)
	if err != nil {
		return err
	}
	if stopped {
		return context.Canceled
	}
	return warmCtx.Err()
}

func (p *ProcessPool) Stop(ctx context.Context) {
	p.mu.Lock()
	p.generation++
	host, done := p.releaseStandbyLocked(true)
	p.mu.Unlock()
	if host != nil {
		host.Stop(ctx)
	}
	if done != nil {
		<-done
	}
}

// releaseStandbyLocked cancels only the empty interpreter. Idle reclamation must
// leave the pool generation intact so an in-flight dedicated or preflight start can finish.
func (p *ProcessPool) releaseStandbyLocked(cancelPreflight bool) (Host, <-chan struct{}) {
	host := p.standby
	p.standby = nil
	p.lastAttempt = nil
	if p.warmCancel != nil && (cancelPreflight || !p.warmPreflight) {
		p.warmCancel()
	}
	return host, p.warmDone
}

func (p *ProcessPool) IsStarted(ctx context.Context) bool {
	if p.disableStandby {
		return true
	}
	p.mu.Lock()
	ready := p.standby != nil && p.standby.IsStarted(ctx)
	p.mu.Unlock()
	if ready {
		return true
	}
	return slices.ContainsFunc(p.active.Keys(), func(h Host) bool { return h.IsStarted(ctx) })
}

func (p *ProcessPool) RuntimeStatus(ctx context.Context) RuntimeHostStatus {
	p.mu.Lock()
	source := p.lastAttempt
	if p.standby != nil && p.standby.IsStarted(ctx) {
		source = p.standby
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

// ProcessID returns the current standby interpreter's PID, or zero if none exists.
func (p *ProcessPool) ProcessID() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return hostPID(p.standby)
}

// StandbyMembers reads only the sampled standby generation. It may be handed off between samples.
func (p *ProcessPool) StandbyMembers(pid int) []processmemory.DescendantProcess {
	p.mu.Lock()
	host := p.standby
	p.mu.Unlock()
	if host == nil || hostPID(host) != pid {
		return nil
	}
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
	host := p.standby
	p.standby = nil
	enabled := !p.disableStandby && p.standbyEnabled()
	replenish := enabled && !p.reclaimed && (p.hiddenSince.IsZero() || time.Since(p.hiddenSince) < pluginIdleTimeoutDuration(ctx))
	p.mu.Unlock()
	if host != nil && (!enabled || !host.IsStarted(ctx)) {
		host.Stop(ctx)
		host = nil
	}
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
