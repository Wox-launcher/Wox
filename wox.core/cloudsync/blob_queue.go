package cloudsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// BlobTaskKind identifies the durable client-side blob lifecycle operation.
type BlobTaskKind string

const (
	BlobTaskUpload  BlobTaskKind = "upload"
	BlobTaskConfirm BlobTaskKind = "confirm"
	BlobTaskRelease BlobTaskKind = "release"
)

// BlobTask represents one persisted upload, oplog-gated confirm, or ref release operation.
type BlobTask struct {
	ID             string             `json:"id"`
	Kind           BlobTaskKind       `json:"kind"`
	AccountID      string             `json:"account_id,omitempty"`
	SyncGeneration int                `json:"sync_generation,omitempty"`
	PluginID       string             `json:"plugin_id,omitempty"`
	RelPath        string             `json:"rel_path,omitempty"`
	LocalPath      string             `json:"local_path,omitempty"`
	SettingKey     string             `json:"setting_key,omitempty"`
	Version        uint64             `json:"version,omitempty"`
	RetentionClass BlobRetentionClass `json:"retention_class,omitempty"`
	Filename       string             `json:"filename,omitempty"`
	UploadedRef    *BlobRef           `json:"uploaded_ref,omitempty"`
	RefID          string             `json:"ref_id,omitempty"`
	BlobID         string             `json:"blob_id,omitempty"`
	PreviousRefID  string             `json:"previous_ref_id,omitempty"`
	MinClientTs    int64              `json:"min_client_ts,omitempty"`
	WaitForOplog   bool               `json:"wait_for_oplog,omitempty"`
	OplogSynced    bool               `json:"oplog_synced,omitempty"`
	Attempts       int                `json:"attempts,omitempty"`
	NextRetryAt    int64              `json:"next_retry_at,omitempty"`
	LastError      string             `json:"last_error,omitempty"`
	ResetEpoch     uint64             `json:"reset_epoch,omitempty"`
	CreatedAt      int64              `json:"created_at"`
}

// LocalBlobMaterialization tracks which remote blob_id is currently materialized on this device's disk (local-only).
type LocalBlobMaterialization struct {
	AccountID      string `json:"account_id,omitempty"`
	SyncGeneration int    `json:"sync_generation,omitempty"`
	PluginID       string `json:"plugin_id"`
	RelPath        string `json:"rel_path"`
	BlobID         string `json:"blob_id"`
	FileSize       int64  `json:"file_size"`
	ModTimeUnixNs  int64  `json:"mod_time_unix_ns"`
}

// BlobTokenBackoffState persists token acquisition failure backoff so background ticks do not storm wox-sync.
type BlobTokenBackoffState struct {
	NextRetryAt int64  `json:"next_retry_at"`
	Attempts    int    `json:"attempts"`
	Reason      string `json:"reason,omitempty"`
}

type blobQueueState struct {
	FileVersions     map[string]uint64                   `json:"file_versions"`
	LastSyncedTs     map[string]int64                    `json:"last_synced_ts,omitempty"`
	LastErrors       map[string]string                   `json:"last_errors,omitempty"`
	Materializations map[string]LocalBlobMaterialization `json:"materializations,omitempty"`
	TokenBackoffs    map[string]BlobTokenBackoffState    `json:"token_backoffs,omitempty"`
	ResetEpochs      map[string]uint64                   `json:"reset_epochs,omitempty"`
	Tasks            []BlobTask                          `json:"tasks"`
}

// BlobTaskQueue persists pending blob uploads, oplog-gated confirmations, and ref releases across restarts.
type BlobTaskQueue struct {
	mu    sync.Mutex
	path  string
	state blobQueueState
}

func blobFileVersionKey(accountID, pluginID, relSlash string) string {
	return accountID + "\x00" + pluginID + "\x00" + filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
}

func blobSettingSyncKey(accountID, pluginID, settingKey string) string {
	return accountID + "\x00" + pluginID + "\x00" + settingKey
}

