package audio

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

type streamRoundTripFunc func(*http.Request) (*http.Response, error)

func (f streamRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The upstream transport is synthetic. Only the native player's loopback connection uses a socket.
func TestStreamAuthorizesRedirectsAndPlaylistChildren(t *testing.T) {
	const origin = "https://8.8.8.8"
	var childAllowed atomic.Bool
	childAllowed.Store(true)
	var deniedHits atomic.Int32
	authorize := func(raw string) error {
		u, err := url.Parse(raw)
		if err != nil || u.Host != "8.8.8.8" || (u.Path == "/segment.aac" && !childAllowed.Load()) {
			return errors.New("denied")
		}
		return nil
	}
	transport := streamRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		header := make(http.Header)
		status := 200
		var content string
		switch r.URL.Path {
		case "/index.m3u8":
			content = "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n#EXTINF:2,\nsegment.aac\n"
		case "/redirect":
			status = 302
			header.Set("Location", "https://1.1.1.1/forbidden")
		case "/blocked.m3u8":
			content = "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"https://1.1.1.1/key\"\n"
		case "/segment.aac":
			content = "\xff\xf1\x00\x00"
			header.Set("Content-Type", "audio/aac")
		default:
			deniedHits.Add(1)
		}
		return &http.Response{Request: r, StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(content))}, nil
	})
	for _, path := range []string{"/redirect", "/blocked.m3u8", "/index.m3u8"} {
		local, closeStream, err := OpenStream(t.Context(), origin+path, transport, authorize)
		require.NoError(t, err)
		t.Cleanup(closeStream)
		response, err := http.Get(local)
		require.NoError(t, err)
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		require.NoError(t, err)
		if path != "/index.m3u8" {
			require.Equal(t, http.StatusBadGateway, response.StatusCode)
			continue
		}
		require.Equal(t, 200, response.StatusCode)
		lines := strings.Split(strings.TrimSpace(string(body)), "\n")
		require.Contains(t, lines[2], `URI="http://127.0.0.1:`)
		child := lines[len(lines)-1]
		require.True(t, strings.HasPrefix(child, "http://127.0.0.1:"))
		res, err := http.Get(child)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		childAllowed.Store(false)
		res, err = http.Get(child)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, http.StatusBadGateway, res.StatusCode)
		closeStream()
		_, err = http.Get(local)
		require.Error(t, err)
	}
	require.Zero(t, deniedHits.Load())
}
