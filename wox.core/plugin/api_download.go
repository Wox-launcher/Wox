package plugin

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	runtimedebug "runtime/debug"
	"strings"
	"sync"
	"time"
	"wox/network"
	"wox/util"
	"wox/util/processmemory"
	"wox/util/sqlitememory"
)

const (
	defaultDownloadMaxBytes     = int64(128 << 20)
	hardDownloadMaxBytes        = int64(256 << 20)
	downloadProgressInterval    = 350 * time.Millisecond
	downloadAttemptsPerURL      = 3
	maxDownloadPostProcessSteps = 10000
	downloadPostProcessYield    = 5 * time.Millisecond
)

// DownloadState is the lifecycle phase of a plugin download. The values are part of the wire contract.
type DownloadState string

const (
	DownloadStatePending     DownloadState = "pending"
	DownloadStateDownloading DownloadState = "downloading"
	DownloadStateVerifying   DownloadState = "verifying"
	DownloadStateCompleted   DownloadState = "completed"
	DownloadStateFailed      DownloadState = "failed"
	DownloadStateCanceled    DownloadState = "canceled"
)

func (s DownloadState) active() bool {
	return s == DownloadStatePending || s == DownloadStateDownloading || s == DownloadStateVerifying
}

// DownloadStatus is a snapshot of one download job.
type DownloadStatus struct {
	ID         string        `json:"ID"`
	State      DownloadState `json:"State"`
	BytesDone  int64         `json:"BytesDone"`
	BytesTotal int64         `json:"BytesTotal"`
	CacheKey   string        `json:"CacheKey"`
	Error      string        `json:"Error,omitempty"`
}

// StartDownloadOption describes a background download into the plugin's download cache.
type StartDownloadOption struct {
	ID           string            `json:"ID"`
	URL          string            `json:"URL"`
	FallbackURLs []string          `json:"FallbackURLs,omitempty"`
	Headers      map[string]string `json:"Headers,omitempty"`
	// CacheKey names the file inside <plugin cache>/downloads. It never becomes a path.
	CacheKey string `json:"CacheKey"`
	// Integrity is an SRI value such as sha512-<base64>; empty skips verification.
	Integrity string `json:"Integrity,omitempty"`
	MaxBytes  int64  `json:"MaxBytes,omitempty"`
	// OnProgress receives status changes from a background goroutine. After the download completes it
	// is called repeatedly while it returns true, so a plugin can post-process in short cooperative steps.
	OnProgress func(context.Context, DownloadStatus) bool `json:"-"`
}

// StartDownloadResult reports whether a job started or one was already running for the ID.
type StartDownloadResult struct {
	Success        bool           `json:"Success"`
	Job            DownloadStatus `json:"Job"`
	AlreadyRunning bool           `json:"AlreadyRunning,omitempty"`
	ErrMsg         string         `json:"ErrMsg,omitempty"`
}

// GetDownloadStatusOption identifies a job.
type GetDownloadStatusOption struct {
	ID string `json:"ID"`
}

// GetDownloadStatusResult returns the job when it is known.
type GetDownloadStatusResult struct {
	Success bool           `json:"Success"`
	Found   bool           `json:"Found"`
	Job     DownloadStatus `json:"Job"`
	ErrMsg  string         `json:"ErrMsg,omitempty"`
}

// CancelDownloadOption identifies a job to cancel.
type CancelDownloadOption struct {
	ID string `json:"ID"`
}

// CancelDownloadResult reports whether a running job was signalled.
type CancelDownloadResult struct {
	Success  bool   `json:"Success"`
	Canceled bool   `json:"Canceled,omitempty"`
	ErrMsg   string `json:"ErrMsg,omitempty"`
}

// DeleteDownloadCacheOption names a downloaded file to remove.
type DeleteDownloadCacheOption struct {
	CacheKey string `json:"CacheKey"`
}

// DeleteDownloadCacheResult reports whether the file was removed.
type DeleteDownloadCacheResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

type pluginDownloadJob struct {
	mu     sync.Mutex
	status DownloadStatus
	cancel context.CancelFunc
}

func (j *pluginDownloadJob) snapshot() DownloadStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

func (j *pluginDownloadJob) update(change func(*DownloadStatus)) DownloadStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	change(&j.status)
	return j.status
}

