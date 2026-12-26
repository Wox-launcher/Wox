package app

import (
	"context"
	"fmt"
	"time"

	"wox/util"
)

// refreshUserAppDirectories updates custom roots without enumerating system applications again.
func (a *ApplicationPlugin) refreshUserAppDirectories(ctx context.Context) {
	a.appIndexMu.Lock()
	defer a.appIndexMu.Unlock()
	a.stopAppChangeWatcher()
	if ctx.Err() != nil {
		return
	}
	defer a.startAppChangeWatcher()
	started := time.Now()
	directories := a.getUserAddedPaths(ctx)
	defaults := a.retriever.GetAppDirectories(ctx)
	// A retry from a removed custom root must not reintroduce its app when
	// monitoring restarts. Preserve failures for overlapping active roots.
	if a.unparsableApps != nil && len(a.indexedUserDirectories) > 0 {
		active := append(append([]appDirectory(nil), directories...), defaults...)
		for _, key := range a.unparsableApps.Keys() {
			if a.extraAppPathKeys[key] || !a.isAppInDirectories(key, a.indexedUserDirectories) {
				continue
			}
			if !a.isAppInDirectories(key, active) {
				a.unparsableApps.Delete(key)
			}
		}
	}
	paths := a.deduplicateAppPaths(a.getAppPaths(ctx, directories))
	apps := a.indexAppsByPaths(ctx, paths, nil)
	if ctx.Err() != nil {
		return
	}
	a.apps = a.mergeUserDirectoryApps(apps, directories, defaults)
	a.indexedUserDirectories = directories
	a.rebuildHotkeyAppCandidates(ctx)
	a.rebuildQueryEntries(ctx)
	a.saveAppToCache(ctx)
	util.GetLogger().Info(ctx, fmt.Sprintf("app directories updated: roots=%d apps=%d cost=%d ms", len(directories), len(apps), time.Since(started).Milliseconds()))
}

// isAppInDirectories uses the same depth limits and exclusions as discovery.
func (a *ApplicationPlugin) isAppInDirectories(path string, directories []appDirectory) bool {
	for _, directory := range directories {
		if a.isAppPathInDirectoryScope(path, directory) {
			return true
		}
	}
	return false
}

// mergeUserDirectoryApps replaces custom-root entries while preserving other discovery sources.
func (a *ApplicationPlugin) mergeUserDirectoryApps(apps []appInfo, directories, defaultDirectories []appDirectory) []appInfo {
	updatedPaths := make(map[string]bool, len(apps))
	for _, app := range apps {
		updatedPaths[a.pathCacheKey(app.Path)] = true
	}
	scopes := append(append([]appDirectory(nil), a.indexedUserDirectories...), directories...)
	merged := make([]appInfo, 0, len(a.apps)+len(apps))
	for _, app := range a.apps {
		key := a.pathCacheKey(app.Path)
		if updatedPaths[key] {
			continue
		}
		catalog := a.extraAppPathKeys[key] || isAppsFolderIndexedApp(app) || app.Type == AppTypeWindowsSetting
		if catalog || !a.isAppInDirectories(app.Path, scopes) || a.isAppInDirectories(app.Path, defaultDirectories) {
			merged = append(merged, app)
		}
	}
	return append(merged, apps...)
}
