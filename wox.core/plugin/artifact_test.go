package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassifyPluginArtifact(t *testing.T) {
	kind, err := ClassifyPluginArtifact(PLUGIN_RUNTIME_PYTHON, "https://example.com/plugin.py?version=1")
	require.NoError(t, err)
	assert.Equal(t, PluginArtifactSingleFile, kind)

	kind, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_NODEJS, "https://example.com/plugin.js?token=x")
	require.NoError(t, err)
	assert.Equal(t, PluginArtifactSingleFile, kind)

	kind, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_PYTHON, "https://example.com/plugin.wox")
	require.NoError(t, err)
	assert.Equal(t, PluginArtifactPackage, kind)

	kind, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_SCRIPT, "https://example.com/Wox.Plugin.Script.Timestamp.py")
	require.NoError(t, err)
	assert.Equal(t, PluginArtifactScript, kind)

	kind, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_SCRIPT, "https://example.com/Wox.Plugin.Script.UUID")
	require.NoError(t, err)
	assert.Equal(t, PluginArtifactScript, kind)
	require.NoError(t, ValidateStorePluginManifest(StorePluginManifest{
		Runtime:     PLUGIN_RUNTIME_SCRIPT,
		DownloadUrl: "https://example.com/Wox.Plugin.Script.UUID",
	}))

	_, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_PYTHON, "https://example.com/plugin")
	require.Error(t, err)

	_, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_PYTHON, "https://example.com/plugin.js")
	require.Error(t, err)

	_, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_NODEJS, "https://example.com/plugin.py")
	require.Error(t, err)

	_, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_SCRIPT, "https://example.com/plugin.wox")
	require.Error(t, err)

	_, err = ClassifyPluginArtifact(PLUGIN_RUNTIME_NODEJS, "https://example.com/plugin.exe")
	require.Error(t, err)
}

