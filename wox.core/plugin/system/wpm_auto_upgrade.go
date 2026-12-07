package system

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"wox/network"
	"wox/plugin"
	"wox/util"
)

type wpmAutoUpgrader struct {
	mu                sync.Mutex
	running           bool
	pending           bool
	pendingAllowVis   bool
	attemptedVersions *util.HashMap[string, string]

	isEnabled            func(ctx context.Context) bool
	isWPMDisabled        func() bool
	isThirdPartyDisabled func() bool
	isOffline            func() bool
	isVisible            func() bool
	getManifests         func(ctx context.Context) []plugin.StorePluginManifest
	getInstalled         func() map[string]*plugin.Instance
	upgradeFn            func(ctx context.Context, manifest plugin.StorePluginManifest) error
	runAsync             func(ctx context.Context, desc string, fn func())
}

func (w *WPMPlugin) newAutoUpgrader() *wpmAutoUpgrader {
	return &wpmAutoUpgrader{
		attemptedVersions: util.NewHashMap[string, string](),
		isEnabled: func(ctx context.Context) bool {
			return w.api != nil && w.api.GetSetting(ctx, autoUpgradePluginsKey) == "true"
		},
		isWPMDisabled: func() bool {
			inst := plugin.GetPluginManager().GetPluginInstanceById(wpmPluginID)
			return inst != nil && inst.Setting != nil && inst.Setting.Disabled != nil && inst.Setting.Disabled.Get()
		},
		isThirdPartyDisabled: util.IsThirdPartyPluginsDisabled,
		isOffline:            network.IsOffline,
		isVisible: func() bool {
			return plugin.GetPluginManager().HasAnyVisibleSession()
		},
		getManifests: func(ctx context.Context) []plugin.StorePluginManifest {
			return plugin.GetStoreManager().Search(ctx, "")
		},
		getInstalled: w.buildInstalledPluginLookup,
		upgradeFn: func(ctx context.Context, manifest plugin.StorePluginManifest) error {
			return plugin.GetStoreManager().AutoUpgrade(ctx, manifest)
		},
		runAsync: func(ctx context.Context, desc string, fn func()) {
			util.Go(ctx, desc, fn)
		},
	}
}

// ResetAttempted clears per-session skip/failure deduplication so the next
// trigger retries every eligible plugin version (e.g. when the user toggles the setting on).
func (u *wpmAutoUpgrader) ResetAttempted() {
	if u == nil || u.attemptedVersions == nil {
		return
	}
	u.attemptedVersions.Clear()
}

// CancelPending drops any queued run that was waiting for the launcher to hide.
func (u *wpmAutoUpgrader) CancelPending() {
	if u == nil {
		return
	}
	u.mu.Lock()
	u.pending = false
	u.pendingAllowVis = false
	u.mu.Unlock()
}

// Trigger schedules a background auto-upgrade pass. When deferIfVisible is true,
// execution waits until all launcher/UI sessions are hidden.
func (u *wpmAutoUpgrader) Trigger(ctx context.Context, deferIfVisible bool) {
	if u == nil {
		return
	}
	if !u.canProceed(ctx) {
		return
	}

	u.mu.Lock()
	if deferIfVisible && u.isVisible != nil && u.isVisible() {
		u.pending = true
		u.mu.Unlock()
		return
	}
	if u.running {
		u.pending = true
		if !deferIfVisible {
			u.pendingAllowVis = true
		}
		u.mu.Unlock()
		return
	}
	u.running = true
	u.pending = false
	u.pendingAllowVis = false
	u.mu.Unlock()

	runCtx := context.WithoutCancel(ctx)
	u.runAsync(runCtx, "wpm auto upgrade plugins", func() {
		u.runLoop(runCtx, deferIfVisible)
	})
}

// OnAllSessionsHidden resumes a deferred auto-upgrade pass once no UI session is visible.
func (u *wpmAutoUpgrader) OnAllSessionsHidden(ctx context.Context) {
	if u == nil {
		return
	}
	u.mu.Lock()
	shouldRun := u.pending && !u.running
	u.mu.Unlock()
	if !shouldRun {
		return
	}
	u.Trigger(ctx, true)
}

