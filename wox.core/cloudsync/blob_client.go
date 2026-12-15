package cloudsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"wox/network"
	"wox/util"

	"golang.org/x/sync/singleflight"
)

// BlobTokenProvider supplies short-lived wox-blob access tokens.
type BlobTokenProvider interface {
	FetchBlobToken(ctx context.Context, deviceID string) (*BlobTokenResponse, error)
}

// BlobHTTPError captures structured HTTP status, error code, and Retry-After hints for retry/circuit-breaker policy.
type BlobHTTPError struct {
	StatusCode int
	Code       string
	RetryAfter time.Duration
	Message    string
}

func (e *BlobHTTPError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("blob request failed (%d %s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("blob request failed (%d): %s", e.StatusCode, e.Message)
}

// BlobTokenBackoffStore persists token acquisition backoff windows across restarts.
type BlobTokenBackoffStore interface {
	TokenBackoff(accountID string) (BlobTokenBackoffState, bool)
	RecordTokenFailure(accountID, reason string, nextRetryAt int64, attempts int)
	ClearTokenBackoff(accountID string)
}

// BlobHTTPClient talks to wox-blob using cached short-lived ES256 tokens.
type BlobHTTPClient struct {
	tokenProvider  BlobTokenProvider
	deviceProvider CloudSyncDeviceProvider
	httpClient     *http.Client

	mu              sync.Mutex
	accountIDFn     func(context.Context) string
	cachedAccountID string
	cachedToken     *BlobTokenResponse
	backoffStore    BlobTokenBackoffStore
	tokenGroup      singleflight.Group
}

// SetAccountIDProvider binds cached access tokens to the active account identity.
func (c *BlobHTTPClient) SetAccountIDProvider(fn func(context.Context) string) {
	c.mu.Lock()
	c.accountIDFn = fn
	c.mu.Unlock()
}

// SetBackoffStore attaches a persistent token-fetch backoff store shared across all HTTP endpoints.
func (c *BlobHTTPClient) SetBackoffStore(store BlobTokenBackoffStore) {
	c.mu.Lock()
	c.backoffStore = store
	c.mu.Unlock()
}

// NewBlobHTTPClient creates a BlobHTTPClient backed by wox-sync's token issuer.
func NewBlobHTTPClient(tokenProvider BlobTokenProvider, deviceProvider CloudSyncDeviceProvider, httpClient *http.Client) *BlobHTTPClient {
	return &BlobHTTPClient{
		tokenProvider:  tokenProvider,
		deviceProvider: deviceProvider,
		httpClient:     httpClient,
	}
}

func (c *BlobHTTPClient) client(ctx context.Context) *http.Client {
	if c.httpClient != nil {
		return c.httpClient
	}
	base := util.GetHTTPClient(ctx)
	guarded := *base
	guarded.Transport = network.Wrap(base.Transport)
	if guarded.Timeout == 0 {
		guarded.Timeout = 60 * time.Second
	}
	return &guarded
}

// AcquireToken returns a cached token when valid for >60s and matching the active account, otherwise fetches a fresh one.
func (c *BlobHTTPClient) AcquireToken(ctx context.Context, forceRefresh bool) (*BlobTokenResponse, error) {
	c.mu.Lock()
	acctID := ""
	if c.accountIDFn != nil {
		acctID = c.accountIDFn(ctx)
	}
	if c.cachedAccountID != acctID {
		c.cachedToken = nil
	}
	if !forceRefresh && c.cachedToken != nil && time.UnixMilli(c.cachedToken.ExpiresAt).After(time.Now().Add(60*time.Second)) {
		tok := *c.cachedToken
		c.mu.Unlock()
		return &tok, nil
	}
	backoffStore := c.backoffStore
	c.mu.Unlock()

	if backoffStore != nil {
		if b, ok := backoffStore.TokenBackoff(acctID); ok && time.Now().UnixMilli() < b.NextRetryAt {
			return nil, &BlobHTTPError{
				StatusCode: http.StatusTooManyRequests,
				Code:       "token_backoff_" + b.Reason,
				RetryAfter: time.Until(time.UnixMilli(b.NextRetryAt)),
				Message:    "blob token fetch paused in backoff",
			}
		}
	}

	if c.tokenProvider == nil {
		return nil, errors.New("blob token provider not configured")
	}
	v, err, _ := c.tokenGroup.Do(acctID, func() (any, error) {
		deviceID := ""
		if c.deviceProvider != nil {
			id, err := c.deviceProvider.DeviceID(ctx)
			if err == nil {
				deviceID = id
			}
		}
		tok, err := c.tokenProvider.FetchBlobToken(ctx, deviceID)
		if err != nil {
			if backoffStore != nil {
				prev, _ := backoffStore.TokenBackoff(acctID)
				attempts := prev.Attempts + 1
				reason, delay := classifyTokenFetchError(err, attempts)
				backoffStore.RecordTokenFailure(acctID, reason, time.Now().Add(delay).UnixMilli(), attempts)
			}
			return nil, err
		}
		if tok.SyncGeneration <= 0 {
			genErr := errors.New("invalid blob sync generation")
			if backoffStore != nil {
				prev, _ := backoffStore.TokenBackoff(acctID)
				attempts := prev.Attempts + 1
				reason, delay := classifyTokenFetchError(genErr, attempts)
				backoffStore.RecordTokenFailure(acctID, reason, time.Now().Add(delay).UnixMilli(), attempts)
			}
			return nil, genErr
		}
		validatedURL, err := ValidateBaseURL(tok.BlobBaseURL, allowLoopbackCloudSyncHTTP())
		if err != nil {
			return nil, err
		}
		tok.BlobBaseURL = validatedURL

		if backoffStore != nil {
			backoffStore.ClearTokenBackoff(acctID)
		}
		c.mu.Lock()
		c.cachedToken = tok
		c.cachedAccountID = acctID
		c.mu.Unlock()
		return tok, nil
	})
	if err != nil {
		return nil, err
	}
	copyTok := *(v.(*BlobTokenResponse))
	return &copyTok, nil
}

func classifyTokenFetchError(err error, attempts int) (string, time.Duration) {
	if errors.Is(err, errCloudSyncUnauthorized) {
		return "unauthorized", 24 * time.Hour
	}
	var reqErr *CloudSyncRequestError
	if errors.As(err, &reqErr) {
		switch reqErr.StatusCode {
		case http.StatusUnauthorized:
			return "unauthorized", 24 * time.Hour
		case http.StatusForbidden:
			return "forbidden", 6 * time.Hour
		case http.StatusTooManyRequests:
			if reqErr.RetryAfter > 60*time.Second {
				return "rate_limited", reqErr.RetryAfter
			}
			return "rate_limited", 60 * time.Second
		}
		codeLower := strings.ToLower(reqErr.Code)
		if strings.Contains(codeLower, "forbidden") || strings.Contains(codeLower, "entitlement") || strings.Contains(codeLower, "expired") || strings.Contains(codeLower, "disabled") {
			return "forbidden", 6 * time.Hour
		}
		if strings.Contains(codeLower, "rate_limit") {
			return "rate_limited", 60 * time.Second
		}
	}
	transientDelays := []time.Duration{
		30 * time.Second,
		2 * time.Minute,
		10 * time.Minute,
		30 * time.Minute,
		1 * time.Hour,
	}
	idx := attempts - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(transientDelays) {
		idx = len(transientDelays) - 1
	}
	return "transient", transientDelays[idx]
}

// InvalidateToken clears the cached wox-blob token after a 401, logout, or key reset.
func (c *BlobHTTPClient) InvalidateToken() {
	c.mu.Lock()
	c.cachedToken = nil
	c.cachedAccountID = ""
	c.mu.Unlock()
}

func (c *BlobHTTPClient) doJSON(ctx context.Context, method string, path string, reqBody any, respOut any) error {
	var bodyBytes []byte
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyBytes = b
	}

	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.AcquireToken(ctx, attempt > 0)
		if err != nil {
			return err
		}
		var reader io.Reader
		if bodyBytes != nil {
			reader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, tok.BlobBaseURL+path, reader)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok.Token)
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.client(ctx).Do(req)
		if err != nil {
			return err
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.InvalidateToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return parseBlobHTTPError(resp.StatusCode, resp.Header, raw)
		}
		if respOut != nil && len(raw) > 0 {
			return json.Unmarshal(raw, respOut)
		}
		return nil
	}
	return errors.New("blob request failed after token refresh")
}