func TestValidateStorePluginManifestRequiresSingleFileMinWoxVersion(t *testing.T) {
	err := ValidateStorePluginManifest(StorePluginManifest{
		Id:          "id",
		Runtime:     PLUGIN_RUNTIME_PYTHON,
		DownloadUrl: "https://example.com/plugin.py",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "MinWoxVersion")

	err = ValidateStorePluginManifest(StorePluginManifest{
		Id:            "id",
		Runtime:       PLUGIN_RUNTIME_PYTHON,
		DownloadUrl:   "https://example.com/plugin.py",
		MinWoxVersion: "2.0.0",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "below")

	err = ValidateStorePluginManifest(StorePluginManifest{
		Id:            "id",
		Runtime:       PLUGIN_RUNTIME_PYTHON,
		DownloadUrl:   "https://example.com/plugin.py",
		MinWoxVersion: SingleFilePluginMinWoxVersion,
	})
	require.NoError(t, err)
}

func TestValidateStorePluginManifestRequiresWasmMinWoxVersion(t *testing.T) {
	for _, minVer := range []string{"", "2.4.5", "2.5.1"} {
		err := ValidateStorePluginManifest(StorePluginManifest{
			Id:            "wasm-id",
			Runtime:       PLUGIN_RUNTIME_WASM,
			DownloadUrl:   "https://example.com/plugin.wox",
			MinWoxVersion: minVer,
		})
		require.Error(t, err)
	}

	err := ValidateStorePluginManifest(StorePluginManifest{
		Id:            "wasm-id",
		Runtime:       PLUGIN_RUNTIME_WASM,
		DownloadUrl:   "https://example.com/plugin.wox",
		MinWoxVersion: WasmPluginMinWoxVersion,
	})
	require.NoError(t, err)
}

func TestValidateArtifactMetadataMatchesManifest(t *testing.T) {
	manifest := StorePluginManifest{Id: "abc", Runtime: PLUGIN_RUNTIME_PYTHON, Version: "1.2.3"}
	err := validateArtifactMetadataMatchesManifest(Metadata{Id: "abc", Runtime: "PYTHON", Version: "1.2.3"}, manifest)
	require.NoError(t, err)

	err = validateArtifactMetadataMatchesManifest(Metadata{Id: "other", Runtime: "PYTHON", Version: "1.2.3"}, manifest)
	require.Error(t, err)

	err = validateArtifactMetadataMatchesManifest(Metadata{Id: "abc", Runtime: "NODEJS", Version: "1.2.3"}, manifest)
	require.Error(t, err)

	err = validateArtifactMetadataMatchesManifest(Metadata{Id: "abc", Runtime: "PYTHON", Version: "9.9.9"}, manifest)
	require.Error(t, err)
}

func TestPluginEntryMode(t *testing.T) {
	assert.Equal(t, PluginEntryModePackage, PluginEntryMode(Metadata{Directory: "/tmp/plugin@1.0.0"}))

	initSingleFileTestLocation(t)
	assert.Equal(t, PluginEntryModeSingleFile, PluginEntryMode(Metadata{
		Directory: util.GetLocation().GetUserSingleFilePluginsDirectory(),
		Entry:     "plugin.py",
	}))
}

func TestSandboxArtifactPermissionsAndUpgradeDecisions(t *testing.T) {
	meta := Metadata{Id: "test", Runtime: "WASM", Version: "1.0.0", Features: []MetadataFeature{{Name: MetadataFeatureAI}}, Permissions: &MetadataPermissions{Capabilities: []PluginCapability{PluginCapabilityAudio}, Network: []string{"api.example.org:443"}}}
	manifest := StorePluginManifest{Id: meta.Id, Runtime: PLUGIN_RUNTIME_WASM, Version: meta.Version}
	require.Error(t, validateArtifactMetadataMatchesManifest(meta, manifest))
	manifest.Permissions = &MetadataPermissions{Network: []string{"API.EXAMPLE.ORG:443"}, Capabilities: []PluginCapability{"AI", "audio"}}
	require.NoError(t, validateArtifactMetadataMatchesManifest(meta, manifest))
	previous := MetadataPermissions{Network: []string{"*.example.org"}, Capabilities: []PluginCapability{"ai"}}
	require.Equal(t, []PluginCapability{"audio"}, addedPermissions(previous, *manifest.Permissions).Capabilities)
	require.Contains(t, addedPermissions(*manifest.Permissions, previous).Network, "*.example.org")
	require.True(t, addedPermissions(MetadataPermissions{}, MetadataPermissions{AllowCustomNetwork: true}).AllowCustomNetwork)

	manifest.Name = "Plugin"
	SetProcessReviewPresenter(nil)
	defer SetProcessReviewPresenter(nil)
	pluginIcon := common.NewWoxImageBase64("data:image/png;base64,iVBORw0KGgo=")
	groups := []PermissionReviewGroup{{Kind: PermissionGroupCapabilities, Title: "Capabilities", Entries: []string{"audio"}}}
	check := func() error {
		_, err := confirmInstallPermissions(t.Context(), manifest, pluginIcon, groups, nil)
		return err
	}
	require.Error(t, check())
	for _, allow := range []bool{false, true} {
		SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
			require.Len(t, items, 1)
			require.Equal(t, ProcessReviewInstall, items[0].Kind)
			require.Equal(t, pluginIcon, items[0].Icon)
			require.Equal(t, groups, items[0].Groups)
			require.Contains(t, items[0].Reason, "audio")
			return []bool{allow}, nil
		})
		if allow {
			require.NoError(t, check())
		} else {
			require.Error(t, check())
		}
	}
}

func TestMetadataPermissionsReviewGroups(t *testing.T) {
	perms := MetadataPermissions{
		Capabilities: []PluginCapability{
			PluginCapabilityClipboardWrite,
			PluginCapabilityOpenURL,
			PluginCapabilityFilesystemRead,
			PluginCapabilityOpenFolder,
		},
		Network:               []string{"api.example.com", "cdn.example.com"},
		AllowCustomNetwork:    true,
		AllowCustomFilesystem: true,
		URLSchemes:            []string{"obsidian"},
	}

	groups := perms.reviewGroups(t.Context())
	require.Len(t, groups, 4)
	require.Equal(t, PermissionGroupCapabilities, groups[0].Kind)
	require.Len(t, groups[0].Entries, 2)
	require.Equal(t, PermissionGroupNetwork, groups[1].Kind)
	require.Equal(t, []string{"api.example.com", "cdn.example.com"}, groups[1].Entries)
	require.NotEmpty(t, groups[1].Note)
	require.Equal(t, PermissionGroupFilesystem, groups[2].Kind)
	require.Len(t, groups[2].Entries, 3)
	require.Equal(t, PermissionGroupURLSchemes, groups[3].Kind)
	require.Equal(t, []string{"obsidian"}, groups[3].Entries)

	customNetworkOnly := MetadataPermissions{AllowCustomNetwork: true}.reviewGroups(t.Context())
	require.Len(t, customNetworkOnly, 1)
	require.Equal(t, PermissionGroupNetwork, customNetworkOnly[0].Kind)
	require.Empty(t, customNetworkOnly[0].Entries)
	require.NotEmpty(t, customNetworkOnly[0].Note)
}

