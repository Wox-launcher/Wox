package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"wox/util/diagnostic"

	"wox/network"
	"wox/setting"
	"wox/util"

	"github.com/Masterminds/semver/v3"
	"github.com/samber/lo"
)

func (l *pluginLifecycle) loadPlugins(ctx context.Context) error {
	logger.Info(ctx, "start loading plugins")
	if err := reconcileInterruptedPluginUpgrades(ctx, filepath.Dir(util.GetLocation().GetPluginDirectory())); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("plugin upgrade recovery incomplete: %s", diagnostic.ErrorKind(err)))
	}

	// load system plugin first
	l.loadSystemPlugins(ctx)
	return l.loadUserPlugins(ctx, false)
}

// discoverUserPluginMetadata reads local plugin sources without starting their runtimes.
func (l *pluginLifecycle) discoverUserPluginMetadata(ctx context.Context) ([]Metadata, error) {
	var discoveryErrors []error
	basePluginDirectory := util.GetLocation().GetPluginDirectory()
	pluginDirectories, readErr := os.ReadDir(basePluginDirectory)
	if readErr != nil && !os.IsNotExist(readErr) {
		discoveryErrors = append(discoveryErrors, fmt.Errorf("read plugin directory: %w", readErr))
	}

	var metaDataList []Metadata
	for _, entry := range pluginDirectories {
		if entry.Name() == ".DS_Store" || IsReservedUserPluginDirectory(entry.Name()) {
			continue
		}
		if !entry.IsDir() {
			continue
		}

		pluginDirectory := path.Join(basePluginDirectory, entry.Name())
		metadata, metadataErr := l.ParseMetadata(ctx, pluginDirectory)
		if metadataErr != nil {
			l.startupHotkeysIncomplete.Store(true)
			logger.Error(ctx, "plugin metadata discovery failed: "+diagnostic.ErrorKind(metadataErr))
			var pathErr *os.PathError
			if errors.As(metadataErr, &pathErr) && !errors.Is(pathErr, os.ErrNotExist) {
				discoveryErrors = append(discoveryErrors, metadataErr)
			}
			continue
		}
		if !supportsPluginPlatform(metadata) {
			util.GetLogger().Info(ctx, "skipped installed plugin: unsupported OS")
			continue
		}

		//check if metadata already exist, only add newer version
		existMetadata, exist := lo.Find(metaDataList, func(item Metadata) bool {
			return item.Id == metadata.Id
		})
		if exist {
			existVersion, existVersionErr := semver.NewVersion(existMetadata.Version)
			currentVersion, currentVersionErr := semver.NewVersion(metadata.Version)
			if existVersionErr == nil && currentVersionErr == nil {
				if existVersion.GreaterThan(currentVersion) || existVersion.Equal(currentVersion) {
					logger.Info(ctx, "skipped already discovered plugin version")
					continue
				} else {
					// remove older version
					logger.Info(ctx, "superseded older plugin metadata")
					var newMetaDataList []Metadata
					for _, item := range metaDataList {
						if item.Id != existMetadata.Id {
							newMetaDataList = append(newMetaDataList, item)
						}
					}
					metaDataList = newMetaDataList
				}
			}
		}
		metaDataList = append(metaDataList, metadata)
	}

	// Load script plugins
	scriptMetaDataList, err := l.loadScriptPlugins(ctx)
	if err != nil {
		discoveryErrors = append(discoveryErrors, fmt.Errorf("discover script plugins: %w", err))
	} else {
		metaDataList = append(metaDataList, scriptMetaDataList...)
	}

	singleFileMetaDataList, err := l.loadSingleFilePlugins(ctx)
	if err != nil {
		discoveryErrors = append(discoveryErrors, fmt.Errorf("discover single-file plugins: %w", err))
	} else {
		metaDataList = append(metaDataList, singleFileMetaDataList...)
	}

	for _, host := range AllHosts {
		catalog, ok := host.(ExternalCatalog)
		if !ok {
			continue
		}
		discovered, discoverErr := catalog.DiscoverMetadata(ctx)
		if discoverErr != nil {
			discoveryErrors = append(discoveryErrors, fmt.Errorf("discover %s plugins: %w", host.GetRuntime(ctx), discoverErr))
			continue
		}
		metaDataList = append(metaDataList, discovered...)
	}
	return slices.DeleteFunc(metaDataList, func(metadata Metadata) bool {
		if supportsPluginPlatform(metadata) {
			return false
		}
		util.GetLogger().Info(ctx, "skipped installed plugin: unsupported OS")
		return true
	}), errors.Join(discoveryErrors...)
}

