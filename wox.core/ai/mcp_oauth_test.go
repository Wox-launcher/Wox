package ai

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// An unrelated browser request must not consume the OAuth attempt.
func TestMCPOAuthLoopbackStateAndLifetime(t *testing.T) {
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var address string
	code, err := waitMCPOAuthCode(ctx, "expected", func(redirectURL string) error {
		u, err := url.Parse(redirectURL)
		require.NoError(t, err)
		require.Equal(t, "http", u.Scheme)
		require.Equal(t, "127.0.0.1", u.Hostname())
		require.NotEmpty(t, u.Port())
		require.Equal(t, mcpOAuthCallbackPath, u.Path)
		address = u.Host
		for _, state := range []string{"wrong", "expected"} {
			res, err := client.Get(redirectURL + "?code=sample&state=" + state)
			require.NoError(t, err)
			res.Body.Close()
			if state == "wrong" {
				require.Equal(t, 400, res.StatusCode)
			} else {
				require.Equal(t, 200, res.StatusCode)
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, "sample", code)
	next, err := net.Listen("tcp4", address)
	require.NoError(t, err)
	next.Close()
}

// Compare overlapping attempts because the OS may reuse a released port.
func TestMCPOAuthConcurrentCallbacksUseIndependentPorts(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := waitMCPOAuthCode(ctx, "first", func(first string) error {
		_, err := waitMCPOAuthCode(ctx, "second", func(second string) error {
			require.NotEqual(t, first, second)
			cancel()
			return nil
		})
		require.ErrorIs(t, err, context.Canceled)
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
}
