package cloudsync

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeBlobTokenProvider struct {
	baseURL string
	calls   atomic.Int32
}

func (f *fakeBlobTokenProvider) FetchBlobToken(_ context.Context, _ string) (*BlobTokenResponse, error) {
	f.calls.Add(1)
	return &BlobTokenResponse{
		Token:          "test-blob-jwt",
		ExpiresAt:      time.Now().Add(10 * time.Minute).UnixMilli(),
		BlobBaseURL:    f.baseURL,
		Plan:           BlobPlanPaid,
		SyncGeneration: 1,
	}, nil
}

type fakeBlobKeyProvider struct {
	key []byte
}

func (k fakeBlobKeyProvider) GetLatestKey(context.Context) ([]byte, int, error) {
	return k.key, 1, nil
}

func (k fakeBlobKeyProvider) GetKey(_ context.Context, version int) ([]byte, error) {
	if version != 1 {
		return nil, os.ErrNotExist
	}
	return k.key, nil
}

func TestBlobSyncServiceUploadDownloadSingleflightAndCache(t *testing.T) {
	masterKey := make([]byte, 32)
	_, err := io.ReadFull(rand.Reader, masterKey)
	require.NoError(t, err)

	var putCalls atomic.Int32
	var getCalls atomic.Int32
	var usageCalls atomic.Int32
	stored := make(map[string]struct {
		body       []byte
		wrappedDek string
		keyVersion string
		encSize    string
		rawSize    string
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/dedup-attach":
			_ = json.NewEncoder(w).Encode(map[string]any{"hit": false})
		case r.Method == http.MethodPut:
			putCalls.Add(1)
			blobID := filepath.Base(r.URL.Path)
			b, _ := io.ReadAll(r.Body)
			stored[blobID] = struct {
				body       []byte
				wrappedDek string
				keyVersion string
				encSize    string
				rawSize    string
			}{
				body:       b,
				wrappedDek: r.Header.Get("X-Wox-Wrapped-Dek"),
				keyVersion: r.Header.Get("X-Wox-Key-Version"),
				encSize:    r.Header.Get("X-Wox-Enc-Size"),
				rawSize:    r.Header.Get("X-Wox-Raw-Size"),
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"blob_id": blobID, "status": "provisional"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/blobs/usage":
			usageCalls.Add(1)
			_ = json.NewEncoder(w).Encode(BlobUsageResponse{
				QuotaBytes:                 1024 * 1024 * 1024,
				UsedBytes:                  65536,
				SoftDeleteRetentionSeconds: 21600,
				Plan:                       BlobPlanPaid,
				Plugins:                    []BlobPluginUsage{{SourcePluginID: "notes", QuotaBytes: 65536, RawBytes: 100, FileCount: 1}},
			})
		case r.Method == http.MethodGet:
			getCalls.Add(1)
			blobID := filepath.Base(r.URL.Path)
			item, ok := stored[blobID]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("X-Wox-Wrapped-Dek", item.wrappedDek)
			w.Header().Set("X-Wox-Key-Version", item.keyVersion)
			w.Header().Set("X-Wox-Enc-Size", item.encSize)
			w.Header().Set("X-Wox-Raw-Size", item.rawSize)
			_, _ = w.Write(item.body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	srcFile := filepath.Join(tmpDir, "hello.txt")
	plain := []byte("hello wox blob sync service! ")
	require.NoError(t, os.WriteFile(srcFile, plain, 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: masterKey}, func(context.Context) string { return "acct_1" }, filepath.Join(tmpDir, "cache"))
	svc.RetryDelays = []time.Duration{5 * time.Millisecond}

	ref, err := svc.UploadFile(context.Background(), BlobUploadOptions{
		LocalPath:      srcFile,
		SourcePluginID: "notes",
		RetentionClass: BlobRetentionDurable,
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), putCalls.Load())

	// Clear local cache so EnsureLocal must download, then fire 5 concurrent EnsureLocal calls -> singleflight coalesces to 1 GET!
	_, err = svc.ClearLocalCache()
	require.NoError(t, err)

	errCh := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func() {
			_, gErr := svc.EnsureLocal(context.Background(), ref, "")
			errCh <- gErr
		}()
	}
	for i := 0; i < 5; i++ {
		require.NoError(t, <-errCh)
	}
	require.Equal(t, int32(1), getCalls.Load())

	// Subsequent EnsureLocal hits local cache (0 extra GET)
	destPath := filepath.Join(tmpDir, "restored.txt")
	outPath, err := svc.EnsureLocal(context.Background(), ref, destPath)
	require.NoError(t, err)
	require.Equal(t, destPath, outPath)
	got, err := os.ReadFile(destPath)
	require.NoError(t, err)
	require.Equal(t, plain, got)
	require.Equal(t, int32(1), getCalls.Load())

	// GetUsage caches for 60s unless forceRefresh=true
	usage, err := svc.GetUsage(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, int64(21600), usage.SoftDeleteRetentionSeconds)
	_, err = svc.GetUsage(context.Background(), false)
	require.NoError(t, err)
	_, err = svc.GetUsage(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, int32(1), usageCalls.Load())
	_, err = svc.GetUsage(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, int32(2), usageCalls.Load())
}

func TestBlobSyncServiceStopsOn4xxAndTripsCircuitBreakerOn5xx(t *testing.T) {
	var attempts atomic.Int32
	statusCode := atomic.Int32{}
	statusCode.Store(http.StatusRequestEntityTooLarge)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(int(statusCode.Load()))
		_, _ = w.Write([]byte(`{"code":"blob_quota_exceeded"}`))
	}))
	defer server.Close()

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, t.TempDir())
	svc.RetryDelays = []time.Duration{2 * time.Millisecond, 2 * time.Millisecond}

	// 413 stops immediately on attempt 1
	err := svc.runWithRetry(context.Background(), func() error {
		_, cErr := client.ConfirmRefs(context.Background(), []string{"11111111-1111-4111-8111-111111111111"})
		return cErr
	})
	require.Error(t, err)
	require.Equal(t, int32(1), attempts.Load())

	// 5 consecutive 500s open circuit breaker
	statusCode.Store(http.StatusInternalServerError)
	svc.RetryDelays = []time.Duration{time.Millisecond}
	for i := 0; i < 3; i++ {
		_ = svc.runWithRetry(context.Background(), func() error {
			_, cErr := client.ConfirmRefs(context.Background(), []string{"11111111-1111-4111-8111-111111111111"})
			return cErr
		})
	}
	err = svc.checkCircuitBreaker()
	require.Error(t, err)
}

