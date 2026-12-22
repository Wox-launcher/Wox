package plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"wox/network"
	"wox/util"

	"github.com/google/uuid"
)

const (
	httpRequestDefaultTimeout     = 30 * time.Second
	httpRequestMaxTimeout         = 5 * time.Minute
	httpRequestDefaultMaxBytes    = int64(5 << 20)
	httpRequestMaxMemoryBytes     = int64(20 << 20)
	httpRequestMaxConcurrent      = 16
	httpRequestCoalesceBytes      = 16 * 1024
	httpRequestCoalesceWindow     = 30 * time.Millisecond
	httpRequestMaxFinishedKept    = 64
	httpRequestFinishedRetention  = 5 * time.Minute
	httpRequestMaxIDLength        = 128
	httpRequestReadChunkSizeBytes = 16 * 1024
)

// HttpRequestState is the lifecycle phase of an asynchronous HTTP request.
type HttpRequestState string

const (
	HttpRequestStatePending   HttpRequestState = "pending"
	HttpRequestStateStreaming HttpRequestState = "streaming"
	HttpRequestStateCompleted HttpRequestState = "completed"
	HttpRequestStateFailed    HttpRequestState = "failed"
	HttpRequestStateCanceled  HttpRequestState = "canceled"
)

func (s HttpRequestState) active() bool {
	return s == HttpRequestStatePending || s == HttpRequestStateStreaming
}

// HttpRequestEventType identifies an event delivered to StartHttpRequestOption.OnEvent.
type HttpRequestEventType string

const (
	HttpRequestEventHeaders   HttpRequestEventType = "headers"
	HttpRequestEventChunk     HttpRequestEventType = "chunk"
	HttpRequestEventCompleted HttpRequestEventType = "completed"
	HttpRequestEventFailed    HttpRequestEventType = "failed"
	HttpRequestEventCanceled  HttpRequestEventType = "canceled"
)

// IsTerminal reports whether no more events will follow for this request.
func (t HttpRequestEventType) IsTerminal() bool {
	return t == HttpRequestEventCompleted || t == HttpRequestEventFailed || t == HttpRequestEventCanceled
}

// StartHttpRequestOption configures an asynchronous streaming HTTP request executed by Core.
type StartHttpRequestOption struct {
	// ID is optional; when empty Core generates a UUID and returns it in StartHttpRequestResult.ID.
	ID               string            `json:"ID,omitempty"`
	URL              string            `json:"URL"`
	Method           string            `json:"Method,omitempty"`
	Headers          map[string]string `json:"Headers,omitempty"`
	Body             string            `json:"Body,omitempty"`
	BodyBase64       string            `json:"BodyBase64,omitempty"`
	TimeoutMs        int               `json:"TimeoutMs,omitempty"`
	FollowRedirects  *bool             `json:"FollowRedirects,omitempty"`
	MaxResponseBytes int64             `json:"MaxResponseBytes,omitempty"`
	ResponseBinary   bool              `json:"ResponseBinary,omitempty"`
	// Detached keeps the request alive across query replacement and launcher hide.
	// Only interactive user tasks may start detached requests; Core holds a process keep-alive lease until completion.
	Detached bool                                         `json:"Detached,omitempty"`
	OnEvent  func(context.Context, HttpRequestEvent) bool `json:"-"`
}

// HttpRequestStatus is a point-in-time snapshot of an asynchronous HTTP request.
type HttpRequestStatus struct {
	ID            string             `json:"ID"`
	State         HttpRequestState   `json:"State"`
	StatusCode    int                `json:"StatusCode,omitempty"`
	FinalURL      string             `json:"FinalURL,omitempty"`
	BytesReceived int64              `json:"BytesReceived,omitempty"`
	ContentLength int64              `json:"ContentLength,omitempty"`
	BlockedHost   string             `json:"BlockedHost,omitempty"`
	ErrCode       HttpFetchErrorCode `json:"ErrCode,omitempty"`
	ErrMsg        string             `json:"ErrMsg,omitempty"`
}

