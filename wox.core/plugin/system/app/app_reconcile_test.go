package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"wox/common"
	"wox/util"
	"wox/util/filesearch"
)

// Loss markers may contain the last dropped file path, but recovery must cover
// the subscribed root to repair every event discarded by the bounded queue.
func TestAppChangeHistoryLossRepairsSubscribedRoot(t *testing.T) {
	plugin := &ApplicationPlugin{api: emptyAPIImpl{}}
	root := t.TempDir()
	change, ok := plugin.getActionableAppChange(filesearch.ChangeSignal{
		Kind: filesearch.ChangeSignalKindHistoryLost, RootID: "apps", Path: filepath.Join(root, "last.lnk"),
	}, []string{".lnk"}, map[string]string{"apps": root})
	if !ok || change.Path != root || !change.PathIsDir || change.SemanticKind != filesearch.ChangeSemanticKindModify {
		t.Fatalf("missing root repair: %+v accepted=%t", change, ok)
	}
}

type skipParseRetriever struct {
	Retriever
	calls atomic.Int32
}

// Initial indexing and directory reconciliation must agree on the exact file
// version that failed. A repaired shortcut should be eligible immediately.
func TestAppIndexSharesPermanentSkipsWithReconciliation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shell.lnk")
	if err := os.WriteFile(path, []byte("empty"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &skipParseRetriever{Retriever: appRetriever}
	a := &ApplicationPlugin{api: emptyAPIImpl{}, retriever: r, unparsableApps: util.NewHashMap[string, unparsableAppEntry]()}
	a.indexAppsByPaths(t.Context(), []string{path}, nil)
	if outcome := a.upsertIndexedAppByPathWithOutcome(t.Context(), path); outcome != appUpsertSkippedCached {
		t.Fatal("first reconciliation retried an unchanged skip")
	}
	a.indexAppsByPaths(t.Context(), []string{path}, nil)
	if r.calls.Load() != 1 || a.nextAppParseRetry() != nil {
		t.Fatal("unchanged permanent skip was retried or scheduled")
	}
	if err := os.WriteFile(path, []byte("different contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.upsertIndexedAppByPath(t.Context(), path)
	if r.calls.Load() != 2 {
		t.Fatal("changed file did not invalidate the cached skip")
	}
}

type busyAppRetriever struct {
	Retriever
	calls atomic.Int32
	ready bool
}

func (r *busyAppRetriever) ParseAppInfo(_ context.Context, path string) (appInfo, error) {
	r.calls.Add(1)
	if !r.ready {
		return appInfo{}, errors.New("file in use")
	}
	return appInfo{Name: "Ready", Path: path, Identity: "ready", Type: AppTypeDesktop}, nil
}

// A failed initial read must schedule bounded retries without sleeping in the
// index owner. Successful retries publish the app even without a new event.
func TestDelayedAppParseRetries(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("cache", 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "busy.exe")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"recovers", "exhausted", "cancelled", "removed"} {
		t.Run(scenario, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				r := &busyAppRetriever{Retriever: appRetriever}
				a := &ApplicationPlugin{
					api: newRecordingAppAPI(), retriever: r, unparsableApps: util.NewHashMap[string, unparsableAppEntry](),
					convertIcon: func(_ context.Context, icon common.WoxImage) common.WoxImage { return icon },
				}
				start := time.Now()
				a.indexAppsByPaths(ctx, []string{path}, nil)
				go a.runAppChangeLoop(ctx, nil, nil, nil, nil)
				synctest.Wait()
				if time.Since(start) != 0 || r.calls.Load() != 1 {
					t.Fatal("initial failure slept or retried inline")
				}
				if scenario == "cancelled" || scenario == "removed" {
					if scenario == "cancelled" {
						cancel()
					} else {
						a.removeIndexedAppByPath(ctx, path)
					}
					time.Sleep(5 * time.Second)
					synctest.Wait()
					if r.calls.Load() != 1 {
						t.Fatal("retried a removed app or a stopped watcher")
					}
					return
				}
				time.Sleep(time.Second)
				synctest.Wait()
				if r.calls.Load() != 2 || len(a.apps) != 0 {
					t.Fatal("missing first delayed retry")
				}
				r.ready = scenario == "recovers"
				time.Sleep(2 * time.Second)
				synctest.Wait()
				if r.calls.Load() != 3 || a.nextAppParseRetry() != nil {
					t.Fatal("expected three attempts and no further timer")
				}
				if r.ready {
					if len(a.apps) != 1 || a.apps[0].Path != path || a.unparsableApps.Len() != 0 {
						t.Fatal("retry did not publish the recovered app")
					}
				} else if a.upsertIndexedAppByPathWithOutcome(ctx, path) != appUpsertSkippedCached {
					t.Fatal("exhausted retries did not respect the failure TTL")
				}
			})
		})
	}
}

