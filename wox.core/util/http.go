package util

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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"wox/network"
)

var (
	httpClient          *http.Client
	currentHTTPProxyURL string
	clientMutex         sync.Mutex
	defaultUA           = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36"

	// fallbackDNSServers are used when the primary DNS resolution fails (e.g., "no such host").
	fallbackDNSServers       = []string{"1.1.1.1:53", "8.8.8.8:53"}
	fallbackDNSLookupTimeout = 3 * time.Second
)

// newRequest creates a new http request with common headers
func newRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUA)
	return req, nil
}

// doRequest executes the request and handles common response processing
func doRequest(req *http.Request) ([]byte, error) {
	resp, err := doRequestWithClient(req, GetHTTPClient(req.Context()), true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, &HTTPStatusError{Method: req.Method, URL: req.URL.String(), StatusCode: resp.StatusCode}
	}

	return io.ReadAll(resp.Body)
}

func doRequestWithClient(req *http.Request, client *http.Client, allowFallback bool) (*http.Response, error) {
	resp, err := client.Do(req)
	if err != nil && allowFallback && shouldRetryWithFallback(err) {
		fallbackClient := getFallbackHTTPClient(req.Context())
		if fallbackClient != nil {
			GetLogger().Warn(req.Context(), "dns resolution failed, retrying with fallback resolver")
			return doRequestWithClient(req.Clone(req.Context()), fallbackClient, false)
		}
	}
	return resp, err
}

func HttpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := newRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return doRequest(req)
}

// HTTPStatusError is a completed HTTP response with a non-success status.
type HTTPStatusError struct {
	Method     string
	URL        string
	StatusCode int
}

func (e *HTTPStatusError) HTTPStatusCode() int { return e.StatusCode }

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("http %s failed, status code: %d", e.Method, e.StatusCode)
}

// HttpOpen performs a GET and returns the response so callers can sniff before reading the body.
func HttpOpen(ctx context.Context, rawURL string) (*http.Response, error) {
	return HttpOpenWithHeaders(ctx, rawURL, nil)
}

// HttpOpenWithHeaders performs a GET with extra headers. Caller must close Body.
func HttpOpenWithHeaders(ctx context.Context, rawURL string, headers map[string]string) (*http.Response, error) {
	req, err := newRequest(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := doRequestWithClient(req, GetHTTPClient(req.Context()), true)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		_ = resp.Body.Close()
		return nil, &HTTPStatusError{Method: http.MethodGet, URL: rawURL, StatusCode: resp.StatusCode}
	}
	return resp, nil
}

func HttpGetWithHeaders(ctx context.Context, url string, headers map[string]string) ([]byte, error) {
	req, err := newRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	return doRequest(req)
}

func HttpPost(ctx context.Context, url string, body any) ([]byte, error) {
	return HttpPostWithHeaders(ctx, url, body, nil)
}