// HttpRequestEvent carries headers, an incremental chunk, or a terminal outcome for one request.
type HttpRequestEvent struct {
	ID            string               `json:"ID"`
	Type          HttpRequestEventType `json:"Type"`
	StatusCode    int                  `json:"StatusCode,omitempty"`
	Headers       map[string]string    `json:"Headers,omitempty"`
	FinalURL      string               `json:"FinalURL,omitempty"`
	Data          string               `json:"Data,omitempty"`
	DataBase64    string               `json:"DataBase64,omitempty"`
	BytesReceived int64                `json:"BytesReceived,omitempty"`
	ContentLength int64                `json:"ContentLength,omitempty"`
	BlockedHost   string               `json:"BlockedHost,omitempty"`
	ErrCode       HttpFetchErrorCode   `json:"ErrCode,omitempty"`
	ErrMsg        string               `json:"ErrMsg,omitempty"`
}

// StartHttpRequestResult reports whether a streaming HTTP request started or an identical ID is already active.
type StartHttpRequestResult struct {
	Success        bool               `json:"Success"`
	ID             string             `json:"ID,omitempty"`
	AlreadyRunning bool               `json:"AlreadyRunning,omitempty"`
	Status         HttpRequestStatus  `json:"Status"`
	ErrCode        HttpFetchErrorCode `json:"ErrCode,omitempty"`
	ErrMsg         string             `json:"ErrMsg,omitempty"`
}

// CancelHttpRequestOption identifies an asynchronous HTTP request to cancel.
type CancelHttpRequestOption struct {
	ID string `json:"ID"`
}

// CancelHttpRequestResult reports whether a running request was signaled to stop.
type CancelHttpRequestResult struct {
	Success  bool   `json:"Success"`
	Canceled bool   `json:"Canceled,omitempty"`
	ErrMsg   string `json:"ErrMsg,omitempty"`
}

// GetHttpRequestStatusOption identifies an asynchronous HTTP request to inspect.
type GetHttpRequestStatusOption struct {
	ID string `json:"ID"`
}

// GetHttpRequestStatusResult returns the request snapshot when known.
type GetHttpRequestStatusResult struct {
	Success bool              `json:"Success"`
	Found   bool              `json:"Found"`
	Status  HttpRequestStatus `json:"Status"`
	ErrMsg  string            `json:"ErrMsg,omitempty"`
}

type pluginHttpJob struct {
	mu         sync.Mutex
	pluginID   string
	status     HttpRequestStatus
	cancel     context.CancelFunc
	finishedAt time.Time
}

func (j *pluginHttpJob) snapshot() HttpRequestStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

func (j *pluginHttpJob) update(fn func(*HttpRequestStatus)) HttpRequestStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(&j.status)
	if !j.status.State.active() && j.finishedAt.IsZero() {
		j.finishedAt = time.Now()
	}
	return j.status
}

func (j *pluginHttpJob) finished() time.Time {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.finishedAt
}

// pluginHttpRequests keys jobs by pluginID + NUL + requestID.
var pluginHttpRequests = util.NewHashMap[string, *pluginHttpJob]()

// pluginHttpActiveCounts tracks active request slots per plugin without re-entering pluginHttpRequests.
var pluginHttpActiveCounts = util.NewHashMap[string, *atomicInt]()

type httpRequestContinuationKey struct{}

// httpRequestContinuation lets active HTTP event callbacks start follow-up requests
// within the same user-initiated task without granting permission prompts or keep-alive leases.
type httpRequestContinuation struct {
	pluginID      string
	detached      bool
	parentJobCtx  context.Context
	queryLifetime *queryResultLifetime
}

func (c *httpRequestContinuation) isActive() bool {
	return c != nil && c.parentJobCtx != nil && c.parentJobCtx.Err() == nil
}

// canStartDetached reports whether a callback may chain a detached request.
func (c *httpRequestContinuation) canStartDetached() bool {
	if !c.isActive() {
		return false
	}
	return c.detached || c.queryLifetime.isActive()
}

