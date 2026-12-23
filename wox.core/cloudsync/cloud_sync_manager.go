package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"wox/database"
	"wox/network"
	"wox/util"
	"wox/util/diagnostic"

	"github.com/google/uuid"
)

const (
	cloudSyncMaxOplogPushFailures = 3
	maxCloudSyncPages             = 1000
)

type CloudSyncConfig struct {
	MaxBatchCount int
	MaxBatchBytes int
	PullLimit     int
	SyncInterval  time.Duration
}

func DefaultCloudSyncConfig() CloudSyncConfig {
	return CloudSyncConfig{
		MaxBatchCount: 100,
		MaxBatchBytes: 1 * 1024 * 1024,
		PullLimit:     200,
		SyncInterval:  5 * time.Minute,
	}
}

type UploadPolicy func(context.Context, []database.Oplog) ([]database.Oplog, []uint, error)

type CloudSyncDependencies struct {
	LocalKeyStatus    func(context.Context) CloudSyncKeyStatus
	PrepareUploads    UploadPolicy
	RecordFormat      func(context.Context) (RecordFormat, error)
	Client            CloudSyncClient
	Crypto            CloudSyncCrypto
	DeviceProvider    CloudSyncDeviceProvider
	Applier           CloudSyncApplier
	OplogStore        CloudSyncOplogStore
	Snapshotter       CloudSyncLocalSnapshotter
	ProgressNotifier  CloudSyncProgressNotifier
	ExclusionProvider CloudSyncPluginExclusionProvider
	SettingReloader   CloudSyncSettingReloader
	HistoryStore      CloudSyncHistoryStore
	ConflictPreserver ConflictPreserver
	AutoSyncAllowed   func(ctx context.Context) bool
	OnOplogsSynced    func(ctx context.Context, changes []CloudSyncChange)
}

type CloudSyncManager struct {
	localKeyStatus    func(context.Context) CloudSyncKeyStatus
	prepareUploads    UploadPolicy
	recordFormat      func(context.Context) (RecordFormat, error)
	config            CloudSyncConfig
	client            CloudSyncClient
	crypto            CloudSyncCrypto
	deviceProvider    CloudSyncDeviceProvider
	applier           CloudSyncApplier
	oplogStore        CloudSyncOplogStore
	snapshotter       CloudSyncLocalSnapshotter
	progressNotifier  CloudSyncProgressNotifier
	exclusions        CloudSyncPluginExclusionProvider
	settingReloader   CloudSyncSettingReloader
	historyStore      CloudSyncHistoryStore
	conflictPreserver ConflictPreserver
	autoSyncAllowed   func(ctx context.Context) bool
	onOplogsSynced    func(ctx context.Context, changes []CloudSyncChange)

	mu         sync.Mutex
	pushMu     sync.Mutex
	pullMu     sync.Mutex
	progressMu sync.RWMutex
	progress   CloudSyncProgress
	randMu     sync.Mutex
	rand       *rand.Rand
	cancel     context.CancelFunc
	started    bool
	loopDone   chan struct{}
	resetting  bool
	activeOps  map[uint64]context.CancelFunc
	nextOpID   uint64
	loopWG     sync.WaitGroup
}

func NewCloudSyncManager(config CloudSyncConfig, deps CloudSyncDependencies) *CloudSyncManager {
	normalized := normalizeCloudSyncConfig(config)
	return &CloudSyncManager{
		localKeyStatus:    deps.LocalKeyStatus,
		config:            normalized,
		prepareUploads:    deps.PrepareUploads,
		recordFormat:      deps.RecordFormat,
		client:            deps.Client,
		crypto:            deps.Crypto,
		deviceProvider:    deps.DeviceProvider,
		applier:           deps.Applier,
		oplogStore:        deps.OplogStore,
		snapshotter:       deps.Snapshotter,
		progressNotifier:  deps.ProgressNotifier,
		exclusions:        deps.ExclusionProvider,
		rand:              rand.New(rand.NewSource(time.Now().UnixNano())),
		settingReloader:   deps.SettingReloader,
		historyStore:      deps.HistoryStore,
		conflictPreserver: deps.ConflictPreserver,
		autoSyncAllowed:   deps.AutoSyncAllowed,
		onOplogsSynced:    deps.OnOplogsSynced,
	}
}

func (m *CloudSyncManager) Start(ctx context.Context) {
	m.mu.Lock()
	if m.loopDone != nil || m.resetting {
		m.mu.Unlock()
		return
	}
	m.started = true
	// Manager startup can do network I/O and must outlive short-lived UI and request contexts.
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	m.cancel = cancel
	m.loopDone = make(chan struct{})
	m.loopWG.Add(1)
	m.mu.Unlock()

	util.Go(runCtx, "cloud sync loop", func() {
		defer func() {
			m.mu.Lock()
			close(m.loopDone)
			m.loopDone = nil
			m.started = false
			m.loopWG.Done()
			m.mu.Unlock()
		}()
		if err := m.updateCurrentDevice(runCtx); err != nil {
			m.recordFailure(runCtx, err)
			if isCloudSyncDeviceRevokedError(err) {
				return
			}
		}
		m.runSyncLoop(runCtx)
	})
}

func (m *CloudSyncManager) updateCurrentDevice(ctx context.Context) error {
	if network.IsOffline() {
		return nil
	}
	if m.client == nil || m.deviceProvider == nil {
		return nil
	}
	deviceID, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return fmt.Errorf("failed to get device id: %w", err)
	}
	_, err = m.client.UpdateDevice(ctx, CloudSyncDeviceUpdateRequest{
		DeviceID:   deviceID,
		DeviceName: resolveDeviceName(),
		Platform:   util.GetCurrentPlatform(),
	})
	if err != nil {
		return fmt.Errorf("cloud sync device update failed: %w", err)
	}
	return nil
}

// runSyncLoop keeps scheduled pull and push work serialized so shared sync state
// is updated in one predictable order.
func (m *CloudSyncManager) runSyncLoop(ctx context.Context) {
	m.syncOnceIfAutoSyncAllowed(ctx, "startup", "startup-missing-keys", true)

	ticker := time.NewTicker(m.config.SyncInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.syncOnceIfAutoSyncAllowed(ctx, "periodic-pull", "periodic-push", false)
		}
	}
}

func (m *CloudSyncManager) isAutoSyncAllowed(ctx context.Context) bool {
	if network.IsOffline() {
		return false
	}
	if m.autoSyncAllowed == nil {
		return true
	}
	return m.autoSyncAllowed(ctx)
}

// syncOnceIfAutoSyncAllowed keeps the scheduler alive while enforcing the current plan at execution time.
func (m *CloudSyncManager) syncOnceIfAutoSyncAllowed(ctx context.Context, pullReason string, pushReason string, pushMissingSnapshot bool) {
	if !m.isAutoSyncAllowed(ctx) {
		return
	}
	m.syncOnce(ctx, pullReason, pushReason, pushMissingSnapshot)
}

// syncOnce performs one ordered sync pass and preserves the startup missing-key
// snapshot behavior separately from normal periodic pushes.
func (m *CloudSyncManager) syncOnce(ctx context.Context, pullReason string, pushReason string, pushMissingSnapshot bool) {
	if ctx.Err() != nil {
		return
	}

	m.Pull(ctx, pullReason)
	if ctx.Err() != nil {
		return
	}

	if pushMissingSnapshot {
		m.PushMissingLocalSnapshot(ctx, pushReason)
		return
	}
	m.PushPending(ctx, pushReason)
}

// Stop requests cancellation without waiting on the calling loop itself.
func (m *CloudSyncManager) Stop(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.started = false
}

// trackOperation registers an in-flight sync operation so beginReset can cancel it promptly.
func (m *CloudSyncManager) trackOperation(ctx context.Context) (context.Context, func()) {
	opCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	if m.resetting {
		m.mu.Unlock()
		cancel()
		return opCtx, func() {}
	}
	if m.activeOps == nil {
		m.activeOps = make(map[uint64]context.CancelFunc)
	}
	m.nextOpID++
	id := m.nextOpID
	m.activeOps[id] = cancel
	m.mu.Unlock()
	return opCtx, func() {
		cancel()
		m.mu.Lock()
		delete(m.activeOps, id)
		m.mu.Unlock()
	}
}

func tryLockUntil(ctx context.Context, mu *sync.Mutex, timeout time.Duration) bool {
	if mu.TryLock() {
		return true
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return mu.TryLock()
		case <-ticker.C:
			if mu.TryLock() {
				return true
			}
		}
	}
}

// beginReset prevents restarts and cancels active sync jobs before destructive cleanup.
func (m *CloudSyncManager) beginReset(ctx context.Context) (func(), error) {
	m.mu.Lock()
	if m.resetting {
		m.mu.Unlock()
		return nil, fmt.Errorf("cloud sync reset in progress")
	}
	m.resetting = true
	done := m.loopDone
	cancels := make([]context.CancelFunc, 0, len(m.activeOps))
	for _, cancel := range m.activeOps {
		cancels = append(cancels, cancel)
	}
	m.mu.Unlock()
	release := func() { m.mu.Lock(); m.resetting = false; m.mu.Unlock() }
	m.Stop(ctx)
	for _, cancel := range cancels {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		case <-time.After(5 * time.Second):
			release()
			return nil, fmt.Errorf("cloud sync has not stopped")
		}
	}
	if !tryLockUntil(ctx, &m.pullMu, 5*time.Second) {
		release()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("cloud sync pull in progress")
	}
	if !tryLockUntil(ctx, &m.pushMu, 5*time.Second) {
		m.pullMu.Unlock()
		release()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("cloud sync push in progress")
	}
	return func() { m.pushMu.Unlock(); m.pullMu.Unlock(); release() }, nil
}

