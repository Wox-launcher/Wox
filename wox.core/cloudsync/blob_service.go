package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/util"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

const (
	blobUploadConcurrency       = 2
	blobDownloadConcurrency     = 3
	blobUsageCacheTTL           = 60 * time.Second
	blobPerPluginPerMinCap      = 60
	blobCircuitBreakerThreshold = 5
	blobCircuitBreakerCooldown  = 60 * time.Second
	// MaxBlobRawBytes enforces the paid single-file raw upload cap before reading into memory.
	MaxBlobRawBytes int64 = 10 << 20
)

// ErrBlobTooLarge indicates the local file exceeds MaxBlobRawBytes before encryption/upload.
var ErrBlobTooLarge = errors.New("blob file exceeds maximum upload size")

var blobRetryBackoffs = []time.Duration{
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
	1 * time.Hour,
}

// BlobUploadOptions configures one file upload to wox-blob.
type BlobUploadOptions struct {
	LocalPath      string
	SourcePluginID string
	RetentionClass BlobRetentionClass
	Mime           string
	Filename       string
}

type pluginUploadWindow struct {
	windowStart time.Time
	count       int
}

// BlobSyncService coordinates encryption, dedup, bounded concurrency, local LRU caching, and retry/circuit-breaking.
type BlobSyncService struct {
	client      *BlobHTTPClient
	keyProvider CloudSyncKeyProvider
	accountIDFn func(context.Context) string
	cache       *BlobCache

	uploadSem   chan struct{}
	downloadSem chan struct{}
	dlGroup     singleflight.Group

	pluginRateMap *util.HashMap[string, pluginUploadWindow]

	usageMu       sync.Mutex
	cachedUsage   *BlobUsageResponse
	usageCachedAt time.Time

	consecutive5xx     atomic.Int32
	circuitUntil       atomic.Int64 // UnixMilli
	lastSyncGeneration atomic.Int64

	queue             *BlobTaskQueue
	exclusionProvider CloudSyncPluginExclusionProvider
	commitHandlerMu   sync.RWMutex
	onUploadCommitted func(ctx context.Context, pluginID, relSlash string, ref BlobRef) (settingKey string, previousRefID string, writeTs int64, outcome BlobCommitOutcome)
	wakeCh            chan struct{}
	workerOnce        sync.Once

	// RetryDelays can be overridden in unit tests for fast deterministic backoff verification.
	RetryDelays []time.Duration
}

// NewBlobSyncService constructs a BlobSyncService with default bounded concurrency and 500 MiB LRU cache.
func NewBlobSyncService(client *BlobHTTPClient, keyProvider CloudSyncKeyProvider, accountIDFn func(context.Context) string, cacheRoot string) *BlobSyncService {
	queuePath := ""
	if cacheRoot != "" {
		queuePath = filepath.Join(cacheRoot, "blob_queue.json")
	}
	queue := NewBlobTaskQueue(queuePath)
	if client != nil {
		if accountIDFn != nil {
			client.SetAccountIDProvider(accountIDFn)
		}
		client.SetBackoffStore(queue)
	}
	return &BlobSyncService{
		client:        client,
		keyProvider:   keyProvider,
		accountIDFn:   accountIDFn,
		cache:         NewBlobCache(cacheRoot, DefaultBlobCacheMaxBytes, DefaultBlobCacheMaxAge),
		uploadSem:     make(chan struct{}, blobUploadConcurrency),
		downloadSem:   make(chan struct{}, blobDownloadConcurrency),
		pluginRateMap: util.NewHashMap[string, pluginUploadWindow](),
		queue:         queue,
		wakeCh:        make(chan struct{}, 1),
		RetryDelays:   blobRetryBackoffs,
	}
}

// ResetAccountState clears account-scoped token, usage, and generation caches on logout or account switch.
func (s *BlobSyncService) ResetAccountState() {
	if s == nil {
		return
	}
	if s.client != nil {
		s.client.InvalidateToken()
	}
	s.invalidateUsageCache()
	s.lastSyncGeneration.Store(0)
	s.consecutive5xx.Store(0)
	s.circuitUntil.Store(0)
}

// SetExclusionProvider configures the shared CloudSync plugin exclusion policy for blob uploads.
func (s *BlobSyncService) SetExclusionProvider(provider CloudSyncPluginExclusionProvider) {
	if s == nil {
		return
	}
	s.exclusionProvider = provider
}