func TestBlobTaskQueueOplogConfirmAndRestartPersistence(t *testing.T) {
	var confirmCalls atomic.Int32
	var confirmedRefs []string
	var mu sync.Mutex
	failConfirm := atomic.Bool{}
	failConfirm.Store(true)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/dedup-attach":
			_, _ = w.Write([]byte(`{"hit":false}`))
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/blobs/"):
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"blob_id":"%s","ref_id":"%s","enc_size":100,"quota_size":65536,"raw_size":5,"status":"provisional"}`,
				strings.TrimPrefix(r.URL.Path, "/v1/blobs/"), r.Header.Get("X-Wox-Ref-Id"))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/refs/confirm":
			confirmCalls.Add(1)
			if failConfirm.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			var body struct {
				RefIDs []string `json:"ref_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			confirmedRefs = append(confirmedRefs, body.RefIDs...)
			mu.Unlock()
			items := make([]BlobConfirmRefItem, 0, len(body.RefIDs))
			for _, id := range body.RefIDs {
				items = append(items, BlobConfirmRefItem{RefID: id, Status: BlobConfirmRefStatusActive})
			}
			_ = json.NewEncoder(w).Encode(BlobConfirmRefsResponse{Confirmed: len(items), Items: items})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "note.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("hello"), 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, tmpDir)
	svc.SetQueuePath(queuePath)
	svc.RetryDelays = []time.Duration{time.Millisecond}
	svc.SetUploadCommitHandler(func(_ context.Context, _ string, relSlash string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		return "__wox_blob_file:" + relSlash, "", 1000, BlobCommitSucceeded
	})

	svc.EnqueueFileUpload(context.Background(), "notes", "attachments/note.txt", localFile, BlobRetentionDurable, "note.txt")
	svc.ProcessPendingTasksOnce(context.Background())

	// Confirm must stay blocked until main oplog push reports EntityPluginSetting synced.
	svc.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(0), confirmCalls.Load())

	svc.NotifyOplogsSynced(context.Background(), []CloudSyncChange{
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "__wox_blob_file:attachments/note.txt", Op: OpUpsert, ClientTs: 1000},
	})
	// Confirm fails with 503 across inner retries; task stays persisted on disk.
	svc.ProcessPendingTasksOnce(context.Background())
	failedCalls := confirmCalls.Load()
	require.GreaterOrEqual(t, failedCalls, int32(1))

	// Simulate app restart by constructing a new BlobSyncService pointing at the same queuePath.
	failConfirm.Store(false)
	svc2 := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, t.TempDir())
	svc2.SetQueuePath(queuePath)
	svc2.RetryDelays = []time.Duration{time.Millisecond}
	time.Sleep(5 * time.Millisecond)
	svc2.ProcessPendingTasksOnce(context.Background())

	require.Equal(t, failedCalls+1, confirmCalls.Load())
	mu.Lock()
	require.Len(t, confirmedRefs, 1)
	mu.Unlock()
}

