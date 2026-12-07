package plugin

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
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
	check := func() error { return confirmInstallPermissions(t.Context(), manifest, pluginIcon, []string{"audio"}) }
	require.Error(t, check())
	for _, allow := range []bool{false, true} {
		SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
			require.Len(t, items, 1)
			require.Equal(t, ProcessReviewInstall, items[0].Kind)
			require.Equal(t, pluginIcon, items[0].Icon)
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

	item := setting.MRUItem{Title: "Cached", SubTitle: "Sub"}

	sleeping, sleepingCalls := makeInst("mru-sleeping", false, false)
	res := manager.restoreFromMRU(t.Context(), sleeping, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 0, *sleepingCalls)
	require.Len(t, res.Actions, 1)
	require.Equal(t, RestoreDefaultActionID, res.Actions[0].Id)

	running, runningCalls := makeInst("mru-running", true, false)
	res = manager.restoreFromMRU(t.Context(), running, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 1, *runningCalls)
	require.Equal(t, "live:Cached", res.Title)
	require.Equal(t, "real", res.Actions[0].Id)

	stopped, stoppedCalls := makeInst("mru-stopped", true, true)
	res = manager.restoreFromMRU(t.Context(), stopped, item, QueryEnv{})
	require.NotNil(t, res)
	require.Equal(t, 0, *stoppedCalls)
	require.Equal(t, RestoreDefaultActionID, res.Actions[0].Id)
}