func (m *CloudSyncManager) Progress() CloudSyncProgress {
	m.progressMu.RLock()
	defer m.progressMu.RUnlock()
	return m.progress
}

func (m *CloudSyncManager) PushPending(ctx context.Context, reason string) {
	if network.IsOffline() {
		return
	}
	ctx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	m.pushMu.Lock()
	defer m.pushMu.Unlock()

	_ = m.pushPendingLocked(ctx, reason)
}

// PushLocalSnapshot queues the current local settings before reusing the normal pending-oplog push path.
func (m *CloudSyncManager) PushLocalSnapshot(ctx context.Context, reason string) error {
	if network.IsOffline() {
		return network.ErrOffline
	}
	ctx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	m.pushMu.Lock()
	defer m.pushMu.Unlock()

	if err := m.ensureConfigured(); err != nil {
		m.recordFailure(ctx, err)
		return err
	}
	if m.snapshotter == nil {
		err := fmt.Errorf("cloud sync local snapshotter not configured")
		m.recordFailure(ctx, err)
		return err
	}

	if m.isBackoffActive(ctx) {
		return errCloudSyncBackoff
	}

	m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationSnapshot})
	if err := m.snapshotter.EnqueueLocalSnapshot(ctx); err != nil {
		err = fmt.Errorf("failed to enqueue local snapshot: %w", err)
		m.recordFailure(ctx, err)
		m.clearProgress(CloudSyncProgressOperationSnapshot)
		return err
	}

	m.clearProgress(CloudSyncProgressOperationSnapshot)
	return m.pushPendingLocked(ctx, reason)
}

// PushMissingLocalSnapshot uploads persisted local records whose identities do not exist on the server yet.
func (m *CloudSyncManager) PushMissingLocalSnapshot(ctx context.Context, reason string) {
	ctx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	m.pushMu.Lock()
	defer m.pushMu.Unlock()

	if err := m.ensureConfigured(); err != nil {
		m.recordFailure(ctx, err)
		return
	}
	if m.snapshotter == nil {
		m.recordFailure(ctx, fmt.Errorf("cloud sync local snapshotter not configured"))
		return
	}

	if m.isBackoffActive(ctx) {
		return
	}

	deviceId, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		m.recordFailure(ctx, fmt.Errorf("failed to get device id: %w", err))
		return
	}

	resp, err := m.client.ListRecordKeys(ctx, CloudSyncRecordKeyListRequest{DeviceID: deviceId, Platform: util.GetCurrentPlatform()})
	if err != nil {
		m.recordFailure(ctx, fmt.Errorf("cloud sync record key list failed: %w", err))
		return
	}
	var remoteKeys []CloudSyncRecordKey
	if resp != nil {
		remoteKeys = resp.Keys
	}

	m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationSnapshot})
	if err := m.snapshotter.EnqueueMissingLocalSnapshot(ctx, remoteKeys); err != nil {
		m.recordFailure(ctx, fmt.Errorf("failed to enqueue missing local snapshot: %w", err))
		m.clearProgress(CloudSyncProgressOperationSnapshot)
		return
	}

	m.clearProgress(CloudSyncProgressOperationSnapshot)
	_ = m.pushPendingLocked(ctx, reason)
}

func (m *CloudSyncManager) pushPendingLocked(ctx context.Context, reason string) error {
	startedAt := util.GetSystemTimestamp()
	historyItemCount := 0
	entityCounts := map[string]int{}
	historyKeys := []CloudSyncRecordKey{}
	historyDetails := []CloudSyncHistoryRecordDetail{}
	historyStatus := ""
	var historyErr error
	defer func() {
		m.recordOperationHistory(ctx, CloudSyncProgressOperationPush, reason, startedAt, historyItemCount, entityCounts, historyKeys, historyDetails, historyStatus, historyErr)
	}()
	fail := func(err error) {
		historyStatus = CloudSyncHistoryStatusFailed
		historyErr = err
		m.recordFailure(ctx, err)
	}

	if err := m.ensureConfigured(); err != nil {
		fail(err)
		return historyErr
	}

	if m.isBackoffActive(ctx) {
		return errCloudSyncBackoff
	}

	total := m.countPendingOplogs(ctx)
	processed := 0
	progressStarted := false
	defer func() {
		if progressStarted {
			m.clearProgress(CloudSyncProgressOperationPush)
		}
	}()

	for {
		if ctx.Err() != nil {
			historyStatus = "cancelled"
			return ctx.Err()
		}

		pending, err := m.oplogStore.LoadPending(ctx, m.config.MaxBatchCount*4)
		if err != nil {
			fail(fmt.Errorf("failed to load pending oplogs: %w", err))
			return historyErr
		}
		if len(pending) == 0 {
			return nil
		}

		if !progressStarted {
			progressStarted = true
			m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationPush, Current: processed, Total: total})
		}
		m.setProgressFromOplog(CloudSyncProgressOperationPush, pending[0], processed, total)
		eligible, dropped := m.filterOplogsByDisabledPlugins(ctx, pending)
		if m.prepareUploads != nil && len(eligible) > 0 {
			var blocked []uint
			eligible, blocked, err = m.prepareUploads(ctx, eligible)
			if err != nil {
				fail(err)
				return historyErr
			}
			dropped = append(dropped, blocked...)
		}
		if len(dropped) > 0 {
			if err := m.oplogStore.MarkSynced(ctx, dropped); err != nil {
				fail(fmt.Errorf("failed to retire excluded oplogs: %w", err))
				return historyErr
			}
			processed += len(dropped)
		}

		if len(eligible) == 0 {
			if len(dropped) > 0 || (m.prepareUploads != nil && len(pending) == m.config.MaxBatchCount*4) {
				m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationPush, Current: processed, Total: total})
				continue
			}
			return nil
		}

		changes, oplogIds, err := m.buildPushBatch(ctx, eligible)
		if err != nil {
			fail(fmt.Errorf("failed to build push batch: %w", err))
			return historyErr
		}
		if len(changes) == 0 {
			return nil
		}

		m.setProgressFromOplog(CloudSyncProgressOperationPush, eligible[0], processed, total)
		deviceId, err := m.deviceProvider.DeviceID(ctx)
		if err != nil {
			fail(fmt.Errorf("failed to get device id: %w", err))
			return historyErr
		}

		resp, err := m.client.Push(ctx, CloudSyncPushRequest{
			DeviceID: deviceId,
			Platform: util.GetCurrentPlatform(),
			Changes:  changes,
		})
		if err != nil {
			fail(fmt.Errorf("cloud sync push failed: %w", err))
			return historyErr
		}

		syncedIds, rejectedFailures, err := m.resolvePushResults(resp, changes, oplogIds, eligible)
		if err != nil {
			fail(err)
			return historyErr
		}
		if len(syncedIds) > 0 {
			if err := m.oplogStore.MarkSynced(ctx, syncedIds); err != nil {
				fail(fmt.Errorf("failed to mark oplogs synced: %w", err))
				return historyErr
			}
			syncedChanges := cloudSyncChangesForIDs(changes, oplogIds, syncedIds)
			if m.onOplogsSynced != nil {
				m.onOplogsSynced(ctx, syncedChanges)
			}
			addCloudSyncChangeEntityCounts(entityCounts, syncedChanges)
			historyKeys = append(historyKeys, cloudSyncChangeRecordKeys(syncedChanges)...)
		}
		if len(rejectedFailures) > 0 {
			if err := m.oplogStore.MarkPushFailed(ctx, rejectedFailures); err != nil {
				fail(fmt.Errorf("failed to mark oplogs failed: %w", err))
				return historyErr
			}
			historyStatus = CloudSyncHistoryStatusFailed
			if len(syncedIds) > 0 {
				historyStatus = CloudSyncHistoryStatusPartialSucceeded
			}
			historyErr = errors.New(lastCloudSyncOplogPushFailureError(rejectedFailures))
		}
		if len(syncedIds) > 0 || len(rejectedFailures) > 0 {
			historyDetails = append(historyDetails, cloudSyncPushHistoryDetails(changes, oplogIds, syncedIds, rejectedFailures)...)
			historyItemCount = len(historyDetails)
		}

		processed += len(syncedIds) + countDiscardedOplogPushFailures(rejectedFailures)
		if processed > 0 {
			progressIndex := min(processed-1, len(eligible)-1)
			m.setProgressFromOplog(CloudSyncProgressOperationPush, eligible[progressIndex], processed, total)
		}
		m.recordPushSuccess(ctx, resp)

		if len(rejectedFailures) > 0 {
			return historyErr
		}
		if len(eligible) <= len(oplogIds) && (m.prepareUploads == nil || len(pending) < m.config.MaxBatchCount*4) {
			return nil
		}
	}
}

