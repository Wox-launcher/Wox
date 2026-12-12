package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func TestAutoUpgradeRejectsNonWasmRuntime(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	managerInstance = newManager()
	t.Cleanup(func() { managerInstance = previousManager })

	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		prompts++
		return []bool{true}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	store := &Store{}

	// 1. Store manifest is Python.
	err := store.AutoUpgrade(t.Context(), StorePluginManifest{
		Id:          "py-plugin",
		Name:        "Py",
		Version:     "2.0.0",
		Runtime:     PLUGIN_RUNTIME_PYTHON,
		DownloadUrl: "https://example.invalid/py.wox",
	})
	require.ErrorIs(t, err, ErrAutoUpgradeUnsupportedRuntime)

	// 2. Installed plugin is NodeJS, store manifest is WASM (Node -> WASM transition).
	nodeInst := &Instance{
		Metadata: Metadata{Id: "node-to-wasm", Name: "NodePlugin", Version: "1.0.0", Runtime: string(PLUGIN_RUNTIME_NODEJS)},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "node-to-wasm"), "disabled", false)},
	}
	require.True(t, managerInstance.lifecycle.appendPluginInstance(nodeInst))
	err = store.AutoUpgrade(t.Context(), StorePluginManifest{
		Id:            "node-to-wasm",
		Name:          "NodePlugin",
		Version:       "2.0.0",
		MinWoxVersion: WasmPluginMinWoxVersion,
		Runtime:       PLUGIN_RUNTIME_WASM,
		DownloadUrl:   "https://example.invalid/plugin.wox",
	})
	require.ErrorIs(t, err, ErrAutoUpgradeUnsupportedRuntime)

	// 3. Installed plugin is WASM, store manifest is NodeJS (WASM -> Node transition).
	wasmInst := sandboxedInstance("wasm-to-node", []string{"api.example"})
	wasmInst.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "wasm-to-node"), "disabled", false)}
	require.True(t, managerInstance.lifecycle.appendPluginInstance(wasmInst))
	err = store.AutoUpgrade(t.Context(), StorePluginManifest{
		Id:          "wasm-to-node",
		Name:        "WasmPlugin",
		Version:     "2.0.0",
		Runtime:     PLUGIN_RUNTIME_NODEJS,
		DownloadUrl: "https://example.invalid/plugin.wox",
	})
	require.ErrorIs(t, err, ErrAutoUpgradeUnsupportedRuntime)
	require.Equal(t, 0, prompts)
}

func TestAutoUpgradeSkipsPermissionExpansionWithoutPrompting(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	managerInstance = newManager()
	t.Cleanup(func() { managerInstance = previousManager })

	old := sandboxedInstance("wasm-perm-expand", []string{"old.example"})
	old.Metadata.Version = "1.0.0"
	old.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), old.Metadata.Id), "disabled", false)}
	require.True(t, managerInstance.lifecycle.appendPluginInstance(old))

	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		prompts++
		return []bool{true}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	store := &Store{}
	manifest := StorePluginManifest{
		Id:            old.Metadata.Id,
		Name:          "Reader",
		Version:       "2.0.0",
		MinWoxVersion: WasmPluginMinWoxVersion,
		Runtime:       PLUGIN_RUNTIME_WASM,
		DownloadUrl:   "https://example.invalid/reader.wox",
		Permissions:   &MetadataPermissions{Network: []string{"old.example", "new.example"}},
	}
	err := store.AutoUpgrade(t.Context(), manifest)
	require.ErrorIs(t, err, ErrAutoUpgradeRequiresPermissionReview)
	require.Equal(t, 0, prompts)
	require.Same(t, old, managerInstance.GetPluginInstanceById(old.Metadata.Id))
	require.Equal(t, "1.0.0", old.Metadata.Version)
}

func TestAutoUpgradeSkipsDisabledSystemAndUpToDatePlugins(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	managerInstance = newManager()
	t.Cleanup(func() { managerInstance = previousManager })

	disabled := sandboxedInstance("wasm-disabled", nil)
	disabled.Metadata.Version = "1.0.0"
	disabled.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), disabled.Metadata.Id), "disabled", true)}

	sys := sandboxedInstance("wasm-sys", nil)
	sys.Metadata.Version = "1.0.0"
	sys.IsSystemPlugin = true
	sys.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), sys.Metadata.Id), "disabled", false)}

	upToDate := sandboxedInstance("wasm-current", nil)
	upToDate.Metadata.Version = "2.0.0"
	upToDate.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), upToDate.Metadata.Id), "disabled", false)}

	for _, inst := range []*Instance{disabled, sys, upToDate} {
		require.True(t, managerInstance.lifecycle.appendPluginInstance(inst))
	}

	store := &Store{}
	for _, id := range []string{"wasm-missing", disabled.Metadata.Id, sys.Metadata.Id, upToDate.Metadata.Id} {
		err := store.AutoUpgrade(t.Context(), StorePluginManifest{
			Id:            id,
			Name:          id,
			Version:       "2.0.0",
			MinWoxVersion: WasmPluginMinWoxVersion,
			Runtime:       PLUGIN_RUNTIME_WASM,
			DownloadUrl:   "https://example.invalid/plugin.wox",
		})
		require.ErrorIs(t, err, ErrAutoUpgradeSkipped)
	}
}