func HttpPostWithHeaders(ctx context.Context, url string, body any, headers map[string]string) ([]byte, error) {
	jsonData, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := newRequest(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	if headers != nil {
		for k, v := range headers {
			req.Header.Set(k, v)
		}
	}

	return doRequest(req)
}

func HttpDownload(ctx context.Context, url string, dest string) error {
	return HttpDownloadWithProgress(ctx, url, dest, nil)
}

// HttpDownloadWithProgress downloads a file from url to dest with optional progress callback
// progressCallback receives (downloaded bytes, total bytes). Total bytes may be -1 if Content-Length is not available.
func HttpDownloadWithProgress(ctx context.Context, url string, dest string, progressCallback func(downloaded int64, total int64)) error {
	req, err := newRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	return httpDownloadWithClient(ctx, req, dest, progressCallback, GetHTTPClient(ctx), true)
}

// HttpDownloadBytes downloads a small resource with a hard size limit and reports transferred bytes.
func HttpDownloadBytes(ctx context.Context, url string, limit int64, progress func(int64, int64)) ([]byte, error) {
	req, err := newRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := doRequestWithClient(req, GetHTTPClient(ctx), true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{Method: req.Method, URL: url, StatusCode: resp.StatusCode}
	}
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("download exceeds %d bytes", limit)
	}
	var data bytes.Buffer
	reader := io.LimitReader(resp.Body, limit+1)
	buffer := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buffer)
		data.Write(buffer[:n])
		if int64(data.Len()) > limit {
			return nil, fmt.Errorf("download exceeds %d bytes", limit)
		}
		if n > 0 && progress != nil {
			progress(int64(data.Len()), resp.ContentLength)
		}
		if err == io.EOF {
			return data.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// ApplyHTTPProxy installs the current proxy switch and address on the shared client.
// A disabled switch clears the explicit proxy immediately, even when an address is still stored.
func ApplyHTTPProxy(ctx context.Context, enabled bool, proxyURL string) {
	if !enabled {
		proxyURL = ""
	}
	UpdateHTTPProxy(ctx, proxyURL)
}

func UpdateHTTPProxy(ctx context.Context, proxyUrl string) {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	proxyUrl = strings.TrimSpace(proxyUrl)
	previous := httpClient
	if proxyUrl == "" {
		// An empty address means Wox's own proxy is off. Drop the explicit client so the
		// next request uses the same default transport as a startup with the switch off.
		// Keeping the previous client is why turning the switch off still dialed the old proxy.
		currentHTTPProxyURL = ""
		if httpClient == nil {
			return
		}
		httpClient = nil
		GetLogger().Info(ctx, "cleared HTTP proxy")
		closeIdleHTTPClient(previous)
		return
	}

	proxyURL, err := url.Parse(proxyUrl)
	if err != nil {
		GetLogger().Error(ctx, "failed to parse HTTP proxy URL")
		return
	}

	GetLogger().Info(ctx, "enabled HTTP proxy")
	currentHTTPProxyURL = proxyUrl
	httpClient = &http.Client{
		Transport: network.Wrap(&http.Transport{Proxy: http.ProxyURL(proxyURL)}),
	}
	closeIdleHTTPClient(previous)
}

// CurrentHTTPProxyURL returns the active explicit proxy URL so short-lived helpers can mirror it.
func CurrentHTTPProxyURL() string {
	clientMutex.Lock()
	defer clientMutex.Unlock()
	return currentHTTPProxyURL
}

func closeIdleHTTPClient(client *http.Client) {
	if client == nil || client.Transport == nil {
		return
	}
	closer, ok := client.Transport.(interface{ CloseIdleConnections() })
	if !ok {
		return
	}
	closer.CloseIdleConnections()
}

func getClient() *http.Client {
	if httpClient == nil {
		httpClient = &http.Client{Transport: network.Wrap(nil)}
	}
	return httpClient
}

// GetHTTPClient returns a http client with proxy settings from context
func GetHTTPClient(ctx context.Context) *http.Client {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	return getClient()
}

func shouldRetryWithFallback(err error) bool {
	// Check if the error is a DNS error, see #4303
	var dnsErr *net.DNSError
	return !network.IsOffline() && errors.As(err, &dnsErr)
}

func getFallbackHTTPClient(ctx context.Context) *http.Client {
	clientMutex.Lock()
	defer clientMutex.Unlock()

	baseClient := getClient()

	var baseTransport *http.Transport
	switch t := network.BaseTransport(baseClient.Transport).(type) {
	case nil:
		baseTransport = http.DefaultTransport.(*http.Transport)
	case *http.Transport:
		baseTransport = t
	default:
		GetLogger().Warn(ctx, fmt.Sprintf("unsupported transport type, skip DNS fallback: %T", baseClient.Transport))
		return nil
	}

	fallbackTransport := baseTransport.Clone()
	fallbackTransport.DialContext = func(dialCtx context.Context, networkName, addr string) (net.Conn, error) {
		return dialWithFallbackDNS(dialCtx, networkName, addr, fallbackDNSServers, fallbackDNSLookupTimeout)
	}

	return &http.Client{
		Transport: network.Wrap(fallbackTransport),
		Timeout:   baseClient.Timeout,
	}
}

// newFallbackServerResolver returns a pure-Go resolver pinned to a single fallback DNS server.
func newFallbackServerResolver(dnsAddr string, dialTimeout time.Duration) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(dialCtx context.Context, networkName, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: dialTimeout}
			return d.DialContext(dialCtx, networkName, dnsAddr)
		},
	}
}