func supportsPluginPlatform(metadata Metadata) bool {
	return len(metadata.SupportedOS) == 0 || IsAnySupportedInCurrentOS(metadata.SupportedOS)
}

// loadUserPlugins restores installed plugins without changing their persisted enablement.
func (l *pluginLifecycle) loadUserPlugins(ctx context.Context, wait bool) error {
	if util.IsThirdPartyPluginsDisabled() {
		logger.Info(ctx, "troubleshooting mode: skipping third-party plugins and runtime hosts")
		return nil
	}

	metaDataList, discoveryErr := l.discoverUserPluginMetadata(ctx)
	if discoveryErr != nil {
		l.startupHotkeysIncomplete.Store(true)
		logger.Error(ctx, "plugin discovery failed: "+diagnostic.ErrorKind(discoveryErr))
	}

	uniqueMetadata := make([]Metadata, 0, len(metaDataList))
	seenPluginIDs := make(map[string]Metadata, len(metaDataList))
	for _, instance := range l.pluginInstancesSnapshot() {
		seenPluginIDs[strings.ToLower(instance.Metadata.Id)] = instance.Metadata
	}
	for _, metadata := range metaDataList {
		key := strings.ToLower(metadata.Id)
		if _, exists := seenPluginIDs[key]; exists {
			logger.Error(ctx, "skipped plugin with duplicate ID")
			continue
		}
		seenPluginIDs[key] = metadata
		uniqueMetadata = append(uniqueMetadata, metadata)
	}
	metaDataList = uniqueMetadata

	logger.Info(ctx, fmt.Sprintf("start loading user plugins, found %d user plugins", len(metaDataList)))

	var pending sync.WaitGroup
	var loadMu sync.Mutex
	var loadErrors []error
	for _, host := range AllHosts {
		if network.IsOffline() && IsRuntimeSuspendedOffline(host.GetRuntime(ctx)) {
			l.startupHotkeysIncomplete.Store(true)
			for _, metadata := range metaDataList {
				if strings.EqualFold(metadata.Runtime, string(host.GetRuntime(ctx))) {
					if err := l.registerOfflinePlugin(ctx, host, metadata); err != nil {
						util.GetLogger().Warn(ctx, "offline plugin registration failed: "+diagnostic.ErrorKind(err))
					}
				}
			}
			continue
		}
		_, pooled := host.(*ProcessPool)
		if wait || pooled {
			hasPending := false
			for _, metadata := range metaDataList {
				if strings.EqualFold(metadata.Runtime, string(host.GetRuntime(ctx))) {
					hasPending = true
					break
				}
			}
			if !hasPending {
				continue
			}
		}
		var lastHotkeyPlugin string
		var hotkeysLoaded func()
		if !wait && util.IsKDEWayland() {
			lastHotkeyPlugin, hotkeysLoaded = l.trackStartupHotkeys(host.GetRuntime(ctx), metaDataList)
		}
		pending.Add(1)
		util.Go(ctx, fmt.Sprintf("[%s] start host", host.GetRuntime(ctx)), func() {
			defer pending.Done()
			if hotkeysLoaded != nil {
				defer hotkeysLoaded() // Release the waiter even if the host fails to start.
			}
			newCtx := util.NewTraceContext()
			recordError := func(err error) {
				if hotkeysLoaded != nil {
					l.startupHotkeysIncomplete.Store(true)
				}
				loadMu.Lock()
				loadErrors = append(loadErrors, err)
				loadMu.Unlock()
				if !(network.IsOffline() && IsRuntimeSuspendedOffline(host.GetRuntime(newCtx))) {
					util.GetLogger().Error(newCtx, fmt.Sprintf("plugin startup failed: runtime=%s error=%s", host.GetRuntime(newCtx), diagnostic.ErrorKind(err)))
				}
			}
			if !pooled && !host.IsStarted(newCtx) {
				if err := host.Start(newCtx); err != nil {
					recordError(err)
					return
				}
			}
			for _, metadata := range metaDataList {
				if !strings.EqualFold(metadata.Runtime, string(host.GetRuntime(newCtx))) {
					continue
				}
				if err := l.loadHostPlugin(newCtx, host, metadata); err != nil {
					recordError(err)
				}
				if hotkeysLoaded != nil && metadata.Id == lastHotkeyPlugin {
					hotkeysLoaded()
				}
			}
			if pool, ok := host.(*ProcessPool); ok {
				l.offlineLifecycle.RLock()
				if !l.stopping.Load() && !(network.IsOffline() && IsRuntimeSuspendedOffline(pool.GetRuntime(newCtx))) {
					l.maintainStandby(newCtx, pool, true, time.Now())
				}
				l.offlineLifecycle.RUnlock()
			}
		})
	}
	if wait {
		pending.Wait()
		return errors.Join(loadErrors...)
	}

	return nil
}

