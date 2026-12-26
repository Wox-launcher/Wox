package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/network"
	"wox/util"
)

// HttpFetchErrorCode classifies a failed HttpFetch. The values are part of the plugin wire contract.
type HttpFetchErrorCode string

const (
	HttpFetchErrorNone             HttpFetchErrorCode = ""
	HttpFetchErrorPermissionDenied HttpFetchErrorCode = "permission_denied"
	HttpFetchErrorOffline          HttpFetchErrorCode = "offline"
	HttpFetchErrorInvalidURL       HttpFetchErrorCode = "invalid_url"
	HttpFetchErrorInvalidOption    HttpFetchErrorCode = "invalid_option"
	HttpFetchErrorTimeout          HttpFetchErrorCode = "timeout"
	HttpFetchErrorCanceled         HttpFetchErrorCode = "canceled"
	HttpFetchErrorResponseTooLarge HttpFetchErrorCode = "response_too_large"
	HttpFetchErrorNetwork          HttpFetchErrorCode = "network_error"
	HttpFetchErrorCacheWrite       HttpFetchErrorCode = "cache_write_error"
)

const (
	httpFetchDefaultTimeout     = 10 * time.Second
	httpFetchMaxTimeout         = 5 * time.Minute
	httpFetchDefaultMaxBytes    = int64(5 << 20)
	httpFetchMaxMemoryBytes     = int64(20 << 20)
	httpFetchMaxCacheBytes      = int64(50 << 20)
	httpFetchMaxRedirects       = 10
	httpFetchDefaultConcurrency = 6
	httpFetchMaxConcurrency     = 16
	httpFetchMaxBatchRequests   = 128
	httpFetchBatchBudgetBytes   = 20 << 20
)

// HttpFetchOption describes one request executed by Core on behalf of a plugin.
// Zero values keep the documented defaults, so fields can be added without breaking callers.
type HttpFetchOption struct {
	URL     string
	Method  string // defaults to GET
	Headers map[string]string
	// Body is sent as UTF-8 text. BodyBase64 takes precedence and carries binary payloads.
	Body       string
	BodyBase64 string
	// TimeoutMs defaults to 10000 and is capped at 300000.
	TimeoutMs int
	// FollowRedirects defaults to true when nil. Every redirect hop is checked against Permissions.Network.
	FollowRedirects *bool
	// MaxResponseBytes defaults to 5 MiB, capped at 20 MiB in memory or 50 MiB with SaveToCache.
	MaxResponseBytes int64
	// ResponseBinary returns the body as BodyBase64 instead of Body.
	ResponseBinary bool
	// SaveToCache streams the body to the plugin cache folder and returns CachedFilePath instead of the body.
	SaveToCache bool
	// CacheKey makes the cached file name deterministic; it never becomes a path.
	CacheKey string
}

type HttpFetchResult struct {
	Success        bool
	StatusCode     int
	Headers        map[string]string
	Body           string
	BodyBase64     string
	CachedFilePath string
	FinalURL       string
	BlockedHost    string
	ErrCode        HttpFetchErrorCode
	ErrMsg         string
}

type HttpFetchBatchOption struct {
	// A batch accepts 128 requests and shares 20 MiB for response headers and in-memory bodies.
	Requests []HttpFetchOption
	// MaxConcurrency defaults to 6 and is capped at 16.
	MaxConcurrency int
}