func (m *CloudSyncManager) Pull(ctx context.Context, reason string) {
	if network.IsOffline() {
		return
	}
	ctx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	// A restored backup is uploaded before this pull. Newer cloud timestamps would otherwise replace it.
	if !m.ensureRestoredSnapshotPushed(ctx) {
		return
	}
	m.pullMu.Lock()
	defer m.pullMu.Unlock()

	startedAt := util.GetSystemTimestamp()
	pulled := 0
	applied := 0
	failed := 0
	parked := 0
	entityCounts := map[string]int{}
	historyKeys := []CloudSyncRecordKey{}
	historyDetails := []CloudSyncHistoryRecordDetail{}
	historyStatus := ""
	var historyErr error
	defer func() {
		m.recordOperationHistory(ctx, CloudSyncProgressOperationPull, reason, startedAt, pulled, entityCounts, historyKeys, historyDetails, historyStatus, historyErr)
	}()
	fail := func(err error) {
		historyStatus = CloudSyncHistoryStatusFailed
		historyErr = err
		m.recordFailure(ctx, err)
	}

	if err := m.ensureConfigured(); err != nil {
		fail(err)
		return
	}
	if m.applier == nil {
		fail(fmt.Errorf("cloud sync applier not configured"))
		return
	}

	if m.isBackoffActive(ctx) {
		return
	}

	defer m.clearProgress(CloudSyncProgressOperationPull)
	m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationPull, Current: pulled})

	state, err := LoadCloudSyncState(ctx)
	if err != nil {
		fail(fmt.Errorf("failed to load cloud sync state: %w", err))
		return
	}

	deviceId, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		fail(fmt.Errorf("failed to get device id: %w", err))
		return
	}

	// A reset also restarts server revisions. Check the key before accepting an empty page at a stale cursor.
	var version int
	if m.localKeyStatus != nil {
		local := m.localKeyStatus(ctx)
		if !local.Available {
			fail(ErrKeyNotFound)
			return
		}
		version = local.Version
	}
	cursor := state.Cursor
	pages := 0
	for {
		if ctx.Err() != nil {
			historyStatus = "cancelled"
			return
		}
		pages++
		if pages > maxCloudSyncPages {
			fail(fmt.Errorf("cloud sync pagination exceeded limit (%d)", maxCloudSyncPages))
			return
		}

		resp, err := m.client.Pull(ctx, CloudSyncPullRequest{
			KeyVersion: version,
			DeviceID:   deviceId,
			Platform:   util.GetCurrentPlatform(),
			Cursor:     cursor,
			Limit:      m.config.PullLimit,
		})
		if err != nil {
			fail(fmt.Errorf("cloud sync pull failed: %w", err))
			return
		}

		if len(resp.Records) > 0 {
			progressBase := pulled
			pulled += len(resp.Records)
			addCloudSyncRecordEntityCounts(entityCounts, resp.Records)
			historyKeys = append(historyKeys, cloudSyncRecordKeys(resp.Records)...)
			applyResult := m.applyRecordsWithDetails(ctx, resp.Records, &cloudSyncApplyProgress{
				Operation: CloudSyncProgressOperationPull,
				Base:      progressBase,
				Total:     0,
			}, false)
			applied += applyResult.Succeeded
			failed += applyResult.Failed
			parked += applyResult.Parked
			historyDetails = append(historyDetails, applyResult.Details...)
			if applyResult.haltErr != nil {
				// Cursor stays put so the same page is retried. recordFailure also
				// starts backoff, which keeps the following push from uploading oplogs
				// that this page failed to retire.
				fail(fmt.Errorf("cloud sync page not committed: %w", applyResult.haltErr))
				return
			}
			if err := saveRetries(ctx, applyResult.retries); err != nil {
				fail(err)
				return
			}
			if applyErr := applyResult.Err(); applyErr != nil {
				historyErr = fmt.Errorf("failed to apply remote records: %w", applyErr)
			}
			if failed > 0 {
				historyStatus = CloudSyncHistoryStatusFailed
				if applied > 0 {
					historyStatus = CloudSyncHistoryStatusPartialSucceeded
				}
			}
			m.setProgressFromRecord(CloudSyncProgressOperationPull, resp.Records[len(resp.Records)-1], pulled, 0)
		}

		if resp.HasMore && (resp.NextCursor == "" || resp.NextCursor == cursor) {
			fail(fmt.Errorf("cloud sync pagination cursor did not advance"))
			return
		}
		cursor = resp.NextCursor
		if _, err := UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
			s.Cursor = cursor
			s.LastPullTs = util.GetSystemTimestamp()
			s.LastError = ""
			s.BackoffUntil = 0
			s.RetryCount = 0
		}); err != nil {
			fail(fmt.Errorf("failed to update cloud sync state: %w", err))
			return
		}

		if !resp.HasMore {
			if err := m.retryPending(ctx); err != nil {
				fail(err)
				return
			}
			if failed > parked && applied == 0 {
				m.recordFailure(ctx, historyErr)
			}
			return
		}
	}
}

// HasRemoteSnapshotData checks for any server-side sync records without applying them locally.
func (m *CloudSyncManager) HasRemoteSnapshotData(ctx context.Context) (bool, error) {
	if m.client == nil {
		return false, fmt.Errorf("cloud sync client not configured")
	}
	if m.deviceProvider == nil {
		return false, fmt.Errorf("cloud sync device provider not configured")
	}
	deviceId, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to get device id: %w", err)
	}
	resp, err := m.client.Snapshot(ctx, CloudSyncPullRequest{DeviceID: deviceId, Platform: util.GetCurrentPlatform(), Cursor: "", Limit: 1})
	if err != nil {
		return false, fmt.Errorf("cloud sync snapshot check failed: %w", err)
	}
	return len(resp.Records) > 0, nil
}

// RestoreSnapshot applies the full server snapshot locally without treating snapshot offsets as incremental pull cursors.
func (m *CloudSyncManager) RestoreSnapshot(ctx context.Context) error {
	ctx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	m.pullMu.Lock()
	defer m.pullMu.Unlock()
	if m.client == nil {
		return fmt.Errorf("cloud sync client not configured")
	}
	if m.crypto == nil {
		return fmt.Errorf("cloud sync crypto not configured")
	}
	if m.deviceProvider == nil {
		return fmt.Errorf("cloud sync device provider not configured")
	}
	if m.applier == nil {
		return fmt.Errorf("cloud sync applier not configured")
	}

	deviceId, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return fmt.Errorf("failed to get device id: %w", err)
	}

	cursor := ""
	pages := 0
	defer m.clearProgress(CloudSyncProgressOperationRestore)
	restored := 0
	var deferredHotkeys []CloudSyncRecord
	m.setProgress(CloudSyncProgress{Operation: CloudSyncProgressOperationRestore, Current: restored})
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		pages++
		if pages > maxCloudSyncPages {
			return fmt.Errorf("cloud sync snapshot pagination exceeded limit (%d)", maxCloudSyncPages)
		}
		resp, err := m.client.Snapshot(ctx, CloudSyncPullRequest{
			DeviceID: deviceId,
			Platform: util.GetCurrentPlatform(),
			Cursor:   cursor,
			Limit:    m.config.PullLimit,
		})
		if err != nil {
			return fmt.Errorf("cloud sync snapshot failed: %w", err)
		}
		if len(resp.Records) > 0 {
			progressBase := restored
			records := make([]CloudSyncRecord, 0, len(resp.Records))
			for _, record := range resp.Records {
				if isHotkeySyncRecord(record) {
					deferredHotkeys = append(deferredHotkeys, record)
				} else {
					records = append(records, record)
				}
			}
			result := m.applyRecordsWithDetails(ctx, records, &cloudSyncApplyProgress{
				Operation: CloudSyncProgressOperationRestore,
				Base:      progressBase,
				Total:     0,
			}, true)
			if err := saveRetries(ctx, result.retries); err != nil {
				return err
			}
			for _, detail := range result.Details {
				if detail.Status == CloudSyncHistoryStatusFailed {
					util.GetLogger().Warn(ctx, fmt.Sprintf("cloud sync restore failed: entity=%s", diagnosticEntityType(detail.EntityType)))
				}
			}
			if result.restoreErr != nil {
				return fmt.Errorf("failed to apply remote snapshot: %w", result.restoreErr)
			}
			restored += len(resp.Records)
			m.setProgressFromRecord(CloudSyncProgressOperationRestore, resp.Records[len(resp.Records)-1], restored, 0)
		}
		if resp.HasMore && (resp.NextCursor == "" || resp.NextCursor == cursor) {
			return fmt.Errorf("cloud sync snapshot pagination cursor did not advance")
		}
		cursor = resp.NextCursor
		if !resp.HasMore {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Deferred installations must not prevent unrelated snapshot records from restoring.
	if err := m.retryPending(ctx); err != nil {
		return fmt.Errorf("failed to process pending snapshot records: %w", err)
	}
	// Snapshot pages may carry shortcuts before the account switch.
	if len(deferredHotkeys) > 0 {
		if result := m.applyRecordsWithDetails(ctx, deferredHotkeys, nil, true); result.restoreErr != nil {
			return fmt.Errorf("failed to apply remote shortcuts: %w", result.restoreErr)
		}
	}
	_, err = UpdateCloudSyncState(ctx, func(s *database.CloudSyncState) {
		s.LastPullTs = util.GetSystemTimestamp()
		s.LastError = ""
		s.BackoffUntil = 0
		s.RetryCount = 0
		s.Bootstrapped = true
	})
	if err != nil {
		return fmt.Errorf("failed to update cloud sync state: %w", err)
	}
	return nil
}

func (m *CloudSyncManager) applyRecords(ctx context.Context, records []CloudSyncRecord) error {
	return m.applyRecordsWithProgress(ctx, records, nil)
}

// applyRecordsWithProgress applies remote records and optionally reports per-record UI progress.
func (m *CloudSyncManager) applyRecordsWithProgress(ctx context.Context, records []CloudSyncRecord, progress *cloudSyncApplyProgress) error {
	return m.applyRecordsWithDetails(ctx, records, progress, false).Err()
}

// cloudSyncApplyProgress reports which remote record is currently being applied.
type cloudSyncApplyProgress struct {
	Operation string
	Base      int
	Total     int
}

