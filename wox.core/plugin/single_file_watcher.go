package plugin

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"wox/util/diagnostic"

	"wox/util"

	"github.com/fsnotify/fsnotify"
	"github.com/samber/lo"
)

// loadSingleFilePlugins scans the shared single-file directory for .py and .js plugins.
func (l *pluginLifecycle) loadSingleFilePlugins(ctx context.Context) ([]Metadata, error) {
	logger.Debug(ctx, "start loading single-file plugin metadata")

	directory := util.GetLocation().GetUserSingleFilePluginsDirectory()
	entries, readErr := os.ReadDir(directory)
	if os.IsNotExist(readErr) {
		return nil, nil
	}
	if readErr != nil {
		return nil, fmt.Errorf("failed to read single-file plugin directory: %w", readErr)
	}

	var metaDataList []Metadata
	for _, entry := range entries {
		if entry.IsDir() || shouldIgnoreSingleFileWatchName(entry.Name()) || !isSingleFilePluginSourceName(entry.Name()) {
			continue
		}
		filePath := path.Join(directory, entry.Name())
		metadata, metadataErr := l.ParseSingleFilePluginMetadata(ctx, filePath)
		if metadataErr != nil {
			logger.Error(ctx, fmt.Sprintf("failed to parse single-file plugin metadata: %s", diagnostic.ErrorKind(metadataErr)))
			continue
		}
		metaDataList = append(metaDataList, metadata)
	}

	logger.Debug(ctx, fmt.Sprintf("found %d single-file plugins", len(metaDataList)))
	return metaDataList, nil
}

func (l *pluginLifecycle) startSingleFilePluginMonitoring(ctx context.Context) {
	directory := util.GetLocation().GetUserSingleFilePluginsDirectory()
	if err := util.GetLocation().EnsureDirectoryExist(directory); err != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to ensure single-file plugin directory: %s", diagnostic.ErrorKind(err)))
		return
	}

	watch, err := util.WatchDirectory(directory, func(event fsnotify.Event) {
		l.handleSingleFilePluginEvent(ctx, event)
	}, func(watchErr error) {
		logger.Error(ctx, fmt.Sprintf("Single-file plugin watcher error: %s", diagnostic.ErrorKind(watchErr)))
	})
	if err != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to watch single-file plugin directory: %s", diagnostic.ErrorKind(err)))
		return
	}
	l.singleFilePluginWatch = watch
	logger.Info(ctx, fmt.Sprintf("Started monitoring single-file plugins directoryKind: %s", diagnostic.PathKind(directory)))
}

func (l *pluginLifecycle) handleSingleFilePluginEvent(ctx context.Context, event fsnotify.Event) {
	fileName := filepath.Base(event.Name)
	if shouldIgnoreSingleFileWatchName(fileName) || !isSingleFilePluginSourceName(fileName) {
		return
	}
	if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
		return
	}
	if l.isArtifactWatchIgnored(event.Name) {
		return
	}

	logger.Info(ctx, fmt.Sprintf("Single-file plugin event: op=%s", event.Op))

	switch {
	case event.Op&fsnotify.Create != 0 || event.Op&fsnotify.Write != 0:
		l.debounceSingleFilePluginReload(ctx, event.Name, event.Op.String())
	case event.Op&fsnotify.Remove != 0 || event.Op&fsnotify.Rename != 0:
		l.unloadSingleFilePluginByPath(ctx, event.Name)
	case event.Op&fsnotify.Chmod != 0:
		logger.Debug(ctx, "Single-file plugin permissions changed")
	}
}

func (l *pluginLifecycle) debounceSingleFilePluginReload(ctx context.Context, filePath, reason string) {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}
	debounceKeyedTimer(l.singleFileReloadTimers, absPath, singleFileWatchDebounce, func() {
		if l.isArtifactWatchIgnored(absPath) {
			return
		}
		l.reloadSingleFilePlugin(util.NewTraceContext(), absPath, reason)
	})
}

