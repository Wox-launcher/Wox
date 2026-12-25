package wasm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	runtimedebug "runtime/debug"
	"strings"
	"sync"
	"time"

	"wox/plugin"
	"wox/util"
	"wox/util/processmemory"

	"github.com/tetratelabs/wazero"
)

const (
	// 256 MiB is only a cap: wazero commits pages lazily, and plugins that index large datasets
	// (for example icon sets of 10+ MiB) need headroom beyond the old 64 MiB.
	defaultMaxMemoryPages     uint32 = 4096 // 256 MiB (4096 * 64 KiB)
	supportedABIVersion       uint32 = 1
	defaultQueryCancelGrace          = 15 * time.Millisecond
	wasmReclaimThresholdBytes uint64 = 16 << 20
	wasmReclaimDebounceDelay         = 2 * time.Second
)

var (
	wasmReclaimMu    sync.Mutex
	wasmReclaimTimer *time.Timer
	wasmReclaimFunc  = defaultReclaimWasmMemory
	wasmReclaimDelay = wasmReclaimDebounceDelay
)

func defaultReclaimWasmMemory() {
	// FreeOSMemory runs a GC cycle (so wazevo executable finalizers release JIT pages)
	// and scavenges idle Go heap spans back to the OS.
	runtimedebug.FreeOSMemory()
	_ = processmemory.ReleaseIdleNativeHeap()
}

// reclaimWasmMemoryNow cancels any pending debounced reclaim and releases freed WASM memory immediately.
func reclaimWasmMemoryNow() {
	wasmReclaimMu.Lock()
	if wasmReclaimTimer != nil {
		wasmReclaimTimer.Stop()
		wasmReclaimTimer = nil
	}
	reclaim := wasmReclaimFunc
	wasmReclaimMu.Unlock()
	reclaim()
}

// scheduleWasmMemoryReclaim coalesces consecutive WASM plugin exits (such as scheduled runs)
// into a single GC + OS memory reclaim after the burst settles.
func scheduleWasmMemoryReclaim() {
	wasmReclaimMu.Lock()
	delay := wasmReclaimDelay
	if wasmReclaimTimer != nil {
		wasmReclaimTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		wasmReclaimMu.Lock()
		if wasmReclaimTimer != timer {
			wasmReclaimMu.Unlock()
			return
		}
		wasmReclaimTimer = nil
		reclaim := wasmReclaimFunc
		wasmReclaimMu.Unlock()
		reclaim()
	})
	wasmReclaimTimer = timer
	wasmReclaimMu.Unlock()
}

// newDiskCompilationCache opens a per-plugin compilation cache backed by the shared on-disk
// directory so compiled machine code is reused across runs while allowing Close to tear down
// the wazevo engine completely (avoiding wazero's sortedCompiledModules backing-array retention).
func newDiskCompilationCache() wazero.CompilationCache {
	cacheDir := filepath.Join(util.GetLocation().GetCacheDirectory(), "wasm-compile-cache")
	if err := os.MkdirAll(cacheDir, 0o755); err == nil {
		if cache, cacheErr := wazero.NewCompilationCacheWithDir(cacheDir); cacheErr == nil {
			return cache
		}
	}
	return wazero.NewCompilationCache()
}

func init() {
	plugin.AllHosts = append(plugin.AllHosts, plugin.NewProcessPoolWithoutStandby(newWasmHost))
}

func newWasmHost() plugin.Host {
	return &WasmHost{maxMemoryPages: defaultMaxMemoryPages}
}

// WasmHost runs a single sandboxed WebAssembly plugin inside wazero.
// Each active plugin owns its own WasmHost generation via ProcessPoolWithoutStandby.
type WasmHost struct {
	mu             sync.Mutex
	started        bool
	hostCtx        context.Context
	cancelHost     context.CancelFunc
	activePlugin   *WasmPlugin
	maxMemoryPages uint32
	compileCache   wazero.CompilationCache
}

func (h *WasmHost) GetRuntime(context.Context) plugin.Runtime {
	return plugin.PLUGIN_RUNTIME_WASM
}

func (h *WasmHost) Start(context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.started {
		return nil
	}
	h.hostCtx, h.cancelHost = context.WithCancel(context.Background())
	h.started = true
	return nil
}