// cloudSyncApplyRecordsResult tracks per-item outcomes for one local apply batch.
type cloudSyncApplyRecordsResult struct {
	Details []CloudSyncHistoryRecordDetail
	retries []cloudSyncRetryItem

	Succeeded int
	Failed    int
	Parked    int

	err error
	// Optional installations may fail without preventing bootstrap and future pulls.
	restoreErr error
	// haltErr means authentication or bookkeeping failed and the cursor must stay put.
	// The batch stops so the pull cursor and restore bootstrap stay retryable.
	haltErr error
}

// Err returns the last per-record apply error for callers that still need aggregate failure semantics.
func (r cloudSyncApplyRecordsResult) Err() error {
	return r.err
}

func (r *cloudSyncApplyRecordsResult) addSucceeded(record CloudSyncRecord) {
	r.Succeeded++
	r.Details = append(r.Details, cloudSyncHistoryDetailFromRecord(record, CloudSyncHistoryStatusSucceeded, ""))
}

func (r *cloudSyncApplyRecordsResult) addFailed(record CloudSyncRecord, err error, blocksRestore bool) {
	r.Failed++
	r.err = err
	if blocksRestore {
		r.restoreErr = err
	}
	r.Details = append(r.Details, cloudSyncHistoryDetailFromRecord(record, CloudSyncHistoryStatusFailed, userFacingCloudSyncError(err)))
}

// applyUnderSyncMutation compares, applies, and retires conflicting oplogs while holding
// the sync lock. A local write either happens before the comparison or after cleanup.
func (m *CloudSyncManager) applyUnderSyncMutation(ctx context.Context, apply func() error, record CloudSyncRecord, raw string, restore bool) (skipped bool, localTs int64, applyErr error, noteErr error) {
	var notify func()
	_ = WithLocalSyncMutation(func() error {
		if !m.shouldApplyHotkeyRecord(record) {
			applyErr = errSkippedHotkeyPolicy
			return nil
		}
		if !restore {
			var older bool
			older, localTs = remoteChangeIsOlder(record)
			if older {
				skipped = true
				return nil
			}
		}
		preexisting, err := loadPreApplyOplogs(record, restore)
		if err != nil {
			noteErr = err
			return nil
		}
		if m.conflictPreserver != nil {
			if conflict, found := findConflict(record, raw, preexisting); found {
				notify, noteErr = m.conflictPreserver.PreserveConflict(ctx, conflict)
				if noteErr != nil {
					return nil
				}
			}
		}
		applyErr = apply()
		if applyErr != nil && !errors.Is(applyErr, ErrSyncedHotkeyUnavailable) {
			return nil
		}
		noteErr = noteRemoteChangeForApply(record, restore, preexisting)
		return nil
	})
	if notify != nil {
		notify()
	}
	return skipped, localTs, applyErr, noteErr
}

// applyInstallRecord keeps plugin and theme downloads outside the sync lock.
// User installs hold installMu and then take the sync lock to write the oplog.
// Holding the sync lock across InstallLocal waits on installMu in the opposite
// order and also blocks unrelated setting writes for the whole download.
// Oplogs created during the download stay queued: cleanup only retires the
// snapshot taken before install.
func (m *CloudSyncManager) applyInstallRecord(apply func() error, record CloudSyncRecord, restore bool) (skipped bool, localTs int64, applyErr error, noteErr error) {
	var preexisting []preApplyOplog
	_ = WithLocalSyncMutation(func() error {
		if !restore {
			var older bool
			older, localTs = remoteChangeIsOlder(record)
			if older {
				skipped = true
				return nil
			}
		}
		var err error
		preexisting, err = loadPreApplyOplogs(record, restore)
		if err != nil {
			noteErr = err
		}
		return nil
	})
	if skipped || noteErr != nil {
		return skipped, localTs, nil, noteErr
	}
	applyErr = apply()
	if applyErr != nil {
		return skipped, localTs, applyErr, nil
	}
	_ = WithLocalSyncMutation(func() error {
		noteErr = noteRemoteChangeForApply(record, restore, preexisting)
		return nil
	})
	return skipped, localTs, nil, noteErr
}

// deliverDeferredPluginSettingNotification runs a plugin callback after the sync lock is free.
func (m *CloudSyncManager) deliverDeferredPluginSettingNotification(ctx context.Context, pluginID string, key string, value string) {
	notifier, ok := m.applier.(DeferredPluginSettingNotifier)
	if !ok {
		return
	}
	notifier.DeliverDeferredPluginSettingNotification(ctx, pluginID, key, value)
}

// finishRemoteApply runs one record through compare, apply, and oplog cleanup.
// applied is false when the remote change lost last-write-wins or the value itself failed.
// lockAroundApply is false for install records so the download does not hold the sync lock.
func (m *CloudSyncManager) finishRemoteApply(ctx context.Context, result *cloudSyncApplyRecordsResult, record CloudSyncRecord, raw string, restore bool, blocksRestore bool, lockAroundApply bool, apply func() error) (halt bool, applied bool) {
	var skipped bool
	var localTs int64
	var applyErr error
	var noteErr error
	if lockAroundApply {
		skipped, localTs, applyErr, noteErr = m.applyUnderSyncMutation(ctx, apply, record, raw, restore)
	} else {
		skipped, localTs, applyErr, noteErr = m.applyInstallRecord(apply, record, restore)
	}
	if skipped {
		logSkippedOlderRemoteChange(ctx, record, localTs)
		result.addSucceeded(record)
		return false, false
	}
	if noteErr != nil {
		result.addFailed(record, noteErr, true)
		result.haltErr = noteErr
		return true, false
	}
	if applyErr != nil {
		if errors.Is(applyErr, errSkippedHotkeyPolicy) {
			return false, false
		}
		if errors.Is(applyErr, ErrSkippedUnsupportedOS) {
			result.Details = append(result.Details, cloudSyncHistoryDetailFromRecord(record, CloudSyncHistoryStatusSkippedUnsupportedOS, ""))
			return false, false
		}
		if errors.Is(applyErr, ErrSyncedHotkeyUnavailable) {
			result.Succeeded++
			result.Details = append(result.Details, cloudSyncHistoryDetailFromRecord(record, CloudSyncHistoryStatusHotkeyUnavailable, ""))
			return false, true
		}
		retryReason := CloudSyncRetryReasonTransient
		if errors.Is(applyErr, ErrPluginNotReady) {
			blocksRestore = false
			retryReason = CloudSyncRetryReasonPluginNotReady
			result.Parked++
		}
		result.retries = append(result.retries, cloudSyncRetryItem{Record: record, Reason: retryReason})
		result.addFailed(record, applyErr, blocksRestore)
		return false, false
	}
	result.addSucceeded(record)
	return false, true
}

