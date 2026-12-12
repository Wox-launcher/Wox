package audio

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

type failingStreamReader struct {
	sent bool
}

func (f *failingStreamReader) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		data := append([]byte("ID3"), make([]byte, 600)...)
		n := copy(p, data)
		return n, nil
	}
	return 0, errors.New("upstream connection reset")
}

func (f *failingStreamReader) Close() error { return nil }

func TestStreamRelayAbortsMidStreamErrorsAndTimesOutHungHeaders(t *testing.T) {
	const origin = "https://8.8.8.8"
	allowAll := func(string) error { return nil }

	// Mid-stream read errors must abort the HTTP response instead of sending a clean chunked EOF.
	t.Run("mid-stream error aborts response", func(t *testing.T) {
		transport := streamRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			header := make(http.Header)
			header.Set("Content-Type", "audio/mpeg")
			return &http.Response{
				Request:       r,
				StatusCode:    http.StatusOK,
				ContentLength: -1,
				Header:        header,
				Body:          &failingStreamReader{},
			}, nil
		})
		local, closeStream, err := OpenStream(t.Context(), origin+"/live.mp3", transport, allowAll)
		require.NoError(t, err)
		t.Cleanup(closeStream)

		resp, err := http.Get(local)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_, readErr := io.ReadAll(resp.Body)
		require.Error(t, readErr)
	})

	// Hanging upstream headers must fail with 502 instead of blocking indefinitely.
	t.Run("hung headers time out", func(t *testing.T) {
		prevTimeout := streamHeaderTimeout
		streamHeaderTimeout = 80 * time.Millisecond
		t.Cleanup(func() { streamHeaderTimeout = prevTimeout })

		transport := streamRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		local, closeStream, err := OpenStream(t.Context(), origin+"/hung.mp3", transport, allowAll)
		require.NoError(t, err)
		t.Cleanup(closeStream)

		resp, err := http.Get(local)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusBadGateway, resp.StatusCode)
	})

	// Small live chunks must flush immediately rather than waiting for net/http's 4 KiB buffer.
	t.Run("live chunks flush immediately", func(t *testing.T) {
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		transport := streamRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			header := make(http.Header)
			header.Set("Content-Type", "audio/mpeg")
			return &http.Response{
				Request:    r,
				StatusCode: http.StatusOK,
				Header:     header,
				Body:       pr,
			}, nil
		})
		go func() {
			first := append([]byte("ID3"), make([]byte, 600)...)
			_, _ = pw.Write(first)
			// Second chunk is intentionally smaller than net/http's 4 KiB write buffer.
			_, _ = pw.Write(make([]byte, 1400))
		}()

		local, closeStream, err := OpenStream(t.Context(), origin+"/chunked.mp3", transport, allowAll)
		require.NoError(t, err)
		t.Cleanup(closeStream)

		resp, err := http.Get(local)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		done := make(chan int, 1)
		go func() {
			buf := make([]byte, 2003)
			n, _ := io.ReadFull(resp.Body, buf)
			done <- n
		}()
		select {
		case n := <-done:
			require.Equal(t, 2003, n)
		case <-time.After(2 * time.Second):
			t.Fatal("expected live audio chunks to flush before 4 KiB buffer filled")
		}
	})

	// Live streams must asynchronously read ahead into the ring buffer while the client pauses reads.
	t.Run("live stream reads ahead while downstream pauses", func(t *testing.T) {
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		transport := streamRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			header := make(http.Header)
			header.Set("Content-Type", "audio/mpeg")
			return &http.Response{
				Request:       r,
				StatusCode:    http.StatusOK,
				ContentLength: -1,
				Header:        header,
				Body:          pr,
			}, nil
		})
		wroteAll := make(chan struct{})
		payload := append([]byte("ID3"), make([]byte, 128<<10)...)
		for i := 3; i < len(payload); i++ {
			payload[i] = byte(i % 251)
		}
		go func() {
			_, _ = pw.Write(payload[:1024])
			_, _ = pw.Write(payload[1024:])
			close(wroteAll)
			_ = pw.Close()
		}()

		local, closeStream, err := OpenStream(t.Context(), origin+"/readahead.mp3", transport, allowAll)
		require.NoError(t, err)
		t.Cleanup(closeStream)

		resp, err := http.Get(local)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		// Upstream finishes pushing 128 KiB into the relay ring buffer before we start reading.
		select {
		case <-wroteAll:
		case <-time.After(2 * time.Second):
			t.Fatal("expected stream relay read-ahead buffer to drain upstream burst while client waited")
		}

		got, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, payload, got)
	})
}