// IsPluginExcluded reports whether pluginID is excluded from CloudSync by user settings.
func (s *BlobSyncService) IsPluginExcluded(ctx context.Context, pluginID string) bool {
	if s == nil || s.exclusionProvider == nil || pluginID == "" {
		return false
	}
	for _, excluded := range s.exclusionProvider.DisabledPluginIDs(ctx) {
		if strings.EqualFold(strings.TrimSpace(excluded), pluginID) {
			return true
		}
	}
	return false
}

// CanDownload reports whether the service is wired with a client and key provider for remote downloads.
func (s *BlobSyncService) CanDownload() bool {
	return s != nil && s.client != nil && s.keyProvider != nil
}

// RecordLocalMaterialization records the remote blob_id currently materialized on disk for (pluginID, relSlash).
func (s *BlobSyncService) RecordLocalMaterialization(ctx context.Context, pluginID, relSlash, blobID string, fileSize, modTimeUnixNs int64) {
	if s == nil || s.queue == nil {
		return
	}
	s.queue.RecordMaterialization(s.accountID(ctx), int(s.lastSyncGeneration.Load()), pluginID, relSlash, blobID, fileSize, modTimeUnixNs)
}

// GetLocalMaterialization returns the recorded local materialization state for (pluginID, relSlash).
func (s *BlobSyncService) GetLocalMaterialization(ctx context.Context, pluginID, relSlash string) (LocalBlobMaterialization, bool) {
	if s == nil || s.queue == nil {
		return LocalBlobMaterialization{}, false
	}
	return s.queue.GetMaterialization(s.accountID(ctx), pluginID, relSlash)
}

// ClearLocalMaterialization removes any local materialization tracking for (pluginID, relSlash).
func (s *BlobSyncService) ClearLocalMaterialization(ctx context.Context, pluginID, relSlash string) {
	if s == nil || s.queue == nil {
		return
	}
	s.queue.ClearMaterialization(s.accountID(ctx), pluginID, relSlash)
}

// NotifyAuthOrEntitlementChanged clears paused token backoff and wakes the background worker.
func (s *BlobSyncService) NotifyAuthOrEntitlementChanged(ctx context.Context) {
	if s == nil {
		return
	}
	if s.client != nil {
		s.client.InvalidateToken()
	}
	if s.queue != nil {
		s.queue.ClearTokenBackoff(s.accountID(ctx))
	}
	s.triggerWorker()
}

// HandleKeyReset cancels tasks from older sync generations (including generation 0) and clears cached token/usage state.
func (s *BlobSyncService) HandleKeyReset(ctx context.Context, newGeneration int) {
	if s == nil {
		return
	}
	if s.client != nil {
		s.client.InvalidateToken()
	}
	s.invalidateUsageCache()
	prevGen := 0
	if newGeneration > 1 {
		s.lastSyncGeneration.Store(int64(newGeneration))
		prevGen = newGeneration - 1
	} else {
		s.lastSyncGeneration.Store(0)
	}
	if s.queue != nil {
		s.queue.CancelGeneration(s.accountID(ctx), prevGen)
	}
}

// SetQueuePath sets a durable directory path for the persisted blob task queue.
func (s *BlobSyncService) SetQueuePath(path string) {
	if s == nil || s.queue == nil || path == "" {
		return
	}
	s.queue.SetPath(path)
}

// SetUploadCommitHandler registers the callback that persists a committed BlobRef into synced plugin settings.
func (s *BlobSyncService) SetUploadCommitHandler(fn func(ctx context.Context, pluginID, relSlash string, ref BlobRef) (settingKey string, previousRefID string, writeTs int64, outcome BlobCommitOutcome)) {
	if s == nil {
		return
	}
	s.commitHandlerMu.Lock()
	s.onUploadCommitted = fn
	s.commitHandlerMu.Unlock()
	s.triggerWorker()
}

func (s *BlobSyncService) accountID(ctx context.Context) string {
	if s.accountIDFn != nil {
		if id := s.accountIDFn(ctx); id != "" {
			return id
		}
	}
	return "default"
}

func (s *BlobSyncService) checkCircuitBreaker() error {
	until := s.circuitUntil.Load()
	if until > 0 && time.Now().UnixMilli() < until {
		return errors.New("blob service circuit breaker open after consecutive server errors")
	}
	return nil
}

func (s *BlobSyncService) recordOutcome(err error) {
	if err == nil {
		s.consecutive5xx.Store(0)
		return
	}
	var httpErr *BlobHTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode >= 500 {
		if s.consecutive5xx.Add(1) >= blobCircuitBreakerThreshold {
			s.circuitUntil.Store(time.Now().Add(blobCircuitBreakerCooldown).UnixMilli())
		}
		return
	}
	if !errors.As(err, &httpErr) {
		// Network/transport failure also counts toward circuit protection.
		if s.consecutive5xx.Add(1) >= blobCircuitBreakerThreshold {
			s.circuitUntil.Store(time.Now().Add(blobCircuitBreakerCooldown).UnixMilli())
		}
	}
}