// DedupAttach checks for an existing blob with the same content_tag and attaches a provisional ref on hit.
func (c *BlobHTTPClient) DedupAttach(ctx context.Context, refID string, contentTag []byte, retention BlobRetentionClass, sourcePluginID string, idempotencyKey string) (*BlobDedupAttachResponse, error) {
	var resp BlobDedupAttachResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/blobs/dedup-attach", map[string]any{
		"ref_id":           refID,
		"content_tag":      base64.StdEncoding.EncodeToString(contentTag),
		"retention_class":  string(retention),
		"source_plugin_id": sourcePluginID,
		"idempotency_key":  idempotencyKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// UploadBlobFile streams an encrypted temporary file to wox-blob with exact Content-Length.
func (c *BlobHTTPClient) UploadBlobFile(
	ctx context.Context,
	blobID string,
	refID string,
	retention BlobRetentionClass,
	sourcePluginID string,
	contentTag []byte,
	encSize int64,
	rawSize int64,
	keyVersion int,
	wrappedDek string,
	idempotencyKey string,
	encryptedFilePath string,
) (*BlobUploadResponse, error) {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.AcquireToken(ctx, attempt > 0)
		if err != nil {
			return nil, err
		}
		f, err := os.Open(encryptedFilePath)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPut, tok.BlobBaseURL+"/v1/blobs/"+blobID, f)
		if err != nil {
			f.Close()
			return nil, err
		}
		req.ContentLength = encSize
		req.Header.Set("Authorization", "Bearer "+tok.Token)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("X-Wox-Ref-Id", refID)
		req.Header.Set("X-Wox-Retention-Class", string(retention))
		req.Header.Set("X-Wox-Source-Plugin-Id", sourcePluginID)
		req.Header.Set("X-Wox-Content-Tag", base64.StdEncoding.EncodeToString(contentTag))
		req.Header.Set("X-Wox-Enc-Size", strconv.FormatInt(encSize, 10))
		req.Header.Set("X-Wox-Raw-Size", strconv.FormatInt(rawSize, 10))
		req.Header.Set("X-Wox-Key-Version", strconv.Itoa(keyVersion))
		req.Header.Set("X-Wox-Wrapped-Dek", wrappedDek)
		if idempotencyKey != "" {
			req.Header.Set("X-Wox-Idempotency-Key", idempotencyKey)
		}

		resp, err := c.client(ctx).Do(req)
		f.Close()
		if err != nil {
			return nil, err
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.InvalidateToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, parseBlobHTTPError(resp.StatusCode, resp.Header, raw)
		}
		var out BlobUploadResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		return &out, nil
	}
	return nil, errors.New("blob upload failed after token refresh")
}