// ParseAppInfo reports a permanent indexing skip and counts how often reconciliation asks.
func (r *skipParseRetriever) ParseAppInfo(context.Context, string) (appInfo, error) {
	r.calls.Add(1)
	return appInfo{}, fmt.Errorf("%w: launcher is hidden", errSkipAppIndexing)
}

// TestUpsertSkipsPermanentParseFailureWithoutRetrySleep keeps hidden launchers from
// blocking the change feed. Each retry used to sleep for six seconds.
func TestUpsertSkipsPermanentParseFailureWithoutRetrySleep(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "hidden.desktop")
	if err := os.WriteFile(appPath, []byte("[Desktop Entry]\nNoDisplay=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	retriever := &skipParseRetriever{Retriever: appRetriever}
	plugin := &ApplicationPlugin{
		api:            emptyAPIImpl{},
		retriever:      retriever,
		unparsableApps: util.NewHashMap[string, unparsableAppEntry](),
	}

	started := time.Now()
	if plugin.upsertIndexedAppByPath(context.Background(), appPath) {
		t.Fatal("hidden launcher was indexed")
	}
	if elapsed := time.Since(started); elapsed >= 500*time.Millisecond {
		t.Fatalf("permanent skip slept for %s", elapsed)
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls = %d, want 1", calls)
	}

	if plugin.upsertIndexedAppByPath(context.Background(), appPath) {
		t.Fatal("unchanged hidden launcher was indexed on the next reconcile")
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls after remembering the skip = %d, want 1", calls)
	}
}

// A shortcut whose target disappeared must keep reusing its cache entry; otherwise the
// fallback reconciliation reparses it every cycle and rebuilds the whole query index.
func TestReuseAppFromCacheKeepsEntryWhileIconSourceStaysMissing(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "Cursor.lnk")
	if err := os.WriteFile(appPath, []byte("shortcut"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileInfo, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}
	plugin := &ApplicationPlugin{retriever: appRetriever, api: emptyAPIImpl{}}
	missingSource := filepath.Join(t.TempDir(), "Cursor.exe")
	cached := appInfo{
		Path:             appPath,
		Identity:         "cursor",
		LastModifiedUnix: plugin.getAppModifiedUnix(appPath, fileInfo),
		IconSourcePath:   missingSource,
	}
	cache := map[string]appInfo{plugin.pathCacheKey(appPath): cached}

	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, fileInfo, cache); !reused {
		t.Fatal("expected cache reuse while the icon source is still missing")
	}

	if err := os.WriteFile(missingSource, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, fileInfo, cache); reused {
		t.Fatal("expected reparse once the icon source reappears")
	}

	sourceInfo, err := os.Stat(missingSource)
	if err != nil {
		t.Fatal(err)
	}
	cached.IconSourceModifiedUnix = sourceInfo.ModTime().UnixNano()
	cache[plugin.pathCacheKey(appPath)] = cached
	if err := os.Remove(missingSource); err != nil {
		t.Fatal(err)
	}
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, fileInfo, cache); reused {
		t.Fatal("expected reparse when a previously present icon source disappears")
	}
}

func TestAppInfoEqualsIgnoresRuntimeOnlyState(t *testing.T) {
	base := appInfo{
		Name:            "Cursor",
		SearchableNames: []string{"cursor", "editor"},
		Path:            `C:\apps\Cursor.lnk`,
		Icon:            common.WoxImage{ImageType: common.WoxImageTypeAbsolutePath, ImageData: `C:\cache\cursor.png`},
		IconSourcePath:  `C:\apps\Cursor.exe`,
		Pid:             10,
	}
	same := base
	same.Pid = 99
	if !base.equals(same) {
		t.Fatal("expected entries differing only by pid to be equal")
	}
	changedIcon := base
	changedIcon.Icon.ImageData = `C:\cache\cursor-2.png`
	if base.equals(changedIcon) {
		t.Fatal("expected icon change to be detected")
	}
	changedClassification := base
	changedClassification.HasDedicatedIcon = true
	if base.equals(changedClassification) {
		t.Fatal("expected native icon classification change to be detected")
	}
	changedNames := base
	changedNames.SearchableNames = []string{"cursor"}
	if base.equals(changedNames) {
		t.Fatal("expected searchable name change to be detected")
	}
}