// pluginDownloads keys jobs by pluginID + NUL + job ID.
var pluginDownloads = util.NewHashMap[string, *pluginDownloadJob]()

func pluginDownloadKey(pluginID, id string) string { return pluginID + "\x00" + id }

// CancelPluginDownloads forgets the unloaded plugin's jobs and signals any remaining workers.
func CancelPluginDownloads(pluginID string) {
	prefix := pluginID + "\x00"
	for _, key := range pluginDownloads.Keys() {
		if strings.HasPrefix(key, prefix) {
			if job, ok := pluginDownloads.LoadAndDelete(key); ok {
				job.cancel()
			}
		}
	}
}

func (a *APIImpl) pluginDownloadsDir() (string, error) {
	if a.pluginInstance == nil {
		return "", errors.New("plugin instance is not initialized")
	}
	cacheDir, err := util.GetLocation().EnsurePluginCacheDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cacheDir, "downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// StartDownload downloads in the background with retries, resume and optional integrity checking.
func (a *APIImpl) StartDownload(_ context.Context, option StartDownloadOption) StartDownloadResult {
	if err := validateCacheKey(option.ID); err != nil {
		return StartDownloadResult{ErrMsg: "invalid download ID: " + err.Error()}
	}
	if err := validateCacheKey(option.CacheKey); err != nil {
		return StartDownloadResult{ErrMsg: "invalid cache key: " + err.Error()}
	}
	owner := a.pluginInstance
	if owner == nil {
		return StartDownloadResult{ErrMsg: "plugin instance is not initialized"}
	}
	generation := owner.implementationSlot()
	if network.IsOffline() {
		return StartDownloadResult{ErrMsg: network.ErrOffline.Error()}
	}
	urls := append([]string{option.URL}, option.FallbackURLs...)
	for _, rawURL := range urls {
		if err := owner.CanAccessNetworkURL(rawURL); err != nil {
			return StartDownloadResult{ErrMsg: err.Error()}
		}
	}
	maxBytes := option.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultDownloadMaxBytes
	}
	maxBytes = min(maxBytes, hardDownloadMaxBytes)
	dir, err := a.pluginDownloadsDir()
	if err != nil {
		return StartDownloadResult{ErrMsg: err.Error()}
	}

	// Unload closes admission under the same lock before removing this generation's jobs.
	if p := owner.process; p != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closing || generation == nil || owner.implementationSlot() != generation {
			return StartDownloadResult{ErrMsg: "plugin is stopping"}
		}
	}
	jobCtx, cancel := context.WithCancel(util.NewTraceContext())
	job := &pluginDownloadJob{cancel: cancel, status: DownloadStatus{ID: option.ID, State: DownloadStatePending, CacheKey: option.CacheKey}}
	key := pluginDownloadKey(owner.Metadata.Id, option.ID)
	var existing *pluginDownloadJob
	pluginDownloads.Compute(key, func(current *pluginDownloadJob, exists bool) (*pluginDownloadJob, bool) {
		if exists && current.snapshot().State.active() {
			existing = current
			return current, true
		}
		return job, true
	})
	if existing != nil {
		cancel()
		return StartDownloadResult{Success: true, AlreadyRunning: true, Job: existing.snapshot()}
	}

	util.Go(jobCtx, "plugin download "+option.ID, func() {
		a.runDownload(jobCtx, job, option, urls, maxBytes, dir)
	})
	return StartDownloadResult{Success: true, Job: job.snapshot()}
}