// NewBlobTaskQueue loads or initializes a durable blob task queue at the given file path.
func NewBlobTaskQueue(path string) *BlobTaskQueue {
	q := &BlobTaskQueue{
		path: path,
		state: blobQueueState{
			FileVersions:     make(map[string]uint64),
			LastSyncedTs:     make(map[string]int64),
			LastErrors:       make(map[string]string),
			Materializations: make(map[string]LocalBlobMaterialization),
			TokenBackoffs:    make(map[string]BlobTokenBackoffState),
			ResetEpochs:      make(map[string]uint64),
		},
	}
	q.loadLocked()
	return q
}

func (q *BlobTaskQueue) loadLocked() {
	if q.path == "" {
		return
	}
	raw, err := os.ReadFile(q.path)
	if err != nil {
		return
	}
	var loaded blobQueueState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return
	}
	if loaded.FileVersions == nil {
		loaded.FileVersions = make(map[string]uint64)
	}
	if loaded.LastSyncedTs == nil {
		loaded.LastSyncedTs = make(map[string]int64)
	}
	if loaded.LastErrors == nil {
		loaded.LastErrors = make(map[string]string)
	}
	if loaded.Materializations == nil {
		loaded.Materializations = make(map[string]LocalBlobMaterialization)
	}
	if loaded.TokenBackoffs == nil {
		loaded.TokenBackoffs = make(map[string]BlobTokenBackoffState)
	}
	if loaded.ResetEpochs == nil {
		loaded.ResetEpochs = make(map[string]uint64)
	}
	q.state = loaded
}

func (q *BlobTaskQueue) persistLocked() error {
	if q.path == "" {
		return nil
	}
	dir := filepath.Dir(q.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(q.state)
	if err != nil {
		return err
	}
	tmp := q.path + ".tmp." + uuid.NewString()
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, q.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// SetPath updates the persistence location, loading any existing persisted state first if empty.
func (q *BlobTaskQueue) SetPath(path string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if path == q.path {
		return
	}
	q.path = path
	if len(q.state.Tasks) == 0 && len(q.state.FileVersions) == 0 {
		q.loadLocked()
	} else {
		_ = q.persistLocked()
	}
}

// EnqueueUpload records a new upload version for (accountID, pluginID, relSlash), superseding older queued uploads.
func (q *BlobTaskQueue) EnqueueUpload(accountID string, syncGen int, pluginID, relSlash, localPath string, retention BlobRetentionClass, filename string) (uint64, string) {
	q.mu.Lock()
	defer q.mu.Unlock()

	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	key := blobFileVersionKey(accountID, pluginID, normRel)
	version := q.state.FileVersions[key] + 1
	q.state.FileVersions[key] = version
	delete(q.state.LastErrors, key)

	filtered := q.state.Tasks[:0]
	for _, t := range q.state.Tasks {
		if t.Kind == BlobTaskUpload && t.AccountID == accountID && t.PluginID == pluginID && t.RelPath == normRel {
			continue
		}
		filtered = append(filtered, t)
	}
	task := BlobTask{
		ID:             uuid.NewString(),
		Kind:           BlobTaskUpload,
		AccountID:      accountID,
		SyncGeneration: syncGen,
		PluginID:       pluginID,
		RelPath:        normRel,
		LocalPath:      localPath,
		Version:        version,
		RetentionClass: retention,
		Filename:       filename,
		ResetEpoch:     q.state.ResetEpochs[accountID],
		CreatedAt:      time.Now().UnixMilli(),
	}
	q.state.Tasks = append(filtered, task)
	_ = q.persistLocked()
	return version, task.ID
}

// SetUploadResult persists the uploaded BlobRef on an upload task so restart recovery never re-uploads the file.
func (q *BlobTaskQueue) SetUploadResult(taskID string, ref BlobRef, syncGen int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.state.Tasks {
		if q.state.Tasks[i].ID == taskID {
			copyRef := ref
			q.state.Tasks[i].UploadedRef = &copyRef
			if syncGen > 0 {
				q.state.Tasks[i].SyncGeneration = syncGen
			}
			_ = q.persistLocked()
			return
		}
	}
}

// BumpFileVersionAndCancelUploads invalidates any in-flight upload for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) BumpFileVersionAndCancelUploads(accountID, pluginID, relSlash string) uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()

	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	key := blobFileVersionKey(accountID, pluginID, normRel)
	version := q.state.FileVersions[key] + 1
	q.state.FileVersions[key] = version
	delete(q.state.LastErrors, key)

	filtered := q.state.Tasks[:0]
	for _, t := range q.state.Tasks {
		if t.Kind == BlobTaskUpload && t.AccountID == accountID && t.PluginID == pluginID && t.RelPath == normRel {
			continue
		}
		filtered = append(filtered, t)
	}
	q.state.Tasks = filtered
	_ = q.persistLocked()
	return version
}

// CurrentFileVersion returns the latest write generation for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) CurrentFileVersion(accountID, pluginID, relSlash string) uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.state.FileVersions[blobFileVersionKey(accountID, pluginID, relSlash)]
}