func (l *pluginLifecycle) reloadSingleFilePlugin(ctx context.Context, filePath, reason string) {
	logger.Info(ctx, fmt.Sprintf("Reloading single-file plugin: %s, reason: %s", diagnostic.PathKind(filePath), reason))

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		logger.Warn(ctx, fmt.Sprintf("Single-file plugin no longer exists: %s", diagnostic.PathKind(filePath)))
		return
	}

	content, err := readFileWithRetry(filePath, singleFileReadRetryWindow)
	if err != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to read single-file plugin %s: %s", diagnostic.PathKind(filePath), diagnostic.ErrorKind(err)))
		return
	}

	parsed, parseErr := parseInlineMetadataContent(filePath, content)
	if parseErr != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to parse single-file plugin metadata, keeping existing instance: %s", diagnostic.ErrorKind(parseErr)))
		return
	}
	metadata, metadataErr := validateSingleFilePluginMetadata(ctx, filePath, parsed)
	if metadataErr != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to validate single-file plugin metadata, keeping existing instance: %s", diagnostic.ErrorKind(metadataErr)))
		return
	}
	if conflictErr := l.ensureSingleFilePluginIDAvailable(metadata); conflictErr != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to reload single-file plugin, keeping existing instance: %s", diagnostic.ErrorKind(conflictErr)))
		return
	}

	previous := l.GetPluginInstanceById(metadata.Id)
	review := previous == nil || (slices.Contains(metadata.TriggerKeywords, "*") && !slices.Contains(previous.Metadata.TriggerKeywords, "*"))
	if previous != nil && metadata.Lifecycle != nil {
		review = review || previous.Metadata.Lifecycle == nil || metadata.Lifecycle.Mode != previous.Metadata.Lifecycle.Mode
	}
	l.unloadSingleFilePluginByPath(ctx, filePath)

	pluginHost, exist := lo.Find(AllHosts, func(item Host) bool {
		return strings.EqualFold(string(item.GetRuntime(ctx)), metadata.Runtime)
	})
	if !exist {
		logger.Error(ctx, fmt.Sprintf("unsupported runtime for single-file plugin: %s", metadata.Runtime))
		return
	}
	if _, pooled := pluginHost.(*ProcessPool); !pooled && !pluginHost.IsStarted(ctx) {
		if startErr := pluginHost.Start(ctx); startErr != nil {
			logger.Error(ctx, fmt.Sprintf("Failed to start host for single-file plugin: %s", diagnostic.ErrorKind(startErr)))
			return
		}
	}

	if err := l.loadHostPlugin(ctx, pluginHost, metadata); err != nil {
		logger.Error(ctx, fmt.Sprintf("Failed to reload single-file plugin: %s", diagnostic.ErrorKind(err)))
		return
	}
	if review && GetPluginManager().GetPluginInstanceById(metadata.Id) != nil {
		util.Go(ctx, "review single-file plugin permissions", func() { GetPluginManager().reviewInstalledProcess(context.WithoutCancel(ctx), metadata.Id) })
	}
	logger.Info(ctx, "Successfully reloaded single-file plugin")
	util.Go(context.WithoutCancel(ctx), "sync hot-loaded single-file plugin", func() {
		syncInstalledPluginAfterInstall(context.WithoutCancel(ctx), metadata.Id)
	})
}

func (l *pluginLifecycle) unloadSingleFilePluginByPath(ctx context.Context, filePath string) {
	directory := filepath.Dir(filePath)
	entry := filepath.Base(filePath)
	logger.Info(ctx, fmt.Sprintf("Unloading single-file plugin by pathKind: %s", diagnostic.PathKind(filePath)))

	for _, instance := range l.pluginInstancesSnapshot() {
		if !IsSingleFilePlugin(instance.Metadata) {
			continue
		}
		if !pluginPathsEqual(instance.Metadata.Directory, directory) {
			continue
		}
		if !strings.EqualFold(instance.Metadata.Entry, entry) {
			continue
		}
		logger.Info(ctx, "Found single-file plugin to unload")
		l.UnloadPlugin(ctx, instance)
	}
}