// runDownload owns the job from the first byte to the last post-processing step.
func (a *APIImpl) runDownload(ctx context.Context, job *pluginDownloadJob, option StartDownloadOption, urls []string, maxBytes int64, dir string) {
	// Keep an on-demand plugin loaded until its progress callbacks have all returned.
	if release := a.pluginInstance.TrackProcessActivityWithReason(ProcessPinDownloading); release != nil {
		defer release()
	}
	final := filepath.Join(dir, option.CacheKey)
	part := final + ".part"

	notify := func(status DownloadStatus) bool {
		if option.OnProgress == nil {
			return false
		}
		// Terminal notifications must still reach the plugin after the job context is canceled.
		notifyCtx := ctx
		if ctx.Err() != nil {
			notifyCtx = util.NewTraceContext()
		}
		return option.OnProgress(notifyCtx, status)
	}
	fail := func(state DownloadState, message string) {
		notify(job.update(func(s *DownloadStatus) { s.State, s.Error = state, message }))
	}

	if option.Integrity != "" {
		if _, err := os.Stat(final); err == nil && verifyIntegrity(final, option.Integrity) == nil {
			size := fileSize(final)
			a.finishDownload(ctx, job, notify, size)
			return
		}
	}

	var lastErr error
	succeeded := false
	for _, rawURL := range urls {
		for attempt := 0; attempt < downloadAttemptsPerURL && !succeeded; attempt++ {
			if ctx.Err() != nil {
				fail(DownloadStateCanceled, "")
				return
			}
			var lastEmit time.Time
			err := a.downloadOnce(ctx, rawURL, part, option.Headers, maxBytes, func(done, total int64) {
				status := job.update(func(s *DownloadStatus) {
					s.State, s.BytesDone, s.BytesTotal, s.Error = DownloadStateDownloading, done, total, ""
				})
				if time.Since(lastEmit) >= downloadProgressInterval {
					lastEmit = time.Now()
					notify(status)
				}
			})
			if err == nil {
				succeeded = true
				break
			}
			lastErr = err
			if ctx.Err() != nil {
				fail(DownloadStateCanceled, "")
				return
			}
			if !isRetryableDownloadError(err) {
				break
			}
			if attempt < downloadAttemptsPerURL-1 {
				select {
				case <-ctx.Done():
					fail(DownloadStateCanceled, "")
					return
				case <-time.After(time.Duration(1<<attempt) * time.Second):
				}
			}
		}
		if succeeded {
			break
		}
	}
	if !succeeded {
		message := "download failed"
		if lastErr != nil {
			message = lastErr.Error()
		}
		fail(DownloadStateFailed, message)
		return
	}

	if option.Integrity != "" {
		notify(job.update(func(s *DownloadStatus) { s.State = DownloadStateVerifying }))
		if err := verifyIntegrity(part, option.Integrity); err != nil {
			// A corrupt partial file must not poison the next resume attempt.
			_ = os.Remove(part)
			fail(DownloadStateFailed, err.Error())
			return
		}
	}
	if err := os.Rename(part, final); err != nil {
		fail(DownloadStateFailed, err.Error())
		return
	}
	a.finishDownload(ctx, job, notify, fileSize(final))
}

// finishDownload publishes completion, then keeps calling the plugin while it asks for more steps.
func (a *APIImpl) finishDownload(ctx context.Context, job *pluginDownloadJob, notify func(DownloadStatus) bool, size int64) {
	status := job.update(func(s *DownloadStatus) {
		s.State, s.BytesDone, s.BytesTotal, s.Error = DownloadStateCompleted, size, size, ""
	})
	ranPostProcess := false
	defer func() {
		if ranPostProcess {
			sqlitememory.ReleaseIdleMemory(ctx)
			runtimedebug.FreeOSMemory()
			_ = processmemory.ReleaseIdleNativeHeap()
		}
	}()
	for step := 0; step < maxDownloadPostProcessSteps; step++ {
		if ctx.Err() != nil {
			notify(job.update(func(s *DownloadStatus) { s.State = DownloadStateCanceled }))
			return
		}
		if !notify(status) {
			return
		}
		ranPostProcess = true
		// Yield so queries and actions can take the plugin between steps.
		select {
		case <-ctx.Done():
		case <-time.After(downloadPostProcessYield):
		}
	}
}

func fileSize(path string) int64 {
	if info, err := os.Stat(path); err == nil {
		return info.Size()
	}
	return 0
}

type downloadHTTPError struct{ code int }

func (e *downloadHTTPError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

func isRetryableDownloadError(err error) bool {
	if errors.Is(err, network.ErrOffline) {
		return false
	}
	var httpErr *downloadHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.code {
		case 408, 429, 500, 502, 503, 504:
			return true
		}
		return false
	}
	var denied *errRedirectDenied
	var tooLarge *errResponseTooLarge
	return !errors.As(err, &denied) && !errors.As(err, &tooLarge)
}