// applyRecordsWithDetails keeps applying independent remote records after one item fails.
// restore adopts the cloud snapshot instead of protecting newer unpushed local changes.
func (m *CloudSyncManager) applyRecordsWithDetails(ctx context.Context, records []CloudSyncRecord, progress *cloudSyncApplyProgress, restore bool) cloudSyncApplyRecordsResult {
	started := time.Now()
	defer func() {
		util.GetLogger().Debug(ctx, fmt.Sprintf("cloud_sync_timing stage=apply_records count=%d restore=%t costMs=%d", len(records), restore, time.Since(started).Milliseconds()))
	}()
	disabled := m.disabledPluginSet(ctx)
	appliedWoxSetting := false
	appliedPluginSetting := false
	appliedInstalledPlugin := false
	appliedInstalledTheme := false
	themeSettingChanged := false
	var installedPluginIDs []string
	result := cloudSyncApplyRecordsResult{}
	format, err := m.formatForBatch(ctx)
	if err != nil {
		result.err = err
		result.restoreErr = err
		result.haltErr = err
		return result
	}
records:
	for index, record := range orderHotkeyPolicy(records) {
		if progress != nil {
			// Include the current item in the count so long installs still show movement.
			m.setProgressFromRecord(progress.Operation, record, progress.Base+index+1, progress.Total)
		}
		if _, blocked := disabled[syncExclusionPluginID(record.EntityType, record.PluginID, record.Key)]; blocked {
			continue
		}
		if !isSyncRecordForCurrentPlatform(record) || !m.shouldApplyHotkeyRecord(record) {
			continue
		}

		rawValue, err := m.openRecord(ctx, format, record)
		if err != nil {
			result.addFailed(record, err, true)
			result.haltErr = err
			break records
		}

		// Explicit restore may replace local edits, but must never roll back an authenticated remote baseline.
		if format == RecordAuthenticated {
			var seen int64
			err := database.GetDB().WithContext(ctx).Model(&database.CloudSyncRecordVersion{}).
				Where("entity_type = ? AND entity_id = ? AND key = ? AND client_ts >= ?", record.EntityType, syncRecordEntityID(record), record.Key, record.ClientTs).Count(&seen).Error
			if err != nil {
				result.addFailed(record, err, true)
				result.haltErr = err
				break records
			}
			if seen > 0 {
				result.addSucceeded(record)
				continue
			}
		}

		// Incremental sync protects a newer unpushed local change. Restore replaces
		// local state, including newer oplogs written before sync was enabled.
		// Both decisions run inside finishRemoteApply with the apply and cleanup.
		switch record.EntityType {
		case EntityWoxSetting:
			willChangeCurrentTheme := themeSettingWillChange(record, rawValue)
			halt, applied := m.finishRemoteApply(ctx, &result, record, rawValue, restore, true, true, func() error {
				return m.applier.ApplyWoxSetting(ctx, record.Key, record.Op, rawValue)
			})
			if halt {
				break records
			}
			if !applied {
				continue
			}
			if pluginID := PluginProcessSettingID(record.Key); pluginID != "" {
				if notifier, ok := m.applier.(SyncedPluginProcessNotifier); ok {
					notifier.RefreshSyncedPluginProcess(ctx, pluginID)
				}
				appliedPluginSetting = true
			} else {
				if notifier, ok := m.applier.(SyncedWoxSettingNotifier); ok {
					notifier.NotifySyncedWoxSetting(record.Key)
				}
				appliedWoxSetting = true
				themeSettingChanged = themeSettingChanged || willChangeCurrentTheme
			}
		case EntityPluginSetting:
			halt, applied := m.finishRemoteApply(ctx, &result, record, rawValue, restore, true, true, func() error {
				return m.applier.ApplyPluginSetting(ctx, record.PluginID, record.Key, record.Op, rawValue)
			})
			if halt {
				break records
			}
			if !applied {
				continue
			}
			clearRetriesForAppliedRecord(ctx, record)
			appliedPluginSetting = true
			// The callback can await a setting write on another goroutine. That
			// write needs the sync lock, so it must run only after this record's
			// apply and bookkeeping have released it.
			notifyValue := rawValue
			if record.Op == OpDelete {
				notifyValue = ""
			}
			m.deliverDeferredPluginSettingNotification(ctx, record.PluginID, record.Key, notifyValue)
		case EntityInstalledPlugin:
			halt, applied := m.finishRemoteApply(ctx, &result, record, rawValue, restore, record.Op != OpUpsert, false, func() error {
				return m.applier.ApplyInstalledPlugin(ctx, record.Key, record.Op, rawValue)
			})
			if halt {
				break records
			}
			if !applied {
				continue
			}
			appliedInstalledPlugin = true
			if record.Op == OpUpsert {
				// Re-arm parked rows immediately on install so even if a later record halts this page,
				// the next normal Pull/retryPending will still replay them.
				if rearmErr := rearmPluginRetries(ctx, record.Key); rearmErr != nil {
					util.GetLogger().Warn(ctx, fmt.Sprintf("failed to rearm parked settings after auto-install for plugin %s: %s", record.Key, rearmErr.Error()))
				}
				installedPluginIDs = append(installedPluginIDs, record.Key)
			}
		case EntityInstalledTheme:
			halt, applied := m.finishRemoteApply(ctx, &result, record, rawValue, restore, record.Op != OpUpsert, false, func() error {
				return m.applier.ApplyInstalledTheme(ctx, record.Key, record.Op, rawValue)
			})
			if halt {
				break records
			}
			if !applied {
				continue
			}
			appliedInstalledTheme = true
		default:
			util.GetLogger().Warn(ctx, "unknown cloud sync entity type")
			result.addSucceeded(record)
		}
	}

	if result.haltErr == nil && len(installedPluginIDs) > 0 {
		// Replay parked settings for plugins auto-installed by cloud sync while already holding pullMu.
		seen := make(map[string]struct{}, len(installedPluginIDs))
		for _, pluginID := range installedPluginIDs {
			normalized := strings.ToLower(strings.TrimSpace(pluginID))
			if normalized == "" {
				continue
			}
			if _, ok := seen[normalized]; ok {
				continue
			}
			seen[normalized] = struct{}{}
			replayed, replayErr := m.retryPendingForPlugin(ctx, normalized)
			if replayErr != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("failed to replay parked settings after auto-install for plugin %s: %s", normalized, replayErr.Error()))
			}
			if replayed > 0 {
				appliedPluginSetting = true
			}
		}
	}

	m.reloadAppliedSettings(ctx, appliedWoxSetting, appliedPluginSetting, appliedInstalledPlugin, appliedInstalledTheme, themeSettingChanged)
	return result
}

// cloudSyncHistoryDetailFromRecord converts an apply attempt into persisted history detail.
func cloudSyncHistoryDetailFromRecord(record CloudSyncRecord, status string, errorMessage string) CloudSyncHistoryRecordDetail {
	encoded, _ := json.Marshal(record) // Wire record fields cannot fail JSON encoding.
	return CloudSyncHistoryRecordDetail{
		EntityType: record.EntityType,
		PluginID:   record.PluginID,
		Key:        record.Key,
		Op:         record.Op,
		Status:     status,
		Error:      errorMessage,
		SizeBytes:  len(encoded),
	}
}

func isSyncRecordForCurrentPlatform(record CloudSyncRecord) bool {
	switch record.EntityType {
	case EntityWoxSetting, EntityPluginSetting:
		platform, ok := splitSyncPlatformKey(record.Key)
		return !ok || platform == util.GetCurrentPlatform()
	default:
		return true
	}
}

func splitSyncPlatformKey(key string) (string, bool) {
	index := strings.LastIndex(key, "@")
	if index <= 0 || index == len(key)-1 {
		return "", false
	}

	platform := strings.ToLower(strings.TrimSpace(key[index+1:]))
	if !util.IsSupportedPlatform(platform) {
		return "", false
	}
	return platform, true
}

func themeSettingWillChange(record CloudSyncRecord, rawValue string) bool {
	if record.EntityType != EntityWoxSetting || record.Key != "ThemeId" {
		return false
	}

	db := database.GetDB()
	if db == nil {
		return true
	}

	var stored database.WoxSetting
	err := db.Where("key = ?", record.Key).First(&stored).Error
	switch record.Op {
	case OpUpsert:
		return err != nil || stored.Value != rawValue
	case OpDelete:
		return err == nil
	default:
		return false
	}
}

// reloadAppliedSettings refreshes UI caches once per applied remote batch
// instead of once per individual record.
func (m *CloudSyncManager) reloadAppliedSettings(ctx context.Context, reloadWoxSettings bool, reloadPluginSettings bool, reloadInstalledPlugins bool, reloadInstalledThemes bool, applyCurrentTheme bool) {
	if m.settingReloader == nil {
		return
	}
	if reloadWoxSettings {
		m.settingReloader.ReloadSetting(ctx)
	}
	if reloadPluginSettings || reloadInstalledPlugins {
		m.settingReloader.ReloadSettingPlugins(ctx)
	}
	if reloadInstalledThemes {
		m.settingReloader.ReloadSettingThemes(ctx)
	}
	if applyCurrentTheme {
		if themeApplier, ok := m.settingReloader.(CloudSyncCurrentThemeApplier); ok {
			themeApplier.ApplyCurrentTheme(ctx)
		}
	}
}

func (m *CloudSyncManager) buildPushBatch(ctx context.Context, oplogs []database.Oplog) ([]CloudSyncChange, []uint, error) {
	started := time.Now()
	defer func() {
		util.GetLogger().Debug(ctx, fmt.Sprintf("cloud_sync_timing stage=build_push_batch candidates=%d costMs=%d", len(oplogs), time.Since(started).Milliseconds()))
	}()
	var changes []CloudSyncChange
	var oplogIds []uint
	var totalBytes int

	format, err := m.formatForBatch(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, oplog := range oplogs {
		change, err := m.oplogToChange(ctx, oplog, format)
		if err != nil {
			return nil, nil, err
		}

		encoded, err := json.Marshal(change)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to encode change: %w", err)
		}

		if len(changes) > 0 && totalBytes+len(encoded) > m.config.MaxBatchBytes {
			break
		}

		changes = append(changes, change)
		oplogIds = append(oplogIds, oplog.ID)
		totalBytes += len(encoded)

		if len(changes) >= m.config.MaxBatchCount {
			break
		}
	}

	return changes, oplogIds, nil
}

// resolvePushResults maps server per-change results back to local oplog IDs and advances local failure counters.
func (m *CloudSyncManager) resolvePushResults(resp *CloudSyncPushResponse, changes []CloudSyncChange, oplogIds []uint, oplogs []database.Oplog) ([]uint, []CloudSyncOplogPushFailure, error) {
	if resp == nil {
		return nil, nil, errors.New("cloud sync push response is empty")
	}
	if len(resp.Applied) == 0 && len(changes) > 0 {
		return nil, nil, errors.New("cloud sync push response has no per-change results")
	}

	oplogByID := map[uint]database.Oplog{}
	for _, oplog := range oplogs {
		oplogByID[oplog.ID] = oplog
	}
	changeIDToOplogID := map[string]uint{}
	for i, change := range changes {
		if i >= len(oplogIds) {
			return nil, nil, errors.New("cloud sync push batch result mapping is invalid")
		}
		changeIDToOplogID[change.ChangeID] = oplogIds[i]
	}

	seen := map[string]struct{}{}
	var synced []uint
	var failures []CloudSyncOplogPushFailure
	for _, result := range resp.Applied {
		oplogID, ok := changeIDToOplogID[result.ChangeID]
		if !ok {
			return nil, nil, fmt.Errorf("cloud sync push response referenced unknown change %s", result.ChangeID)
		}
		seen[result.ChangeID] = struct{}{}
		switch result.Status {
		case "ok":
			synced = append(synced, oplogID)
		case "rejected":
			oplog, ok := oplogByID[oplogID]
			if !ok {
				return nil, nil, fmt.Errorf("cloud sync push response referenced unknown oplog %d", oplogID)
			}
			failedCount := oplog.CloudSyncPushFailedCount + 1
			failures = append(failures, CloudSyncOplogPushFailure{
				ID:          oplogID,
				FailedCount: failedCount,
				LastError:   cloudSyncAppliedChangeError(result),
				Discarded:   failedCount >= cloudSyncMaxOplogPushFailures,
			})
		default:
			return nil, nil, fmt.Errorf("cloud sync push response has unsupported change status %q", result.Status)
		}
	}
	for _, change := range changes {
		if _, ok := seen[change.ChangeID]; !ok {
			return nil, nil, fmt.Errorf("cloud sync push response missing result for change %s", change.ChangeID)
		}
	}
	return synced, failures, nil
}