func TestAppPathInDirectoryScopeMatchesRecursiveDepth(t *testing.T) {
	rootPath := t.TempDir()
	plugin := &ApplicationPlugin{}
	directory := appDirectory{Path: rootPath, Recursive: true, RecursiveDepth: 1}

	if !plugin.isAppPathInDirectoryScope(filepath.Join(rootPath, "Obsidian.lnk"), directory) {
		t.Fatal("expected root app to be in scope")
	}
	if !plugin.isAppPathInDirectoryScope(filepath.Join(rootPath, "Scoop Apps", "Obsidian.lnk"), directory) {
		t.Fatal("expected child app to be in scope")
	}
	if plugin.isAppPathInDirectoryScope(filepath.Join(rootPath, "Scoop Apps", "Nested", "Obsidian.lnk"), directory) {
		t.Fatal("did not expect app beyond recursive depth")
	}
}

func TestFallbackReconcileDirectoriesSelectsOnlyTrackedFallbackRoots(t *testing.T) {
	trackedPath := t.TempDir()
	untrackedPath := t.TempDir()
	plugin := &ApplicationPlugin{retriever: appRetriever}
	directories := []appDirectory{
		{Path: trackedPath, trackChanges: true},
		{Path: untrackedPath},
	}
	roots := []filesearch.RootRecord{{ID: "tracked", Path: trackedPath}}
	feed := filesearch.NewFallbackChangeFeed()
	defer feed.Close()

	selected := plugin.getFallbackReconcileDirectories(context.Background(), feed, roots, directories)
	if len(selected) != 1 || selected[0].Path != trackedPath {
		t.Fatalf("expected tracked fallback root, got %#v", selected)
	}
}

type zeroMtimeRetriever struct {
	Retriever
}

func TestReuseAppFromCacheHandlesZeroMtimeAndInvalidatesOnUpgrade(t *testing.T) {
	dir := t.TempDir()
	appPath := filepath.Join(dir, "org.example.App.desktop")
	iconPath := filepath.Join(dir, "icon.png")
	requireZeroMtimeFile := func(path string, content string) os.FileInfo {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		epoch := time.Unix(0, 0)
		if err := os.Chtimes(path, epoch, epoch); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info
	}

	appStat := requireZeroMtimeFile(appPath, "[Desktop Entry]\nName=Example\n")
	requireZeroMtimeFile(iconPath, "png-v1")

	// Use a retriever that does not implement appModifiedUnixRetriever (matching Linux)
	// so getAppModifiedUnix reads fileInfo.ModTime().UnixNano() directly.
	plugin := &ApplicationPlugin{retriever: zeroMtimeRetriever{Retriever: appRetriever}, api: emptyAPIImpl{}}
	info := appInfo{
		Name:           "Example",
		Identity:       "org.example.App",
		Path:           appPath,
		Icon:           common.NewWoxImageAbsolutePath(iconPath),
		IconSourcePath: iconPath,
	}
	plugin.populateAppMetadata(context.Background(), appPath, &info, appStat)
	if info.LastModifiedUnix != 0 || info.IconSourceModifiedUnix != 0 {
		t.Fatalf("expected zero mtimes on epoch-0 files, got app=%d icon=%d", info.LastModifiedUnix, info.IconSourceModifiedUnix)
	}
	if info.LastModifiedFingerprint == nil || info.IconSourceFingerprint == nil {
		t.Fatal("expected file fingerprints to be populated for zero-mtime files")
	}

	cache := map[string]appInfo{plugin.pathCacheKey(appPath): info}
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, appStat, cache); !reused {
		t.Fatal("expected unchanged zero-mtime app and icon to hit cache")
	}

	// Simulate an atomic OSTree / package upgrade: replace the file with a new
	// file whose mtime is also pinned to epoch 0 (same size, new inode/ctime).
	stagedApp := filepath.Join(dir, "org.example.App.desktop.next")
	requireZeroMtimeFile(stagedApp, "[Desktop Entry]\nName=Updated\n")
	if err := os.Rename(stagedApp, appPath); err != nil {
		t.Fatal(err)
	}
	upgradedAppStat, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, upgradedAppStat, cache); reused {
		t.Fatal("expected cache miss after replacing zero-mtime app file")
	}

	// Restore matching app metadata and verify icon replacement with mtime=0 also invalidates.
	info.LastModifiedFingerprint = buildAppFileFingerprint(appPath, plugin.getAppModifiedUnix(appPath, upgradedAppStat), upgradedAppStat)
	cache[plugin.pathCacheKey(appPath)] = info
	stagedIcon := filepath.Join(dir, "icon.png.next")
	requireZeroMtimeFile(stagedIcon, "png-v2")
	if err := os.Rename(stagedIcon, iconPath); err != nil {
		t.Fatal(err)
	}
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, upgradedAppStat, cache); reused {
		t.Fatal("expected cache miss after replacing zero-mtime icon source")
	}
}

