package plugin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"wox/network"
	"wox/setting"
	"wox/util"
)

// IsRuntimeSuspendedOffline reports whether plugins of this runtime must stay suspended in offline mode.
// Built-in Go plugins and sandboxed WASM plugins stay runnable offline (with network APIs blocked),
// while unsandboxed runtimes cannot have their outbound network access isolated by Core.
func IsRuntimeSuspendedOffline(runtime Runtime) bool {
	normalized := ConvertToRuntime(strings.TrimSpace(string(runtime)))
	return normalized != PLUGIN_RUNTIME_GO && normalized != PLUGIN_RUNTIME_WASM
}

// IsOfflineSuspended reports whether this plugin instance is paused by offline mode.
// Built-in plugins and sandboxed WASM plugins stay runnable offline.
func (i *Instance) IsOfflineSuspended() bool {
	if i == nil || i.Host == nil || i.IsSandboxed() {
		return false
	}
	return network.IsOffline()
}

// SuspendOfflinePlugins releases unsandboxed third-party runtimes and stops in-flight network
// work for sandboxed plugins without changing saved plugin preferences.
func (l *pluginLifecycle) SuspendOfflinePlugins(ctx context.Context) {
	defer l.wakePeriodic()
	l.offlineLifecycle.Lock()
	defer l.offlineLifecycle.Unlock()
	for _, instance := range l.pluginInstancesSnapshot() {
		if instance.Host == nil {
			continue
		}
		if instance.IsSandboxed() {
			CancelPluginDownloads(instance.Metadata.Id)
			CancelPluginHttpRequests(instance.Metadata.Id)
			stopPluginNetworkAudio(instance.Metadata.Id)
			continue
		}
		l.deactivatePlugin(ctx, instance)
	}
	for _, host := range AllHosts {
		if IsRuntimeSuspendedOffline(host.GetRuntime(ctx)) {
			host.Stop(ctx)
		}
	}
	if l.alarms != nil {
		// Drop deadlines for newly suspended unsandboxed plugins while keeping sandboxed/system alarms scheduled.
		l.alarms.Wake()
	}
}

// ResumeOfflinePlugins reactivates known instances and discovers plugins skipped at offline startup.
func (l *pluginLifecycle) ResumeOfflinePlugins(ctx context.Context) error {
	defer l.wakePeriodic()
	if util.IsThirdPartyPluginsDisabled() {
		return nil
	}
	var failures []error
	for _, instance := range l.pluginInstancesSnapshot() {
		if instance.Host == nil || pluginInstanceDisabled(instance) {
			continue
		}
		if err := l.activatePlugin(ctx, instance); err != nil {
			failures = append(failures, fmt.Errorf("plugin %s: %w", instance.Metadata.Id, err))
		}

	}
	if network.IsOffline() {
		return errors.Join(append(failures, network.ErrOffline)...)
	}
	if l.alarms != nil {
		// Offline mode disarms the timer, including for owners that were already registered.
		l.alarms.Wake()
	}
	return errors.Join(append(failures, l.loadUserPlugins(ctx, true))...)
}

// registerOfflinePlugin exposes installed metadata without executing any third-party code.
func (l *pluginLifecycle) registerOfflinePlugin(ctx context.Context, host Host, metadata Metadata) error {
	if err := ensureWoxVersionSupported(metadata.GetName(ctx), metadata.MinWoxVersion); err != nil {
		return err
	}
	if pool, ok := host.(*ProcessPool); ok {
		return l.registerProcessPlugin(ctx, pool, metadata, true)
	}
	settings, err := setting.GetSettingManager().LoadPluginSetting(ctx, metadata.Id, metadata.SettingDefinitions.ToMap())
	if err != nil {
		return err
	}
	instance := &Instance{Metadata: metadata, Host: host, PluginDirectory: metadata.Directory, Setting: settings}
	instance.API = NewAPI(instance)
	instance.beginInitCycle()
	instance.finishInit(false, nil)
	l.appendPluginInstance(instance)
	return nil
}
