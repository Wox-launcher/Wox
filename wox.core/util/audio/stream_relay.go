package audio

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	streamHeaderTimeout   = 15 * time.Second
	liveStreamBufferBytes = 512 << 10 // 512 KiB (~64s of 64kbps live audio)
)

// A native player only receives signed loopback URLs. All upstream requests, including
// redirects, HLS renditions, encryption keys and segments, return through Core's policy.
type streamRelay struct {
	base      string
	key       []byte
	client    http.Client
	authorize func(string) error
}

// OpenStream gives the caller a session-scoped URL and a release function for the listener and active streams.
func OpenStream(ctx context.Context, raw string, transport http.RoundTripper, authorize func(string) error) (string, func(), error) {
	check := func(ctx context.Context, raw string) error {
		if len(raw) > 8192 {
			return errors.New("audio URL too long")
		}
		if err := authorize(raw); err != nil {
			return err
		}
		resolveCtx, cancel := context.WithTimeout(ctx, streamResolveTimeout)
		defer cancel()
		_, err := validatePublicHTTPURL(resolveCtx, raw)
		return err
	}
	if err := check(ctx, raw); err != nil {
		return "", nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	relay := &streamRelay{base: "http://" + listener.Addr().String(), key: []byte(rand.Text()), authorize: authorize}
	relay.client.Transport = streamTransport{transport, check}
	relay.client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxStreamRedirects {
			return errors.New("too many audio redirects")
		}
		return nil
	}
	server := &http.Server{Handler: relay, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	go server.Serve(listener)
	return relay.localURL(raw, false), func() { _ = server.Close() }, nil
}

type streamTransport struct {
	base  http.RoundTripper
	check func(context.Context, string) error
}

func (t streamTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.check(req.Context(), req.URL.String()); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func (s *streamRelay) signature(raw string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *streamRelay) localURL(raw string, key bool) string {
	u, _ := url.Parse(raw)
	resource := "media" + url.PathEscape(path.Ext(u.Path))
	if key {
		resource = "key"
	}
	return s.base + "/" + s.signature(resource+"?"+raw) + "/" + resource + "?src=" + url.QueryEscape(raw)
}

func (s *streamRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("src")
	sig, resource, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/")
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !hmac.Equal([]byte(sig), []byte(s.signature(resource+"?"+raw))) {
		http.NotFound(w, r)
		return
	}
	if err := s.serve(w, r, raw, resource == "key"); err != nil {
		http.Error(w, "audio source unavailable", http.StatusBadGateway)
	}
}

// serve follows remote redirects inside Core and never forwards an upstream Location to the player.
func (s *streamRelay) serve(w http.ResponseWriter, r *http.Request, raw string, key bool) error {
	headerCtx, cancelHeader := context.WithCancel(r.Context())
	defer cancelHeader()
	var headerSettled atomic.Bool
	headerTimer := time.AfterFunc(streamHeaderTimeout, func() {
		if headerSettled.CompareAndSwap(false, true) {
			cancelHeader()
		}
	})
	defer headerTimer.Stop()

	req, err := http.NewRequestWithContext(headerCtx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", streamUserAgentHeader)
	if v := r.Header.Get("Range"); v != "" && !key {
		req.Header.Set("Range", v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if !headerSettled.CompareAndSwap(false, true) && r.Context().Err() == nil {
			return context.DeadlineExceeded
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		headerSettled.Store(true)
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	// Identity keys are opaque AES-128 bytes and may be entirely printable.
	if key {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 17))
		headerSettled.Store(true)
		if err != nil || len(data) != 16 {
			return errors.New("invalid HLS key")
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "16")
		if r.Method != http.MethodHead {
			_, err = w.Write(data)
		}
		return err
	}
	reader := bufio.NewReader(resp.Body)
	prefix, peekErr := reader.Peek(512)
	if !headerSettled.CompareAndSwap(false, true) {
		return context.DeadlineExceeded
	}
	headerTimer.Stop()
	if len(prefix) == 0 && peekErr != nil && peekErr != io.EOF {
		return peekErr
	}
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	ext := strings.ToLower(path.Ext(resp.Request.URL.Path))
	isPLS := ext == ".pls" || ct == "audio/x-scpls" || bytes.HasPrefix(bytes.ToLower(prefix), []byte("[playlist]"))
	playlist := isPLS || ext == ".m3u8" || ext == ".m3u" || strings.Contains(ct, "mpegurl") || bytes.HasPrefix(bytes.TrimSpace(prefix), []byte("#EXTM3U"))
	if playlist {
		// A byte range cannot be safely rewritten as a complete playlist.
		if resp.StatusCode == http.StatusPartialContent {
			if req.Header.Get("Range") == "" {
				return errors.New("partial playlist")
			}
			full := r.Clone(r.Context())
			full.Header.Del("Range")
			return s.serve(w, full, raw, false)
		}
		body, err := io.ReadAll(io.LimitReader(reader, maxPlaylistBytes+1))
		if err != nil || len(body) > maxPlaylistBytes {
			return errors.New("invalid audio playlist size")
		}
		if !strings.Contains(string(body), "#EXT-X-") {
			ref := extractPlaylistStreamURL(string(body), isPLS)
			if ref == "" {
				return errors.New("empty audio playlist")
			}
			local, err := s.playlistURL(resp.Request.URL, ref, false)
			if err != nil {
				return err
			}
			http.Redirect(w, r, local, http.StatusFound)
			return nil
		}
		doc, err := s.rewriteHLS(resp.Request.URL, string(body))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		if r.Method != http.MethodHead {
			_, err = io.WriteString(w, doc)
		}
		return err
	}
	// Do not hand an unrecognized text manifest to a native framework which may follow its URLs.
	// AVPlayer probes seekable resources with a two-byte range before requesting media.
	probe := len(prefix) == 2 && resp.StatusCode == http.StatusPartialContent && strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-1/") && strings.HasPrefix(ct, "audio/")
	if !probe && !isMediaResponse(prefix, ct) {
		return errors.New("unsupported audio source")
	}
	for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		flusher, _ := w.(http.Flusher)
		var src io.Reader = reader
		if resp.ContentLength < 0 && r.Header.Get("Range") == "" {
			// Decouple bursty live-stream upstream reads from the player socket so bursts
			// accumulate in memory (up to liveStreamBufferBytes) and smooth out jitter.
			rb := newStreamReadAhead(reader, liveStreamBufferBytes)
			stopCancel := context.AfterFunc(r.Context(), func() {
				rb.Close()
				cancelHeader()
			})
			defer func() {
				stopCancel()
				rb.Close()
				cancelHeader()
				_ = resp.Body.Close()
				rb.Wait()
			}()
			src = rb
		}
		var block [32 << 10]byte
		for {
			n, err := src.Read(block[:])
			if n > 0 {
				if s.authorize(resp.Request.URL.String()) != nil {
					panic(http.ErrAbortHandler)
				}
				if _, writeErr := w.Write(block[:n]); writeErr != nil {
					return nil
				}
				// Flush each live audio chunk immediately instead of waiting for net/http's 4 KiB buffer.
				if flusher != nil {
					flusher.Flush()
				}
			}
			if err != nil {
				// Abort mid-stream network errors so native players see a dropped connection
				// rather than a clean chunked EOF (0\r\n\r\n).
				if err != io.EOF && r.Context().Err() == nil {
					panic(http.ErrAbortHandler)
				}
				return nil
			}
		}
	}
	return nil
}

// streamReadAhead continuously drains an upstream live reader into a bounded ring buffer
// so transient network bursts are absorbed without stalling the native player.
type streamReadAhead struct {
	mu       sync.Mutex
	notEmpty *sync.Cond
	notFull  *sync.Cond
	buf      []byte
	head     int
	tail     int
	count    int
	done     bool
	readErr  error
	closed   bool
	finished chan struct{}
}

func newStreamReadAhead(src io.Reader, capacity int) *streamReadAhead {
	if capacity < 32<<10 {
		capacity = 32 << 10
	}
	rb := &streamReadAhead{
		buf:      make([]byte, capacity),
		finished: make(chan struct{}),
	}
	rb.notEmpty = sync.NewCond(&rb.mu)
	rb.notFull = sync.NewCond(&rb.mu)
	go rb.produce(src)
	return rb
}

func (rb *streamReadAhead) produce(src io.Reader) {
	defer close(rb.finished)
	var chunk [32 << 10]byte
	for {
		n, err := src.Read(chunk[:])
		if n > 0 && !rb.push(chunk[:n]) {
			return
		}
		if err != nil {
			rb.mu.Lock()
			rb.done = true
			rb.readErr = err
			rb.notEmpty.Broadcast()
			rb.mu.Unlock()
			return
		}
	}
}

func (rb *streamReadAhead) push(data []byte) bool {
	for len(data) > 0 {
		rb.mu.Lock()
		for rb.count == len(rb.buf) && !rb.closed {
			rb.notFull.Wait()
		}
		if rb.closed {
			rb.mu.Unlock()
			return false
		}
		free := len(rb.buf) - rb.count
		take := min(len(data), free)
		first := min(take, len(rb.buf)-rb.tail)
		copy(rb.buf[rb.tail:rb.tail+first], data[:first])
		if first < take {
			copy(rb.buf[0:take-first], data[first:take])
		}
		rb.tail = (rb.tail + take) % len(rb.buf)
		rb.count += take
		data = data[take:]
		rb.notEmpty.Signal()
		rb.mu.Unlock()
	}
	return true
}

func (rb *streamReadAhead) Read(p []byte) (int, error) {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	for rb.count == 0 && !rb.done && !rb.closed {
		rb.notEmpty.Wait()
	}
	if rb.count > 0 {
		take := min(len(p), rb.count)
		first := min(take, len(rb.buf)-rb.head)
		copy(p[:first], rb.buf[rb.head:rb.head+first])
		if first < take {
			copy(p[first:take], rb.buf[0:take-first])
		}
		rb.head = (rb.head + take) % len(rb.buf)
		rb.count -= take
		rb.notFull.Signal()
		return take, nil
	}
	if rb.done && rb.readErr != nil {
		return 0, rb.readErr
	}
	return 0, io.EOF
}

func (rb *streamReadAhead) Close() {
	rb.mu.Lock()
	if !rb.closed {
		rb.closed = true
		rb.notEmpty.Broadcast()
		rb.notFull.Broadcast()
	}
	rb.mu.Unlock()
}

func (rb *streamReadAhead) Wait() {
	<-rb.finished
}

// Reject unknown text-based manifests that a native media framework might otherwise expand.
func isMediaResponse(prefix []byte, contentType string) bool {
	if len(prefix) == 0 || strings.HasPrefix(contentType, "text/") || strings.Contains(contentType, "xml") || strings.Contains(contentType, "json") {
		return false
	}
	for _, magic := range []string{"ID3", "OggS", "fLaC", "RIFF", "FORM"} {
		if bytes.HasPrefix(prefix, []byte(magic)) {
			return true
		}
	}
	return !strings.HasPrefix(http.DetectContentType(prefix), "text/")
}

func (s *streamRelay) playlistURL(base *url.URL, ref string, key bool) (string, error) {
	target, err := base.Parse(ref)
	if err != nil {
		return "", err
	}
	if len(target.String()) > 8192 {
		return "", errors.New("audio URL too long")
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return "", errors.New("unsupported audio URL")
	}
	if err := s.authorize(target.String()); err != nil {
		return "", err
	}
	return s.localURL(target.String(), key), nil
}

// Parse entire attribute lists so commas in quoted values cannot hide a URI.
var hlsAttribute = regexp.MustCompile(`^([A-Z0-9-]+)=("[^"\r\n]*"|[^,"\r\n]+)(,|$)`)

func (s *streamRelay) rewriteHLS(base *url.URL, doc string) (string, error) {
	var out strings.Builder
	for _, raw := range strings.Split(doc, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.ContainsAny(line, "\r\x00") {
			return "", errors.New("invalid HLS line")
		}
		tag, attrs, _ := strings.Cut(line, ":")
		switch tag {
		case "#EXTM3U", "#EXTINF", "#EXT-X-VERSION", "#EXT-X-TARGETDURATION", "#EXT-X-MEDIA-SEQUENCE", "#EXT-X-DISCONTINUITY-SEQUENCE", "#EXT-X-ENDLIST", "#EXT-X-DISCONTINUITY", "#EXT-X-PLAYLIST-TYPE", "#EXT-X-INDEPENDENT-SEGMENTS", "#EXT-X-BYTERANGE", "#EXT-X-PROGRAM-DATE-TIME", "#EXT-X-GAP":
		case "#EXT-X-KEY", "#EXT-X-SESSION-KEY", "#EXT-X-MAP", "#EXT-X-MEDIA", "#EXT-X-STREAM-INF", "#EXT-X-I-FRAME-STREAM-INF", "#EXT-X-PART", "#EXT-X-PRELOAD-HINT", "#EXT-X-RENDITION-REPORT":
			var attributes strings.Builder
			attributes.WriteString(tag + ":")
			for len(attrs) > 0 {
				m := hlsAttribute.FindStringSubmatch(attrs)
				if m == nil {
					return "", errors.New("invalid HLS attributes")
				}
				value := m[2]
				if m[1] == "URI" {
					if !strings.HasPrefix(value, "\"") {
						return "", errors.New("invalid HLS URI")
					}
					local, err := s.playlistURL(base, strings.Trim(value, "\""), tag == "#EXT-X-KEY" || tag == "#EXT-X-SESSION-KEY")
					if err != nil {
						return "", err
					}
					value = "\"" + local + "\""
				}
				attributes.WriteString(m[1] + "=" + value + m[3])
				if attributes.Len() > 1<<20 {
					return "", errors.New("HLS exceeds size limit")
				}
				attrs = attrs[len(m[0]):]
			}
			line = attributes.String()
		default:
			if strings.HasPrefix(line, "#") {
				continue
			}
			local, err := s.playlistURL(base, line, false)
			if err != nil {
				return "", err
			}
			line = local
		}
		if out.Len()+len(line)+1 > 1<<20 {
			return "", errors.New("HLS exceeds size limit")
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String(), nil
}