func TestBlobTaskQueueMidUploadDeleteAndOverwriteRaces(t *testing.T) {
	var releasedRefs []string
	var releaseMu sync.Mutex
	uploadStarted := make(chan struct{})
	releaseUpload := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/dedup-attach":
			_, _ = w.Write([]byte(`{"hit":false}`))
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/blobs/"):
			select {
			case uploadStarted <- struct{}{}:
			default:
			}
			<-releaseUpload
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"blob_id":"%s","ref_id":"%s","enc_size":100,"quota_size":65536,"raw_size":5,"status":"provisional"}`,
				strings.TrimPrefix(r.URL.Path, "/v1/blobs/"), r.Header.Get("X-Wox-Ref-Id"))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/blobs/refs/"):
			releaseMu.Lock()
			releasedRefs = append(releasedRefs, strings.TrimPrefix(r.URL.Path, "/v1/blobs/refs/"))
			releaseMu.Unlock()
			_, _ = w.Write([]byte(`{"released":true}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	localFile := filepath.Join(tmpDir, "a.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("v1"), 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, tmpDir)
	committedCount := atomic.Int32{}
	svc.SetUploadCommitHandler(func(_ context.Context, _ string, relSlash string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		committedCount.Add(1)
		return "__wox_blob_file:" + relSlash, "", 1000, BlobCommitSucceeded
	})

	svc.EnqueueFileUpload(context.Background(), "notes", "a.txt", localFile, BlobRetentionDurable, "a.txt")
	done := make(chan struct{})
	go func() {
		svc.ProcessPendingTasksOnce(context.Background())
		close(done)
	}()
	<-uploadStarted
	// Delete file mid-upload!
	svc.CancelFileSyncAndRelease(context.Background(), "notes", "a.txt", "", "", 0)
	close(releaseUpload)
	<-done

	// Stale upload must NOT commit setting, and must queue & execute ReleaseRef for its orphaned ref.
	require.Equal(t, int32(0), committedCount.Load())
	svc.ProcessPendingTasksOnce(context.Background())
	releaseMu.Lock()
	require.Len(t, releasedRefs, 1)
	releaseMu.Unlock()
}