func TestUnifiedInstallReviewCombinesRequiredAndProcessPermissions(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	managerInstance = newManager()
	t.Cleanup(func() { managerInstance = previousManager })

	manifest := StorePluginManifest{
		Id:            "stock-plugin",
		Name:          "Stock",
		Version:       "1.2.0",
		MinWoxVersion: WasmPluginMinWoxVersion,
		Runtime:       PLUGIN_RUNTIME_WASM,
	}
	metadata := Metadata{
		Id:              manifest.Id,
		Name:            "Stock",
		Version:         manifest.Version,
		Runtime:         string(PLUGIN_RUNTIME_WASM),
		TriggerKeywords: []string{"stock"},
		Lifecycle: &LifecycleDeclaration{
			Mode:            LifecycleScheduled,
			IntervalSeconds: 60,
			Reason:          "Refresh watchlist stock quotes every minute.",
			Handler:         "refresh",
		},
		Permissions: &MetadataPermissions{
			Capabilities: []PluginCapability{PluginCapabilityClipboardWrite, PluginCapabilityOpenURL},
			Network:      []string{"query1.finance.yahoo.com", "qt.gtimg.cn"},
		},
	}

	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		prompts++
		require.Len(t, items, 2)
		require.Equal(t, ProcessReviewInstall, items[0].Kind)
		require.Len(t, items[0].Groups, 2)
		require.Equal(t, PermissionGroupCapabilities, items[0].Groups[0].Kind)
		require.Equal(t, PermissionGroupNetwork, items[0].Groups[1].Kind)

		require.Equal(t, ProcessReviewPermission, items[1].Kind)
		require.Equal(t, PermissionScheduled, items[1].Permission)
		require.Equal(t, 60, items[1].IntervalSeconds)
		require.Equal(t, "Refresh watchlist stock quotes every minute.", items[1].Reason)
		require.True(t, items[1].Allowed)
		return []bool{true, true}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	store := &Store{}
	choices, reviewed, err := store.lockReviewedInstallWithMetadata(t.Context(), manifest, &metadata, common.WoxImage{}, true)
	require.NoError(t, err)
	store.installMu.Unlock()
	require.Equal(t, 1, prompts)
	require.True(t, reviewed)
	require.Equal(t, []installProcessChoice{{Permission: PermissionScheduled, Allow: true}}, choices)

	// Cancel aborts installation even when optional checkboxes are absent/unchecked.
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		return nil, nil
	})
	_, reviewed, err = store.lockReviewedInstallWithMetadata(t.Context(), manifest, &metadata, common.WoxImage{}, true)
	require.ErrorContains(t, err, "not approved")
	require.False(t, reviewed)

	// Already-granted process permissions are not prompted again.
	old := sandboxedInstance(manifest.Id, []string{"query1.finance.yahoo.com"})
	old.process = newProcessLifecycle(manifest.Id)
	require.NoError(t, old.process.scheduledPermission.SetLocal(true))
	require.True(t, managerInstance.lifecycle.appendPluginInstance(old))
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		require.Len(t, items, 1)
		require.Equal(t, ProcessReviewInstall, items[0].Kind)
		return []bool{true}, nil
	})
	choices, reviewed, err = store.lockReviewedInstallWithMetadata(t.Context(), manifest, &metadata, common.WoxImage{}, true)
	require.NoError(t, err)
	store.installMu.Unlock()
	require.True(t, reviewed)
	require.Empty(t, choices)
}