// httpRequestContinuationFromContext extracts the continuation token attached to an HTTP event callback.
func httpRequestContinuationFromContext(ctx context.Context) (*httpRequestContinuation, bool) {
	if ctx == nil {
		return nil, false
	}
	cont, ok := ctx.Value(httpRequestContinuationKey{}).(*httpRequestContinuation)
	return cont, ok && cont != nil
}

// httpRequestRunParams bundles execution and lifecycle parameters for runHttpRequest.
type httpRequestRunParams struct {
	method        string
	bodyData      []byte
	timeout       time.Duration
	maxBytes      int64
	transport     http.RoundTripper
	sessionID     string
	queryID       string
	queryLifetime *queryResultLifetime
	releaseSlot   func()
}

type atomicInt struct {
	mu sync.Mutex
	n  int
}

func (c *atomicInt) tryAcquire(limit int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n >= limit {
		return false
	}
	c.n++
	return true
}

func (c *atomicInt) release() {
	c.mu.Lock()
	if c.n > 0 {
		c.n--
	}
	c.mu.Unlock()
}

func getPluginHttpCounter(pluginID string) *atomicInt {
	counter, _ := pluginHttpActiveCounts.LoadOrStore(pluginID, &atomicInt{})
	return counter
}

func pluginHttpRequestKey(pluginID, id string) string { return pluginID + "\x00" + id }

// CancelPluginHttpRequests cancels and drops all HTTP request jobs owned by an unloaded plugin.
func CancelPluginHttpRequests(pluginID string) {
	prefix := pluginID + "\x00"
	for _, key := range pluginHttpRequests.Keys() {
		if strings.HasPrefix(key, prefix) {
			if job, ok := pluginHttpRequests.LoadAndDelete(key); ok {
				job.cancel()
			}
		}
	}
}

func validateHttpRequestID(id string) error {
	if len(id) > httpRequestMaxIDLength {
		return fmt.Errorf("request ID exceeds %d characters", httpRequestMaxIDLength)
	}
	if strings.ContainsRune(id, '\x00') {
		return errors.New("request ID must not contain NUL")
	}
	return nil
}

func httpRequestFailure(code HttpFetchErrorCode, message string) StartHttpRequestResult {
	return StartHttpRequestResult{ErrCode: code, ErrMsg: message}
}

func canStartDetachedHttpRequest(ctx context.Context, owner *Instance) bool {
	// Check continuation before interactiveUserTaskState because WASM httpRequestEvent keeps
	// interactive=false and isUserTask=false (preventing permission prompts and AcquireKeepAlive)
	// while still allowing active HTTP callbacks to chain follow-up requests.
	if cont, ok := httpRequestContinuationFromContext(ctx); ok {
		return owner != nil && cont.pluginID == owner.Metadata.Id && cont.canStartDetached()
	}
	if interactive, set := interactiveUserTaskState(ctx); set {
		return interactive
	}
	if owner == nil {
		return false
	}
	if p := owner.process; p != nil {
		return p.hasActiveUserTask()
	}
	return owner.IsSystemPlugin
}

func pruneFinishedHttpJobs(pluginID string) {
	prefix := pluginID + "\x00"
	now := time.Now()
	type finishedEntry struct {
		key string
		at  time.Time
	}
	var finished []finishedEntry
	for _, key := range pluginHttpRequests.Keys() {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		job, ok := pluginHttpRequests.Load(key)
		if !ok {
			continue
		}
		at := job.finished()
		if at.IsZero() {
			continue
		}
		if now.Sub(at) > httpRequestFinishedRetention {
			pluginHttpRequests.Delete(key)
			continue
		}
		finished = append(finished, finishedEntry{key: key, at: at})
	}
	if len(finished) <= httpRequestMaxFinishedKept {
		return
	}
	// Evict oldest finished entries until within the per-plugin cap.
	for len(finished) > httpRequestMaxFinishedKept {
		oldestIdx := 0
		for i := 1; i < len(finished); i++ {
			if finished[i].at.Before(finished[oldestIdx].at) {
				oldestIdx = i
			}
		}
		pluginHttpRequests.Delete(finished[oldestIdx].key)
		finished = append(finished[:oldestIdx], finished[oldestIdx+1:]...)
	}
}