func TestAutoUpgradeUpgradesSandboxedWasmWithoutPrompting(t *testing.T) {
	t.Run("immediate", func(t *testing.T) { checkWasmUpgrade(t, false, false) })
	t.Run("on-demand", func(t *testing.T) { checkWasmUpgrade(t, true, false) })
	t.Run("on-demand init failure", func(t *testing.T) { checkWasmUpgrade(t, true, true) })
}

// checkWasmUpgrade exercises the store transaction with both immediate and lazy host registration.
func checkWasmUpgrade(t *testing.T, pooled, failNew bool) {
	t.Helper()
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	previousHosts := AllHosts
	managerInstance = newManager()
	t.Cleanup(func() {
		managerInstance = previousManager
		AllHosts = previousHosts
	})

	newHost := func() Host {
		return &migrationTestHost{runtime: PLUGIN_RUNTIME_WASM, failNew: failNew, fakeHost: fakeHost{started: true}}
	}
	wasmHost := newHost()
	if pooled {
		wasmHost = NewProcessPoolWithoutStandby(newHost)
		t.Cleanup(func() { wasmHost.Stop(context.Background()) })
	}
	AllHosts = []Host{wasmHost}

	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		prompts++
		return []bool{true}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	const id = "wasm-auto-upgrade-ok"
	perms := &MetadataPermissions{Network: []string{"api.example"}}
	oldMeta := Metadata{
		Id:              id,
		Name:            "AutoWasm",
		Version:         "1.0.0",
		MinWoxVersion:   WasmPluginMinWoxVersion,
		Runtime:         string(PLUGIN_RUNTIME_WASM),
		Entry:           "plugin.wasm",
		TriggerKeywords: []string{"aw"},
		SupportedOS:     []string{"darwin", "windows", "linux"},
		Permissions:     perms,
		Directory:       filepath.Join(util.GetLocation().GetPluginDirectory(), id+"@1.0.0"),
	}
	require.NoError(t, os.MkdirAll(oldMeta.Directory, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(oldMeta.Directory, "plugin.wasm"), []byte("old"), 0644))

	ctx := context.Background()
	require.NoError(t, managerInstance.lifecycle.loadHostPlugin(ctx, wasmHost, oldMeta))
	oldInst := managerInstance.GetPluginInstanceById(id)
	require.NotNil(t, oldInst)
	require.NoError(t, oldInst.WaitInit(ctx))

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entry, err := zw.Create("plugin.json")
	require.NoError(t, err)
	newMeta := map[string]any{
		"Id":              id,
		"Name":            "AutoWasm",
		"Version":         "2.0.0",
		"MinWoxVersion":   WasmPluginMinWoxVersion,
		"Runtime":         "WASM",
		"Entry":           "plugin.wasm",
		"TriggerKeywords": []string{"aw"},
		"SupportedOS":     []string{"darwin", "windows", "linux"},
		"Permissions":     perms,
		"Lifecycle":       map[string]any{"Mode": "background", "Reason": "sync in background"},
	}
	metaBytes, err := json.Marshal(newMeta)
	require.NoError(t, err)
	_, err = entry.Write(metaBytes)
	require.NoError(t, err)
	wasmEntry, err := zw.Create("plugin.wasm")
	require.NoError(t, err)
	_, err = wasmEntry.Write([]byte("new"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(server.Close)

	store := &Store{}
	manifest := StorePluginManifest{
		Id:            id,
		Name:          "AutoWasm",
		Version:       "2.0.0",
		MinWoxVersion: WasmPluginMinWoxVersion,
		Runtime:       PLUGIN_RUNTIME_WASM,
		DownloadUrl:   server.URL + "/autowasm.wox",
		SupportedOS:   []string{"darwin", "windows", "linux"},
		Permissions:   perms,
	}
	err = store.AutoUpgrade(ctx, manifest)
	require.Equal(t, 0, prompts)
	if failNew {
		require.ErrorContains(t, err, "new plugin init failed")
		restored := managerInstance.GetPluginInstanceById(id)
		require.NotNil(t, restored)
		require.Equal(t, "1.0.0", restored.Metadata.Version)
		require.FileExists(t, filepath.Join(oldMeta.Directory, "plugin.wasm"))
		done, err := managerInstance.UsePluginProcess(ctx, restored)
		require.NoError(t, err)
		done()
		return
	}
	require.NoError(t, err)

	updated := managerInstance.GetPluginInstanceById(id)
	require.NotNil(t, updated)
	require.Equal(t, "2.0.0", updated.Metadata.Version)
	// Background lifecycle declared in the new version must stay ungranted on auto-upgrade.
	if pooled {
		require.NotNil(t, updated.process)
		require.Nil(t, updated.Implementation())
		require.False(t, updated.backgroundAllowed())
	}
}

func TestStoreOnManifestsUpdatedFiresOnlyOnChange(t *testing.T) {
	store := &Store{}
	var calls int
	store.OnManifestsUpdated(func(context.Context) {
		calls++
	})

	manifests := []StorePluginManifest{{Id: "p1", Version: "1.0.0"}}
	store.setPluginManifests(context.Background(), manifests)
	require.Equal(t, 1, calls)

	// Identical signature should not notify listeners again.
	store.setPluginManifests(context.Background(), manifests)
	require.Equal(t, 1, calls)

	store.setPluginManifests(context.Background(), []StorePluginManifest{{Id: "p1", Version: "1.1.0"}})
	require.Equal(t, 2, calls)
}