func TestInstallFromLocalWithProgressPromptsOnceForCombinedPermissions(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	previousHosts := AllHosts
	managerInstance = newManager()
	pool := NewProcessPoolWithoutStandby(func() Host {
		return &migrationTestHost{runtime: PLUGIN_RUNTIME_WASM, fakeHost: fakeHost{started: true}}
	})
	t.Cleanup(func() {
		pool.Stop(context.Background())
		managerInstance = previousManager
		AllHosts = previousHosts
	})
	AllHosts = []Host{pool}

	pkgPath := filepath.Join(t.TempDir(), "stock.wox")
	f, err := os.Create(pkgPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	entry, err := zw.Create("plugin.json")
	require.NoError(t, err)
	metaJSON, err := json.Marshal(map[string]any{
		"Id":              "local-combined-wasm",
		"Name":            "Stock",
		"Version":         "1.0.0",
		"MinWoxVersion":   WasmPluginMinWoxVersion,
		"Runtime":         "WASM",
		"Entry":           "plugin.wasm",
		"TriggerKeywords": []string{"stock"},
		"SupportedOS":     []string{"windows", "darwin", "linux"},
		"Lifecycle": map[string]any{
			"Mode":            "scheduled",
			"IntervalSeconds": 60,
			"Reason":          "Refresh watchlist stock quotes every minute.",
			"Handler":         "refresh",
		},
		"Permissions": map[string]any{
			"Capabilities": []string{"clipboard_write"},
			"Network":      []string{"api.example.com"},
		},
	})
	require.NoError(t, err)
	_, err = entry.Write(metaJSON)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		prompts++
		require.Len(t, items, 2)
		require.Equal(t, ProcessReviewInstall, items[0].Kind)
		require.Equal(t, ProcessReviewPermission, items[1].Kind)
		require.Equal(t, PermissionScheduled, items[1].Permission)
		require.True(t, items[1].Allowed)
		return []bool{true, true}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	require.NoError(t, (&Store{}).InstallFromLocalWithProgress(t.Context(), pkgPath, nil))
	// Give any stray background review goroutine a moment to surface if one were spawned.
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, prompts)

	installed := managerInstance.GetPluginInstanceById("local-combined-wasm")
	require.NotNil(t, installed)
	require.NotNil(t, installed.process)
	require.True(t, processPermissionAllowed(installed.process.scheduledPermission))
}