func isPermanentBlobError(err error) (time.Duration, bool) {
	var reqErr *CloudSyncRequestError
	if errors.As(err, &reqErr) {
		switch reqErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
			return 0, true
		}
	}
	var httpErr *BlobHTTPError
	if !errors.As(err, &httpErr) {
		return 0, false
	}
	if strings.HasPrefix(httpErr.Code, "token_backoff_") {
		return 0, true
	}
	switch httpErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone, http.StatusRequestEntityTooLarge, http.StatusBadRequest, http.StatusConflict:
		return 0, true
	case http.StatusTooManyRequests:
		return httpErr.RetryAfter, false
	default:
		return 0, false
	}
}

func (s *BlobSyncService) runWithRetry(ctx context.Context, fn func() error) error {
	delays := s.RetryDelays
	if len(delays) == 0 {
		delays = blobRetryBackoffs
	}
	var lastErr error
	for attempt := 0; attempt <= len(delays); attempt++ {
		if err := s.checkCircuitBreaker(); err != nil {
			return err
		}
		err := fn()
		s.recordOutcome(err)
		if err == nil {
			return nil
		}
		lastErr = err
		retryAfter, permanent := isPermanentBlobError(err)
		if permanent || attempt == len(delays) {
			return err
		}

		wait := delays[attempt]
		if retryAfter > wait {
			wait = retryAfter
		}
		// Add +/- 15% jitter to prevent thundering herd.
		if wait > 10*time.Millisecond {
			jitter := time.Duration(float64(wait) * (0.85 + 0.30*rand.Float64()))
			wait = jitter
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func (s *BlobSyncService) checkPluginUploadRate(pluginID string) error {
	now := time.Now()
	allowed := true
	s.pluginRateMap.Compute(pluginID, func(win pluginUploadWindow, exists bool) (pluginUploadWindow, bool) {
		if !exists || now.Sub(win.windowStart) >= time.Minute {
			return pluginUploadWindow{windowStart: now, count: 1}, true
		}
		if win.count >= blobPerPluginPerMinCap {
			allowed = false
			return win, true
		}
		win.count++
		return win, true
	})
	if !allowed {
		return fmt.Errorf("plugin %s exceeded per-minute blob upload guardrail", pluginID)
	}
	return nil
}

// UploadFile compresses, encrypts, deduplicates, and streams a local file to wox-blob.
func (s *BlobSyncService) UploadFile(ctx context.Context, opts BlobUploadOptions) (BlobRef, error) {
	if s == nil || s.client == nil || s.keyProvider == nil {
		return BlobRef{}, errors.New("blob sync service is not configured")
	}
	if opts.SourcePluginID == "" {
		return BlobRef{}, errors.New("source_plugin_id is required")
	}
	if err := s.checkPluginUploadRate(opts.SourcePluginID); err != nil {
		return BlobRef{}, err
	}
	retention := opts.RetentionClass
	if retention == "" {
		retention = BlobRetentionDurable
	}

	// Reject oversized or non-regular files before acquiring upload slots or reading into memory.
	info, err := os.Stat(opts.LocalPath)
	if err != nil {
		return BlobRef{}, err
	}
	if !info.Mode().IsRegular() {
		return BlobRef{}, errors.New("blob source path is not a regular file")
	}
	if info.Size() > MaxBlobRawBytes {
		return BlobRef{}, fmt.Errorf("%w: %d > %d", ErrBlobTooLarge, info.Size(), MaxBlobRawBytes)
	}

	// Bound memory and CPU during file read, compression, and encryption in addition to network upload.
	select {
	case s.uploadSem <- struct{}{}:
		defer func() { <-s.uploadSem }()
	case <-ctx.Done():
		return BlobRef{}, ctx.Err()
	}

	rawBytes, err := os.ReadFile(opts.LocalPath)
	if err != nil {
		return BlobRef{}, err
	}
	rawSize := int64(len(rawBytes))

	filename := opts.Filename
	if filename == "" {
		filename = filepath.Base(opts.LocalPath)
	}
	bodyBytes, compression, err := CompressBlobBody(rawBytes, opts.Mime, filename)
	if err != nil {
		return BlobRef{}, err
	}

	masterKey, keyVersion, err := s.keyProvider.GetLatestKey(ctx)
	if err != nil {
		return BlobRef{}, err
	}

	tok, err := s.client.AcquireToken(ctx, false)
	if err != nil {
		return BlobRef{}, err
	}
	if tok.SyncGeneration > 0 {
		s.lastSyncGeneration.Store(int64(tok.SyncGeneration))
	}

	candidateBlobID := uuid.NewString()
	refID := uuid.NewString()
	idemKey := uuid.NewString()

	encRes, err := EncryptBlobV1(EncryptBlobV1Options{
		MasterKey:      masterKey,
		KeyVersion:     keyVersion,
		SyncGeneration: tok.SyncGeneration,
		BlobID:         candidateBlobID,
		Meta: BlobInnerMeta{
			Compression: compression,
			Mime:        opts.Mime,
			Filename:    filename,
		},
		BodyBytes: bodyBytes,
	})
	if err != nil {
		return BlobRef{}, err
	}

	// Protect local cache entry if already present while upload is active.
	acctID := s.accountID(ctx)
	s.cache.Protect(acctID, tok.SyncGeneration, candidateBlobID)
	defer s.cache.Unprotect(acctID, tok.SyncGeneration, candidateBlobID)

	// Step 1: Try dedup-attach before transmitting ciphertext.
	var dedupResp *BlobDedupAttachResponse
	err = s.runWithRetry(ctx, func() error {
		r, dErr := s.client.DedupAttach(ctx, refID, encRes.ContentTag, retention, opts.SourcePluginID, "dedup_"+idemKey)
		if dErr != nil {
			return dErr
		}
		dedupResp = r
		return nil
	})
	if err != nil {
		return BlobRef{}, err
	}
	if dedupResp != nil && dedupResp.Hit {
		_, _ = s.cache.Put(acctID, tok.SyncGeneration, dedupResp.BlobID, rawBytes)
		s.invalidateUsageCache()
		return BlobRef{BlobID: dedupResp.BlobID, RefID: refID, RawSize: rawSize}, nil
	}

	// Step 2: Write encrypted stream to temp file and stream PUT via os.Open.
	tmpFile, err := os.CreateTemp("", "wox-blob-up-*")
	if err != nil {
		return BlobRef{}, err
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(encRes.WireBytes); err != nil {
		tmpFile.Close()
		return BlobRef{}, err
	}
	if err := tmpFile.Close(); err != nil {
		return BlobRef{}, err
	}

	encSize := int64(len(encRes.WireBytes))
	err = s.runWithRetry(ctx, func() error {
		_, uErr := s.client.UploadBlobFile(
			ctx,
			candidateBlobID,
			refID,
			retention,
			opts.SourcePluginID,
			encRes.ContentTag,
			encSize,
			rawSize,
			keyVersion,
			encRes.WrappedDek,
			"put_"+idemKey,
			tmpPath,
		)
		return uErr
	})
	if err != nil {
		return BlobRef{}, err
	}

	_, _ = s.cache.Put(acctID, tok.SyncGeneration, candidateBlobID, rawBytes)
	s.invalidateUsageCache()
	return BlobRef{BlobID: candidateBlobID, RefID: refID, RawSize: rawSize}, nil
}

// EnsureLocal fetches, decrypts, and caches a blob locally, coalescing concurrent requests via singleflight.
func (s *BlobSyncService) EnsureLocal(ctx context.Context, ref BlobRef, destPath string) (string, error) {
	if s == nil || s.client == nil || s.keyProvider == nil {
		return "", errors.New("blob sync service is not configured")
	}
	if ref.BlobID == "" {
		return "", errors.New("blob_id is required")
	}

	tok, err := s.client.AcquireToken(ctx, false)
	if err != nil {
		return "", err
	}
	acctID := s.accountID(ctx)
	if cachedPath, ok := s.cache.Get(acctID, tok.SyncGeneration, ref.BlobID); ok {
		if destPath != "" {
			if err := copyCachedBlobToDest(cachedPath, destPath); err != nil {
				return "", err
			}
			return destPath, nil
		}
		return cachedPath, nil
	}

	sfKey := fmt.Sprintf("%s:%d:%s", acctID, tok.SyncGeneration, ref.BlobID)
	v, err, _ := s.dlGroup.Do(sfKey, func() (any, error) {
		if cachedPath, ok := s.cache.Get(acctID, tok.SyncGeneration, ref.BlobID); ok {
			return cachedPath, nil
		}

		select {
		case s.downloadSem <- struct{}{}:
			defer func() { <-s.downloadSem }()
		case <-ctx.Done():
			return "", ctx.Err()
		}

		tmpFile, err := os.CreateTemp("", "wox-blob-dl-*")
		if err != nil {
			return "", err
		}
		tmpPath := tmpFile.Name()
		tmpFile.Close()
		defer os.Remove(tmpPath)

		var dlMeta *DownloadBlobResult
		err = s.runWithRetry(ctx, func() error {
			res, dErr := s.client.DownloadBlobToFile(ctx, ref.BlobID, tmpPath)
			if dErr != nil {
				return dErr
			}
			dlMeta = res
			return nil
		})
		if err != nil {
			return "", err
		}

		wireBytes, err := os.ReadFile(tmpPath)
		if err != nil {
			return "", err
		}
		masterKey, err := s.keyProvider.GetKey(ctx, dlMeta.KeyVersion)
		if err != nil {
			return "", err
		}
		meta, bodyBytes, err := DecryptBlobV1(masterKey, dlMeta.KeyVersion, tok.SyncGeneration, ref.BlobID, dlMeta.WrappedDek, wireBytes)
		if err != nil {
			return "", err
		}
		maxOut := ref.RawSize
		if maxOut <= 0 {
			maxOut = BlobDefaultMaxRawLen
		}
		rawBytes, err := DecompressBlobBody(bodyBytes, meta.Compression, maxOut)
		if err != nil {
			return "", err
		}
		return s.cache.Put(acctID, tok.SyncGeneration, ref.BlobID, rawBytes)
	})
	if err != nil {
		return "", err
	}

	cachedPath := v.(string)
	if destPath != "" {
		if err := CopyFileAtomic(cachedPath, destPath); err != nil {
			return "", err
		}
		return destPath, nil
	}
	return cachedPath, nil
}

// EnsureCached downloads and decrypts ref into the local LRU cache and returns the cached path without touching destPath.
func (s *BlobSyncService) EnsureCached(ctx context.Context, ref BlobRef) (string, error) {
	return s.EnsureLocal(ctx, ref, "")
}

// CopyFileAtomic writes src to dest via a temp file in dest's directory and atomic rename.
func CopyFileAtomic(src string, dest string) error {
	return copyCachedBlobToDest(src, dest)
}

func copyCachedBlobToDest(src string, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".wox-dest-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func (s *BlobSyncService) ConfirmRefs(ctx context.Context, refIDs []string) (*BlobConfirmRefsResponse, error) {
	if s == nil || s.client == nil || len(refIDs) == 0 {
		return &BlobConfirmRefsResponse{}, nil
	}
	var resp *BlobConfirmRefsResponse
	err := s.runWithRetry(ctx, func() error {
		r, cErr := s.client.ConfirmRefs(ctx, refIDs)
		if cErr != nil {
			return cErr
		}
		resp = r
		return nil
	})
	return resp, err
}

func (s *BlobSyncService) ReleaseRef(ctx context.Context, refID string) error {
	if s == nil || s.client == nil || refID == "" {
		return nil
	}
	err := s.runWithRetry(ctx, func() error {
		return s.client.ReleaseRef(ctx, refID)
	})
	if err == nil {
		s.invalidateUsageCache()
	}
	return err
}

func (s *BlobSyncService) invalidateUsageCache() {
	s.usageMu.Lock()
	s.cachedUsage = nil
	s.usageMu.Unlock()
}

// GetUsage returns cloud blob usage and per-plugin breakdown, cached for 60 seconds unless forceRefresh is true.
func (s *BlobSyncService) GetUsage(ctx context.Context, forceRefresh bool) (BlobUsageResponse, error) {
	if s == nil || s.client == nil {
		return BlobUsageResponse{}, errors.New("blob sync service is not configured")
	}
	s.usageMu.Lock()
	if !forceRefresh && s.cachedUsage != nil && time.Since(s.usageCachedAt) < blobUsageCacheTTL {
		copyVal := *s.cachedUsage
		s.usageMu.Unlock()
		return copyVal, nil
	}
	s.usageMu.Unlock()

	resp, err := s.client.GetUsage(ctx)
	if err != nil {
		return BlobUsageResponse{}, err
	}
	s.usageMu.Lock()
	s.cachedUsage = resp
	s.usageCachedAt = time.Now()
	s.usageMu.Unlock()
	return *resp, nil
}

// Cleanup releases cloud blob references for a specific plugin or all plugins.
func (s *BlobSyncService) Cleanup(ctx context.Context, scope BlobCleanupScope, sourcePluginID string) (int, error) {
	if s == nil || s.client == nil {
		return 0, errors.New("blob sync service is not configured")
	}
	released, err := s.client.Cleanup(ctx, scope, sourcePluginID)
	if err == nil {
		s.invalidateUsageCache()
	}
	return released, err
}

// LocalCacheStats returns the local LRU blob cache usage.
func (s *BlobSyncService) LocalCacheStats() BlobLocalCacheStats {
	if s == nil || s.cache == nil {
		return BlobLocalCacheStats{LimitBytes: DefaultBlobCacheMaxBytes}
	}
	return s.cache.Stats()
}

// ClearLocalCache removes all unprotected local cached blobs.
func (s *BlobSyncService) ClearLocalCache() (int64, error) {
	if s == nil || s.cache == nil {
		return 0, nil
	}
	return s.cache.Clear()
}

// EnqueueFileUpload persists an upload task for (account, pluginID, relSlash) unless the plugin is excluded, and wakes the background worker.
func (s *BlobSyncService) EnqueueFileUpload(ctx context.Context, pluginID, relSlash, localPath string, retention BlobRetentionClass, filename string) bool {
	if s == nil || s.queue == nil || s.IsPluginExcluded(ctx, pluginID) {
		return false
	}
	s.queue.EnqueueUpload(s.accountID(ctx), int(s.lastSyncGeneration.Load()), pluginID, relSlash, localPath, retention, filename)
	s.triggerWorker()
	return true
}

// CancelFileSyncAndRelease bumps the path version to discard any in-flight upload and queues ref release if needed.
// When settingKey and deleteWriteTs are provided, the remote ref release waits until that delete oplog syncs.
func (s *BlobSyncService) CancelFileSyncAndRelease(ctx context.Context, pluginID, relSlash, existingRefID, settingKey string, deleteWriteTs int64) {
	if s == nil || s.queue == nil {
		return
	}
	acctID := s.accountID(ctx)
	s.queue.BumpFileVersionAndCancelUploads(acctID, pluginID, relSlash)
	if existingRefID != "" {
		waitForOplog := settingKey != "" && deleteWriteTs > 0
		s.queue.EnqueueRelease(acctID, int(s.lastSyncGeneration.Load()), existingRefID, pluginID, settingKey, deleteWriteTs, waitForOplog)
	}
	s.triggerWorker()
}

// HasPendingUpload reports whether a file currently has a queued upload task for the active account.
func (s *BlobSyncService) HasPendingUpload(ctx context.Context, pluginID, relSlash string) bool {
	if s == nil || s.queue == nil {
		return false
	}
	return s.queue.HasPendingUpload(s.accountID(ctx), pluginID, relSlash)
}

// LastFileError returns the last terminal upload/commit error recorded for (account, pluginID, relSlash).
func (s *BlobSyncService) LastFileError(ctx context.Context, pluginID, relSlash string) string {
	if s == nil || s.queue == nil {
		return ""
	}
	return s.queue.LastFileError(s.accountID(ctx), pluginID, relSlash)
}

// NotifyOplogsSynced unblocks queued BlobTaskConfirm and delete-gated BlobTaskRelease items whose oplogs pushed.
func (s *BlobSyncService) NotifyOplogsSynced(ctx context.Context, syncedChanges []CloudSyncChange) {
	if s == nil || s.queue == nil {
		return
	}
	if s.queue.MarkOplogsSynced(s.accountID(ctx), syncedChanges) > 0 {
		s.triggerWorker()
	}
}

func (s *BlobSyncService) triggerWorker() {
	if s == nil || s.wakeCh == nil {
		return
	}
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// StartWorker runs the durable background queue processor until ctx is cancelled.
func (s *BlobSyncService) StartWorker(ctx context.Context) {
	if s == nil || s.queue == nil {
		return
	}
	s.workerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			s.ProcessPendingTasksOnce(ctx)
			for {
				select {
				case <-ctx.Done():
					return
				case <-s.wakeCh:
					s.ProcessPendingTasksOnce(ctx)
				case <-ticker.C:
					s.ProcessPendingTasksOnce(ctx)
				}
			}
		}()
	})
}

// ProcessPendingTasksOnce executes all currently due tasks for the active account and generation.
func (s *BlobSyncService) ProcessPendingTasksOnce(ctx context.Context) int {
	if s == nil || s.queue == nil {
		return 0
	}
	acctID := s.accountID(ctx)
	activeGen := int(s.lastSyncGeneration.Load())
	if activeGen <= 0 && s.queue.HasAnyTasksForAccount(acctID) {
		if s.client == nil {
			return 0
		}
		tok, err := s.client.AcquireToken(ctx, false)
		if err != nil || tok.SyncGeneration <= 0 {
			return 0
		}
		activeGen = tok.SyncGeneration
		s.lastSyncGeneration.Store(int64(activeGen))
	}
	due := s.queue.SnapshotDue(time.Now().UnixMilli(), acctID, activeGen)
	processed := 0
	for _, task := range due {
		if ctx.Err() != nil {
			break
		}
		switch task.Kind {
		case BlobTaskUpload:
			if s.IsPluginExcluded(ctx, task.PluginID) {
				if task.UploadedRef != nil && task.UploadedRef.RefID != "" {
					s.queue.EnqueueRelease(acctID, task.SyncGeneration, task.UploadedRef.RefID, "", "", 0, false)
				}
				s.queue.Complete(task.ID)
				processed++
				continue
			}
			s.processUploadTask(ctx, task)
		case BlobTaskConfirm:
			s.processConfirmTask(ctx, task)
		case BlobTaskRelease:
			s.processReleaseTask(ctx, task)
		default:
			s.queue.Complete(task.ID)
		}
		processed++
	}
	return processed
}

func (s *BlobSyncService) nextTaskBackoff(attempts int) int64 {
	delays := s.RetryDelays
	if len(delays) == 0 {
		delays = blobRetryBackoffs
	}
	idx := attempts - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(delays) {
		idx = len(delays) - 1
	}
	wait := delays[idx]
	if wait > 10*time.Millisecond {
		wait = time.Duration(float64(wait) * (0.85 + 0.30*rand.Float64()))
	}
	return time.Now().Add(wait).UnixMilli()
}

func isPermanentBlobTaskError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrBlobTooLarge) {
		return true
	}
	var httpErr *BlobHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone, http.StatusRequestEntityTooLarge:
			return true
		}
	}
	return false
}