func (h *WasmHost) Stop(ctx context.Context) {
	h.mu.Lock()
	cancel := h.cancelHost
	active := h.activePlugin
	h.cancelHost = nil
	h.hostCtx = nil
	h.activePlugin = nil
	h.started = false
	h.mu.Unlock()

	// Cancel first so any running WASM loop is interrupted immediately via WithCloseOnContextDone.
	if cancel != nil {
		cancel()
	}
	if active != nil {
		peak := max(active.peakMemoryBytes(), active.memoryBytes())
		active.close(ctx)
		if peak >= wasmReclaimThresholdBytes {
			reclaimWasmMemoryNow()
		} else {
			scheduleWasmMemoryReclaim()
		}
	}
}

func (h *WasmHost) IsStarted(context.Context) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.started
}

func (h *WasmHost) RuntimeStatus(context.Context) plugin.RuntimeHostStatus {
	return plugin.RuntimeHostStatus{
		StatusCode:    plugin.RuntimeHostStatusRunning,
		StatusMessage: "Built-in WebAssembly sandbox runtime (wazero).",
		CanRestart:    false,
	}
}

func (h *WasmHost) InProcessMemoryBytes() uint64 {
	h.mu.Lock()
	active := h.activePlugin
	h.mu.Unlock()
	if active == nil {
		return 0
	}
	return active.memoryBytes()
}

func (h *WasmHost) InProcessCPUTime() time.Duration {
	h.mu.Lock()
	active := h.activePlugin
	h.mu.Unlock()
	if active == nil {
		return 0
	}
	return active.cpuTime()
}

func (h *WasmHost) LoadPlugin(ctx context.Context, metadata plugin.Metadata, pluginDirectory string) (plugin.Plugin, error) {
	entryPath, err := resolveSafeEntryPath(pluginDirectory, metadata.Entry)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if !h.started {
		h.hostCtx, h.cancelHost = context.WithCancel(context.Background())
		h.started = true
	}
	hostCtx := h.hostCtx
	maxPages := h.maxMemoryPages
	if maxPages == 0 {
		maxPages = defaultMaxMemoryPages
	}
	cache := h.compileCache
	var ownedCache wazero.CompilationCache
	if cache == nil {
		ownedCache = newDiskCompilationCache()
		cache = ownedCache
	}
	h.mu.Unlock()

	closeOwnedCache := func() {
		if ownedCache != nil {
			_ = ownedCache.Close(context.Background())
		}
	}

	ctx, cancelLoad := context.WithCancel(ctx)
	defer cancelLoad()
	stopWatch := context.AfterFunc(hostCtx, cancelLoad)
	defer stopWatch()
	wasmBytes, err := os.ReadFile(entryPath)
	if err != nil {
		closeOwnedCache()
		return nil, fmt.Errorf("failed to read wasm entry %s: %w", metadata.Entry, err)
	}

	cfg := wazero.NewRuntimeConfig().
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(maxPages).
		WithCompilationCache(cache)

	rt := wazero.NewRuntimeWithConfig(hostCtx, cfg)
	stderr := newStderrRing(wasiMaxStderrBytes)
	if _, err := instantiateMinimalWASI(ctx, rt, stderr); err != nil {
		_ = rt.Close(context.Background())
		closeOwnedCache()
		return nil, fmt.Errorf("failed to instantiate WASI host module: %w", err)
	}

	wp := &WasmPlugin{
		metadata:          metadata,
		pluginDirectory:   pluginDirectory,
		host:              h,
		hostCtx:           hostCtx,
		runtime:           rt,
		ownedCompileCache: ownedCache,
		stderr:            stderr,
		callGate:          make(chan struct{}, 1),
		queryCancelGrace:  defaultQueryCancelGrace,
		selectionPaths:    util.NewHashMap[string, []string](),
	}

	if err := wp.instantiateWoxHostModule(ctx); err != nil {
		_ = rt.Close(context.Background())
		closeOwnedCache()
		return nil, fmt.Errorf("failed to instantiate wox host module: %w", err)
	}

	compiled, err := rt.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = rt.Close(context.Background())
		closeOwnedCache()
		return nil, fmt.Errorf("failed to compile wasm module: %w", err)
	}
	wp.compiled = compiled

	if err := wp.instantiateGuestLocked(ctx); err != nil {
		_ = compiled.Close(context.Background())
		_ = rt.Close(context.Background())
		closeOwnedCache()
		return nil, err
	}

	h.mu.Lock()
	if h.hostCtx != hostCtx || h.activePlugin != nil {
		h.mu.Unlock()
		wp.close(ctx)
		return nil, context.Canceled
	}
	h.activePlugin = wp
	h.mu.Unlock()

	return wp, nil
}