func TestUpsertCachesUnparsableZeroMtimeAppAndRetriesOnUpgrade(t *testing.T) {
	dir := t.TempDir()
	appPath := filepath.Join(dir, "hidden.desktop")
	writeEpochZero := func(path string, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		epoch := time.Unix(0, 0)
		if err := os.Chtimes(path, epoch, epoch); err != nil {
			t.Fatal(err)
		}
	}
	writeEpochZero(appPath, "[Desktop Entry]\nNoDisplay=true\n")

	retriever := &skipParseRetriever{Retriever: appRetriever}
	plugin := &ApplicationPlugin{
		api:            emptyAPIImpl{},
		retriever:      retriever,
		unparsableApps: util.NewHashMap[string, unparsableAppEntry](),
	}

	if plugin.upsertIndexedAppByPath(context.Background(), appPath) {
		t.Fatal("hidden launcher was indexed")
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls = %d, want 1", calls)
	}

	if plugin.upsertIndexedAppByPath(context.Background(), appPath) {
		t.Fatal("unchanged zero-mtime hidden launcher was indexed on next reconcile")
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls for unchanged zero-mtime skip = %d, want 1", calls)
	}

	staged := filepath.Join(dir, "hidden.desktop.next")
	writeEpochZero(staged, "[Desktop Entry]\nNoDisplay=false\n")
	if err := os.Rename(staged, appPath); err != nil {
		t.Fatal(err)
	}
	_ = plugin.upsertIndexedAppByPath(context.Background(), appPath)
	if calls := retriever.calls.Load(); calls != 2 {
		t.Fatalf("parse calls after replacing zero-mtime file = %d, want 2", calls)
	}
}

type stubCoverageFeed struct {
	filesearch.ChangeFeed
	coverage map[string]filesearch.RootWatchCoverage
}

func (s *stubCoverageFeed) RootWatchCoverage(root filesearch.RootRecord) filesearch.RootWatchCoverage {
	return s.coverage[root.ID]
}

func (s *stubCoverageFeed) SnapshotRootFeed(_ context.Context, _ filesearch.RootRecord) (filesearch.RootFeedSnapshot, error) {
	return filesearch.RootFeedSnapshot{FeedType: filesearch.RootFeedTypeFallback, FeedState: filesearch.RootFeedStateReady}, nil
}

func TestGetDueFallbackReconcileDirectoriesRespectsWatchCoverage(t *testing.T) {
	fullPath := t.TempDir()
	partialPath := t.TempDir()
	unavailPath := t.TempDir()

	plugin := &ApplicationPlugin{retriever: appRetriever}
	directories := []appDirectory{
		{Path: fullPath, trackChanges: true},
		{Path: partialPath, trackChanges: true},
		{Path: unavailPath, trackChanges: true},
	}
	roots := []filesearch.RootRecord{
		{ID: "full", Path: fullPath},
		{ID: "partial", Path: partialPath},
		{ID: "unavail", Path: unavailPath},
	}
	feed := &stubCoverageFeed{
		coverage: map[string]filesearch.RootWatchCoverage{
			"full":    filesearch.RootWatchCoverageFull,
			"partial": filesearch.RootWatchCoveragePartial,
			"unavail": filesearch.RootWatchCoverageUnavailable,
		},
	}

	base := time.Now()
	last := map[string]time.Time{
		plugin.pathCacheKey(fullPath):    base,
		plugin.pathCacheKey(partialPath): base,
		plugin.pathCacheKey(unavailPath): base,
	}

	if due := plugin.getDueFallbackReconcileDirectories(context.Background(), feed, roots, directories, base.Add(15*time.Second), last); len(due) != 0 {
		t.Fatalf("expected no directories due at +15s, got %#v", due)
	}

	due30 := plugin.getDueFallbackReconcileDirectories(context.Background(), feed, roots, directories, base.Add(30*time.Second), last)
	if len(due30) != 1 || due30[0].Path != unavailPath {
		t.Fatalf("expected only unavailable root due at +30s, got %#v", due30)
	}

	due2m := plugin.getDueFallbackReconcileDirectories(context.Background(), feed, roots, directories, base.Add(appPartialWatchReconcileInterval), last)
	if len(due2m) != 2 {
		t.Fatalf("expected unavailable and partial roots due at +2m, got %#v", due2m)
	}

	due10m := plugin.getDueFallbackReconcileDirectories(context.Background(), feed, roots, directories, base.Add(appFullWatchReconcileInterval), last)
	if len(due10m) != 3 {
		t.Fatalf("expected all 3 roots due at +10m, got %#v", due10m)
	}
}