// UnmarshalJSON checks the item limit while decoding, before an untrusted array can grow the request slice.
func (o *HttpFetchBatchOption) UnmarshalJSON(data []byte) error {
	var wire struct {
		Requests       json.RawMessage
		MaxConcurrency int
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	next := HttpFetchBatchOption{MaxConcurrency: wire.MaxConcurrency}
	if len(wire.Requests) > 0 && !bytes.Equal(wire.Requests, []byte("null")) {
		d := json.NewDecoder(bytes.NewReader(wire.Requests))
		if token, err := d.Token(); err != nil || token != json.Delim('[') {
			return errors.New("Requests must be an array")
		}
		for d.More() {
			if len(next.Requests) >= httpFetchMaxBatchRequests {
				return fmt.Errorf("batch exceeds %d requests", httpFetchMaxBatchRequests)
			}
			var item HttpFetchOption
			if err := d.Decode(&item); err != nil {
				return err
			}
			next.Requests = append(next.Requests, item)
		}
	}
	*o = next
	return nil
}

// HttpFetchBatchResult keeps Results in the same order as the requests.
type HttpFetchBatchResult struct {
	Success bool
	ErrMsg  string
	Results []HttpFetchResult
}

// errRedirectDenied marks a redirect blocked by the network allowlist.
type errRedirectDenied struct {
	cause error
	host  string
}

func (e *errRedirectDenied) Error() string { return e.cause.Error() }
func (e *errRedirectDenied) Unwrap() error { return e.cause }

func extractBlockedHost(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if port := parsed.Port(); port != "" {
		return host + ":" + port
	}
	return host
}

func httpFetchFailure(code HttpFetchErrorCode, message string) HttpFetchResult {
	return HttpFetchResult{ErrCode: code, ErrMsg: message}
}

// HttpFetch performs the request in Core so the proxy, offline mode and permission policy
// apply uniformly, whatever runtime the plugin uses.
func (a *APIImpl) HttpFetch(ctx context.Context, option HttpFetchOption) HttpFetchResult {
	return a.httpFetch(ctx, option, nil)
}

// httpFetch charges retained headers and in-memory bodies to the optional shared batch budget.
func (a *APIImpl) httpFetch(ctx context.Context, option HttpFetchOption, budget *httpBatchBudget) HttpFetchResult {
	if network.IsOffline() {
		return httpFetchFailure(HttpFetchErrorOffline, network.ErrOffline.Error())
	}
	if err := a.pluginInstance.CanAccessNetworkURL(option.URL); err != nil {
		code := HttpFetchErrorPermissionDenied
		if strings.HasPrefix(err.Error(), "invalid url") {
			code = HttpFetchErrorInvalidURL
		}
		failure := httpFetchFailure(code, err.Error())
		if code == HttpFetchErrorPermissionDenied {
			failure.BlockedHost = extractBlockedHost(option.URL)
		}
		return failure
	}

	method := strings.ToUpper(strings.TrimSpace(option.Method))
	if method == "" {
		method = http.MethodGet
	}
	timeout := httpFetchDefaultTimeout
	if option.TimeoutMs < 0 {
		return httpFetchFailure(HttpFetchErrorInvalidOption, "TimeoutMs must not be negative")
	}
	if option.TimeoutMs > 0 {
		timeout = min(time.Duration(option.TimeoutMs)*time.Millisecond, httpFetchMaxTimeout)
	}
	maxBytes := option.MaxResponseBytes
	limit := httpFetchMaxMemoryBytes
	if option.SaveToCache {
		limit = httpFetchMaxCacheBytes
	}
	if maxBytes < 0 {
		return httpFetchFailure(HttpFetchErrorInvalidOption, "MaxResponseBytes must not be negative")
	}
	if maxBytes == 0 {
		maxBytes = min(httpFetchDefaultMaxBytes, limit)
		if option.SaveToCache {
			maxBytes = limit
		}
	}
	maxBytes = min(maxBytes, limit)

	var body io.Reader
	switch {
	case option.BodyBase64 != "":
		decoded, err := base64.StdEncoding.DecodeString(option.BodyBase64)
		if err != nil {
			return httpFetchFailure(HttpFetchErrorInvalidOption, "BodyBase64 is not valid base64")
		}
		body = bytes.NewReader(decoded)
	case option.Body != "":
		body = strings.NewReader(option.Body)
	}

	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, method, option.URL, body)
	if err != nil {
		return httpFetchFailure(HttpFetchErrorInvalidURL, err.Error())
	}
	request.Header.Set("User-Agent", "Wox")
	for key, value := range option.Headers {
		request.Header.Set(key, value)
	}

	// The shared client carries Wox's proxy and offline guard; only redirect handling is request-scoped.
	base := util.GetHTTPClient(ctx)
	followRedirects := option.FollowRedirects == nil || *option.FollowRedirects
	client := &http.Client{Transport: base.Transport, Jar: nil, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !followRedirects {
			return http.ErrUseLastResponse
		}
		if len(via) >= httpFetchMaxRedirects {
			return errors.New("stopped after too many redirects")
		}
		if network.IsOffline() {
			return network.ErrOffline
		}
		if err := a.pluginInstance.CanAccessNetworkURL(req.URL.String()); err != nil {
			return &errRedirectDenied{cause: err, host: extractBlockedHost(req.URL.String())}
		}
		return nil
	}}

	response, err := client.Do(request)
	if err != nil {
		return classifyHttpFetchError(ctx, requestCtx, err)
	}
	defer response.Body.Close()

	result := HttpFetchResult{
		Success:    true,
		StatusCode: response.StatusCode,
		Headers:    make(map[string]string, len(response.Header)),
		FinalURL:   response.Request.URL.String(),
	}
	for key := range response.Header {
		value := response.Header.Get(key)
		if budget != nil && !budget.reserve(len(key)+len(value)) {
			return httpFetchFailure(HttpFetchErrorResponseTooLarge, "batch response budget exceeded")
		}
		result.Headers[key] = value
	}

	if option.SaveToCache && response.StatusCode >= 200 && response.StatusCode < 300 {
		cached, fetchErr := a.saveHttpFetchToCache(option, result.FinalURL, response, maxBytes)
		if fetchErr != nil {
			failure := classifyHttpFetchError(ctx, requestCtx, fetchErr)
			failure.StatusCode, failure.FinalURL, failure.Headers = result.StatusCode, result.FinalURL, result.Headers
			return failure
		}
		result.CachedFilePath = cached
		return result
	}

	var responseReader io.Reader = response.Body
	if budget != nil {
		responseReader = &batchBodyReader{Reader: responseReader, budget: budget, binary: option.ResponseBinary}
	}
	limited := &io.LimitedReader{R: responseReader, N: maxBytes + 1}
	payload, err := readHttpFetchBody(limited, option.ResponseBinary)
	if err != nil {
		return classifyHttpFetchError(ctx, requestCtx, err)
	}
	if limited.N == 0 {
		failure := httpFetchFailure(HttpFetchErrorResponseTooLarge, fmt.Sprintf("response exceeds %d bytes", maxBytes))
		failure.StatusCode, failure.FinalURL = result.StatusCode, result.FinalURL
		return failure
	}
	if option.ResponseBinary {
		result.BodyBase64 = payload
	} else {
		result.Body = payload
	}
	return result
}

