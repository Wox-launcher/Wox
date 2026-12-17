package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"wox/i18n"
	"wox/network"
	"wox/util"
)

type CloudSyncAuthProvider interface {
	AccessToken(ctx context.Context) (string, error)
}

type CloudSyncRefreshAuthProvider interface {
	CloudSyncAuthProvider
	RefreshAccessToken(ctx context.Context) (string, error)
	MarkSessionExpired(ctx context.Context)
}

type StaticAuthProvider struct {
	Token string
}

func (p StaticAuthProvider) AccessToken(ctx context.Context) (string, error) {
	_ = ctx
	return p.Token, nil
}

type CloudSyncHTTPClientConfig struct {
	BaseURL        string
	AuthProvider   CloudSyncAuthProvider
	DeviceProvider CloudSyncDeviceProvider
	AppVersion     string
	Platform       string
	HTTPClient     *http.Client
}

type CloudSyncHTTPClient struct {
	baseURL        string
	baseURLMu      sync.RWMutex
	authProvider   CloudSyncAuthProvider
	deviceProvider CloudSyncDeviceProvider
	appVersion     string
	platform       string
	httpClient     *http.Client
}

type responseEnvelope struct {
	Status  int             `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type CloudSyncRequestError struct {
	StatusCode int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *CloudSyncRequestError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return e.Code
	}
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

func NewCloudSyncHTTPClient(config CloudSyncHTTPClientConfig) (*CloudSyncHTTPClient, error) {
	baseURL, err := ValidateBaseURL(config.BaseURL, allowLoopbackCloudSyncHTTP())
	if err != nil {
		return nil, err
	}

	return &CloudSyncHTTPClient{
		baseURL:        baseURL,
		authProvider:   config.AuthProvider,
		deviceProvider: config.DeviceProvider,
		appVersion:     strings.TrimSpace(config.AppVersion),
		platform:       strings.TrimSpace(config.Platform),
		httpClient:     config.HTTPClient,
	}, nil
}

func (c *CloudSyncHTTPClient) SetBaseURL(baseURL string) {
	if c == nil {
		return
	}
	validated, err := ValidateBaseURL(baseURL, allowLoopbackCloudSyncHTTP())
	if err != nil {
		return
	}
	c.baseURLMu.Lock()
	defer c.baseURLMu.Unlock()
	c.baseURL = validated
}

func (c *CloudSyncHTTPClient) BaseURL() string {
	if c == nil {
		return ""
	}
	c.baseURLMu.RLock()
	defer c.baseURLMu.RUnlock()
	return c.baseURL
}

func allowLoopbackCloudSyncHTTP() bool {
	return util.IsDev() || util.IsTestMode() || testing.Testing()
}

// ValidateBaseURL enforces HTTPS for remote sync endpoints and permits HTTP only for loopback dev/test targets.
func ValidateBaseURL(raw string, allowLoopbackHTTP bool) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", fmt.Errorf("cloud sync base url is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid cloud sync base url: %w", err)
	}
	if parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("invalid cloud sync base url")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "https" {
		return trimmed, nil
	}
	if scheme == "http" && allowLoopbackHTTP && isLoopbackHost(parsed.Hostname()) {
		return trimmed, nil
	}
	return "", fmt.Errorf("unsupported cloud sync base url scheme %q", parsed.Scheme)
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c *CloudSyncHTTPClient) Push(ctx context.Context, req CloudSyncPushRequest) (*CloudSyncPushResponse, error) {
	var resp CloudSyncPushResponse
	if err := c.post(ctx, "/v1/sync/push", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) Pull(ctx context.Context, req CloudSyncPullRequest) (*CloudSyncPullResponse, error) {
	var resp CloudSyncPullResponse
	if err := c.post(ctx, "/v1/sync/pull", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) Snapshot(ctx context.Context, req CloudSyncPullRequest) (*CloudSyncPullResponse, error) {
	var resp CloudSyncPullResponse
	if err := c.post(ctx, "/v1/sync/snapshot", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) ListRecordKeys(ctx context.Context, req CloudSyncRecordKeyListRequest) (*CloudSyncRecordKeyListResponse, error) {
	var resp CloudSyncRecordKeyListResponse
	if err := c.post(ctx, "/v1/sync/record-keys", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) PluginSnapshot(ctx context.Context, req CloudSyncPluginSnapshotRequest) (*CloudSyncPullResponse, error) {
	var resp CloudSyncPullResponse
	if err := c.post(ctx, "/v1/sync/plugin/snapshot", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) ListPluginBackups(ctx context.Context, req CloudSyncPluginBackupListRequest) (*CloudSyncPluginBackupListResponse, error) {
	var resp CloudSyncPluginBackupListResponse
	if err := c.post(ctx, "/v1/sync/plugin/backups/list", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) GetPluginBackup(ctx context.Context, req CloudSyncPluginBackupGetRequest) (*CloudSyncPluginBackupGetResponse, error) {
	var resp CloudSyncPluginBackupGetResponse
	if err := c.post(ctx, "/v1/sync/plugin/backups/get", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) DeletePluginBackup(ctx context.Context, req CloudSyncPluginBackupDeleteRequest) (*CloudSyncPluginBackupDeleteResponse, error) {
	var resp CloudSyncPluginBackupDeleteResponse
	if err := c.post(ctx, "/v1/sync/plugin/backups/delete", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) ListDevices(ctx context.Context, req CloudSyncDeviceListRequest) (*CloudSyncDeviceListResponse, error) {
	var resp CloudSyncDeviceListResponse
	if err := c.post(ctx, "/v1/sync/devices/list", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) RevokeDevice(ctx context.Context, req CloudSyncDeviceRevokeRequest) (*CloudSyncDeviceRevokeResponse, error) {
	var resp CloudSyncDeviceRevokeResponse
	if err := c.post(ctx, "/v1/sync/devices/revoke", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) JoinDevice(ctx context.Context, req CloudSyncDeviceJoinRequest) (*CloudSyncDeviceJoinResponse, error) {
	var resp CloudSyncDeviceJoinResponse
	if err := c.post(ctx, "/v1/sync/devices/join", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) UpdateDevice(ctx context.Context, req CloudSyncDeviceUpdateRequest) (*CloudSyncDeviceUpdateResponse, error) {
	var resp CloudSyncDeviceUpdateResponse
	if err := c.post(ctx, "/v1/sync/devices/update", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) Status(ctx context.Context) (CloudSyncKeyStatus, error) {
	var resp struct {
		CloudSyncKeyStatus
		KeyVersion int `json:"key_version"`
	}
	if err := c.post(ctx, "/v1/sync/key/status", map[string]any{}, &resp); err != nil {
		return CloudSyncKeyStatus{}, err
	}
	if resp.KeyVersion > 0 {
		resp.Version = resp.KeyVersion
	}
	return resp.CloudSyncKeyStatus, nil
}

func (c *CloudSyncHTTPClient) InitKey(ctx context.Context, req CloudSyncKeyInitRequest) (*CloudSyncKeyInitResponse, error) {
	var resp CloudSyncKeyInitResponse
	if err := c.post(ctx, "/v1/sync/key/init", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) FetchKey(ctx context.Context, req CloudSyncKeyFetchRequest) (*CloudSyncKeyFetchResponse, error) {
	var resp CloudSyncKeyFetchResponse
	if err := c.post(ctx, "/v1/sync/key/fetch", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) PrepareKeyReset(ctx context.Context) (*CloudSyncKeyResetPrepareResponse, error) {
	var resp CloudSyncKeyResetPrepareResponse
	if err := c.post(ctx, "/v1/sync/key/reset/prepare", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) ResetKey(ctx context.Context, req CloudSyncKeyResetRequest) (*CloudSyncKeyResetResponse, error) {
	var resp CloudSyncKeyResetResponse
	if err := c.post(ctx, "/v1/sync/key/reset", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) post(ctx context.Context, path string, body any, target any) error {
	if network.IsOffline() {
		return network.ErrOffline
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to encode request: %w", err)
	}

	if err := c.postWithToken(ctx, path, payload, target, ""); err != nil {
		if errors.Is(err, errCloudSyncUnauthorized) {
			if refreshProvider, ok := c.authProvider.(CloudSyncRefreshAuthProvider); ok {
				token, refreshErr := refreshProvider.RefreshAccessToken(ctx)
				if refreshErr != nil {
					return refreshErr
				}
				return c.postWithToken(ctx, path, payload, target, token)
			}
		}
		return err
	}
	return nil
}

var errCloudSyncUnauthorized = fmt.Errorf("cloud sync unauthorized")

func (c *CloudSyncHTTPClient) postWithToken(ctx context.Context, path string, payload []byte, target any, tokenOverride string) error {
	started := time.Now()
	var prepareCost, httpCost time.Duration
	statusCode := 0
	defer func() {
		util.GetLogger().Debug(ctx, fmt.Sprintf("cloud_sync_timing stage=request path=%s requestBytes=%d status=%d prepareMs=%d httpMs=%d totalMs=%d", path, len(payload), statusCode, prepareCost.Milliseconds(), httpCost.Milliseconds(), time.Since(started).Milliseconds()))
	}()
	url := c.BaseURL() + path

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Set("X-Wox-Sync-Protocol", "2")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", strings.ReplaceAll(string(i18n.GetI18nManager().GetCurrentLangCode()), "_", "-"))

	token := tokenOverride
	if token == "" {
		resolvedToken, err := c.resolveAccessToken(ctx)
		if err != nil {
			return err
		}
		token = resolvedToken
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	if deviceID, err := c.resolveDeviceID(ctx); err != nil {
		return err
	} else if deviceID != "" {
		req.Header.Set("X-Device-Id", deviceID)
	}

	if c.appVersion != "" {
		req.Header.Set("X-App-Version", c.appVersion)
	}

	platform := c.platform
	if platform == "" {
		platform = util.GetCurrentPlatform()
	}
	if platform != "" {
		req.Header.Set("X-Platform", platform)
	}

	if traceId := util.GetContextTraceId(ctx); traceId != "" {
		req.Header.Set("X-Trace-Id", traceId)
	}

	client := c.httpClient
	if client == nil {
		client = util.GetHTTPClient(ctx)
	}

	prepareCost = time.Since(started)
	httpStarted := time.Now()
	guarded := *client
	guarded.Transport = network.Wrap(client.Transport)
	guarded.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if guarded.Timeout == 0 {
		guarded.Timeout = 30 * time.Second
	}
	resp, err := guarded.Do(req)
	httpCost = time.Since(httpStarted)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	statusCode = resp.StatusCode

	const maxCloudSyncResponseBytes = 16 << 20
	responsePayload, err := io.ReadAll(io.LimitReader(resp.Body, maxCloudSyncResponseBytes+1))
	httpCost = time.Since(httpStarted)
	if err != nil {
		return err
	}
	if len(responsePayload) > maxCloudSyncResponseBytes {
		return fmt.Errorf("cloud sync response exceeded %d bytes", maxCloudSyncResponseBytes)
	}

	var envelope responseEnvelope
	envelopeErr := json.Unmarshal(responsePayload, &envelope)
	if resp.StatusCode == http.StatusUnauthorized {
		return errCloudSyncUnauthorized
	}
	if resp.StatusCode >= 400 {
		retryAfter := parseRetryAfterHeader(resp.Header.Get("Retry-After"))
		if envelopeErr == nil && envelope.Code != "" {
			return &CloudSyncRequestError{
				StatusCode: resp.StatusCode,
				Code:       envelope.Code,
				Message:    envelope.Message,
				RetryAfter: retryAfter,
			}
		}
		if envelopeErr == nil && envelope.Message != "" {
			return &CloudSyncRequestError{
				StatusCode: resp.StatusCode,
				Message:    envelope.Message,
				RetryAfter: retryAfter,
			}
		}
		rawError := strings.TrimSpace(string(responsePayload))
		if len(rawError) > 256 {
			rawError = rawError[:256] + "..."
		}
		return &CloudSyncRequestError{
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("cloud sync request failed (%d): %s", resp.StatusCode, rawError),
			RetryAfter: retryAfter,
		}
	}

	if target == nil {
		return nil
	}

	if envelopeErr == nil && envelope.Code != "" {
		if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
			return nil
		}
		if err := json.Unmarshal(envelope.Data, target); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
		return nil
	}

	if err := json.Unmarshal(responsePayload, target); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	return nil
}

func parseRetryAfterHeader(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func cloudSyncRequestErrorFromEnvelope(envelope responseEnvelope) error {
	return &CloudSyncRequestError{Code: envelope.Code, Message: envelope.Message}
}

// FetchBlobToken requests a short-lived asymmetric access token for wox-blob.
func (c *CloudSyncHTTPClient) FetchBlobToken(ctx context.Context, deviceID string) (*BlobTokenResponse, error) {
	if deviceID == "" {
		resolved, err := c.resolveDeviceID(ctx)
		if err != nil {
			return nil, err
		}
		deviceID = resolved
	}
	var resp BlobTokenResponse
	if err := c.post(ctx, "/v1/blobs/token", map[string]string{"device_id": deviceID}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *CloudSyncHTTPClient) resolveAccessToken(ctx context.Context) (string, error) {
	if c.authProvider == nil {
		return "", nil
	}
	return c.authProvider.AccessToken(ctx)
}

func (c *CloudSyncHTTPClient) resolveDeviceID(ctx context.Context) (string, error) {
	if c.deviceProvider == nil {
		return "", nil
	}
	return c.deviceProvider.DeviceID(ctx)
}