// cloudSyncAppliedChangeError uses the server-localized message for user-facing diagnostics.
func cloudSyncAppliedChangeError(result CloudSyncAppliedChange) string {
	if result.Message != "" {
		return result.Message
	}
	if result.Code != "" {
		return result.Code
	}
	return "cloud sync change rejected"
}

// cloudSyncChangesForIDs preserves batch order when recording counts and history for successful rows only.
func cloudSyncChangesForIDs(changes []CloudSyncChange, oplogIds []uint, selectedIds []uint) []CloudSyncChange {
	if len(selectedIds) == 0 {
		return nil
	}
	selected := make([]CloudSyncChange, 0, len(selectedIds))
	for i, oplogID := range oplogIds {
		if i < len(changes) && slices.Contains(selectedIds, oplogID) {
			selected = append(selected, changes[i])
		}
	}
	return selected
}

// cloudSyncPushHistoryDetails records per-item outcomes in original batch order for the detail view.
func cloudSyncPushHistoryDetails(changes []CloudSyncChange, oplogIds []uint, syncedIds []uint, failures []CloudSyncOplogPushFailure) []CloudSyncHistoryRecordDetail {
	failureByID := map[uint]CloudSyncOplogPushFailure{}
	for _, failure := range failures {
		failureByID[failure.ID] = failure
	}

	details := make([]CloudSyncHistoryRecordDetail, 0, len(syncedIds)+len(failures))
	for i, oplogID := range oplogIds {
		if i >= len(changes) {
			continue
		}
		status := ""
		errorMessage := ""
		if slices.Contains(syncedIds, oplogID) {
			status = CloudSyncHistoryStatusSucceeded
		}
		if failure, ok := failureByID[oplogID]; ok {
			status = CloudSyncHistoryStatusFailed
			errorMessage = failure.LastError
		}
		if status == "" {
			continue
		}
		encoded, _ := json.Marshal(changes[i]) // Wire change fields cannot fail JSON encoding.
		details = append(details, CloudSyncHistoryRecordDetail{
			EntityType: changes[i].EntityType,
			PluginID:   changes[i].PluginID,
			Key:        changes[i].Key,
			Op:         changes[i].Op,
			Status:     status,
			Error:      errorMessage,
			SizeBytes:  len(encoded),
		})
	}
	return details
}

func countDiscardedOplogPushFailures(failures []CloudSyncOplogPushFailure) int {
	count := 0
	for _, failure := range failures {
		if failure.Discarded {
			count++
		}
	}
	return count
}

// lastCloudSyncOplogPushFailureError returns the most recent rejection reason for operation history.
func lastCloudSyncOplogPushFailureError(failures []CloudSyncOplogPushFailure) string {
	for i := len(failures) - 1; i >= 0; i-- {
		if failures[i].LastError != "" {
			return failures[i].LastError
		}
	}
	return "cloud sync change rejected"
}

func (m *CloudSyncManager) oplogToChange(ctx context.Context, oplog database.Oplog, format RecordFormat) (CloudSyncChange, error) {
	pluginId := ""
	if oplog.EntityType == EntityPluginSetting {
		pluginId = oplog.EntityID
	}

	var encrypted *CloudSyncEncryptedValue
	if format == RecordAuthenticated && oplog.Timestamp <= 0 {
		return CloudSyncChange{}, fmt.Errorf("missing client timestamp")
	}
	if oplog.Operation == OpUpsert || format == RecordAuthenticated {
		aad := recordAAD(format, oplog.EntityType, pluginId, oplog.Key, oplog.Operation, oplog.Timestamp)
		payload := oplog.Value
		if oplog.Operation == OpDelete {
			payload = ""
		}
		value, err := m.crypto.Encrypt(ctx, payload, aad)
		if err != nil {
			return CloudSyncChange{}, err
		}
		encrypted = value
	}

	return CloudSyncChange{
		RecordFormat: format,
		ChangeID:     uuid.NewString(),
		EntityType:   oplog.EntityType,
		PluginID:     pluginId,
		Key:          oplog.Key,
		Op:           oplog.Operation,
		ClientTs:     oplog.Timestamp,
		Value:        encrypted,
	}, nil
}

func (m *CloudSyncManager) filterOplogsByDisabledPlugins(ctx context.Context, oplogs []database.Oplog) ([]database.Oplog, []uint) {
	disabled := m.disabledPluginSet(ctx)
	if len(disabled) == 0 {
		return oplogs, nil
	}

	eligible := make([]database.Oplog, 0, len(oplogs))
	var dropped []uint
	for _, oplog := range oplogs {
		if _, blocked := disabled[syncExclusionPluginID(oplog.EntityType, oplog.EntityID, oplog.Key)]; blocked {
			dropped = append(dropped, oplog.ID)
			continue
		}
		eligible = append(eligible, oplog)
	}

	return eligible, dropped
}

// syncExclusionPluginID includes Core-owned process settings in per-plugin Cloud Sync exclusions.
func syncExclusionPluginID(entityType string, pluginID string, key string) string {
	switch entityType {
	case EntityWoxSetting:
		return strings.ToLower(PluginProcessSettingID(key))
	case EntityInstalledPlugin, EntityPluginSetting:
		if pluginID == "" {
			pluginID = key
		}
		return strings.ToLower(pluginID)
	default:
		return ""
	}
}

func (m *CloudSyncManager) disabledPluginSet(ctx context.Context) map[string]struct{} {
	if m.exclusions == nil {
		return nil
	}

	disabledList := m.exclusions.DisabledPluginIDs(ctx)
	if len(disabledList) == 0 {
		return nil
	}

	disabled := make(map[string]struct{}, len(disabledList))
	for _, pluginId := range disabledList {
		if pluginId == "" {
			continue
		}
		disabled[strings.ToLower(pluginId)] = struct{}{}
	}

	return disabled
}

func (m *CloudSyncManager) countPendingOplogs(ctx context.Context) int {
	counter, ok := m.oplogStore.(CloudSyncPendingCounter)
	if !ok {
		return 0
	}

	total, err := counter.CountPending(ctx)
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to count pending cloud sync oplogs: %s", diagnostic.ErrorKind(err)))
		return 0
	}
	return total
}

func (m *CloudSyncManager) setProgress(progress CloudSyncProgress) {
	progress.Active = true
	m.progressMu.Lock()
	m.progress = progress
	m.progressMu.Unlock()
	m.notifyProgressChanged(progress)
}

func (m *CloudSyncManager) clearProgress(operation string) {
	m.progressMu.Lock()
	if operation == "" || m.progress.Operation == operation {
		m.progress = CloudSyncProgress{}
		m.progressMu.Unlock()
		m.notifyProgressChanged(CloudSyncProgress{})
		return
	}
	m.progressMu.Unlock()
}

func (m *CloudSyncManager) setProgressFromOplog(operation string, oplog database.Oplog, current int, total int) {
	pluginId := ""
	if oplog.EntityType == EntityPluginSetting || oplog.EntityType == EntityInstalledPlugin {
		pluginId = oplog.EntityID
	}
	m.setProgress(CloudSyncProgress{
		Operation:  operation,
		EntityType: oplog.EntityType,
		PluginID:   pluginId,
		Key:        oplog.Key,
		Current:    current,
		Total:      total,
	})
}

func (m *CloudSyncManager) setProgressFromRecord(operation string, record CloudSyncRecord, current int, total int) {
	pluginID := record.PluginID
	if pluginID == "" && record.EntityType == EntityInstalledPlugin {
		pluginID = record.Key
	}
	m.setProgress(CloudSyncProgress{
		Operation:  operation,
		EntityType: record.EntityType,
		PluginID:   pluginID,
		Key:        record.Key,
		Current:    current,
		Total:      total,
	})
}

func (m *CloudSyncManager) notifyProgressChanged(progress CloudSyncProgress) {
	if m.progressNotifier == nil {
		return
	}

	util.Go(context.Background(), "cloud sync progress changed", func() {
		m.progressNotifier.CloudSyncProgressChanged(context.Background(), progress)
	})
}

func (m *CloudSyncManager) ensureConfigured() error {
	if m.client == nil {
		return fmt.Errorf("cloud sync client not configured")
	}
	if m.crypto == nil {
		return fmt.Errorf("cloud sync crypto not configured")
	}
	if m.deviceProvider == nil {
		return fmt.Errorf("cloud sync device provider not configured")
	}
	if m.oplogStore == nil {
		return fmt.Errorf("cloud sync oplog store not configured")
	}
	return nil
}

func (m *CloudSyncManager) isBackoffActive(ctx context.Context) bool {
	state, err := LoadCloudSyncState(ctx)
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to load cloud sync state: %s", diagnostic.ErrorKind(err)))
		return false
	}

	now := util.GetSystemTimestamp()
	return state.BackoffUntil > now
}

func (m *CloudSyncManager) recordFailure(ctx context.Context, err error) {
	if network.IsOffline() {
		return
	}
	if err == nil {
		return
	}

	var apiErr *CloudSyncRequestError
	keyChanged := errors.As(err, &apiErr) && apiErr.Code == "sync_key_changed"
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		if keyChanged {
			state.Bootstrapped = false
		}
		state.LastError = userFacingCloudSyncError(err)
		if keyChanged || isCloudSyncDeviceRevokedError(err) {
			state.RetryCount = 0
			state.BackoffUntil = 0
			return
		}
		state.RetryCount++
		state.BackoffUntil = util.GetSystemTimestamp() + m.nextBackoffMs(state.RetryCount)
	})

	if keyChanged || isCloudSyncDeviceRevokedError(err) {
		m.Stop(ctx)
	}
}

