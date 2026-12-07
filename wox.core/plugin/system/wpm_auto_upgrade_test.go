package system

import (
	"context"
	"errors"
	"sync"
	"testing"

	"wox/database"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func TestWPMAutoUpgradeSettingDefinition(t *testing.T) {
	w := &WPMPlugin{}
	defs := w.GetMetadata().SettingDefinitions

	var found *definition.PluginSettingValueCheckBox
	var isPlatformSpecific bool
	for _, item := range defs {
		if item.Value != nil && item.Value.GetKey() == autoUpgradePluginsKey {
			isPlatformSpecific = item.IsPlatformSpecific
			cb, ok := item.Value.(*definition.PluginSettingValueCheckBox)
			require.True(t, ok, "auto_upgrade_plugins must be a checkbox")
			found = cb
			break
		}
	}
	require.NotNil(t, found)
	require.False(t, isPlatformSpecific, "auto_upgrade_plugins should sync across platforms")
	require.Equal(t, "false", found.DefaultValue)
	require.Equal(t, "i18n:plugin_wpm_auto_upgrade_plugins", found.Label)
	require.Equal(t, "i18n:plugin_wpm_auto_upgrade_plugins_tooltip", found.Tooltip)
}

func TestWPMAutoUpgradeCandidatesFilterToEnabledWasm(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	require.NoError(t, util.GetLocation().Init())
	require.NoError(t, database.Init(context.Background()))
	sqlDB, err := database.GetDB().DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	mkInst := func(id, version string, runtime plugin.Runtime, disabled, sys, dev bool) *plugin.Instance {
		return &plugin.Instance{
			Metadata: plugin.Metadata{
				Id:      id,
				Version: version,
				Runtime: string(runtime),
			},
			IsSystemPlugin: sys,
			IsDevPlugin:    dev,
			Setting: &setting.PluginSetting{
				Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), id), "disabled", disabled),
			},
		}
	}

	installed := map[string]*plugin.Instance{
		"wasm-ok":       mkInst("wasm-ok", "1.0.0", plugin.PLUGIN_RUNTIME_WASM, false, false, false),
		"wasm-disabled": mkInst("wasm-disabled", "1.0.0", plugin.PLUGIN_RUNTIME_WASM, true, false, false),
		"wasm-system":   mkInst("wasm-system", "1.0.0", plugin.PLUGIN_RUNTIME_WASM, false, true, false),
		"wasm-dev":      mkInst("wasm-dev", "1.0.0", plugin.PLUGIN_RUNTIME_WASM, false, false, true),
		"wasm-current":  mkInst("wasm-current", "2.0.0", plugin.PLUGIN_RUNTIME_WASM, false, false, false),
		"wasm-to-node":  mkInst("wasm-to-node", "1.0.0", plugin.PLUGIN_RUNTIME_WASM, false, false, false),
		"py-plugin":     mkInst("py-plugin", "1.0.0", plugin.PLUGIN_RUNTIME_PYTHON, false, false, false),
		"node-to-wasm":  mkInst("node-to-wasm", "1.0.0", plugin.PLUGIN_RUNTIME_NODEJS, false, false, false),
	}

	manifests := []plugin.StorePluginManifest{
		{Id: "wasm-ok", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-disabled", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-system", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-dev", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-current", Version: "2.0.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-to-node", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_NODEJS},
		{Id: "py-plugin", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_PYTHON},
		{Id: "node-to-wasm", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "not-installed", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
	}

	got := wpmAutoUpgradeCandidates(manifests, installed)
	require.Len(t, got, 1)
	require.Equal(t, "wasm-ok", got[0].Id)
}

func newTestAutoUpgrader(
	enabled *bool,
	wpmDisabled *bool,
	offline *bool,
	visible *bool,
	manifests *[]plugin.StorePluginManifest,
	installed *map[string]*plugin.Instance,
	upgradeFn func(ctx context.Context, manifest plugin.StorePluginManifest) error,
) *wpmAutoUpgrader {
	return &wpmAutoUpgrader{
		attemptedVersions:    util.NewHashMap[string, string](),
		isEnabled:            func(context.Context) bool { return *enabled },
		isWPMDisabled:        func() bool { return *wpmDisabled },
		isThirdPartyDisabled: func() bool { return false },
		isOffline:            func() bool { return *offline },
		isVisible:            func() bool { return *visible },
		getManifests:         func(context.Context) []plugin.StorePluginManifest { return *manifests },
		getInstalled:         func() map[string]*plugin.Instance { return *installed },
		upgradeFn:            upgradeFn,
		runAsync:             func(_ context.Context, _ string, fn func()) { fn() },
	}
}