func TestResolvePackageIconExtractsRelativeImages(t *testing.T) {
	pkgPath := filepath.Join(t.TempDir(), "sample.wox")
	f, err := os.Create(pkgPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	w, err := zw.Create("images/app.png")
	require.NoError(t, err)
	_, err = w.Write([]byte("PNGDATA"))
	require.NoError(t, err)
	wSvg, err := zw.Create("images/app.svg")
	require.NoError(t, err)
	_, err = wSvg.Write([]byte("<svg/>"))
	require.NoError(t, err)
	wWin, err := zw.Create(`images\win.png`)
	require.NoError(t, err)
	_, err = wWin.Write([]byte("WINPNGDATA"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	fallback := icons.Get(icons.SettingsPlugins)
	pngImg := ResolvePackageIcon(pkgPath, "relative:images/app.png", fallback)
	require.Equal(t, common.WoxImageTypeBase64, pngImg.ImageType)
	require.Contains(t, pngImg.ImageData, "data:image/png;base64,")

	winPngImg := ResolvePackageIcon(pkgPath, "relative:images/win.png", fallback)
	require.Equal(t, common.WoxImageTypeBase64, winPngImg.ImageType)
	require.Contains(t, winPngImg.ImageData, "data:image/png;base64,")

	svgImg := ResolvePackageIcon(pkgPath, "relative:images/app.svg", fallback)
	require.Equal(t, common.WoxImageTypeSvg, svgImg.ImageType)
	require.Equal(t, "<svg/>", svgImg.ImageData)

	missingImg := ResolvePackageIcon(pkgPath, "relative:images/missing.png", fallback)
	require.Equal(t, fallback, missingImg)
}

func TestResolveInstallReviewIconFallsBackToOldPlugin(t *testing.T) {
	// Keep the process-wide crash log outside the disposable test directory on Windows.
	util.GetLogger()
	initSingleFileTestLocation(t)
	pluginDir := t.TempDir()
	imgDir := filepath.Join(pluginDir, "images")
	require.NoError(t, os.MkdirAll(imgDir, 0755))
	iconFile := filepath.Join(imgDir, "radio.png")
	require.NoError(t, os.WriteFile(iconFile, []byte("PNGDATA"), 0644))

	old := &Instance{
		PluginDirectory: pluginDir,
		Metadata: Metadata{
			Id:   "radio-id",
			Icon: "relative:images/radio.png",
		},
	}
	resolved := resolveInstallReviewIcon(t.Context(), StorePluginManifest{Id: "radio-id"}, old, common.WoxImage{})
	require.Equal(t, common.WoxImageTypeAbsolutePath, resolved.ImageType)
	resolvedBytes, err := os.ReadFile(resolved.ImageData)
	require.NoError(t, err)
	require.Equal(t, []byte("PNGDATA"), resolvedBytes)

	oldEmoji := &Instance{
		Metadata: Metadata{
			Id:   "emoji-id",
			Icon: "emoji:📻",
		},
	}
	resolvedEmoji := resolveInstallReviewIcon(t.Context(), StorePluginManifest{Id: "emoji-id"}, oldEmoji, common.WoxImage{})
	require.Equal(t, common.WoxImageTypeEmoji, resolvedEmoji.ImageType)
	require.Equal(t, "📻", resolvedEmoji.ImageData)
}

// Rejection happens before runtime startup or artifact promotion, including the sync restore entry point.
func TestWasmInstallDeclineKeepsInstalledVersion(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	old := sandboxedInstance("wasm-decline-upgrade", []string{"old.example"})
	old.Metadata.Version = "1.0.0"
	require.True(t, manager.lifecycle.appendPluginInstance(old))
	t.Cleanup(func() { manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == old }) })
	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		prompts++
		require.Contains(t, items[0].Reason, "new.example")
		require.NotContains(t, items[0].Reason, "old.example")
		return []bool{false}, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })
	manifest := StorePluginManifest{Id: old.Metadata.Id, Name: "Reader", Version: "2.0.0", MinWoxVersion: WasmPluginMinWoxVersion, Runtime: PLUGIN_RUNTIME_WASM, DownloadUrl: "https://example.invalid/reader.wox", Permissions: &MetadataPermissions{Network: []string{"old.example", "new.example"}}}
	err := (&Store{}).InstallLocal(t.Context(), manifest)
	require.ErrorContains(t, err, "not approved")
	require.Equal(t, 1, prompts)
	require.Same(t, old, manager.GetPluginInstanceById(manifest.Id))
	require.Equal(t, "1.0.0", old.Metadata.Version)
}

func TestLockReviewedInstallSkipsPromptForFreshNonInteractiveInstall(t *testing.T) {
	initPluginManagerLoadTest(t)
	SetProcessReviewPresenter(nil)
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	store := &Store{}
	manifest := StorePluginManifest{
		Id:            "fresh-wasm-sync",
		Name:          "Fresh WASM",
		Version:       "1.0.0",
		MinWoxVersion: WasmPluginMinWoxVersion,
		Runtime:       PLUGIN_RUNTIME_WASM,
		Permissions:   &MetadataPermissions{Network: []string{"api.example"}},
	}

	require.NoError(t, store.lockReviewedInstall(t.Context(), manifest, common.WoxImage{}, false))
	store.installMu.Unlock()

	err := store.lockReviewedInstall(t.Context(), manifest, common.WoxImage{}, true)
	require.ErrorContains(t, err, "unavailable")
}