func isCloudSyncDeviceRevokedError(err error) bool {
	var requestErr *CloudSyncRequestError
	return errors.As(err, &requestErr) && requestErr.Code == "device_revoked"
}

// userFacingCloudSyncError keeps server-localized messages visible without leaking local wrapper text or protocol codes.
func userFacingCloudSyncError(err error) string {
	var requestErr *CloudSyncRequestError
	if errors.As(err, &requestErr) && strings.TrimSpace(requestErr.Message) != "" {
		return requestErr.Message
	}
	return err.Error()
}

// recordOperationHistory keeps user-visible sync history separate from sync cursor/state semantics.
func (m *CloudSyncManager) recordOperationHistory(ctx context.Context, operation string, reason string, startedAt int64, itemCount int, entityCounts map[string]int, keys []CloudSyncRecordKey, details []CloudSyncHistoryRecordDetail, status string, err error) {
	if m.historyStore == nil {
		return
	}
	if status == "" {
		status = CloudSyncHistoryStatusSucceeded
	}
	if status == CloudSyncHistoryStatusSucceeded && itemCount == 0 {
		return
	}
	if status != CloudSyncHistoryStatusSucceeded && status != CloudSyncHistoryStatusPartialSucceeded && status != CloudSyncHistoryStatusFailed {
		return
	}

	finishedAt := util.GetSystemTimestamp()
	util.GetLogger().Debug(ctx, fmt.Sprintf("cloud_sync_timing stage=operation operation=%s reason=%s count=%d status=%s costMs=%d", operation, reason, itemCount, status, finishedAt-startedAt))
	record := CloudSyncHistoryRecord{
		Operation:    operation,
		Reason:       reason,
		Status:       status,
		StartedAt:    startedAt,
		FinishedAt:   finishedAt,
		DurationMs:   finishedAt - startedAt,
		ItemCount:    itemCount,
		EntityCounts: copyCloudSyncEntityCounts(entityCounts),
		Keys:         append([]CloudSyncRecordKey(nil), keys...),
		Details:      append([]CloudSyncHistoryRecordDetail(nil), details...),
	}
	if err != nil {
		record.Error = userFacingCloudSyncError(err)
	}

	if recordErr := m.historyStore.Record(ctx, record); recordErr != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to record cloud sync history: %s", diagnostic.ErrorKind(recordErr)))
	}
}

func (m *CloudSyncManager) recordPushSuccess(ctx context.Context, resp *CloudSyncPushResponse) {
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.LastError = ""
		state.RetryCount = 0
		state.BackoffUntil = 0
		state.LastPushTs = util.GetSystemTimestamp()
		if resp != nil {
			if resp.ServerTs > 0 {
				state.LastPushTs = resp.ServerTs
			}
		}
		// Push revisions are not pull acknowledgements; pull advances the cursor after applying remote records.
	})
}

func (m *CloudSyncManager) nextBackoffMs(retryCount int) int64 {
	if retryCount < 1 {
		retryCount = 1
	}

	base := int64(1000)
	max := int64(120000)
	exp := int64(1) << minInt(retryCount-1, 7)
	delay := base * exp
	if delay > max {
		delay = max
	}

	jitterRange := delay / 4
	if jitterRange <= 0 {
		return delay
	}

	return delay + m.randInt63n(jitterRange+1)
}

func (m *CloudSyncManager) randInt63n(n int64) int64 {
	m.randMu.Lock()
	defer m.randMu.Unlock()
	if m.rand == nil {
		m.rand = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	return m.rand.Int63n(n)
}

func buildCloudSyncAAD(entityType string, pluginId string, key string, op string) string {
	return fmt.Sprintf("%s:%s:%s:%s", entityType, pluginId, key, op)
}

func addCloudSyncChangeEntityCounts(counts map[string]int, changes []CloudSyncChange) {
	for _, change := range changes {
		if change.EntityType != "" {
			counts[change.EntityType]++
		}
	}
}

func addCloudSyncRecordEntityCounts(counts map[string]int, records []CloudSyncRecord) {
	for _, record := range records {
		if record.EntityType != "" {
			counts[record.EntityType]++
		}
	}
}

func cloudSyncChangeRecordKeys(changes []CloudSyncChange) []CloudSyncRecordKey {
	keys := make([]CloudSyncRecordKey, 0, len(changes))
	for _, change := range changes {
		keys = append(keys, CloudSyncRecordKey{
			EntityType: change.EntityType,
			PluginID:   change.PluginID,
			Key:        change.Key,
			Op:         change.Op,
		})
	}
	return keys
}

func cloudSyncRecordKeys(records []CloudSyncRecord) []CloudSyncRecordKey {
	keys := make([]CloudSyncRecordKey, 0, len(records))
	for _, record := range records {
		keys = append(keys, CloudSyncRecordKey{
			EntityType: record.EntityType,
			PluginID:   record.PluginID,
			Key:        record.Key,
			Op:         record.Op,
		})
	}
	return keys
}

func copyCloudSyncEntityCounts(counts map[string]int) map[string]int {
	copied := map[string]int{}
	for entityType, count := range counts {
		if entityType != "" && count > 0 {
			copied[entityType] = count
		}
	}
	return copied
}

func normalizeCloudSyncConfig(config CloudSyncConfig) CloudSyncConfig {
	normalized := config
	defaults := DefaultCloudSyncConfig()

	if normalized.MaxBatchCount <= 0 {
		normalized.MaxBatchCount = defaults.MaxBatchCount
	}
	if normalized.MaxBatchBytes <= 0 {
		normalized.MaxBatchBytes = defaults.MaxBatchBytes
	}
	if normalized.PullLimit <= 0 {
		normalized.PullLimit = defaults.PullLimit
	}
	if normalized.SyncInterval <= 0 {
		normalized.SyncInterval = defaults.SyncInterval
	}

	return normalized
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

// formatForBatch avoids a keyring lookup per record when checking the pinned protocol.
func (m *CloudSyncManager) formatForBatch(ctx context.Context) (RecordFormat, error) {
	if m.recordFormat == nil {
		return RecordLegacy, nil
	}
	return m.recordFormat(ctx)
}

// recordAAD preserves legacy bytes and uses unambiguous field boundaries for authenticated records.
func recordAAD(format RecordFormat, entity, pluginID, key, op string, ts int64) string {
	if format == RecordLegacy {
		return buildCloudSyncAAD(entity, pluginID, key, op)
	}
	encoded, _ := json.Marshal([]any{"wox.sync.v2", entity, pluginID, key, op, ts})
	return string(encoded)
}

// openRecord never falls back to legacy verification after authentication fails.
func (m *CloudSyncManager) openRecord(ctx context.Context, format RecordFormat, r CloudSyncRecord) (string, error) {
	if r.Op != OpUpsert && r.Op != OpDelete {
		return "", fmt.Errorf("invalid cloud sync operation")
	}
	if format == RecordLegacy && r.Op == OpDelete {
		return "", nil
	}
	if r.Value == nil {
		return "", fmt.Errorf("missing encrypted value for %s", r.Op)
	}
	if format == RecordAuthenticated && r.ClientTs <= 0 {
		return "", fmt.Errorf("missing client timestamp")
	}
	raw, err := m.crypto.Decrypt(ctx, *r.Value, recordAAD(format, r.EntityType, r.PluginID, r.Key, r.Op, r.ClientTs))
	if err != nil {
		return "", err
	}
	if r.Op == OpDelete && raw != "" {
		return "", fmt.Errorf("unexpected deletion payload")
	}
	return raw, nil
}

// SyncInstalledPlugin replays parked local retries for pluginID and falls back to
// a targeted cloud plugin snapshot so manually installed plugins receive their settings immediately.
func (m *CloudSyncManager) SyncInstalledPlugin(ctx context.Context, pluginID string) (int, error) {
	pluginID = strings.TrimSpace(pluginID)
	if m == nil || pluginID == "" || m.ensureConfigured() != nil || m.applier == nil {
		return 0, nil
	}
	if m.localKeyStatus != nil && !m.localKeyStatus(ctx).Available {
		return 0, nil
	}
	state, err := LoadCloudSyncState(ctx)
	if err != nil || !state.Bootstrapped {
		return 0, nil
	}
	if _, blocked := m.disabledPluginSet(ctx)[strings.ToLower(pluginID)]; blocked {
		return 0, nil
	}

	opCtx, stopOp := m.trackOperation(ctx)
	defer stopOp()

	// Re-arm parked retries before acquiring pullMu so even if ctx expires waiting on pullMu,
	// the active/next Pull's retryPending pass will pick up the newly installed plugin's settings.
	if rearmErr := rearmPluginRetries(ctx, pluginID); rearmErr != nil {
		util.GetLogger().Warn(opCtx, fmt.Sprintf("failed to rearm parked settings for installed plugin %s: %s", pluginID, rearmErr.Error()))
	}

	snapshotClient, supportsPluginSnapshot := m.client.(CloudSyncPluginSnapshotClient)
	canFetchCloud := supportsPluginSnapshot && !network.IsOffline() && !m.isBackoffActive(context.WithoutCancel(ctx))

	lockTimeout := 5 * time.Second
	if deadline, ok := opCtx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < lockTimeout {
			if remaining < 0 {
				lockTimeout = 0
			} else {
				lockTimeout = remaining
			}
		}
	}
	if !tryLockUntil(opCtx, &m.pullMu, lockTimeout) {
		// Avoid blocking manual/store install behind a long background pull; finish replay/snapshot asynchronously.
		bgCtx := context.WithoutCancel(ctx)
		util.Go(bgCtx, "cloud sync installed plugin fallback", func() {
			fallbackCtx, cancel := context.WithTimeout(bgCtx, 15*time.Second)
			defer cancel()
			fallbackOpCtx, stopFallback := m.trackOperation(fallbackCtx)
			defer stopFallback()
			if !tryLockUntil(fallbackOpCtx, &m.pullMu, 15*time.Second) {
				return
			}
			replayed, err := m.retryPendingForPlugin(fallbackOpCtx, pluginID)
			applied := replayed
			if err == nil && replayed == 0 && canFetchCloud {
				var pulled int
				pulled, err = m.pullPluginSnapshotLocked(fallbackOpCtx, snapshotClient, pluginID)
				applied += pulled
			}
			m.pullMu.Unlock()
			if err == nil && applied > 0 {
				m.reloadAppliedSettings(fallbackOpCtx, false, true, false, false, false)
			}
		})
		if err := opCtx.Err(); err != nil {
			return 0, err
		}
		return 0, context.DeadlineExceeded
	}
	replayed, replayErr := m.retryPendingForPlugin(opCtx, pluginID)
	if replayErr != nil {
		m.pullMu.Unlock()
		return replayed, replayErr
	}

	totalApplied := replayed
	if canFetchCloud && replayed == 0 {
		pulled, pullErr := m.pullPluginSnapshotLocked(opCtx, snapshotClient, pluginID)
		m.pullMu.Unlock()
		if pullErr != nil {
			if totalApplied > 0 {
				m.reloadAppliedSettings(opCtx, false, true, false, false, false)
			}
			return totalApplied, pullErr
		}
		totalApplied += pulled
		if totalApplied > 0 {
			m.reloadAppliedSettings(opCtx, false, true, false, false, false)
		}
		return totalApplied, nil
	}
	m.pullMu.Unlock()

	if totalApplied > 0 {
		m.reloadAppliedSettings(opCtx, false, true, false, false, false)
	}
	if canFetchCloud && replayed > 0 {
		// Local parked retries already populated settings immediately; refresh newer cloud updates in the background.
		bgCtx := context.WithoutCancel(ctx)
		util.Go(bgCtx, "cloud sync plugin snapshot refresh", func() {
			refreshCtx, cancel := context.WithTimeout(bgCtx, 10*time.Second)
			defer cancel()
			refreshOpCtx, stopRefresh := m.trackOperation(refreshCtx)
			defer stopRefresh()
			if !tryLockUntil(refreshOpCtx, &m.pullMu, 10*time.Second) {
				return
			}
			pulled, err := m.pullPluginSnapshotLocked(refreshOpCtx, snapshotClient, pluginID)
			m.pullMu.Unlock()
			if err == nil && pulled > 0 {
				m.reloadAppliedSettings(refreshOpCtx, false, true, false, false, false)
			}
		})
	}
	return totalApplied, nil
}

// pullPluginSnapshotLocked pulls paginated plugin_setting records directly from the cloud snapshot endpoint
// while pullMu is already held, used when no local parked retries exist for pluginID.
func (m *CloudSyncManager) pullPluginSnapshotLocked(ctx context.Context, client CloudSyncPluginSnapshotClient, pluginID string) (int, error) {
	if m.deviceProvider == nil {
		return 0, fmt.Errorf("cloud sync device provider not configured")
	}
	deviceID, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get device id: %w", err)
	}

	cursor := ""
	pages := 0
	appliedTotal := 0
	for {
		if ctx.Err() != nil {
			return appliedTotal, ctx.Err()
		}
		pages++
		if pages > maxCloudSyncPages {
			return appliedTotal, fmt.Errorf("cloud sync plugin snapshot pagination exceeded limit (%d)", maxCloudSyncPages)
		}

		resp, err := client.PluginSnapshot(ctx, CloudSyncPluginSnapshotRequest{
			DeviceID: deviceID,
			Platform: util.GetCurrentPlatform(),
			PluginID: pluginID,
			Cursor:   cursor,
			Limit:    m.config.PullLimit,
		})
		if err != nil {
			var reqErr *CloudSyncRequestError
			if errors.As(err, &reqErr) && reqErr.StatusCode == http.StatusNotFound {
				// Older wox-sync servers do not implement /v1/sync/plugin/snapshot.
				return appliedTotal, nil
			}
			return appliedTotal, err
		}

		if len(resp.Records) > 0 {
			filtered := make([]CloudSyncRecord, 0, len(resp.Records))
			for _, rec := range resp.Records {
				if rec.EntityType == EntityPluginSetting && strings.EqualFold(rec.PluginID, pluginID) {
					filtered = append(filtered, rec)
				}
			}
			if len(filtered) > 0 {
				res := m.applyRecordsWithDetails(ctx, filtered, nil, false)
				if res.haltErr != nil {
					return appliedTotal, res.haltErr
				}
				if err := saveRetries(ctx, res.retries); err != nil {
					return appliedTotal, err
				}
				appliedTotal += res.Succeeded
			}
		}

		if resp.HasMore && (resp.NextCursor == "" || resp.NextCursor == cursor) {
			return appliedTotal, fmt.Errorf("cloud sync plugin snapshot cursor did not advance")
		}
		cursor = resp.NextCursor
		if !resp.HasMore {
			break
		}
	}
	return appliedTotal, nil
}