// resolveHostWithFallbackDNS queries each DNS server sequentially with its own lookup timeout.
// Looping inside net.Resolver.Dial does not fail over for UDP because UDP DialContext succeeds
// without verifying server reachability, so a timed-out first server previously blocked later servers.
func resolveHostWithFallbackDNS(ctx context.Context, host string, dnsServers []string, perServerTimeout time.Duration) (string, []net.IPAddr, error) {
	var lastErr error
	for _, dnsAddr := range dnsServers {
		if ctx.Err() != nil {
			if lastErr != nil {
				return "", nil, lastErr
			}
			return "", nil, ctx.Err()
		}

		serverCtx, cancel := context.WithTimeout(ctx, perServerTimeout)
		ips, err := newFallbackServerResolver(dnsAddr, perServerTimeout).LookupIPAddr(serverCtx, host)
		cancel()
		if err == nil && len(ips) > 0 {
			return dnsAddr, ips, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return "", nil, lastErr
	}
	return "", nil, fmt.Errorf("all fallback DNS servers failed")
}

// dialWithFallbackDNS selects a reachable fallback DNS server and delegates dialing to net.Dialer
// so Go retains native RFC 6555 dual-stack (Happy Eyeballs) connection behavior.
func dialWithFallbackDNS(ctx context.Context, networkName, addr string, dnsServers []string, perServerTimeout time.Duration) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) != nil {
		return (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext(ctx, networkName, addr)
	}

	dnsAddr, _, err := resolveHostWithFallbackDNS(ctx, host, dnsServers, perServerTimeout)
	if err != nil {
		return nil, err
	}

	return (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Resolver:  newFallbackServerResolver(dnsAddr, perServerTimeout),
	}).DialContext(ctx, networkName, addr)
}

func httpDownloadWithClient(ctx context.Context, req *http.Request, dest string, progressCallback func(downloaded int64, total int64), client *http.Client, allowFallback bool) (resultErr error) {
	resp, err := client.Do(req)
	if err != nil {
		if allowFallback && shouldRetryWithFallback(err) {
			fallbackClient := getFallbackHTTPClient(ctx)
			if fallbackClient != nil {
				GetLogger().Warn(ctx, "dns resolution failed, retrying download with fallback resolver")
				return httpDownloadWithClient(ctx, req.Clone(ctx), dest, progressCallback, fallbackClient, false)
			}
		}
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return &HTTPStatusError{Method: req.Method, URL: req.URL.String(), StatusCode: resp.StatusCode}
	}

	out, err := os.CreateTemp(filepath.Dir(dest), ".wox-download-*")
	if err != nil {
		return err
	}
	// Commit only a complete download so cancellation never destroys an existing cached resource.
	defer func() {
		closeErr := out.Close()
		if resultErr == nil {
			resultErr = closeErr
		}
		if resultErr == nil {
			resultErr = os.Rename(out.Name(), dest)
		}
		if resultErr != nil {
			_ = os.Remove(out.Name())
		}
	}()

	// Get total size from Content-Length header (may be -1 if not available)
	totalSize := resp.ContentLength

	// If no progress callback provided, use simple copy
	if progressCallback == nil {
		_, err = io.Copy(out, resp.Body)
		return err
	}

	// Use progress tracking copy
	var downloaded int64
	buf := make([]byte, 32*1024) // 32KB buffer

	for {
		nr, er := resp.Body.Read(buf)
		if nr > 0 {
			nw, ew := out.Write(buf[0:nr])
			if nw > 0 {
				downloaded += int64(nw)
			}
			if ew != nil {
				err = ew
				break
			}
			if nr != nw {
				err = io.ErrShortWrite
				break
			}

			// Call progress callback
			progressCallback(downloaded, totalSize)
		}
		if er != nil {
			if er != io.EOF {
				err = er
			}
			break
		}
	}

	return err
}