func (s *BlobSyncService) processUploadTask(ctx context.Context, task BlobTask) {
	activeAcct := s.accountID(ctx)
	if task.AccountID != "" && activeAcct != "" && task.AccountID != activeAcct {
		return
	}
	taskAcct := task.AccountID
	if taskAcct == "" {
		taskAcct = activeAcct
	}
	if s.IsPluginExcluded(ctx, task.PluginID) {
		if task.UploadedRef != nil && task.UploadedRef.RefID != "" {
			s.queue.EnqueueRelease(taskAcct, task.SyncGeneration, task.UploadedRef.RefID, "", "", 0, false)
		}
		s.queue.Complete(task.ID)
		return
	}
	if s.queue.CurrentFileVersion(taskAcct, task.PluginID, task.RelPath) != task.Version {
		if task.UploadedRef != nil && task.UploadedRef.RefID != "" {
			s.queue.EnqueueRelease(taskAcct, task.SyncGeneration, task.UploadedRef.RefID, "", "", 0, false)
		}
		s.queue.Complete(task.ID)
		return
	}

	s.commitHandlerMu.RLock()
	handler := s.onUploadCommitted
	s.commitHandlerMu.RUnlock()
	if handler == nil {
		// Defer until startup/plugin commit handler is registered without dropping or releasing the task.
		attempts := task.Attempts + 1
		s.queue.Reschedule(task.ID, attempts, s.nextTaskBackoff(attempts), "commit handler not ready")
		return
	}

	var ref BlobRef
	syncGen := task.SyncGeneration
	if task.UploadedRef != nil && task.UploadedRef.BlobID != "" {
		ref = *task.UploadedRef
	} else {
		uploaded, err := s.UploadFile(ctx, BlobUploadOptions{
			LocalPath:      task.LocalPath,
			SourcePluginID: task.PluginID,
			RetentionClass: task.RetentionClass,
			Filename:       task.Filename,
		})
		if err != nil {
			if isPermanentBlobTaskError(err) || task.Attempts >= 5 {
				util.GetLogger().Warn(ctx, fmt.Sprintf("blob upload task %s permanently failed for %s/%s: %s", task.ID, task.PluginID, task.RelPath, err.Error()))
				s.queue.RecordFileError(taskAcct, task.PluginID, task.RelPath, err.Error())
				s.queue.Complete(task.ID)
				return
			}
			attempts := task.Attempts + 1
			s.queue.Reschedule(task.ID, attempts, s.nextTaskBackoff(attempts), err.Error())
			return
		}
		ref = uploaded
		syncGen = int(s.lastSyncGeneration.Load())
		s.queue.SetUploadResult(task.ID, ref, syncGen)
	}

	// Re-check account, generation & file version after upload: if overwritten, deleted, or switched, handle cleanly.
	curGen := int(s.lastSyncGeneration.Load())
	if s.accountID(ctx) != taskAcct || (curGen > 0 && syncGen > 0 && syncGen < curGen) {
		return
	}
	if s.IsPluginExcluded(ctx, task.PluginID) {
		if task.UploadedRef != nil && task.UploadedRef.RefID != "" {
			s.queue.EnqueueRelease(taskAcct, task.SyncGeneration, task.UploadedRef.RefID, "", "", 0, false)
		}
		s.queue.Complete(task.ID)
		return
	}
	if s.queue.CurrentFileVersion(taskAcct, task.PluginID, task.RelPath) != task.Version {
		s.queue.EnqueueRelease(taskAcct, syncGen, ref.RefID, "", "", 0, false)
		s.queue.Complete(task.ID)
		s.triggerWorker()
		return
	}

	settingKey, previousRefID, writeTs, outcome := handler(ctx, task.PluginID, task.RelPath, ref)
	switch outcome {
	case BlobCommitNotReady:
		// Keep UploadedRef persisted so restart/plugin load retries commit without re-uploading.
		attempts := task.Attempts + 1
		s.queue.Reschedule(task.ID, attempts, s.nextTaskBackoff(attempts), "plugin not ready")
		return
	case BlobCommitFailed:
		s.queue.RecordFileError(taskAcct, task.PluginID, task.RelPath, "failed to persist blob reference")
		s.queue.EnqueueRelease(taskAcct, syncGen, ref.RefID, "", "", 0, false)
		s.queue.Complete(task.ID)
		s.triggerWorker()
		return
	case BlobCommitSucceeded:
		if info, statErr := os.Stat(task.LocalPath); statErr == nil {
			s.queue.RecordMaterialization(taskAcct, syncGen, task.PluginID, task.RelPath, ref.BlobID, info.Size(), info.ModTime().UnixNano())
		}
		s.queue.EnqueueConfirm(taskAcct, syncGen, task.PluginID, task.RelPath, settingKey, ref.RefID, ref.BlobID, previousRefID, writeTs)
		s.queue.Complete(task.ID)
		s.triggerWorker()
	}
}