const httpFetchBlockSize = 32 << 10

// Reuse one block per active reader. Overflow blocks belong to the response
// so a burst of large downloads cannot leave entire bodies in the pool.
var httpFetchFirstBlock = sync.Pool{New: func() any { return new([httpFetchBlockSize]byte) }}

// readHttpFetchBody assembles the final string directly from bounded blocks.
// Decompressed and chunked responses often have no usable Content-Length.
func readHttpFetchBody(r *io.LimitedReader, binary bool) (string, error) {
	first := httpFetchFirstBlock.Get().(*[httpFetchBlockSize]byte)
	defer httpFetchFirstBlock.Put(first)
	block := first[:0]
	blocks := make([][]byte, 0, 8)
	total := 0
	for {
		n, err := r.Read(block[len(block):cap(block)])
		if err != nil && err != io.EOF {
			return "", err
		}
		if r.N == 0 {
			// The caller includes one extra byte to distinguish an exact fit.
			return "", nil
		}
		total += n
		block = block[:len(block)+n]
		if err == io.EOF {
			break
		}
		if len(block) == cap(block) {
			blocks = append(blocks, block)
			// Keep the first overflow small for responses just over 32 KiB.
			// Larger bodies amortize allocations without growing a contiguous slice.
			size := httpFetchBlockSize
			if len(blocks) > 1 {
				size *= 2
			}
			block = make([]byte, 0, min(int64(size), r.N))
		}
	}
	if len(blocks) == 0 && !binary {
		return string(block), nil
	}

	blocks = append(blocks, block)
	var out strings.Builder
	if binary {
		// One encoder carries partial triples across block boundaries.
		out.Grow(base64.StdEncoding.EncodedLen(total))
		enc := base64.NewEncoder(base64.StdEncoding, &out)
		for _, part := range blocks {
			_, _ = enc.Write(part)
		}
		_ = enc.Close()
	} else {
		out.Grow(total)
		for _, part := range blocks {
			out.Write(part)
		}
	}
	return out.String(), nil
}

// errCacheWrite wraps local cache failures so they are not reported as network errors.
type errCacheWrite struct{ cause error }

func (e *errCacheWrite) Error() string { return e.cause.Error() }
func (e *errCacheWrite) Unwrap() error { return e.cause }