// downloadOnce streams one URL into part, resuming from its current size when the server allows it.
func (a *APIImpl) downloadOnce(ctx context.Context, rawURL, part string, headers map[string]string, maxBytes int64, progress func(done, total int64)) error {
	if network.IsOffline() {
		return network.ErrOffline
	}
	existing := fileSize(part)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "Wox")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	if existing > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}
	base := util.GetHTTPClient(ctx)
	client := &http.Client{Transport: base.Transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= httpFetchMaxRedirects {
			return errors.New("stopped after too many redirects")
		}
		if network.IsOffline() {
			return network.ErrOffline
		}
		if err := a.pluginInstance.CanAccessNetworkURL(req.URL.String()); err != nil {
			return &errRedirectDenied{cause: err}
		}
		return nil
	}}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusRequestedRangeNotSatisfiable && existing > 0 {
		// The partial file already holds the whole body.
		progress(existing, existing)
		return nil
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		return &downloadHTTPError{code: response.StatusCode}
	}

	flags := os.O_CREATE | os.O_WRONLY
	done := int64(0)
	total := response.ContentLength
	if response.StatusCode == http.StatusPartialContent {
		flags |= os.O_APPEND
		done = existing
		if total > 0 {
			total += existing
		}
	} else {
		flags |= os.O_TRUNC
	}
	if total > maxBytes {
		return &errResponseTooLarge{limit: maxBytes}
	}
	file, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	progress(done, max(total, 0))

	buffer := make([]byte, 256*1024)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if done+int64(n) > maxBytes {
				return &errResponseTooLarge{limit: maxBytes}
			}
			if _, err := file.Write(buffer[:n]); err != nil {
				return err
			}
			done += int64(n)
			progress(done, max(total, 0))
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

// verifyIntegrity checks an SRI string: sha512-<base64>, sha256-<base64> or sha256-<hex>.
func verifyIntegrity(path, integrity string) error {
	algorithm, digest, found := strings.Cut(strings.TrimSpace(integrity), "-")
	if !found || digest == "" {
		return fmt.Errorf("unsupported integrity value")
	}
	var hasher hash.Hash
	switch algorithm {
	case "sha512":
		hasher = sha512.New()
	case "sha256":
		hasher = sha256.New()
	default:
		return fmt.Errorf("unsupported integrity algorithm %q", algorithm)
	}
	expected, err := base64.StdEncoding.DecodeString(digest)
	if err != nil || len(expected) != hasher.Size() {
		expected, err = hex.DecodeString(digest)
		if err != nil || len(expected) != hasher.Size() {
			return fmt.Errorf("integrity digest is malformed")
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := io.Copy(hasher, file); err != nil {
		return err
	}
	if !hmacEqual(hasher.Sum(nil), expected) {
		return fmt.Errorf("downloaded file checksum did not match")
	}
	return nil
}

func hmacEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// GetDownloadStatus returns the latest snapshot of a job.
func (a *APIImpl) GetDownloadStatus(_ context.Context, option GetDownloadStatusOption) GetDownloadStatusResult {
	job, ok := pluginDownloads.Load(pluginDownloadKey(a.pluginInstance.Metadata.Id, option.ID))
	if !ok {
		return GetDownloadStatusResult{Success: true}
	}
	return GetDownloadStatusResult{Success: true, Found: true, Job: job.snapshot()}
}

// CancelDownload stops a running job; its plugin callback receives a canceled status.
func (a *APIImpl) CancelDownload(_ context.Context, option CancelDownloadOption) CancelDownloadResult {
	job, ok := pluginDownloads.Load(pluginDownloadKey(a.pluginInstance.Metadata.Id, option.ID))
	if !ok || !job.snapshot().State.active() {
		return CancelDownloadResult{Success: true}
	}
	job.cancel()
	return CancelDownloadResult{Success: true, Canceled: true}
}

// DeleteDownloadCache removes a downloaded file and any partial data.
func (a *APIImpl) DeleteDownloadCache(_ context.Context, option DeleteDownloadCacheOption) DeleteDownloadCacheResult {
	if err := validateCacheKey(option.CacheKey); err != nil {
		return DeleteDownloadCacheResult{ErrMsg: err.Error()}
	}
	dir, err := a.pluginDownloadsDir()
	if err != nil {
		return DeleteDownloadCacheResult{ErrMsg: err.Error()}
	}
	for _, name := range []string{option.CacheKey, option.CacheKey + ".part"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return DeleteDownloadCacheResult{ErrMsg: err.Error()}
		}
	}
	return DeleteDownloadCacheResult{Success: true}
}