// ListPluginBackups lists the user's daily plugin configuration backups for the current platform.
func (m *CloudSyncManager) ListPluginBackups(ctx context.Context) ([]CloudSyncPluginBackupSummary, error) {
	if err := m.ensureConfigured(); err != nil {
		return nil, err
	}
	backupClient, ok := m.client.(CloudSyncPluginBackupClient)
	if !ok {
		return nil, fmt.Errorf("cloud sync plugin backups not supported by client")
	}
	deviceID, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get device id: %w", err)
	}
	resp, err := backupClient.ListPluginBackups(ctx, CloudSyncPluginBackupListRequest{
		DeviceID: deviceID,
		Platform: util.GetCurrentPlatform(),
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}
	return resp.Backups, nil
}

// DeletePluginBackup removes a plugin's cloud configuration backup.
func (m *CloudSyncManager) DeletePluginBackup(ctx context.Context, pluginID string) error {
	if err := m.ensureConfigured(); err != nil {
		return err
	}
	backupClient, ok := m.client.(CloudSyncPluginBackupClient)
	if !ok {
		return fmt.Errorf("cloud sync plugin backups not supported by client")
	}
	deviceID, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return fmt.Errorf("failed to get device id: %w", err)
	}
	_, err = backupClient.DeletePluginBackup(ctx, CloudSyncPluginBackupDeleteRequest{
		DeviceID: deviceID,
		PluginID: pluginID,
	})
	return err
}

// RestorePluginBackup downloads, pre-flight authenticates, and merges a plugin's cloud backup into local settings.
func (m *CloudSyncManager) RestorePluginBackup(ctx context.Context, pluginID string) (CloudSyncPluginBackupRestoreResult, error) {
	if err := m.ensureConfigured(); err != nil {
		return CloudSyncPluginBackupRestoreResult{}, err
	}
	backupClient, ok := m.client.(CloudSyncPluginBackupClient)
	if !ok {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("cloud sync plugin backups not supported by client")
	}
	backupApplier, ok := m.applier.(CloudSyncPluginBackupApplier)
	if !ok {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("cloud sync plugin backup restore not supported by applier")
	}
	if m.localKeyStatus != nil && !m.localKeyStatus(ctx).Available {
		return CloudSyncPluginBackupRestoreResult{}, ErrKeyNotFound
	}
	deviceID, err := m.deviceProvider.DeviceID(ctx)
	if err != nil {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("failed to get device id: %w", err)
	}

	resp, err := backupClient.GetPluginBackup(ctx, CloudSyncPluginBackupGetRequest{
		DeviceID: deviceID,
		Platform: util.GetCurrentPlatform(),
		PluginID: pluginID,
	})
	if err != nil {
		return CloudSyncPluginBackupRestoreResult{}, err
	}
	if resp == nil {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("empty plugin backup response")
	}
	if !strings.EqualFold(resp.Backup.PluginID, pluginID) {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("plugin backup response plugin_id mismatch")
	}

	format := normalizeRecordFormat(resp.Backup.RecordFormat)
	decrypted := make(map[string]string, len(resp.Records))
	for _, record := range resp.Records {
		if record.EntityType != EntityPluginSetting || !isSyncRecordForCurrentPlatform(record) {
			continue
		}
		if !strings.EqualFold(record.PluginID, resp.Backup.PluginID) {
			return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("plugin backup record plugin_id mismatch")
		}
		if record.Op != OpUpsert {
			continue
		}
		// Pre-flight authenticate every record before mutating any local plugin setting.
		rawValue, err := m.openRecord(ctx, format, record)
		if err != nil {
			return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("failed to authenticate backup record %s: %w", record.Key, err)
		}
		decrypted[record.Key] = rawValue
	}

	applied, skippedLocal, skippedSandbox, err := backupApplier.RestorePluginSettings(ctx, pluginID, decrypted)
	if err != nil {
		return CloudSyncPluginBackupRestoreResult{}, err
	}
	if applied > 0 {
		m.reloadAppliedSettings(ctx, false, true, false, false, false)
		m.PushPending(ctx, "restore-plugin-backup")
	}
	return CloudSyncPluginBackupRestoreResult{
		PluginID:       pluginID,
		Applied:        applied,
		SkippedLocal:   skippedLocal,
		SkippedSandbox: skippedSandbox,
	}, nil
}