func classifyHttpFetchError(parent, request context.Context, err error) HttpFetchResult {
	var denied *errRedirectDenied
	var cacheErr *errCacheWrite
	var tooLarge *errResponseTooLarge
	switch {
	case errors.As(err, &denied):
		failure := httpFetchFailure(HttpFetchErrorPermissionDenied, denied.Error())
		failure.BlockedHost = denied.host
		return failure
	case errors.As(err, &cacheErr):
		return httpFetchFailure(HttpFetchErrorCacheWrite, cacheErr.Error())
	case errors.As(err, &tooLarge):
		return httpFetchFailure(HttpFetchErrorResponseTooLarge, tooLarge.Error())
	case parent.Err() != nil:
		return httpFetchFailure(HttpFetchErrorCanceled, parent.Err().Error())
	case errors.Is(request.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		return httpFetchFailure(HttpFetchErrorTimeout, "request timed out")
	case errors.Is(err, network.ErrOffline):
		return httpFetchFailure(HttpFetchErrorOffline, err.Error())
	}
	return httpFetchFailure(HttpFetchErrorNetwork, err.Error())
}

type errResponseTooLarge struct{ limit int64 }

func (e *errResponseTooLarge) Error() string {
	return fmt.Sprintf("response exceeds %d bytes", e.limit)
}

// saveHttpFetchToCache streams to a temp file and renames it so readers never see partial images.
func (a *APIImpl) saveHttpFetchToCache(option HttpFetchOption, finalURL string, response *http.Response, maxBytes int64) (string, error) {
	directory, err := util.GetLocation().EnsurePluginCacheDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return "", &errCacheWrite{cause: err}
	}
	name := httpFetchCacheFileName(option.CacheKey, finalURL, response.Header.Get("Content-Type"))
	temp, err := os.CreateTemp(directory, ".fetch-*")
	if err != nil {
		return "", &errCacheWrite{cause: err}
	}
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(temp.Name())
		}
	}()
	written, err := io.Copy(temp, io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return "", err
	}
	if written > maxBytes {
		return "", &errResponseTooLarge{limit: maxBytes}
	}
	if err := temp.Close(); err != nil {
		return "", &errCacheWrite{cause: err}
	}
	target := filepath.Join(directory, name)
	if err := os.Rename(temp.Name(), target); err != nil {
		return "", &errCacheWrite{cause: err}
	}
	committed = true
	return target, nil
}

// httpFetchCacheFileName derives a flat, traversal-proof file name from the key or URL.
func httpFetchCacheFileName(cacheKey, finalURL, contentType string) string {
	seed := cacheKey
	if seed == "" {
		seed = finalURL
	}
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:16]) + httpFetchCacheExtension(finalURL, contentType)
}

func httpFetchCacheExtension(finalURL, contentType string) string {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch mediaType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/svg+xml":
		return ".svg"
	}
	if parsed, err := url.Parse(finalURL); err == nil {
		ext := strings.ToLower(path.Ext(parsed.Path))
		if len(ext) >= 2 && len(ext) <= 6 && strings.Trim(ext[1:], "abcdefghijklmnopqrstuvwxyz0123456789") == "" {
			return ext
		}
	}
	return ".bin"
}

// The shared budget counts bytes as they arrive, before concurrent workers retain their bodies.
type httpBatchBudget struct{ remaining atomic.Int64 }

func (b *httpBatchBudget) reserve(n int) bool {
	for {
		left := b.remaining.Load()
		if int64(n) > left {
			return false
		}
		if b.remaining.CompareAndSwap(left, left-int64(n)) {
			return true
		}
	}
}

type batchBodyReader struct {
	io.Reader
	budget    *httpBatchBudget
	binary    bool
	bytesRead int
}

func (r *batchBodyReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	cost := n
	if r.binary {
		cost = base64.StdEncoding.EncodedLen(r.bytesRead+n) - base64.StdEncoding.EncodedLen(r.bytesRead)
		r.bytesRead += n
	}
	if !r.budget.reserve(cost) {
		return 0, &errResponseTooLarge{limit: httpFetchBatchBudgetBytes}
	}
	return n, err
}

// HttpFetchBatch runs requests concurrently while keeping result order and isolating failures.
func (a *APIImpl) HttpFetchBatch(ctx context.Context, option HttpFetchBatchOption) HttpFetchBatchResult {
	if len(option.Requests) > httpFetchMaxBatchRequests {
		return HttpFetchBatchResult{ErrMsg: fmt.Sprintf("batch exceeds %d requests", httpFetchMaxBatchRequests)}
	}
	results := make([]HttpFetchResult, len(option.Requests))
	concurrency := option.MaxConcurrency
	if concurrency <= 0 {
		concurrency = httpFetchDefaultConcurrency
	}
	concurrency = min(concurrency, httpFetchMaxConcurrency)

	var budget httpBatchBudget
	budget.remaining.Store(httpFetchBatchBudgetBytes)
	var next atomic.Int64
	var wait sync.WaitGroup
	for range min(concurrency, len(results)) {
		wait.Go(func() {
			for {
				index := int(next.Add(1) - 1)
				if index >= len(results) {
					return
				}
				if err := ctx.Err(); err != nil {
					results[index] = httpFetchFailure(HttpFetchErrorCanceled, err.Error())
					continue
				}
				results[index] = a.httpFetch(ctx, option.Requests[index], &budget)
			}
		})
	}
	wait.Wait()
	return HttpFetchBatchResult{Success: true, Results: results}
}