func TestLockReviewedInstallNonWasmPolicy(t *testing.T) {
	initPluginManagerLoadTest(t)
	previousManager := GetPluginManager()
	managerInstance = newManager()
	t.Cleanup(func() {
		SetProcessReviewPresenter(nil)
		managerInstance = previousManager
	})

	store := &Store{}
	manifest := StorePluginManifest{
		Id:      "fresh-node-plugin",
		Name:    "ASCII Art",
		Version: "1.0.0",
		Runtime: PLUGIN_RUNTIME_NODEJS,
	}
	metadata := Metadata{
		Id:      manifest.Id,
		Name:    common.I18nString(manifest.Name),
		Version: manifest.Version,
		Runtime: string(PLUGIN_RUNTIME_NODEJS),
		Lifecycle: &LifecycleDeclaration{
			Mode:   LifecycleBackground,
			Reason: "Listen for events.",
		},
	}

	// Fresh non-interactive install skips the prompt.
	SetProcessReviewPresenter(nil)
	require.NoError(t, store.lockReviewedInstall(t.Context(), manifest, common.WoxImage{}, false))
	store.installMu.Unlock()

	// Fresh interactive install prompts once with PermissionGroupRuntime combined with optional process items.
	var prompts int
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		prompts++
		require.Len(t, items, 2)
		require.Equal(t, ProcessReviewInstall, items[0].Kind)
		require.Len(t, items[0].Groups, 1)
		require.Equal(t, PermissionGroupRuntime, items[0].Groups[0].Kind)
		require.Contains(t, items[0].Groups[0].Note, "Node.js")
		require.Equal(t, ProcessReviewPermission, items[1].Kind)
		require.Equal(t, PermissionBackground, items[1].Permission)
		return []bool{true, false}, nil
	})
	choices, reviewed, err := store.lockReviewedInstallWithMetadata(t.Context(), manifest, &metadata, common.WoxImage{}, true)
	require.NoError(t, err)
	store.installMu.Unlock()
	require.Equal(t, 1, prompts)
	require.True(t, reviewed)
	require.Equal(t, []installProcessChoice{{Permission: PermissionBackground, Allow: false}}, choices)

	// Declining the fresh non-WASM install aborts installation.
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		return []bool{false, false}, nil
	})
	_, reviewed, err = store.lockReviewedInstallWithMetadata(t.Context(), manifest, &metadata, common.WoxImage{}, true)
	require.ErrorContains(t, err, "not approved")
	require.False(t, reviewed)

	// Upgrading an existing non-WASM plugin does not re-prompt for unsandboxed runtime.
	oldNode := &Instance{Metadata: Metadata{Id: manifest.Id, Runtime: string(PLUGIN_RUNTIME_NODEJS), Version: "1.0.0"}}
	require.True(t, managerInstance.lifecycle.appendPluginInstance(oldNode))
	prompts = 0
	SetProcessReviewPresenter(func(_ context.Context, _ []ProcessReviewItem) ([]bool, error) {
		prompts++
		return []bool{true}, nil
	})
	require.NoError(t, store.lockReviewedInstall(t.Context(), manifest, common.WoxImage{}, true))
	store.installMu.Unlock()
	require.Equal(t, 0, prompts)

	// Upgrading from WASM to non-WASM still prompts PermissionGroupRuntime.
	managerInstance.lifecycle.removePluginInstances(func(i *Instance) bool { return i == oldNode })
	oldWasm := sandboxedInstance(manifest.Id, nil)
	require.True(t, managerInstance.lifecycle.appendPluginInstance(oldWasm))
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		prompts++
		require.Len(t, items, 1)
		require.Len(t, items[0].Groups, 1)
		require.Equal(t, PermissionGroupRuntime, items[0].Groups[0].Kind)
		require.Contains(t, items[0].Groups[0].Note, "Node.js")
		return []bool{true}, nil
	})
	require.NoError(t, store.lockReviewedInstall(t.Context(), manifest, common.WoxImage{}, true))
	store.installMu.Unlock()
	require.Equal(t, 1, prompts)
}