func TestWPMAutoUpgradeDefersWhileVisibleAndRunsOnHide(t *testing.T) {
	enabled := true
	wpmDisabled := false
	offline := false
	visible := true

	installed := map[string]*plugin.Instance{
		"wasm-1": {Metadata: plugin.Metadata{Id: "wasm-1", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
		"wasm-2": {Metadata: plugin.Metadata{Id: "wasm-2", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
	}
	manifests := []plugin.StorePluginManifest{
		{Id: "wasm-1", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-2", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
	}

	var upgraded []string
	upgrader := newTestAutoUpgrader(&enabled, &wpmDisabled, &offline, &visible, &manifests, &installed, func(_ context.Context, m plugin.StorePluginManifest) error {
		upgraded = append(upgraded, m.Id)
		installed[m.Id].Metadata.Version = m.Version
		// Simulate user opening the launcher mid-batch after the first plugin finishes.
		if m.Id == "wasm-1" {
			visible = true
		}
		return nil
	})

	// Initial trigger while visible: deferred.
	upgrader.Trigger(context.Background(), true)
	require.Empty(t, upgraded)

	// Hide launcher: runs wasm-1, then defers wasm-2 when launcher re-opens mid-batch.
	visible = false
	upgrader.OnAllSessionsHidden(context.Background())
	require.Equal(t, []string{"wasm-1"}, upgraded)

	// Hide launcher again: completes wasm-2.
	visible = false
	upgrader.OnAllSessionsHidden(context.Background())
	require.Equal(t, []string{"wasm-1", "wasm-2"}, upgraded)
}

func TestWPMAutoUpgradeToggleOnRunsImmediatelyAndResetsDedup(t *testing.T) {
	enabled := true
	wpmDisabled := false
	offline := false
	visible := true // User is in Settings, so UI is visible.

	installed := map[string]*plugin.Instance{
		"wasm-1": {Metadata: plugin.Metadata{Id: "wasm-1", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
	}
	manifests := []plugin.StorePluginManifest{
		{Id: "wasm-1", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
	}

	var attempts int
	upgrader := newTestAutoUpgrader(&enabled, &wpmDisabled, &offline, &visible, &manifests, &installed, func(_ context.Context, m plugin.StorePluginManifest) error {
		attempts++
		if attempts == 1 {
			return errors.New("transient error")
		}
		installed[m.Id].Metadata.Version = m.Version
		return nil
	})

	// First explicit toggle ON runs even while Settings is visible.
	upgrader.ResetAttempted()
	upgrader.Trigger(context.Background(), false)
	require.Equal(t, 1, attempts)
	require.Equal(t, "1.0.0", installed["wasm-1"].Metadata.Version)

	// Background trigger while hidden skips the already-failed 1.1.0.
	visible = false
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 1, attempts)

	// Toggling ON again resets dedup and retries immediately even while Settings is visible.
	visible = true
	upgrader.ResetAttempted()
	upgrader.Trigger(context.Background(), false)
	require.Equal(t, 2, attempts)
	require.Equal(t, "1.1.0", installed["wasm-1"].Metadata.Version)
}

func TestWPMAutoUpgradeDeduplicatesFailedAndPermissionSkippedVersions(t *testing.T) {
	enabled := true
	wpmDisabled := false
	offline := false
	visible := false

	installed := map[string]*plugin.Instance{
		"wasm-perm": {Metadata: plugin.Metadata{Id: "wasm-perm", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
		"wasm-net":  {Metadata: plugin.Metadata{Id: "wasm-net", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
	}
	manifests := []plugin.StorePluginManifest{
		{Id: "wasm-net", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
		{Id: "wasm-perm", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
	}

	var mu sync.Mutex
	calls := map[string]int{}
	netErr := network.ErrOffline
	upgrader := newTestAutoUpgrader(&enabled, &wpmDisabled, &offline, &visible, &manifests, &installed, func(_ context.Context, m plugin.StorePluginManifest) error {
		mu.Lock()
		calls[m.Id+"@"+m.Version]++
		mu.Unlock()
		if m.Id == "wasm-perm" {
			return plugin.ErrAutoUpgradeRequiresPermissionReview
		}
		return netErr
	})

	upgrader.Trigger(context.Background(), true)
	// wasm-net fails with ErrOffline (not cached and breaks loop); wasm-perm not reached yet.
	require.Equal(t, 1, calls["wasm-net@1.1.0"])
	require.Equal(t, 0, calls["wasm-perm@1.1.0"])

	// Next refresh with network restored: wasm-net retries and succeeds, wasm-perm hits permission skip and is cached.
	netErr = nil
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 2, calls["wasm-net@1.1.0"])
	require.Equal(t, 1, calls["wasm-perm@1.1.0"])

	// Next refresh for same 1.1.0: wasm-perm is NOT retried.
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 1, calls["wasm-perm@1.1.0"])

	// When store publishes 1.2.0 for wasm-perm, it IS retried.
	manifests[1].Version = "1.2.0"
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 1, calls["wasm-perm@1.2.0"])
}

func TestWPMAutoUpgradeRespectsDisabledWPMAndOfflineMode(t *testing.T) {
	enabled := true
	wpmDisabled := true
	offline := false
	visible := false

	installed := map[string]*plugin.Instance{
		"wasm-1": {Metadata: plugin.Metadata{Id: "wasm-1", Version: "1.0.0", Runtime: string(plugin.PLUGIN_RUNTIME_WASM)}},
	}
	manifests := []plugin.StorePluginManifest{
		{Id: "wasm-1", Version: "1.1.0", Runtime: plugin.PLUGIN_RUNTIME_WASM},
	}

	var calls int
	upgrader := newTestAutoUpgrader(&enabled, &wpmDisabled, &offline, &visible, &manifests, &installed, func(_ context.Context, m plugin.StorePluginManifest) error {
		calls++
		return nil
	})

	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 0, calls)

	wpmDisabled = false
	offline = true
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 0, calls)

	offline = false
	enabled = false
	upgrader.Trigger(context.Background(), true)
	require.Equal(t, 0, calls)
}