// StartHttpRequest starts a streaming HTTP request managed by Core.
func (a *APIImpl) StartHttpRequest(ctx context.Context, option StartHttpRequestOption) StartHttpRequestResult {
	owner := a.pluginInstance
	if owner == nil {
		return httpRequestFailure(HttpFetchErrorInvalidOption, "plugin instance is not initialized")
	}
	if network.IsOffline() {
		return httpRequestFailure(HttpFetchErrorOffline, network.ErrOffline.Error())
	}
	if err := owner.CanAccessNetworkURL(option.URL); err != nil {
		code := HttpFetchErrorPermissionDenied
		if strings.HasPrefix(err.Error(), "invalid url") {
			code = HttpFetchErrorInvalidURL
		}
		res := httpRequestFailure(code, err.Error())
		if code == HttpFetchErrorPermissionDenied {
			res.Status.BlockedHost = extractBlockedHost(option.URL)
		}
		return res
	}

	method := strings.ToUpper(strings.TrimSpace(option.Method))
	if method == "" {
		method = http.MethodGet
	}
	if option.TimeoutMs < 0 {
		return httpRequestFailure(HttpFetchErrorInvalidOption, "TimeoutMs must not be negative")
	}
	timeout := httpRequestDefaultTimeout
	if option.TimeoutMs > 0 {
		timeout = min(time.Duration(option.TimeoutMs)*time.Millisecond, httpRequestMaxTimeout)
	}
	if option.MaxResponseBytes < 0 {
		return httpRequestFailure(HttpFetchErrorInvalidOption, "MaxResponseBytes must not be negative")
	}
	maxBytes := option.MaxResponseBytes
	if maxBytes == 0 {
		maxBytes = httpRequestDefaultMaxBytes
	}
	maxBytes = min(maxBytes, httpRequestMaxMemoryBytes)

	var bodyData []byte
	switch {
	case option.BodyBase64 != "":
		decoded, err := base64.StdEncoding.DecodeString(option.BodyBase64)
		if err != nil {
			return httpRequestFailure(HttpFetchErrorInvalidOption, "BodyBase64 is not valid base64")
		}
		bodyData = decoded
	case option.Body != "":
		bodyData = []byte(option.Body)
	}

	id := strings.TrimSpace(option.ID)
	if id != "" {
		if err := validateHttpRequestID(id); err != nil {
			return httpRequestFailure(HttpFetchErrorInvalidOption, err.Error())
		}
	} else {
		id = uuid.NewString()
	}

	if cont, ok := httpRequestContinuationFromContext(ctx); ok {
		if cont.pluginID != owner.Metadata.Id || !cont.isActive() {
			return httpRequestFailure(HttpFetchErrorCanceled, "parent HTTP request was canceled")
		}
	}

	var queryLifetime *queryResultLifetime
	var sessionID string
	var queryID string
	if !option.Detached {
		lifetimeCtx := AttachQueryResultLifetime(ctx)
		var managed bool
		queryLifetime, managed = queryResultLifetimeFromContext(lifetimeCtx)
		if !managed {
			return httpRequestFailure(HttpFetchErrorInvalidOption, "non-detached HTTP request requires an active query context; set Detached to true for background requests")
		}
		if !queryLifetime.isActive() {
			return httpRequestFailure(HttpFetchErrorCanceled, "query is no longer active")
		}
		sessionID = util.GetContextSessionId(lifetimeCtx)
		queryID = util.GetContextQueryId(lifetimeCtx)
	} else if !canStartDetachedHttpRequest(ctx, owner) {
		return httpRequestFailure(HttpFetchErrorInvalidOption, "detached HTTP request requires an interactive user task")
	}

	if p := owner.process; p != nil {
		generation := owner.implementationSlot()
		p.mu.Lock()
		closing := p.closing || generation == nil || owner.implementationSlot() != generation
		p.mu.Unlock()
		if closing {
			return httpRequestFailure(HttpFetchErrorCanceled, "plugin is stopping")
		}
	}

	pruneFinishedHttpJobs(owner.Metadata.Id)
	jobCtx, cancel := context.WithCancel(util.NewTraceContext())
	job := &pluginHttpJob{
		pluginID: owner.Metadata.Id,
		cancel:   cancel,
		status: HttpRequestStatus{
			ID:    id,
			State: HttpRequestStatePending,
		},
	}

	counter := getPluginHttpCounter(owner.Metadata.Id)
	if !counter.tryAcquire(httpRequestMaxConcurrent) {
		return httpRequestFailure(HttpFetchErrorInvalidOption, fmt.Sprintf("too many concurrent HTTP requests (max %d)", httpRequestMaxConcurrent))
	}

	key := pluginHttpRequestKey(owner.Metadata.Id, id)
	var existing *pluginHttpJob
	pluginHttpRequests.Compute(key, func(current *pluginHttpJob, exists bool) (*pluginHttpJob, bool) {
		if exists && current.snapshot().State.active() {
			existing = current
			return current, true
		}
		return job, true
	})
	if existing != nil {
		counter.release()
		cancel()
		return StartHttpRequestResult{
			Success:        true,
			ID:             id,
			AlreadyRunning: true,
			Status:         existing.snapshot(),
		}
	}

	var releasePin func()
	if queryLifetime != nil {
		if !queryLifetime.registerIfActive(job, func() {
			job.cancel()
		}) {
			pluginHttpRequests.Delete(key)
			counter.release()
			cancel()
			return httpRequestFailure(HttpFetchErrorCanceled, "query is no longer active")
		}
	}
	if option.Detached {
		releasePin = owner.TrackProcessActivityWithReason(ProcessPinActiveTask)
	}

	var releaseSlotOnce sync.Once
	releaseSlot := func() {
		releaseSlotOnce.Do(counter.release)
	}

	params := httpRequestRunParams{
		method:        method,
		bodyData:      bodyData,
		timeout:       timeout,
		maxBytes:      maxBytes,
		transport:     util.GetHTTPClient(ctx).Transport,
		sessionID:     sessionID,
		queryID:       queryID,
		queryLifetime: queryLifetime,
		releaseSlot:   releaseSlot,
	}
	util.Go(jobCtx, "plugin http "+id, func() {
		defer cancel()
		defer releaseSlot()
		if queryLifetime != nil {
			defer queryLifetime.unregister(job)
		}
		if releasePin != nil {
			defer releasePin()
		}
		a.runHttpRequest(jobCtx, job, option, params)
	})

	return StartHttpRequestResult{
		Success: true,
		ID:      id,
		Status:  job.snapshot(),
	}
}