func TestBlobUploadPreReadSizeLimitAndSemaphore(t *testing.T) {
	tmpDir := t.TempDir()
	oversized := filepath.Join(tmpDir, "big.bin")
	f, err := os.Create(oversized)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(MaxBlobRawBytes+1))
	require.NoError(t, f.Close())

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: "http://127.0.0.1:0"}, nil, &http.Client{})
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, tmpDir)
	_, err = svc.UploadFile(context.Background(), BlobUploadOptions{
		LocalPath:      oversized,
		SourcePluginID: "notes",
	})
	require.ErrorIs(t, err, ErrBlobTooLarge)

	// Verify uploadSem blocks BEFORE os.ReadFile / encryption when 2 slots are held.
	small := filepath.Join(tmpDir, "small.txt")
	require.NoError(t, os.WriteFile(small, []byte("ok"), 0o600))
	svc.uploadSem <- struct{}{}
	svc.uploadSem <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = svc.UploadFile(ctx, BlobUploadOptions{
		LocalPath:      small,
		SourcePluginID: "notes",
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	<-svc.uploadSem
	<-svc.uploadSem
}

func TestBlobTaskQueueRestartUploadBeforePluginReady(t *testing.T) {
	var putCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/dedup-attach":
			_, _ = w.Write([]byte(`{"hit":false}`))
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/blobs/"):
			putCalls.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"blob_id":"%s","ref_id":"%s","enc_size":100,"quota_size":65536,"raw_size":5,"status":"provisional"}`,
				strings.TrimPrefix(r.URL.Path, "/v1/blobs/"), r.Header.Get("X-Wox-Ref-Id"))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "fav.png")
	require.NoError(t, os.WriteFile(localFile, []byte("png"), 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc1 := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, tmpDir)
	svc1.SetQueuePath(queuePath)
	svc1.EnqueueFileUpload(context.Background(), "clipboard", "favorites/fav.png", localFile, BlobRetentionDurable, "fav.png")

	// Restart 1: handler is nil -> upload task must survive (never dropped or turned into release).
	svc2 := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, t.TempDir())
	svc2.SetQueuePath(queuePath)
	svc2.RetryDelays = []time.Duration{time.Millisecond}
	svc2.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(0), putCalls.Load())
	require.True(t, svc2.HasPendingUpload(context.Background(), "clipboard", "favorites/fav.png"))

	// Handler returns BlobCommitNotReady -> uploads once, persists UploadedRef, does NOT re-upload when ready.
	ready := atomic.Bool{}
	committed := atomic.Int32{}
	svc2.SetUploadCommitHandler(func(_ context.Context, _ string, relSlash string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		if !ready.Load() {
			return "", "", 0, BlobCommitNotReady
		}
		committed.Add(1)
		return "__wox_blob_file:" + relSlash, "", 1000, BlobCommitSucceeded
	})
	time.Sleep(5 * time.Millisecond)
	svc2.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(1), putCalls.Load())
	require.Equal(t, int32(0), committed.Load())
	require.True(t, svc2.HasPendingUpload(context.Background(), "clipboard", "favorites/fav.png"))

	ready.Store(true)
	time.Sleep(5 * time.Millisecond)
	svc2.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(1), putCalls.Load())
	require.Equal(t, int32(1), committed.Load())
}

func TestBlobTaskQueueAccountAndGenerationIsolation(t *testing.T) {
	var putCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			putCalls.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "secret.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("a"), 0o600))

	activeAcct := "acct_A"
	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return activeAcct }, tmpDir)
	svc.SetQueuePath(queuePath)
	svc.lastSyncGeneration.Store(1)
	svc.SetUploadCommitHandler(func(_ context.Context, _ string, relSlash string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		return "__wox_blob_file:" + relSlash, "", 1000, BlobCommitSucceeded
	})

	svc.EnqueueFileUpload(context.Background(), "notes", "secret.txt", localFile, BlobRetentionDurable, "secret.txt")

	// Switch to Account B: Account A's upload must NOT run under Account B.
	activeAcct = "acct_B"
	svc.ResetAccountState()
	svc.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(0), putCalls.Load())

	// Switch back to Account A with bumped generation 2 -> old generation 1 task is retired cleanly.
	activeAcct = "acct_A"
	svc.lastSyncGeneration.Store(2)
	svc.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(0), putCalls.Load())
	require.False(t, svc.HasPendingUpload(context.Background(), "notes", "secret.txt"))
}

func TestBlobTaskQueueDeferredOldRefAndExactOplogTimestamp(t *testing.T) {
	var events []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/dedup-attach":
			_, _ = w.Write([]byte(`{"hit":false}`))
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/blobs/"):
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"blob_id":"%s","ref_id":"%s","enc_size":100,"quota_size":65536,"raw_size":2,"status":"provisional"}`,
				strings.TrimPrefix(r.URL.Path, "/v1/blobs/"), r.Header.Get("X-Wox-Ref-Id"))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/refs/confirm":
			var body struct {
				RefIDs []string `json:"ref_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			events = append(events, "confirm:"+strings.Join(body.RefIDs, ","))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"confirmed":1}`))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/blobs/refs/"):
			mu.Lock()
			events = append(events, "release:"+strings.TrimPrefix(r.URL.Path, "/v1/blobs/refs/"))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"released":true}`))
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	localFile := filepath.Join(tmpDir, "doc.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("v2"), 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, nil, tmpDir)
	svc.SetUploadCommitHandler(func(_ context.Context, _ string, relSlash string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		return "__wox_blob_file:" + relSlash, "ref-old", 2000, BlobCommitSucceeded
	})

	svc.EnqueueFileUpload(context.Background(), "notes", "doc.txt", localFile, BlobRetentionDurable, "doc.txt")
	svc.ProcessPendingTasksOnce(context.Background())

	// Older oplog push (ClientTs=1000 < 2000) must NOT unblock confirm or release ref-old!
	svc.NotifyOplogsSynced(context.Background(), []CloudSyncChange{
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "__wox_blob_file:doc.txt", Op: OpUpsert, ClientTs: 1000},
	})
	svc.ProcessPendingTasksOnce(context.Background())
	mu.Lock()
	require.Empty(t, events)
	mu.Unlock()

	// Matching oplog push (ClientTs=2000) unblocks confirm, AND ONLY AFTER confirm succeeds is ref-old released.
	svc.NotifyOplogsSynced(context.Background(), []CloudSyncChange{
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "__wox_blob_file:doc.txt", Op: OpUpsert, ClientTs: 2000},
	})
	svc.ProcessPendingTasksOnce(context.Background())
	svc.ProcessPendingTasksOnce(context.Background())
	mu.Lock()
	require.Len(t, events, 2)
	require.True(t, strings.HasPrefix(events[0], "confirm:"))
	require.Equal(t, "release:ref-old", events[1])
	mu.Unlock()
}

type coldStartGenTokenProvider struct {
	baseURL string
	gen     int
	calls   atomic.Int32
}

func (f *coldStartGenTokenProvider) FetchBlobToken(_ context.Context, _ string) (*BlobTokenResponse, error) {
	f.calls.Add(1)
	return &BlobTokenResponse{
		Token:          "test-blob-jwt",
		ExpiresAt:      time.Now().Add(10 * time.Minute).UnixMilli(),
		BlobBaseURL:    f.baseURL,
		Plan:           BlobPlanPaid,
		SyncGeneration: f.gen,
	}, nil
}

func TestBlobConfirmReleasedOrMissingPreservesOldRefAndActiveIdempotentReleases(t *testing.T) {
	var mu sync.Mutex
	var events []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs/refs/confirm":
			var body struct {
				RefIDs []string `json:"ref_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			items := make([]BlobConfirmRefItem, 0, len(body.RefIDs))
			confirmed := 0
			for _, id := range body.RefIDs {
				mu.Lock()
				events = append(events, "confirm:"+id)
				mu.Unlock()
				switch id {
				case "ref-new-released":
					items = append(items, BlobConfirmRefItem{RefID: id, Status: BlobConfirmRefStatusReleased})
				case "ref-new-missing":
					items = append(items, BlobConfirmRefItem{RefID: id, Status: BlobConfirmRefStatusNotFound})
				case "ref-new-active-idempotent":
					// Simulate retry where confirmed==0 in count, but status is already active
					items = append(items, BlobConfirmRefItem{RefID: id, Status: BlobConfirmRefStatusActive})
				}
			}
			_ = json.NewEncoder(w).Encode(BlobConfirmRefsResponse{Confirmed: confirmed, Items: items})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/blobs/refs/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/blobs/refs/")
			mu.Lock()
			events = append(events, "release:"+id)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"released":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)

	q := svc.queue
	nowTs := time.Now().UnixMilli()
	// Released new ref must NOT release old ref
	q.EnqueueConfirm("acct-1", 1, "notes", "a.png", "k1", "ref-new-released", "blob-1", "ref-old-keep-1", nowTs)
	// Missing new ref must NOT release old ref
	q.EnqueueConfirm("acct-1", 1, "notes", "b.png", "k2", "ref-new-missing", "blob-2", "ref-old-keep-2", nowTs)
	// Already-active idempotent ref MUST release old ref even when confirmed==0
	q.EnqueueConfirm("acct-1", 1, "notes", "c.png", "k3", "ref-new-active-idempotent", "blob-3", "ref-old-release", nowTs)

	q.MarkOplogsSynced("acct-1", []CloudSyncChange{
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "k1", Op: OpUpsert, ClientTs: nowTs},
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "k2", Op: OpUpsert, ClientTs: nowTs},
		{EntityType: EntityPluginSetting, PluginID: "notes", Key: "k3", Op: OpUpsert, ClientTs: nowTs},
	})

	svc.ProcessPendingTasksOnce(context.Background())
	// Run once more to process any enqueued release task
	svc.ProcessPendingTasksOnce(context.Background())

	mu.Lock()
	defer mu.Unlock()
	require.Contains(t, events, "confirm:ref-new-released")
	require.Contains(t, events, "confirm:ref-new-missing")
	require.Contains(t, events, "confirm:ref-new-active-idempotent")
	require.Contains(t, events, "release:ref-old-release")
	require.NotContains(t, events, "release:ref-old-keep-1")
	require.NotContains(t, events, "release:ref-old-keep-2")
}