func TestResetLegacyBackgroundAfterWasmMigration(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()

	register := func(id string, runtime Runtime, lifecycle *LifecycleDeclaration, keywords []string, background bool) *Instance {
		inst := &Instance{
			Metadata: Metadata{Id: id, Name: common.I18nString(id), Runtime: string(runtime), Lifecycle: lifecycle, TriggerKeywords: keywords},
			Host:     &lifecycleTestHost{},
			Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), id), "disabled", false)},
			process:  newProcessLifecycle(id),
		}
		require.NoError(t, inst.process.backgroundPermission.SetLocal(background))
		require.True(t, manager.lifecycle.appendPluginInstance(inst))
		t.Cleanup(func() {
			_ = inst.process.backgroundPermission.DeleteLocal()
			manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
		})
		return inst
	}

	oldNode := &Instance{Metadata: Metadata{Id: "wasm-reset", Runtime: string(PLUGIN_RUNTIME_NODEJS)}}
	onDemandWasm := register("wasm-reset", PLUGIN_RUNTIME_WASM, &LifecycleDeclaration{Mode: LifecycleOnDemand}, []string{"radio"}, true)
	resetLegacyBackgroundAfterWasmMigration(t.Context(), manager, oldNode, onDemandWasm)
	require.False(t, onDemandWasm.backgroundAllowed())

	wildcardWasm := register("wasm-wildcard", PLUGIN_RUNTIME_WASM, &LifecycleDeclaration{Mode: LifecycleOnDemand}, []string{"*"}, true)
	resetLegacyBackgroundAfterWasmMigration(t.Context(), manager, &Instance{Metadata: Metadata{Id: "wasm-wildcard", Runtime: string(PLUGIN_RUNTIME_NODEJS)}}, wildcardWasm)
	require.True(t, wildcardWasm.backgroundAllowed())

	bgWasm := register("wasm-bg", PLUGIN_RUNTIME_WASM, &LifecycleDeclaration{Mode: LifecycleBackground, Reason: "bg"}, []string{"bg"}, true)
	resetLegacyBackgroundAfterWasmMigration(t.Context(), manager, &Instance{Metadata: Metadata{Id: "wasm-bg", Runtime: string(PLUGIN_RUNTIME_NODEJS)}}, bgWasm)
	require.True(t, bgWasm.backgroundAllowed())

	sameRuntimeWasm := register("wasm-same", PLUGIN_RUNTIME_WASM, &LifecycleDeclaration{Mode: LifecycleOnDemand}, []string{"same"}, true)
	resetLegacyBackgroundAfterWasmMigration(t.Context(), manager, &Instance{Metadata: Metadata{Id: "wasm-same", Runtime: string(PLUGIN_RUNTIME_WASM)}}, sameRuntimeWasm)
	require.True(t, sameRuntimeWasm.backgroundAllowed())
}

func TestRestoreFromMRURunningOnDemandPlugin(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()

	makeInst := func(id string, started bool, manualStop bool) (*Instance, *int) {
		calls := 0
		host := &lifecycleTestHost{}
		host.started = started
		inst := &Instance{
			Metadata:      Metadata{Id: id, Name: common.I18nString(id), Runtime: string(PLUGIN_RUNTIME_NODEJS)},
			Host:          host,
			Setting:       &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), id), "disabled", false)},
			process:       newProcessLifecycle(id),
			RuntimeLoaded: started,
		}
		if started {
			inst.setImplementation(lifecycleTestPlugin{})
		}
		inst.process.manualStop.Store(manualStop)
		inst.MRURestoreCallbacks = []func(context.Context, MRUData) (*QueryResult, error){
			func(_ context.Context, data MRUData) (*QueryResult, error) {
				calls++
				return &QueryResult{Title: "live:" + data.Title, Actions: []QueryResultAction{{Id: "real", Name: "Real", IsDefault: true}}}, nil
			},
		}
		return inst, &calls
	}

	item := setting.HomepageItem{Title: "Cached", SubTitle: "Sub"}

	sleeping, sleepingCalls := makeInst("mru-sleeping", false, false)
	res := manager.restoreHomepageOrAliasItem(t.Context(), sleeping, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 0, *sleepingCalls)
	require.Len(t, res.Actions, 1)
	require.Equal(t, RestoreDefaultActionID, res.Actions[0].Id)

	// External plugins always render their durable snapshot first on the start page even when running.
	running, runningCalls := makeInst("mru-running", true, false)
	res = manager.restoreHomepageOrAliasItem(t.Context(), running, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 0, *runningCalls)
	require.Len(t, res.Actions, 1)
	require.Equal(t, RestoreDefaultActionID, res.Actions[0].Id)

	stopped, stoppedCalls := makeInst("mru-stopped", true, true)
	res = manager.restoreHomepageOrAliasItem(t.Context(), stopped, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 0, *stoppedCalls)
	require.Equal(t, RestoreDefaultActionID, res.Actions[0].Id)
}