// HasPendingUpload reports whether an upload task is currently queued for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) HasPendingUpload(accountID, pluginID, relSlash string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	for _, t := range q.state.Tasks {
		if t.Kind == BlobTaskUpload && t.AccountID == accountID && t.PluginID == pluginID && t.RelPath == normRel {
			return true
		}
	}
	return false
}

// RecordFileError stores the last terminal upload/commit error for a path.
func (q *BlobTaskQueue) RecordFileError(accountID, pluginID, relSlash, errMsg string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	key := blobFileVersionKey(accountID, pluginID, relSlash)
	if errMsg == "" {
		delete(q.state.LastErrors, key)
	} else {
		q.state.LastErrors[key] = errMsg
	}
	_ = q.persistLocked()
}

// LastFileError returns any recorded terminal sync error for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) LastFileError(accountID, pluginID, relSlash string) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.state.LastErrors[blobFileVersionKey(accountID, pluginID, relSlash)]
}

// EnqueueConfirm records a provisional ref confirmation gated on the exact setting write timestamp.
func (q *BlobTaskQueue) EnqueueConfirm(accountID string, syncGen int, pluginID, relSlash, settingKey, refID, blobID, previousRefID string, minClientTs int64) {
	if refID == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	for _, t := range q.state.Tasks {
		if t.Kind == BlobTaskConfirm && t.RefID == refID {
			return
		}
	}
	syncKey := blobSettingSyncKey(accountID, pluginID, settingKey)
	alreadySynced := q.state.LastSyncedTs[syncKey] > 0 && q.state.LastSyncedTs[syncKey] >= minClientTs
	q.state.Tasks = append(q.state.Tasks, BlobTask{
		ID:             uuid.NewString(),
		Kind:           BlobTaskConfirm,
		AccountID:      accountID,
		SyncGeneration: syncGen,
		PluginID:       pluginID,
		RelPath:        normRel,
		SettingKey:     settingKey,
		RefID:          refID,
		BlobID:         blobID,
		PreviousRefID:  previousRefID,
		MinClientTs:    minClientTs,
		OplogSynced:    alreadySynced,
		ResetEpoch:     q.state.ResetEpochs[accountID],
		CreatedAt:      time.Now().UnixMilli(),
	})
	_ = q.persistLocked()
}

// EnqueueRelease queues a ref release (optionally gated on delete oplog push) and drops any pending confirm for refID.
func (q *BlobTaskQueue) EnqueueRelease(accountID string, syncGen int, refID, pluginID, settingKey string, minClientTs int64, waitForOplog bool) {
	if refID == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	filtered := q.state.Tasks[:0]
	alreadyQueued := false
	for _, t := range q.state.Tasks {
		if t.Kind == BlobTaskConfirm && t.RefID == refID {
			continue
		}
		if t.Kind == BlobTaskRelease && t.RefID == refID {
			alreadyQueued = true
		}
		filtered = append(filtered, t)
	}
	q.state.Tasks = filtered
	if !alreadyQueued {
		oplogSynced := !waitForOplog
		if waitForOplog {
			syncKey := blobSettingSyncKey(accountID, pluginID, settingKey)
			if q.state.LastSyncedTs[syncKey] > 0 && q.state.LastSyncedTs[syncKey] >= minClientTs {
				oplogSynced = true
			}
		}
		q.state.Tasks = append(q.state.Tasks, BlobTask{
			ID:             uuid.NewString(),
			Kind:           BlobTaskRelease,
			AccountID:      accountID,
			SyncGeneration: syncGen,
			PluginID:       pluginID,
			SettingKey:     settingKey,
			RefID:          refID,
			MinClientTs:    minClientTs,
			WaitForOplog:   waitForOplog,
			OplogSynced:    oplogSynced,
			ResetEpoch:     q.state.ResetEpochs[accountID],
			CreatedAt:      time.Now().UnixMilli(),
		})
	}
	_ = q.persistLocked()
}