func TestBlobColdStartGenerationVerifiedBeforePersistedTaskRuns(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "note.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("hello"), 0o600))

	// Persist a generation-1 task that already uploaded a ref before restart
	q0 := NewBlobTaskQueue(queuePath)
	_, taskID := q0.EnqueueUpload("acct-1", 1, "notes", "note.txt", localFile, BlobRetentionDurable, "note.txt")
	q0.SetUploadResult(taskID, BlobRef{
		BlobID:  "blob-gen1",
		RefID:   "ref-gen1",
		RawSize: 5,
	}, 1)

	// Cold start a fresh BlobSyncService where lastSyncGeneration == 0
	tp := &coldStartGenTokenProvider{baseURL: server.URL, gen: 2}
	client := NewBlobHTTPClient(tp, nil, server.Client())
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)

	var committed atomic.Int32
	svc.SetUploadCommitHandler(func(_ context.Context, _ string, _ string, _ BlobRef) (string, string, int64, BlobCommitOutcome) {
		committed.Add(1)
		return "k", "", 0, BlobCommitSucceeded
	})

	svc.ProcessPendingTasksOnce(context.Background())

	require.GreaterOrEqual(t, tp.calls.Load(), int32(1))
	require.Equal(t, int32(0), committed.Load(), "gen-1 persisted task must not commit after cold start discovers gen-2")
	require.False(t, svc.queue.HasAnyTasksForAccount("acct-1"), "stale gen-1 task should be retired")
}