func (s *BlobSyncService) processConfirmTask(ctx context.Context, task BlobTask) {
	activeAcct := s.accountID(ctx)
	activeGen := int(s.lastSyncGeneration.Load())
	if (task.AccountID != "" && activeAcct != "" && task.AccountID != activeAcct) || (activeGen > 0 && task.SyncGeneration > 0 && task.SyncGeneration < activeGen) {
		return
	}

	resp, err := s.ConfirmRefs(ctx, []string{task.RefID})
	if err == nil {
		confirmedActive := false
		if resp != nil && len(resp.Items) > 0 {
			for _, item := range resp.Items {
				if item.RefID == task.RefID && item.Status == BlobConfirmRefStatusActive {
					confirmedActive = true
					break
				}
			}
		} else if resp != nil && resp.Confirmed > 0 {
			confirmedActive = true
		}

		if confirmedActive {
			if task.PreviousRefID != "" && task.PreviousRefID != task.RefID {
				s.queue.EnqueueRelease(task.AccountID, task.SyncGeneration, task.PreviousRefID, "", "", 0, false)
			}
			s.queue.Complete(task.ID)
			s.triggerWorker()
			return
		}

		// Ref was released or expired before confirm: NEVER release PreviousRefID!
		util.GetLogger().Warn(ctx, fmt.Sprintf("blob confirm ref %s was not active on server; preserving previous ref %s", task.RefID, task.PreviousRefID))
		if task.PluginID != "" && task.RelPath != "" {
			s.queue.RecordFileError(task.AccountID, task.PluginID, task.RelPath, "cloud blob ref expired before confirmation")
		}
		s.queue.Complete(task.ID)
		return
	}
	if isPermanentBlobTaskError(err) {
		util.GetLogger().Warn(ctx, fmt.Sprintf("blob confirm task %s dropped (%s): %s", task.ID, task.RefID, err.Error()))
		s.queue.Complete(task.ID)
		return
	}
	attempts := task.Attempts + 1
	s.queue.Reschedule(task.ID, attempts, s.nextTaskBackoff(attempts), err.Error())
}

func (s *BlobSyncService) processReleaseTask(ctx context.Context, task BlobTask) {
	activeAcct := s.accountID(ctx)
	activeGen := int(s.lastSyncGeneration.Load())
	if (task.AccountID != "" && activeAcct != "" && task.AccountID != activeAcct) || (activeGen > 0 && task.SyncGeneration > 0 && task.SyncGeneration < activeGen) {
		return
	}
	err := s.ReleaseRef(ctx, task.RefID)
	if err == nil || isPermanentBlobTaskError(err) {
		s.queue.Complete(task.ID)
		return
	}
	attempts := task.Attempts + 1
	s.queue.Reschedule(task.ID, attempts, s.nextTaskBackoff(attempts), err.Error())
}
