package plugin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAsyncHttpRequestLifecycleAndStreaming(t *testing.T) {
	text := "你好世界🌍streaming"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/utf8":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			flusher, _ := w.(http.Flusher)
			raw := []byte(text)
			// Write one byte at a time so multi-byte runes are split across reads.
			for i := 0; i < len(raw); i++ {
				_, _ = w.Write(raw[i : i+1])
				if flusher != nil {
					flusher.Flush()
				}
			}
		case "/error-body":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("bad request detail"))
		case "/slow":
			w.Header().Set("Content-Type", "text/plain")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("first"))
			if flusher != nil {
				flusher.Flush()
			}
			<-r.Context().Done()
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", 1024)))
		}
	}))
	defer server.Close()

	inst := sandboxedInstance("http-async-test", []string{"127.0.0.1", "localhost"})
	api := NewAPI(inst)
	t.Cleanup(func() { CancelPluginHttpRequests(inst.Metadata.Id) })

	// 1. Non-detached outside query lifetime must fail.
	noQuery := api.StartHttpRequest(context.Background(), StartHttpRequestOption{URL: server.URL + "/utf8"})
	assert.False(t, noQuery.Success)
	assert.Equal(t, HttpFetchErrorInvalidOption, noQuery.ErrCode)

	// 2. Detached outside interactive user task must fail.
	noInteractive := api.StartHttpRequest(WithInteractiveUserTask(context.Background(), false), StartHttpRequestOption{
		URL:      server.URL + "/utf8",
		Detached: true,
	})
	assert.False(t, noInteractive.Success)
	assert.Equal(t, HttpFetchErrorInvalidOption, noInteractive.ErrCode)

	// 3. UTF-8 multi-byte boundary safety across byte-by-byte writes.
	interactiveCtx := WithInteractiveUserTask(context.Background(), true)
	var mu sync.Mutex
	var events []HttpRequestEvent
	var chunks strings.Builder
	done := make(chan struct{})
	res := api.StartHttpRequest(interactiveCtx, StartHttpRequestOption{
		URL:      server.URL + "/utf8",
		Detached: true,
		OnEvent: func(_ context.Context, ev HttpRequestEvent) bool {
			mu.Lock()
			events = append(events, ev)
			if ev.Type == HttpRequestEventChunk {
				assert.True(t, utf8.ValidString(ev.Data), "chunk must be valid UTF-8: %q", []byte(ev.Data))
				chunks.WriteString(ev.Data)
			}
			mu.Unlock()
			if ev.Type.IsTerminal() {
				close(done)
			}
			return true
		},
	})
	require.True(t, res.Success, res.ErrMsg)
	require.NotEmpty(t, res.ID)
	<-done
	assert.Equal(t, text, chunks.String())
	assert.Equal(t, HttpRequestEventCompleted, events[len(events)-1].Type)
	status := api.GetHttpRequestStatus(context.Background(), GetHttpRequestStatusOption{ID: res.ID})
	require.True(t, status.Found)
	assert.Equal(t, HttpRequestStateCompleted, status.Status.State)

	// 4. HTTP 4xx delivers headers -> chunk -> completed (matching HttpFetch).
	var errBody strings.Builder
	var errTerminal HttpRequestEventType
	var errStatus int
	errDone := make(chan struct{})
	res400 := api.StartHttpRequest(interactiveCtx, StartHttpRequestOption{
		URL:      server.URL + "/error-body",
		Detached: true,
		OnEvent: func(_ context.Context, ev HttpRequestEvent) bool {
			if ev.Type == HttpRequestEventHeaders {
				errStatus = ev.StatusCode
			}
			if ev.Type == HttpRequestEventChunk {
				errBody.WriteString(ev.Data)
			}
			if ev.Type.IsTerminal() {
				errTerminal = ev.Type
				close(errDone)
			}
			return true
		},
	})
	require.True(t, res400.Success, res400.ErrMsg)
	<-errDone
	assert.Equal(t, http.StatusBadRequest, errStatus)
	assert.Equal(t, "bad request detail", errBody.String())
	assert.Equal(t, HttpRequestEventCompleted, errTerminal)

	// 5. Query-bound request cancels when QueryResultLifetime is released.
	store := newQueryResultStore()
	store.startQuery(context.Background(), Query{SessionId: "s1", Id: "q1"})
	queryCtx := store.withQueryResultLifetime(context.Background(), "s1", "q1")
	cancelDone := make(chan HttpRequestEventType, 1)
	slowRes := api.StartHttpRequest(queryCtx, StartHttpRequestOption{
		ID:  "slow-job",
		URL: server.URL + "/slow",
		OnEvent: func(_ context.Context, ev HttpRequestEvent) bool {
			if ev.Type.IsTerminal() {
				cancelDone <- ev.Type
			}
			return true
		},
	})
	require.True(t, slowRes.Success, slowRes.ErrMsg)
	// Duplicate custom ID returns AlreadyRunning.
	dupRes := api.StartHttpRequest(queryCtx, StartHttpRequestOption{
		ID:  "slow-job",
		URL: server.URL + "/slow",
	})
	require.True(t, dupRes.Success)
	assert.True(t, dupRes.AlreadyRunning)
	assert.Equal(t, "slow-job", dupRes.ID)

	set, ok := store.getQuery("s1", "q1")
	require.True(t, ok)
	set.lifetime.release()
	select {
	case evType := <-cancelDone:
		assert.Equal(t, HttpRequestEventCanceled, evType)
	case <-time.After(3 * time.Second):
		t.Fatal("query-bound HTTP request was not canceled on lifetime release")
	}

	// 6. Callback returning false cancels immediately.
	cbDone := make(chan HttpRequestEventType, 1)
	cbRes := api.StartHttpRequest(interactiveCtx, StartHttpRequestOption{
		URL:      server.URL + "/slow",
		Detached: true,
		OnEvent: func(_ context.Context, ev HttpRequestEvent) bool {
			if ev.Type == HttpRequestEventHeaders {
				return false
			}
			if ev.Type.IsTerminal() {
				cbDone <- ev.Type
			}
			return true
		},
	})
	require.True(t, cbRes.Success, cbRes.ErrMsg)
	select {
	case evType := <-cbDone:
		assert.Equal(t, HttpRequestEventCanceled, evType)
	case <-time.After(3 * time.Second):
		t.Fatal("callback returning false did not cancel request")
	}

	// 7. MaxResponseBytes overflow reports failed/response_too_large.
	largeDone := make(chan HttpRequestEvent, 1)
	largeRes := api.StartHttpRequest(interactiveCtx, StartHttpRequestOption{
		URL:              server.URL + "/large",
		MaxResponseBytes: 100,
		Detached:         true,
		OnEvent: func(_ context.Context, ev HttpRequestEvent) bool {
			if ev.Type.IsTerminal() {
				largeDone <- ev
			}
			return true
		},
	})
	require.True(t, largeRes.Success, largeRes.ErrMsg)
	select {
	case ev := <-largeDone:
		assert.Equal(t, HttpRequestEventFailed, ev.Type)
		assert.Equal(t, HttpFetchErrorResponseTooLarge, ev.ErrCode)
	case <-time.After(3 * time.Second):
		t.Fatal("oversized request did not fail")
	}

	// 8. Validate trailingIncompleteUTF8 directly.
	assert.Equal(t, 0, trailingIncompleteUTF8([]byte("hello")))
	assert.Equal(t, 1, trailingIncompleteUTF8([]byte{0xE4}))
	assert.Equal(t, 2, trailingIncompleteUTF8([]byte{0xE4, 0xBD}))
	assert.Equal(t, 0, trailingIncompleteUTF8([]byte{0xE4, 0xBD, 0xA0}))
	assert.Equal(t, 3, trailingIncompleteUTF8([]byte{'a', 0xF0, 0x9F, 0x8C}))
	assert.Equal(t, 0, trailingIncompleteUTF8([]byte(fmt.Sprintf("%s", "🌍"))))
}