// MarkOplogsSynced unblocks BlobTaskConfirm and oplog-gated BlobTaskRelease items whose ClientTs >= MinClientTs.
func (q *BlobTaskQueue) MarkOplogsSynced(accountID string, changes []CloudSyncChange) int {
	if len(changes) == 0 {
		return 0
	}
	type opInfo struct {
		maxTs      int64
		hasUpsert  bool
		maxUpsertT int64
	}
	synced := make(map[string]opInfo, len(changes))
	for _, ch := range changes {
		if ch.EntityType != EntityPluginSetting || ch.PluginID == "" || ch.Key == "" {
			continue
		}
		k := blobSettingSyncKey(accountID, ch.PluginID, ch.Key)
		info := synced[k]
		if ch.ClientTs > info.maxTs {
			info.maxTs = ch.ClientTs
		}
		if ch.Op != OpDelete {
			info.hasUpsert = true
			if ch.ClientTs > info.maxUpsertT {
				info.maxUpsertT = ch.ClientTs
			}
		}
		synced[k] = info
	}
	if len(synced) == 0 {
		return 0
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	changed := false
	for k, info := range synced {
		if info.maxTs > q.state.LastSyncedTs[k] {
			q.state.LastSyncedTs[k] = info.maxTs
			changed = true
		}
	}

	unblocked := 0
	for i := range q.state.Tasks {
		t := &q.state.Tasks[i]
		if t.AccountID != "" && accountID != "" && t.AccountID != accountID {
			continue
		}
		if t.OplogSynced {
			continue
		}
		k := blobSettingSyncKey(t.AccountID, t.PluginID, t.SettingKey)
		info, ok := synced[k]
		if !ok {
			continue
		}
		if t.Kind == BlobTaskConfirm && info.hasUpsert && info.maxUpsertT >= t.MinClientTs {
			t.OplogSynced = true
			t.NextRetryAt = 0
			unblocked++
			changed = true
		} else if t.Kind == BlobTaskRelease && t.WaitForOplog && info.maxTs >= t.MinClientTs {
			t.OplogSynced = true
			t.NextRetryAt = 0
			unblocked++
			changed = true
		}
	}
	if changed {
		_ = q.persistLocked()
	}
	return unblocked
}

// CancelGeneration removes queued tasks for accountID belonging to an older sync_generation or pre-reset epoch (including generation 0).
func (q *BlobTaskQueue) CancelGeneration(accountID string, maxGeneration int) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	newEpoch := q.state.ResetEpochs[accountID] + 1
	q.state.ResetEpochs[accountID] = newEpoch

	removed := 0
	filtered := q.state.Tasks[:0]
	for _, t := range q.state.Tasks {
		if accountID == "" || t.AccountID == accountID {
			if t.SyncGeneration == 0 || (maxGeneration > 0 && t.SyncGeneration <= maxGeneration) || t.ResetEpoch < newEpoch {
				removed++
				continue
			}
		}
		filtered = append(filtered, t)
	}
	q.state.Tasks = filtered
	for k, mat := range q.state.Materializations {
		if accountID == "" || mat.AccountID == accountID {
			delete(q.state.Materializations, k)
		}
	}
	delete(q.state.TokenBackoffs, accountID)
	_ = q.persistLocked()
	return removed
}

// RecordMaterialization records that (accountID, pluginID, relSlash) on disk matches blobID.
func (q *BlobTaskQueue) RecordMaterialization(accountID string, syncGen int, pluginID, relSlash, blobID string, fileSize, modTimeUnixNs int64) {
	if pluginID == "" || relSlash == "" || blobID == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	key := blobFileVersionKey(accountID, pluginID, normRel)
	q.state.Materializations[key] = LocalBlobMaterialization{
		AccountID:      accountID,
		SyncGeneration: syncGen,
		PluginID:       pluginID,
		RelPath:        normRel,
		BlobID:         blobID,
		FileSize:       fileSize,
		ModTimeUnixNs:  modTimeUnixNs,
	}
	_ = q.persistLocked()
}