func (l *pluginLifecycle) loadHostPlugin(ctx context.Context, host Host, metadata Metadata) error {
	unlock := l.lockPluginLoad(metadata.Id)
	defer unlock()
	return l.loadHostPluginLocked(ctx, host, metadata)
}

func (l *pluginLifecycle) loadHostPluginLocked(ctx context.Context, host Host, metadata Metadata) error {
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	if l.stopping.Load() {
		return context.Canceled
	}
	// Installs and reloads must not bypass the startup-only troubleshooting mode.
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(metadata.Runtime)); err != nil {
		return err
	}
	if !supportsPluginPlatform(metadata) {
		return fmt.Errorf("plugin %s is unsupported on this OS", metadata.Id)
	}
	// Plugin loading is the final shared gate for startup, local installs, and dev
	// reloads. Install-time checks can be bypassed by existing files on disk, so
	// keep this guard here to validate metadata and enforce the release version floor.
	if err := ensureWoxVersionSupported(metadata.GetName(ctx), metadata.MinWoxVersion); err != nil {
		return err
	}

	if strings.TrimSpace(metadata.Id) != "" && l.GetPluginInstanceById(metadata.Id) != nil {
		// Startup and store install can both try to load the same on-disk plugin.
		// Treat the second call as success so install does not roll back the file.
		logger.Info(ctx, fmt.Sprintf("[%s HOST] skipped duplicate plugin", host.GetRuntime(ctx)))
		return nil
	}

	if pool, ok := host.(*ProcessPool); ok {
		return l.registerProcessPlugin(ctx, pool, metadata, false)
	}
	loadStartTimestamp := util.GetSystemTimestamp()
	plugin, loadErr := host.LoadPlugin(ctx, metadata, metadata.Directory)
	if loadErr != nil {
		logger.Error(ctx, fmt.Sprintf("[%s HOST] plugin load failed: %s", host.GetRuntime(ctx), diagnostic.ErrorKind(loadErr)))
		return loadErr
	}
	loadFinishTimestamp := util.GetSystemTimestamp()

	instance := &Instance{
		Metadata:              metadata,
		PluginDirectory:       metadata.Directory,
		Plugin:                plugin,
		Host:                  host,
		RuntimeLoaded:         true,
		LoadStartTimestamp:    loadStartTimestamp,
		LoadFinishedTimestamp: loadFinishTimestamp,
	}
	instance.beginInitCycle()
	instance.API = NewAPI(instance)
	pluginSetting, settingErr := setting.GetSettingManager().LoadPluginSetting(ctx, metadata.Id, metadata.SettingDefinitions.ToMap())
	if settingErr != nil {
		instance.API.Log(ctx, LogLevelError, fmt.Errorf("[SYS] failed to load plugin[%s] setting: %w", metadata.GetName(ctx), settingErr).Error())
		instance.finishInit(false, settingErr)
		return settingErr
	}
	instance.Setting = pluginSetting

	if !l.appendPluginInstance(instance) {
		logger.Info(ctx, fmt.Sprintf("[%s HOST] skipped duplicate plugin", host.GetRuntime(ctx)))
		instance.finishInit(false, nil)
		return nil
	}

	if pluginSetting.Disabled.Get() {
		logger.Info(ctx, fmt.Sprintf("[%s HOST] skipped disabled plugin", host.GetRuntime(ctx)))
		instance.API.Log(ctx, LogLevelWarning, fmt.Sprintf("[SYS] plugin is disabled by user, skip init: %s", metadata.GetName(ctx)))
		instance.finishInit(false, nil)
		return nil
	}

	util.Go(ctx, fmt.Sprintf("[%s] init plugin", metadata.GetName(ctx)), func() {
		l.initPlugin(ctx, instance)
	})

	return nil
}