func (u *wpmAutoUpgrader) canProceed(ctx context.Context) bool {
	if u.isThirdPartyDisabled != nil && u.isThirdPartyDisabled() {
		return false
	}
	if u.isWPMDisabled != nil && u.isWPMDisabled() {
		return false
	}
	if u.isEnabled != nil && !u.isEnabled(ctx) {
		return false
	}
	if u.isOffline != nil && u.isOffline() {
		return false
	}
	return true
}

func (u *wpmAutoUpgrader) runLoop(ctx context.Context, deferIfVisible bool) {
	allowVisible := !deferIfVisible
	for {
		if !u.canProceed(ctx) {
			u.mu.Lock()
			u.running = false
			u.pending = false
			u.pendingAllowVis = false
			u.mu.Unlock()
			return
		}

		if !allowVisible && u.isVisible != nil && u.isVisible() {
			u.mu.Lock()
			u.pending = true
			u.running = false
			u.mu.Unlock()
			return
		}

		candidates := wpmAutoUpgradeCandidates(u.getManifests(ctx), u.getInstalled())
		interruptedByVisible := false
		for _, manifest := range candidates {
			if !u.canProceed(ctx) {
				break
			}
			if !allowVisible && u.isVisible != nil && u.isVisible() {
				interruptedByVisible = true
				break
			}
			if attemptedVersion, ok := u.attemptedVersions.Load(manifest.Id); ok && attemptedVersion == manifest.Version {
				continue
			}

			err := u.upgradeFn(ctx, manifest)
			if err == nil {
				u.attemptedVersions.Delete(manifest.Id)
				util.GetLogger().Info(ctx, fmt.Sprintf("auto upgraded WASM plugin %s(%s) to %s", manifest.GetName(ctx), manifest.Id, manifest.Version))
				continue
			}
			if errors.Is(err, network.ErrOffline) {
				break
			}
			u.attemptedVersions.Store(manifest.Id, manifest.Version)
			switch {
			case errors.Is(err, plugin.ErrAutoUpgradeRequiresPermissionReview):
				util.GetLogger().Info(ctx, fmt.Sprintf("skipped auto upgrade for plugin %s(%s) %s: requires permission review", manifest.GetName(ctx), manifest.Id, manifest.Version))
			case errors.Is(err, plugin.ErrAutoUpgradeUnsupportedRuntime), errors.Is(err, plugin.ErrAutoUpgradeSkipped):
				util.GetLogger().Debug(ctx, fmt.Sprintf("skipped auto upgrade for plugin %s(%s) %s: %s", manifest.GetName(ctx), manifest.Id, manifest.Version, err.Error()))
			default:
				util.GetLogger().Warn(ctx, fmt.Sprintf("auto upgrade failed for plugin %s(%s) %s: %s", manifest.GetName(ctx), manifest.Id, manifest.Version, err.Error()))
			}
		}

		u.mu.Lock()
		if interruptedByVisible {
			u.pending = true
			u.running = false
			u.mu.Unlock()
			return
		}
		if !u.pending {
			u.running = false
			u.mu.Unlock()
			return
		}
		nextAllowVisible := u.pendingAllowVis
		if !nextAllowVisible && u.isVisible != nil && u.isVisible() {
			// Keep pending=true so OnAllSessionsHidden picks it up once the UI closes.
			u.running = false
			u.mu.Unlock()
			return
		}
		u.pending = false
		u.pendingAllowVis = false
		allowVisible = nextAllowVisible
		u.mu.Unlock()
	}
}

// wpmAutoUpgradeCandidates returns enabled, installed, sandboxed WASM plugins
// that have a newer WASM version available in the store.
func wpmAutoUpgradeCandidates(manifests []plugin.StorePluginManifest, installed map[string]*plugin.Instance) []plugin.StorePluginManifest {
	var candidates []plugin.StorePluginManifest
	for _, manifest := range manifests {
		inst, ok := installed[manifest.Id]
		if !ok || inst == nil {
			continue
		}
		if inst.IsSystemPlugin || inst.IsDevPlugin {
			continue
		}
		if inst.Setting != nil && inst.Setting.Disabled != nil && inst.Setting.Disabled.Get() {
			continue
		}
		if !inst.IsSandboxed() || plugin.ConvertToRuntime(string(manifest.Runtime)) != plugin.PLUGIN_RUNTIME_WASM {
			continue
		}
		if !plugin.IsVersionUpgradable(inst.Metadata.Version, manifest.Version) {
			continue
		}
		candidates = append(candidates, manifest)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Id < candidates[j].Id
	})
	return candidates
}