// GetMaterialization returns the recorded local materialization metadata for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) GetMaterialization(accountID, pluginID, relSlash string) (LocalBlobMaterialization, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	mat, ok := q.state.Materializations[blobFileVersionKey(accountID, pluginID, normRel)]
	return mat, ok
}

// ClearMaterialization removes the recorded local materialization metadata for (accountID, pluginID, relSlash).
func (q *BlobTaskQueue) ClearMaterialization(accountID, pluginID, relSlash string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	normRel := filepath.ToSlash(strings.ReplaceAll(relSlash, `\`, "/"))
	key := blobFileVersionKey(accountID, pluginID, normRel)
	if _, ok := q.state.Materializations[key]; ok {
		delete(q.state.Materializations, key)
		_ = q.persistLocked()
	}
}

// TokenBackoff returns any persisted token-fetch backoff state for accountID.
func (q *BlobTaskQueue) TokenBackoff(accountID string) (BlobTokenBackoffState, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	b, ok := q.state.TokenBackoffs[accountID]
	return b, ok
}

// RecordTokenFailure persists a token acquisition backoff window for accountID.
func (q *BlobTaskQueue) RecordTokenFailure(accountID, reason string, nextRetryAt int64, attempts int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.state.TokenBackoffs[accountID] = BlobTokenBackoffState{
		NextRetryAt: nextRetryAt,
		Attempts:    attempts,
		Reason:      reason,
	}
	_ = q.persistLocked()
}

// ClearTokenBackoff clears any persisted token-fetch backoff for accountID.
func (q *BlobTaskQueue) ClearTokenBackoff(accountID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.state.TokenBackoffs[accountID]; ok {
		delete(q.state.TokenBackoffs, accountID)
		_ = q.persistLocked()
	}
}

// HasAnyTasksForAccount reports whether the durable queue holds any tasks for accountID.
func (q *BlobTaskQueue) HasAnyTasksForAccount(accountID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range q.state.Tasks {
		if t.AccountID == "" || accountID == "" || t.AccountID == accountID {
			return true
		}
	}
	return false
}

// SnapshotDue returns tasks ready to execute for activeAccountID/activeSyncGen at nowUnixMs.
func (q *BlobTaskQueue) SnapshotDue(nowUnixMs int64, activeAccountID string, activeSyncGen int) []BlobTask {
	q.mu.Lock()
	defer q.mu.Unlock()
	var due []BlobTask
	retired := false
	currentEpoch := q.state.ResetEpochs[activeAccountID]
	filtered := q.state.Tasks[:0]
	for _, t := range q.state.Tasks {
		if t.AccountID != "" && activeAccountID != "" && t.AccountID == activeAccountID {
			if (activeSyncGen > 0 && t.SyncGeneration > 0 && t.SyncGeneration < activeSyncGen) || t.ResetEpoch < currentEpoch {
				retired = true
				continue
			}
		}
		filtered = append(filtered, t)
		if t.AccountID != "" && activeAccountID != "" && t.AccountID != activeAccountID {
			continue
		}
		if t.NextRetryAt > nowUnixMs {
			continue
		}
		if t.Kind == BlobTaskConfirm && !t.OplogSynced {
			continue
		}
		if t.Kind == BlobTaskRelease && t.WaitForOplog && !t.OplogSynced {
			continue
		}
		due = append(due, t)
	}
	if retired {
		q.state.Tasks = filtered
		_ = q.persistLocked()
	}
	return due
}

// Complete removes a finished task from the durable queue.
func (q *BlobTaskQueue) Complete(taskID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	filtered := q.state.Tasks[:0]
	for _, t := range q.state.Tasks {
		if t.ID == taskID {
			continue
		}
		filtered = append(filtered, t)
	}
	q.state.Tasks = filtered
	_ = q.persistLocked()
}

// Reschedule updates retry state for a failed task and persists it.
func (q *BlobTaskQueue) Reschedule(taskID string, attempts int, nextRetryAt int64, lastErr string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.state.Tasks {
		if q.state.Tasks[i].ID == taskID {
			q.state.Tasks[i].Attempts = attempts
			q.state.Tasks[i].NextRetryAt = nextRetryAt
			q.state.Tasks[i].LastError = lastErr
			break
		}
	}
	_ = q.persistLocked()
}