func (a *APIImpl) runHttpRequest(
	jobCtx context.Context,
	job *pluginHttpJob,
	option StartHttpRequestOption,
	params httpRequestRunParams,
) {
	id := job.status.ID
	reqCtx, cancelReq := context.WithTimeout(jobCtx, params.timeout)

	var respBody io.ReadCloser
	var readDone chan struct{}
	var stopFlushTimer func()
	var cleanupOnce sync.Once
	// Tear down the active transport before releasing the concurrency slot or dispatching
	// terminal callbacks, while leaving jobCtx intact so completed/failed callbacks can chain.
	cleanupNetwork := func() {
		cleanupOnce.Do(func() {
			if stopFlushTimer != nil {
				stopFlushTimer()
			}
			if readDone != nil {
				close(readDone)
			}
			cancelReq()
			if respBody != nil {
				_ = respBody.Close()
			}
		})
	}
	defer cleanupNetwork()

	emit := func(ev HttpRequestEvent) bool {
		ev.ID = id
		if ev.Type.IsTerminal() {
			cleanupNetwork()
			if params.releaseSlot != nil {
				// Free the concurrency slot after closing network resources so full-capacity
				// pipelines can start the next request directly from their completion callback.
				params.releaseSlot()
			}
		}
		if option.OnEvent == nil {
			return true
		}
		var notifyCtx context.Context
		if ev.Type == HttpRequestEventCanceled {
			// Canceled callbacks receive a clean context with no continuation or query lifetime.
			notifyCtx = util.NewTraceContext()
		} else {
			if !ev.Type.IsTerminal() && jobCtx.Err() != nil {
				return false
			}
			// Detach cancellation from notifyCtx so canceling the job mid-callback cannot
			// close a WASM module via WithCloseOnContextDone; parentJobCtx still observes cancel.
			notifyCtx = context.WithoutCancel(jobCtx)
			cont := &httpRequestContinuation{
				pluginID:      job.pluginID,
				detached:      option.Detached,
				parentJobCtx:  jobCtx,
				queryLifetime: params.queryLifetime,
			}
			notifyCtx = context.WithValue(notifyCtx, httpRequestContinuationKey{}, cont)
			if !option.Detached && params.queryLifetime != nil {
				if params.sessionID != "" {
					notifyCtx = util.WithSessionContext(notifyCtx, params.sessionID)
				}
				if params.queryID != "" {
					notifyCtx = util.WithQueryIdContext(notifyCtx, params.queryID)
				}
				notifyCtx = context.WithValue(notifyCtx, queryResultLifetimeKey{}, params.queryLifetime)
			}
		}
		return option.OnEvent(notifyCtx, ev)
	}
	finishCanceled := func(msg string) {
		st := job.update(func(s *HttpRequestStatus) {
			s.State = HttpRequestStateCanceled
			s.ErrCode = HttpFetchErrorCanceled
			s.ErrMsg = msg
		})
		emit(HttpRequestEvent{
			Type:          HttpRequestEventCanceled,
			StatusCode:    st.StatusCode,
			FinalURL:      st.FinalURL,
			BytesReceived: st.BytesReceived,
			ContentLength: st.ContentLength,
			ErrCode:       HttpFetchErrorCanceled,
			ErrMsg:        msg,
		})
	}
	finishFailed := func(code HttpFetchErrorCode, msg, blockedHost string) {
		st := job.update(func(s *HttpRequestStatus) {
			s.State = HttpRequestStateFailed
			s.ErrCode = code
			s.ErrMsg = msg
			s.BlockedHost = blockedHost
		})
		emit(HttpRequestEvent{
			Type:          HttpRequestEventFailed,
			StatusCode:    st.StatusCode,
			FinalURL:      st.FinalURL,
			BytesReceived: st.BytesReceived,
			ContentLength: st.ContentLength,
			BlockedHost:   blockedHost,
			ErrCode:       code,
			ErrMsg:        msg,
		})
	}

	var bodyReader io.Reader
	if len(params.bodyData) > 0 {
		bodyReader = bytes.NewReader(params.bodyData)
	}
	req, err := http.NewRequestWithContext(reqCtx, params.method, option.URL, bodyReader)
	if err != nil {
		finishFailed(HttpFetchErrorInvalidURL, err.Error(), "")
		return
	}
	req.Header.Set("User-Agent", "Wox")
	for k, v := range option.Headers {
		req.Header.Set(k, v)
	}

	followRedirects := option.FollowRedirects == nil || *option.FollowRedirects
	client := &http.Client{
		Transport: params.transport,
		Jar:       nil,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if !followRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= httpFetchMaxRedirects {
				return errors.New("stopped after too many redirects")
			}
			if network.IsOffline() {
				return network.ErrOffline
			}
			if err := a.pluginInstance.CanAccessNetworkURL(next.URL.String()); err != nil {
				return &errRedirectDenied{cause: err, host: extractBlockedHost(next.URL.String())}
			}
			return nil
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		failure := classifyHttpFetchError(jobCtx, reqCtx, err)
		if failure.ErrCode == HttpFetchErrorCanceled {
			finishCanceled(failure.ErrMsg)
		} else {
			finishFailed(failure.ErrCode, failure.ErrMsg, failure.BlockedHost)
		}
		return
	}
	respBody = resp.Body

	headers := make(map[string]string, len(resp.Header))
	for key := range resp.Header {
		headers[key] = resp.Header.Get(key)
	}
	finalURL := resp.Request.URL.String()
	contentLength := max(resp.ContentLength, 0)
	st := job.update(func(s *HttpRequestStatus) {
		s.State = HttpRequestStateStreaming
		s.StatusCode = resp.StatusCode
		s.FinalURL = finalURL
		s.ContentLength = contentLength
	})
	if !emit(HttpRequestEvent{
		Type:          HttpRequestEventHeaders,
		StatusCode:    st.StatusCode,
		Headers:       headers,
		FinalURL:      st.FinalURL,
		ContentLength: st.ContentLength,
	}) {
		job.cancel()
		finishCanceled("canceled by callback")
		return
	}

	type readResult struct {
		data []byte
		err  error
	}
	readCh := make(chan readResult, 2)
	readDone = make(chan struct{})
	go func(body io.ReadCloser, done <-chan struct{}) {
		defer close(readCh)
		for {
			buf := make([]byte, httpRequestReadChunkSizeBytes)
			n, rErr := body.Read(buf)
			var chunk []byte
			if n > 0 {
				chunk = buf[:n]
			}
			select {
			case readCh <- readResult{data: chunk, err: rErr}:
			case <-done:
				return
			}
			if rErr != nil {
				return
			}
		}
	}(respBody, readDone)

	var pending []byte
	var totalReceived int64
	var flushTimer *time.Timer
	var flushCh <-chan time.Time
	stopTimer := func() {
		if flushTimer != nil {
			if !flushTimer.Stop() {
				select {
				case <-flushTimer.C:
				default:
				}
			}
			flushTimer = nil
			flushCh = nil
		}
	}
	stopFlushTimer = stopTimer

	flushPending := func(final bool) bool {
		if len(pending) == 0 {
			return true
		}
		var emitBytes []byte
		if !option.ResponseBinary && !final {
			keep := trailingIncompleteUTF8(pending)
			if keep == len(pending) {
				// Wait for the remaining bytes of the split UTF-8 rune.
				return true
			}
			emitBytes = pending[:len(pending)-keep]
			pending = append([]byte(nil), pending[len(pending)-keep:]...)
		} else {
			emitBytes = pending
			pending = nil
		}
		ev := HttpRequestEvent{
			Type:          HttpRequestEventChunk,
			StatusCode:    st.StatusCode,
			FinalURL:      st.FinalURL,
			BytesReceived: totalReceived - int64(len(pending)),
			ContentLength: st.ContentLength,
		}
		if option.ResponseBinary {
			ev.DataBase64 = base64.StdEncoding.EncodeToString(emitBytes)
		} else {
			ev.Data = string(emitBytes)
		}
		job.update(func(s *HttpRequestStatus) {
			s.BytesReceived = ev.BytesReceived
		})
		if !emit(ev) {
			job.cancel()
			finishCanceled("canceled by callback")
			return false
		}
		return true
	}

	for {
		select {
		case <-reqCtx.Done():
			if jobCtx.Err() != nil {
				finishCanceled(jobCtx.Err().Error())
			} else {
				finishFailed(HttpFetchErrorTimeout, "request timed out", "")
			}
			return
		case <-flushCh:
			stopTimer()
			if !flushPending(false) {
				return
			}
		case rr, ok := <-readCh:
			if !ok {
				stopTimer()
				if !flushPending(true) {
					return
				}
				job.update(func(s *HttpRequestStatus) {
					s.State = HttpRequestStateCompleted
					s.BytesReceived = totalReceived
				})
				emit(HttpRequestEvent{
					Type:          HttpRequestEventCompleted,
					StatusCode:    st.StatusCode,
					FinalURL:      st.FinalURL,
					BytesReceived: totalReceived,
					ContentLength: st.ContentLength,
				})
				return
			}
			if len(rr.data) > 0 {
				if totalReceived+int64(len(rr.data)) > params.maxBytes {
					stopTimer()
					finishFailed(HttpFetchErrorResponseTooLarge, fmt.Sprintf("response exceeds %d bytes", params.maxBytes), "")
					return
				}
				totalReceived += int64(len(rr.data))
				pending = append(pending, rr.data...)
				if len(pending) >= httpRequestCoalesceBytes {
					stopTimer()
					if !flushPending(false) {
						return
					}
				} else if flushTimer == nil {
					flushTimer = time.NewTimer(httpRequestCoalesceWindow)
					flushCh = flushTimer.C
				}
			}
			if rr.err == io.EOF {
				stopTimer()
				if !flushPending(true) {
					return
				}
				job.update(func(s *HttpRequestStatus) {
					s.State = HttpRequestStateCompleted
					s.BytesReceived = totalReceived
				})
				emit(HttpRequestEvent{
					Type:          HttpRequestEventCompleted,
					StatusCode:    st.StatusCode,
					FinalURL:      st.FinalURL,
					BytesReceived: totalReceived,
					ContentLength: st.ContentLength,
				})
				return
			}
			if rr.err != nil {
				stopTimer()
				failure := classifyHttpFetchError(jobCtx, reqCtx, rr.err)
				if failure.ErrCode == HttpFetchErrorCanceled {
					finishCanceled(failure.ErrMsg)
				} else {
					finishFailed(failure.ErrCode, failure.ErrMsg, failure.BlockedHost)
				}
				return
			}
		}
	}
}

