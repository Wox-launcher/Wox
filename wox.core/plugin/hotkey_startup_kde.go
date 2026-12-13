package plugin

import (
	"context"
	"errors"
	"strings"
	"sync"
	"wox/network"
	"wox/util"
)

// Startup loads each host's plugins in discovery order. Stop waiting at its last
// hotkey owner so unrelated plugin initialization and standby warming can continue.
func (l *pluginLifecycle) trackStartupHotkeys(runtime Runtime, plugins []Metadata) (string, func()) {
	for i := len(plugins) - 1; i >= 0; i-- {
		metadata := plugins[i]
		if strings.EqualFold(metadata.Runtime, string(runtime)) && metadata.hasGlobalHotkeys() {
			loaded := make(chan struct{})
			l.startupHotkeyLoads = append(l.startupHotkeyLoads, loaded)
			return metadata.Id, sync.OnceFunc(func() { close(loaded) })
		}
	}
	return "", nil
}

// WaitForStartupHotkeys runs after Start has scheduled every host. Shared hosts
// launch Init asynchronously, so loading their manifests alone is insufficient.
func (m *Manager) WaitForStartupHotkeys(ctx context.Context) error {
	for _, loaded := range m.lifecycle.startupHotkeyLoads {
		select {
		case <-loaded:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	incomplete := m.lifecycle.startupHotkeysIncomplete.Load() || network.IsOffline() || util.IsThirdPartyPluginsDisabled()
	for _, instance := range m.pluginInstancesSnapshot() {
		if instance.Metadata.hasGlobalHotkeys() && instance.WaitInit(ctx) != nil {
			// Still wait for the other owners so they can share the first bind.
			incomplete = true
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if incomplete {
		return errors.New("startup hotkeys may be incomplete")
	}
	return nil
}