func (l *pluginLifecycle) loadSystemPlugins(ctx context.Context) {
	start := util.GetSystemTimestamp()
	logger.Info(ctx, fmt.Sprintf("start loading system plugins, found %d system plugins", len(AllSystemPlugin)))

	// Native startup invokes plugin loading on the UI thread before the platform
	// event loop begins. Keep system plugin initialization on that thread because
	// plugins may synchronously call mainthread; waiting here for parallel plugin
	// goroutines would deadlock with their dispatch to the blocked UI thread.
	for _, plugin := range AllSystemPlugin {
		metadata := plugin.GetMetadata()
		// System plugins use Wox's central i18n keys directly. The old path
		// flattened every central language file into every system plugin metadata,
		// which duplicated the same translation maps across all system plugins.
		// Metadata.translate already falls back to TranslateWox, so keeping the
		// central translations owned by the i18n manager preserves behavior while
		// avoiding the per-plugin live heap copy.
		instance := &Instance{
			Metadata:              metadata,
			Plugin:                plugin,
			Host:                  nil,
			IsSystemPlugin:        true,
			RuntimeLoaded:         true,
			PluginDirectory:       metadata.Directory,
			LoadStartTimestamp:    util.GetSystemTimestamp(),
			LoadFinishedTimestamp: util.GetSystemTimestamp(),
		}
		instance.beginInitCycle()
		instance.API = NewAPI(instance)

		startTimestamp := util.GetSystemTimestamp()
		pluginSetting, settingErr := setting.GetSettingManager().LoadPluginSetting(ctx, metadata.Id, metadata.SettingDefinitions.ToMap())
		if settingErr != nil {
			logger.Error(ctx, fmt.Sprintf("failed to load system plugin[%s] setting, use default plugin setting. err: %s", metadata.GetName(ctx), diagnostic.ErrorKind(settingErr)))
			instance.finishInit(false, settingErr)
			continue
		}

		instance.Setting = pluginSetting
		if util.GetSystemTimestamp()-startTimestamp > 100 {
			logger.Warn(ctx, fmt.Sprintf("load system plugin[%s] setting too slow, cost %d ms", metadata.GetName(ctx), util.GetSystemTimestamp()-startTimestamp))
		}
		if pluginSetting.Disabled.Get() {
			logger.Info(ctx, fmt.Sprintf("system plugin is disabled by user, skip init: %s", metadata.GetName(ctx)))
			// Keep the instance discoverable so EnablePlugin can initialize it later.
			instance.finishInit(false, nil)
			l.appendPluginInstance(instance)
			continue
		}

		// Init plugin BEFORE adding to instances list
		// This ensures the plugin is fully initialized before it can be queried
		l.initPlugin(util.NewTraceContext(), instance)
		l.appendPluginInstance(instance)
	}
	close(l.systemPluginsReady)

	logger.Debug(ctx, fmt.Sprintf("finish loading system plugins, cost %d ms", util.GetSystemTimestamp()-start))
}

func (l *pluginLifecycle) initPlugin(ctx context.Context, instance *Instance) {
	instance.initLifecycleMu.Lock()
	defer instance.initLifecycleMu.Unlock()
	l.initPluginLocked(ctx, instance)
}

// initPluginLocked runs Init while the caller holds the instance lifecycle lock.
func (l *pluginLifecycle) initPluginLocked(ctx context.Context, instance *Instance) {
	if instance.IsOfflineSuspended() {
		instance.finishInit(false, network.ErrOffline)
		return
	}
	logger.Info(ctx, fmt.Sprintf("start init plugin: %s", queryDiagnosticPluginLabel(instance)))
	instance.InitStartTimestamp = util.GetSystemTimestamp()
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("plugin init panic: %v", r)
			instance.InitFinishedTimestamp = util.GetSystemTimestamp()
			logger.Error(ctx, fmt.Sprintf("init plugin %s panicked: %s", queryDiagnosticPluginLabel(instance), diagnostic.ErrorKind(err)))
			l.clearRuntimeCallbacks(instance)
			instance.finishInit(false, err)
		}
	}()

	err := runPluginInit(ctx, instance)
	if err == nil {
		if api, ok := instance.API.(*APIImpl); ok {
			err = api.ActivateHotkeys(ctx)
		}
	}
	instance.InitFinishedTimestamp = util.GetSystemTimestamp()
	if err != nil {
		logger.Error(ctx, fmt.Sprintf("init plugin %s failed, cost %d ms: %s", queryDiagnosticPluginLabel(instance), instance.InitFinishedTimestamp-instance.InitStartTimestamp, diagnostic.ErrorKind(err)))
		l.clearRuntimeCallbacks(instance)
		instance.finishInit(false, err)
		return
	}

	logger.Info(ctx, fmt.Sprintf("init plugin %s finished, cost %d ms", queryDiagnosticPluginLabel(instance), instance.InitFinishedTimestamp-instance.InitStartTimestamp))
	instance.finishInit(true, nil)
}

// runPluginInit preserves the legacy Plugin contract while exposing host errors.
func runPluginInit(ctx context.Context, instance *Instance) error {
	params := InitParams{
		BackgroundAllowed: instance.backgroundAllowed(),
		API:               instance.API,
		PluginDirectory:   instance.PluginDirectory,
		ConvertIcon:       instance.ConvertIcon,
	}
	if initer, ok := instance.Implementation().(FallibleInit); ok {
		return initer.InitWithError(ctx, params)
	}
	instance.Implementation().Init(ctx, params)
	return nil
}