// DownloadBlobResult carries encrypted payload metadata returned alongside the downloaded ciphertext file.
type DownloadBlobResult struct {
	WrappedDek string
	KeyVersion int
	EncSize    int64
	RawSize    int64
}

// DownloadBlobToFile streams ciphertext from wox-blob directly into destPath without holding it in memory.
func (c *BlobHTTPClient) DownloadBlobToFile(ctx context.Context, blobID string, destPath string) (*DownloadBlobResult, error) {
	started := time.Now()
	var tokenMs, httpMs, copyMs int64
	var statusCode int
	var bytesCopied int64
	defer func() {
		if logger := util.GetLogger(); logger != nil {
			logger.Debug(ctx, fmt.Sprintf("blob_timing stage=download blobId=%s status=%d bytes=%d tokenMs=%d httpMs=%d copyMs=%d totalMs=%d",
				blobID, statusCode, bytesCopied, tokenMs, httpMs, copyMs, time.Since(started).Milliseconds()))
		}
	}()
	for attempt := 0; attempt < 2; attempt++ {
		tokStarted := time.Now()
		tok, err := c.AcquireToken(ctx, attempt > 0)
		tokenMs += time.Since(tokStarted).Milliseconds()
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, tok.BlobBaseURL+"/v1/blobs/"+blobID, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok.Token)

		httpStarted := time.Now()
		resp, err := c.client(ctx).Do(req)
		httpMs += time.Since(httpStarted).Milliseconds()
		if err != nil {
			return nil, err
		}
		statusCode = resp.StatusCode
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			resp.Body.Close()
			c.InvalidateToken()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, parseBlobHTTPError(resp.StatusCode, resp.Header, raw)
		}

		outFile, err := os.Create(destPath)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		copyStarted := time.Now()
		n, copyErr := io.Copy(outFile, resp.Body)
		copyMs += time.Since(copyStarted).Milliseconds()
		bytesCopied = n
		closeErr := outFile.Close()
		resp.Body.Close()
		if copyErr != nil {
			_ = os.Remove(destPath)
			return nil, copyErr
		}
		if closeErr != nil {
			_ = os.Remove(destPath)
			return nil, closeErr
		}

		keyVer, _ := strconv.Atoi(resp.Header.Get("X-Wox-Key-Version"))
		encSize, _ := strconv.ParseInt(resp.Header.Get("X-Wox-Enc-Size"), 10, 64)
		rawSize, _ := strconv.ParseInt(resp.Header.Get("X-Wox-Raw-Size"), 10, 64)
		return &DownloadBlobResult{
			WrappedDek: resp.Header.Get("X-Wox-Wrapped-Dek"),
			KeyVersion: keyVer,
			EncSize:    encSize,
			RawSize:    rawSize,
		}, nil
	}
	return nil, errors.New("blob download failed after token refresh")
}