type staticExclusionProvider struct {
	ids []string
}

func (p staticExclusionProvider) DisabledPluginIDs(context.Context) []string {
	return p.ids
}

type failingTokenProvider struct {
	err   error
	calls atomic.Int32
}

func (f *failingTokenProvider) FetchBlobToken(_ context.Context, _ string) (*BlobTokenResponse, error) {
	f.calls.Add(1)
	if f.err != nil {
		return nil, f.err
	}
	return &BlobTokenResponse{
		Token:          "ok",
		ExpiresAt:      time.Now().Add(10 * time.Minute).UnixMilli(),
		BlobBaseURL:    "https://blob.woxlauncher.com",
		Plan:           BlobPlanPaid,
		SyncGeneration: 1,
	}, nil
}

func TestBlobExcludedPluginSkipsEnqueueAndCancelsPendingWithoutDeletingFile(t *testing.T) {
	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "secret.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("keep-local"), 0o600))

	client := NewBlobHTTPClient(&fakeBlobTokenProvider{baseURL: "https://blob.woxlauncher.com"}, nil, nil)
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)

	// Enqueue while enabled, then exclude plugin before worker runs
	require.True(t, svc.EnqueueFileUpload(context.Background(), "notes", "secret.txt", localFile, BlobRetentionDurable, "secret.txt"))
	svc.SetExclusionProvider(staticExclusionProvider{ids: []string{"notes"}})
	require.False(t, svc.EnqueueFileUpload(context.Background(), "notes", "other.txt", localFile, BlobRetentionDurable, "other.txt"))

	// Seed generation so ProcessPendingTasksOnce does not need network
	svc.lastSyncGeneration.Store(1)
	svc.ProcessPendingTasksOnce(context.Background())

	require.False(t, svc.queue.HasPendingUpload("acct-1", "notes", "secret.txt"))
	got, err := os.ReadFile(localFile)
	require.NoError(t, err)
	require.Equal(t, "keep-local", string(got))
}