// trailingIncompleteUTF8 returns the number of trailing bytes (0..3) that begin a valid
// multi-byte UTF-8 sequence which is not yet complete.
func trailingIncompleteUTF8(b []byte) int {
	n := len(b)
	for i := 1; i <= 3 && i <= n; i++ {
		tail := b[n-i:]
		lead := tail[0]
		if lead < 0xC2 || lead > 0xF4 {
			continue
		}
		expected := 2
		if lead >= 0xE0 {
			expected = 3
		}
		if lead >= 0xF0 {
			expected = 4
		}
		if i >= expected || utf8.FullRune(tail) {
			return 0
		}
		validCont := true
		for _, c := range tail[1:] {
			if c&0xC0 != 0x80 {
				validCont = false
				break
			}
		}
		if validCont {
			return i
		}
	}
	return 0
}

// CancelHttpRequest signals a running HTTP request owned by this plugin to stop.
func (a *APIImpl) CancelHttpRequest(_ context.Context, option CancelHttpRequestOption) CancelHttpRequestResult {
	if a.pluginInstance == nil {
		return CancelHttpRequestResult{ErrMsg: "plugin instance is not initialized"}
	}
	job, ok := pluginHttpRequests.Load(pluginHttpRequestKey(a.pluginInstance.Metadata.Id, strings.TrimSpace(option.ID)))
	if !ok || !job.snapshot().State.active() {
		return CancelHttpRequestResult{Success: true}
	}
	job.cancel()
	return CancelHttpRequestResult{Success: true, Canceled: true}
}

// GetHttpRequestStatus returns the latest snapshot of an asynchronous HTTP request.
func (a *APIImpl) GetHttpRequestStatus(_ context.Context, option GetHttpRequestStatusOption) GetHttpRequestStatusResult {
	if a.pluginInstance == nil {
		return GetHttpRequestStatusResult{ErrMsg: "plugin instance is not initialized"}
	}
	job, ok := pluginHttpRequests.Load(pluginHttpRequestKey(a.pluginInstance.Metadata.Id, strings.TrimSpace(option.ID)))
	if !ok {
		return GetHttpRequestStatusResult{Success: true}
	}
	return GetHttpRequestStatusResult{Success: true, Found: true, Status: job.snapshot()}
}