type transientSkipRetriever struct {
	Retriever
	calls atomic.Int32
}

func (r *transientSkipRetriever) ParseAppInfo(context.Context, string) (appInfo, error) {
	r.calls.Add(1)
	return appInfo{}, fmt.Errorf("%w: TryExec target missing", errSkipAppIndexingTransient)
}

func TestUpsertTransientFailureExpiresAndRetries(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "pending.desktop")
	if err := os.WriteFile(appPath, []byte("[Desktop Entry]\nTryExec=/missing/bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	retriever := &transientSkipRetriever{Retriever: appRetriever}
	plugin := &ApplicationPlugin{
		api:            emptyAPIImpl{},
		retriever:      retriever,
		unparsableApps: util.NewHashMap[string, unparsableAppEntry](),
	}

	started := time.Now()
	if plugin.upsertIndexedAppByPath(context.Background(), appPath) {
		t.Fatal("transiently skipped launcher was indexed")
	}
	if elapsed := time.Since(started); elapsed >= 500*time.Millisecond {
		t.Fatalf("transient skip slept for %s", elapsed)
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls = %d, want 1", calls)
	}

	// Within TTL, unchanged file is skipped from cache.
	if outcome := plugin.upsertIndexedAppByPathWithOutcome(context.Background(), appPath); outcome != appUpsertSkippedCached {
		t.Fatalf("expected appUpsertSkippedCached within TTL, got %d", outcome)
	}
	if calls := retriever.calls.Load(); calls != 1 {
		t.Fatalf("parse calls within TTL = %d, want 1", calls)
	}

	// Expire the entry and verify it retries even without .desktop file changes.
	key := plugin.pathCacheKey(appPath)
	entry, ok := plugin.unparsableApps.Load(key)
	if !ok || entry.expiresAt.IsZero() {
		t.Fatalf("expected non-zero expiry for transient skip, got ok=%t entry=%+v", ok, entry)
	}
	entry.expiresAt = time.Now().Add(-time.Second)
	plugin.unparsableApps.Store(key, entry)

	_ = plugin.upsertIndexedAppByPathWithOutcome(context.Background(), appPath)
	if calls := retriever.calls.Load(); calls != 2 {
		t.Fatalf("parse calls after TTL expiry = %d, want 2", calls)
	}
}

func TestReuseAppFromCacheInvalidatesWhenPendingIconAppears(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "org.example.Pending.desktop")
	if err := os.WriteFile(appPath, []byte("[Desktop Entry]\nName=Pending\nIcon=org.example.Pending\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileInfo, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}

	iconAvailable := false
	origCheck := checkPendingPlatformIcon
	checkPendingPlatformIcon = func(iconName string) bool {
		return iconAvailable && iconName == "org.example.Pending"
	}
	defer func() {
		checkPendingPlatformIcon = origCheck
	}()

	plugin := &ApplicationPlugin{retriever: zeroMtimeRetriever{Retriever: appRetriever}, api: emptyAPIImpl{}}
	info := appInfo{
		Name:            "Pending",
		Identity:        "org.example.Pending",
		Path:            appPath,
		PendingIconName: "org.example.Pending",
	}
	plugin.populateAppMetadata(context.Background(), appPath, &info, fileInfo)
	cache := map[string]appInfo{plugin.pathCacheKey(appPath): info}

	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, fileInfo, cache); !reused {
		t.Fatal("expected cache hit while pending icon is still absent")
	}

	iconAvailable = true
	if _, reused := plugin.reuseAppFromCache(context.Background(), appPath, fileInfo, cache); reused {
		t.Fatal("expected cache miss once pending icon appears")
	}
}