func (c *BlobHTTPClient) ConfirmRefs(ctx context.Context, refIDs []string) (*BlobConfirmRefsResponse, error) {
	if len(refIDs) == 0 {
		return &BlobConfirmRefsResponse{}, nil
	}
	var resp BlobConfirmRefsResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/blobs/refs/confirm", map[string]any{"ref_ids": refIDs}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *BlobHTTPClient) UpdateRef(ctx context.Context, refID string, retention BlobRetentionClass) error {
	return c.doJSON(ctx, http.MethodPost, "/v1/blobs/refs/update", map[string]any{
		"ref_id":          refID,
		"retention_class": string(retention),
	}, nil)
}

func (c *BlobHTTPClient) ReleaseRef(ctx context.Context, refID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/blobs/refs/"+refID, nil, nil)
}

func (c *BlobHTTPClient) GetUsage(ctx context.Context) (*BlobUsageResponse, error) {
	var resp BlobUsageResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/blobs/usage", nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *BlobHTTPClient) Cleanup(ctx context.Context, scope BlobCleanupScope, sourcePluginID string) (int, error) {
	var resp struct {
		ReleasedRefs int `json:"released_refs"`
	}
	body := map[string]any{"scope": string(scope)}
	if sourcePluginID != "" {
		body["source_plugin_id"] = sourcePluginID
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/blobs/cleanup", body, &resp); err != nil {
		return 0, err
	}
	return resp.ReleasedRefs, nil
}

func parseBlobHTTPError(statusCode int, headers http.Header, raw []byte) error {
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &payload)
	var retryAfter time.Duration
	if ra := strings.TrimSpace(headers.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			retryAfter = time.Duration(secs) * time.Second
		}
	}
	msg := payload.Message
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
	}
	return &BlobHTTPError{
		StatusCode: statusCode,
		Code:       payload.Code,
		RetryAfter: retryAfter,
		Message:    msg,
	}
}