func TestBlobTokenFetchFailureAppliesBackoffAndResumesOnAuthChange(t *testing.T) {
	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "note.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("hello"), 0o600))

	tp := &failingTokenProvider{
		err: &CloudSyncRequestError{StatusCode: http.StatusForbidden, Code: "entitlement_expired", Message: "expired"},
	}
	client := NewBlobHTTPClient(tp, nil, nil)
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)
	require.True(t, svc.EnqueueFileUpload(context.Background(), "notes", "note.txt", localFile, BlobRetentionDurable, "note.txt"))

	for i := 0; i < 10; i++ {
		svc.ProcessPendingTasksOnce(context.Background())
	}
	require.Equal(t, int32(1), tp.calls.Load(), "403 token failure must back off instead of polling every tick")

	// Simulate subscription renewal / auth change clearing backoff
	tp.err = nil
	svc.NotifyAuthOrEntitlementChanged(context.Background())
	svc.ProcessPendingTasksOnce(context.Background())
	require.Equal(t, int32(2), tp.calls.Load())
}

func TestBlobHandleKeyResetCancelsGenerationZeroTasks(t *testing.T) {
	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	localFile := filepath.Join(tmpDir, "note.txt")
	require.NoError(t, os.WriteFile(localFile, []byte("hello"), 0o600))

	svc := NewBlobSyncService(nil, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)
	require.True(t, svc.EnqueueFileUpload(context.Background(), "notes", "note.txt", localFile, BlobRetentionDurable, "note.txt"))
	require.True(t, svc.queue.HasAnyTasksForAccount("acct-1"))

	svc.HandleKeyReset(context.Background(), 2)
	require.False(t, svc.queue.HasAnyTasksForAccount("acct-1"), "generation 0 task must be cancelled on key reset")
}

func TestBlobHTTPClientUnifiedTokenBackoffAcrossEndpoints(t *testing.T) {
	tmpDir := t.TempDir()
	queuePath := filepath.Join(tmpDir, "blob_queue.json")
	tp := &failingTokenProvider{
		err: &CloudSyncRequestError{StatusCode: http.StatusForbidden, Code: "entitlement_expired", Message: "expired"},
	}
	client := NewBlobHTTPClient(tp, nil, nil)
	svc := NewBlobSyncService(client, fakeBlobKeyProvider{key: make([]byte, 32)}, func(context.Context) string { return "acct-1" }, tmpDir)
	svc.SetQueuePath(queuePath)
	// Even when active generation is already known (>0), all endpoints share AcquireToken backoff.
	svc.lastSyncGeneration.Store(1)

	_, err1 := svc.GetUsage(context.Background(), true)
	require.Error(t, err1)
	_, err2 := svc.ConfirmRefs(context.Background(), []string{"11111111-1111-4111-8111-111111111111"})
	require.Error(t, err2)
	_, err3 := svc.EnsureLocal(context.Background(), BlobRef{BlobID: "blob-1"}, "")
	require.Error(t, err3)

	require.Equal(t, int32(1), tp.calls.Load(), "all endpoints must honor unified AcquireToken backoff")

	// Auth/entitlement change clears backoff and allows next FetchBlobToken call
	tp.err = nil
	svc.NotifyAuthOrEntitlementChanged(context.Background())
	_, err4 := client.AcquireToken(context.Background(), false)
	require.NoError(t, err4)
	require.Equal(t, int32(2), tp.calls.Load())
}