func (h *WasmHost) UnloadPlugin(ctx context.Context, _ plugin.Metadata) {
	h.Stop(ctx)
}

func resolveSafeEntryPath(pluginDirectory, entry string) (string, error) {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return "", fmt.Errorf("missing wasm Entry in plugin.json")
	}
	if filepath.IsAbs(trimmed) {
		return "", fmt.Errorf("wasm Entry must be a relative path")
	}
	absDir, err := filepath.Abs(pluginDirectory)
	if err != nil {
		return "", err
	}
	target := filepath.Clean(filepath.Join(absDir, trimmed))
	rel, err := filepath.Rel(absDir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("wasm Entry escapes plugin directory: %s", entry)
	}
	return target, nil
}

func (p *WasmPlugin) instantiateGuestLocked(ctx context.Context) error {
	p.selectionPaths.Clear()
	p.moduleGeneration.Add(1)
	modCfg := wazero.NewModuleConfig().WithName("")
	// Failed instantiation can leave allocated pages without a module to close.
	defer func() {
		if p.mod == nil {
			p.memory.release()
		}
	}()
	mod, err := p.runtime.InstantiateModule(p.memory.withAllocator(ctx), p.compiled, modCfg)
	if err != nil {
		msg := p.stderr.takeString()
		if msg != "" {
			return fmt.Errorf("failed to instantiate wasm module: %w (stderr: %s)", err, msg)
		}
		return fmt.Errorf("failed to instantiate wasm module: %w", err)
	}

	abiFn := mod.ExportedFunction("wox_abi_version")
	allocFn := mod.ExportedFunction("wox_alloc")
	freeFn := mod.ExportedFunction("wox_free")
	handleFn := mod.ExportedFunction("wox_handle")
	if abiFn == nil || allocFn == nil || freeFn == nil || handleFn == nil || mod.Memory() == nil {
		_ = mod.Close(ctx)
		return fmt.Errorf("wasm module missing required ABI exports (wox_abi_version, wox_alloc, wox_free, wox_handle, memory)")
	}

	res, err := abiFn.Call(ctx)
	if err != nil {
		_ = mod.Close(ctx)
		return fmt.Errorf("failed to query wox_abi_version: %w", err)
	}
	if len(res) != 1 || uint32(res[0]) != supportedABIVersion {
		_ = mod.Close(ctx)
		got := uint32(0)
		if len(res) > 0 {
			got = uint32(res[0])
		}
		return fmt.Errorf("unsupported wox ABI version %d (expected %d)", got, supportedABIVersion)
	}

	p.mod = mod
	p.fnAlloc = allocFn
	p.fnFree = freeFn
	p.fnHandle = handleFn
	p.tainted.Store(false)
	return nil
}

func (p *WasmPlugin) memoryBytes() uint64 {
	p.modMu.RLock()
	mod := p.mod
	p.modMu.RUnlock()
	if mod == nil || mod.IsClosed() || mod.Memory() == nil {
		return 0
	}
	return uint64(mod.Memory().Size())
}

func (p *WasmPlugin) cpuTime() time.Duration {
	return time.Duration(p.wasmCPUNanos.Load())
}

func (p *WasmPlugin) close(ctx context.Context) {
	p.closed.Store(true)
	// Stop cancels hostCtx before waiting. Let the current call finish using its
	// module exports, including the final free, before clearing the handles.
	p.callGate <- struct{}{}
	defer func() { <-p.callGate }()
	p.releaseGuestResources()
	p.selectionPaths.Clear()
	closeCtx := context.Background()
	p.modMu.Lock()
	p.closeGuestLocked()
	p.modMu.Unlock()
	if p.compiled != nil {
		_ = p.compiled.Close(closeCtx)
		p.compiled = nil
	}
	if p.runtime != nil {
		_ = p.runtime.Close(closeCtx)
		p.runtime = nil
	}
	if p.ownedCompileCache != nil {
		_ = p.ownedCompileCache.Close(closeCtx)
		p.ownedCompileCache = nil
	}
}

// Called with callGate and modMu held, after all guest frames have unwound.
func (p *WasmPlugin) closeGuestLocked() {
	if p.mod != nil {
		_ = p.mod.Close(context.Background())
		p.mod = nil
		p.fnAlloc = nil
		p.fnFree = nil
		p.fnHandle = nil
	}
	p.memory.release()
}
