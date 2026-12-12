package util

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"wox/network"
)

func TestUpdateHTTPProxyReplacesAndClearsExplicitProxy(t *testing.T) {
	if err := GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")

	clientMutex.Lock()
	previous := httpClient
	previousProxyURL := currentHTTPProxyURL
	httpClient = nil
	currentHTTPProxyURL = ""
	clientMutex.Unlock()
	t.Cleanup(func() {
		clientMutex.Lock()
		httpClient = previous
		currentHTTPProxyURL = previousProxyURL
		clientMutex.Unlock()
	})

	ctx := context.Background()
	const rawURL = "https://sync.woxlauncher.com/v1/sync/devices/list"
	ApplyHTTPProxy(ctx, true, "http://127.0.0.1:7890")
	if got := proxyFor(t, rawURL); got != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %q, want http://127.0.0.1:7890", got)
	}
	if got := CurrentHTTPProxyURL(); got != "http://127.0.0.1:7890" {
		t.Fatalf("CurrentHTTPProxyURL() = %q, want http://127.0.0.1:7890", got)
	}

	ApplyHTTPProxy(ctx, true, "http://127.0.0.1:8080")
	if got := proxyFor(t, rawURL); got != "http://127.0.0.1:8080" {
		t.Fatalf("proxy = %q, want http://127.0.0.1:8080", got)
	}
	if got := CurrentHTTPProxyURL(); got != "http://127.0.0.1:8080" {
		t.Fatalf("CurrentHTTPProxyURL() = %q, want http://127.0.0.1:8080", got)
	}

	ApplyHTTPProxy(ctx, false, "http://127.0.0.1:8080")
	if got := proxyFor(t, rawURL); got != "" {
		t.Fatalf("proxy after disable = %q, want direct", got)
	}
	if got := CurrentHTTPProxyURL(); got != "" {
		t.Fatalf("CurrentHTTPProxyURL() after disable = %q, want empty", got)
	}
}

func proxyFor(t *testing.T, rawURL string) string {
	t.Helper()
	client := GetHTTPClient(context.Background())
	transport, ok := network.BaseTransport(client.Transport).(*http.Transport)
	if !ok || transport == nil || transport.Proxy == nil {
		return ""
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	proxyURL, err := transport.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxyURL == nil {
		return ""
	}
	return proxyURL.String()
}

// HTTP status errors can reach the core log through callers that format the error.
func TestHTTPStatusErrorHidesURL(t *testing.T) {
	const marker = "synthetic-private-url"
	err := &HTTPStatusError{Method: http.MethodGet, URL: "https://user:" + marker + "@" + marker + ".example/" + marker + "?q=" + marker + "#" + marker, StatusCode: 403}
	if text := err.Error(); strings.Contains(text, marker) || !strings.Contains(text, "403") || !strings.Contains(text, "GET") {
		t.Fatalf("unexpected HTTP diagnostic: %s", text)
	}
}
