package filesearch

import (
	"context"
	"path/filepath"
	"slices"

	"wox/util"
)

// nativeNameIndex owns ordinary-user columns whose facts require a platform
// broker. Query and storage policy remain identical to configured-root indexes.
type nativeNameIndex interface {
	Search(context.Context, SearchQuery, int) ([]SearchResult, error)
	Status(context.Context) (StatusSnapshot, IndexStatsSnapshot, error)
	Progress() StatusSnapshot
	Close() error
	directoryView() *directoryIndex
	updateIgnoreRules(FilenameIgnoreRules) bool
}

type nativeIndexCallbacks struct {
	ignore             FilenameIgnoreRules
	availability       func(string, bool)
	status             func()
	content            func(context.Context, []ContentHookNotification)
	wantsContent       func() bool
	contentScopes      func() ([]string, bool)
	notificationScopes func(string) ([]string, bool)
	loadElapsed        func(context.Context, string) (int64, error)
	saveElapsed        func(context.Context, string, int64) error
}

// NativeVolumeRoots returns the volumes actually attached after ignore rules.
func (e *Engine) NativeVolumeRoots() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	roots := nativeRootPaths(e.nativeIndex)
	slices.Sort(roots)
	return roots
}

// RefreshNativeNameIndex reconciles the source after a service install, update,
// or removal. Lifecycle calls serialize with reset and application shutdown.
func (e *Engine) RefreshNativeNameIndex(ctx context.Context) error {
	e.resetMu.Lock()
	defer e.resetMu.Unlock()
	return e.refreshNativeNameIndex(ctx)
}

// refreshNativeNameIndex requires resetMu and closes readers before reopening
// their directory, preventing two source loops from writing the same journal.
func (e *Engine) refreshNativeNameIndex(ctx context.Context) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	previous := e.nativeIndex
	db := e.db
	e.closeContentHookLocked()
	e.nativeIndex = nil
	e.nativeRefreshing = previous != nil
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.nativeRefreshing = false; e.mu.Unlock() }()
	if previous != nil {
		if err := previous.Close(); err != nil {
			return err
		}
	}
	callbacks := nativeIndexCallbacks{
		status:        func() { e.notifyStatusChanged(util.NewTraceContext()) },
		content:       e.notifyNativeContent,
		wantsContent:  func() bool { e.mu.RLock(); defer e.mu.RUnlock(); return e.contentHook != nil },
		contentScopes: e.nativeContentScopes,
	}
	if e.policy != nil {
		e.policy.mu.RLock()
		callbacks.ignore = e.policy.policy.FilenameIgnore
		e.policy.mu.RUnlock()
	}
	if db != nil {
		callbacks.loadElapsed = db.lastNativeFullIndexElapsedMs
		callbacks.saveElapsed = db.setNativeFullIndexElapsedMs
	}
	index, err := openNativeNameIndex(ctx, filepath.Join(util.GetLocation().GetFileSearchDirectory(), "native-columns"), callbacks)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.nativeIndex = index
	e.mu.Unlock()
	return nil
}

func (e *Engine) nativeContentScopes() ([]string, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.contentHook == nil {
		return nil, true
	}
	if hook, ok := e.contentHook.(*ContentIndexHook); ok {
		return hook.rootPaths(), true
	}
	return nil, false
}

// notifyNativeContent runs only after the directory mutation is visible. The
// hook owns filtering, bounded coalescing and extraction off the USN reader.
func (e *Engine) notifyNativeContent(ctx context.Context, notifications []ContentHookNotification) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.contentHook == nil {
		return
	}
	for _, notification := range notifications {
		e.contentHook.Notify(ctx, notification)
	}
}

// stopNativeNameIndex requires resetMu, but releases the engine lock before
// joining workers because their final status notification also reads the engine.
func (e *Engine) stopNativeNameIndex() error {
	e.mu.Lock()
	index := e.nativeIndex
	e.nativeIndex = nil
	e.mu.Unlock()
	if index != nil {
		return index.Close()
	}
	return nil
}
