package plugin

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

// Partial reads and the last byte arriving with EOF must preserve arbitrary bytes.
func TestHttpFetchBodyBlocks(t *testing.T) {
	source := bytes.Repeat([]byte("中\xff\x00abc"), httpFetchBlockSize)
	for _, n := range []int{0, 1, 2, 3, httpFetchBlockSize - 1, httpFetchBlockSize, httpFetchBlockSize + 1, 3*httpFetchBlockSize + 2} {
		for _, binary := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/binary=%t", n, binary), func(t *testing.T) {
				input := source[:n]
				want := string(input)
				if binary {
					want = base64.StdEncoding.EncodeToString(input)
				}
				budget := new(httpBatchBudget)
				budget.remaining.Store(int64(len(want)))
				reader := iotest.DataErrReader(iotest.HalfReader(bytes.NewReader(input)))
				charged := &batchBodyReader{Reader: reader, budget: budget, binary: binary}
				limited := &io.LimitedReader{R: charged, N: int64(n) + 1}
				got, err := readHttpFetchBody(limited, binary)
				require.NoError(t, err)
				require.Equal(t, want, got)
				require.Equal(t, int64(1), limited.N)
				require.Zero(t, budget.remaining.Load())
			})
		}
	}
}

// Failed or oversized responses must never expose partially materialized bodies.
func TestHttpFetchBodyFailure(t *testing.T) {
	partial := strings.Repeat("a", httpFetchBlockSize+7)
	fail := errors.New("connection lost")
	for _, binary := range []bool{false, true} {
		r := io.MultiReader(strings.NewReader(partial), iotest.ErrReader(fail))
		got, err := readHttpFetchBody(&io.LimitedReader{R: r, N: int64(len(partial)) + 1}, binary)
		require.ErrorIs(t, err, fail)
		require.Empty(t, got)

		budget := new(httpBatchBudget)
		budget.remaining.Store(httpFetchBlockSize)
		charged := &batchBodyReader{Reader: strings.NewReader(partial), budget: budget, binary: binary}
		got, err = readHttpFetchBody(&io.LimitedReader{R: charged, N: int64(len(partial)) + 1}, binary)
		require.ErrorAs(t, err, new(*errResponseTooLarge))
		require.Empty(t, got)
	}
}

// Flush the headers before writing so concurrent requests cannot rely on Content-Length.
func TestHttpFetchBatchChunkedLimits(t *testing.T) {
	payload := strings.Repeat("x", httpFetchBlockSize+1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, r.URL.Path+payload)
	}))
	defer server.Close()
	api, _ := newFetchAPI(t, hostPort(t, server))
	var requests []HttpFetchOption
	for i := range 24 {
		path := fmt.Sprintf("/%d", i)
		requests = append(requests, HttpFetchOption{
			URL: server.URL + path, ResponseBinary: i%2 == 1,
			MaxResponseBytes: int64(len(payload) + len(path) - (i/2)%2),
		})
	}
	batch := api.HttpFetchBatch(t.Context(), HttpFetchBatchOption{Requests: requests})
	require.True(t, batch.Success)
	require.Len(t, batch.Results, len(requests))
	for i, res := range batch.Results {
		require.Equal(t, http.StatusAccepted, res.StatusCode)
		require.Equal(t, requests[i].URL, res.FinalURL)
		if (i/2)%2 != 0 {
			require.Equal(t, HttpFetchErrorResponseTooLarge, res.ErrCode)
			require.Empty(t, res.Body)
			require.Empty(t, res.BodyBase64)
			continue
		}
		require.True(t, res.Success, res.ErrMsg)
		want := fmt.Sprintf("/%d", i) + payload
		if requests[i].ResponseBinary {
			require.Equal(t, base64.StdEncoding.EncodeToString([]byte(want)), res.BodyBase64)
		} else {
			require.Equal(t, want, res.Body)
		}
	}
}

// Benchmark the previous implementation against the same bytes and reader limit.
func benchmarkReadAll(r *io.LimitedReader, binary bool) (string, error) {
	buf, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	if binary {
		return base64.StdEncoding.EncodeToString(buf), nil
	}
	return string(buf), nil
}

// Compare identical decoded sizes without DNS or HTTP transport variance.
func BenchmarkHttpFetchBody(b *testing.B) {
	for _, mode := range []struct {
		name string
		read func(*io.LimitedReader, bool) (string, error)
	}{{"ReadAll", benchmarkReadAll}, {"Blocks", readHttpFetchBody}} {
		for _, n := range []int{512, 28 << 10, 768 << 10} {
			data := bytes.Repeat([]byte("x"), n)
			for _, binary := range []bool{false, true} {
				b.Run(fmt.Sprintf("%s/%d/binary=%t", mode.name, n, binary), func(b *testing.B) {
					b.SetBytes(int64(n))
					b.ReportAllocs()
					for b.Loop() {
						input := &io.LimitedReader{R: bytes.NewReader(data), N: httpFetchDefaultMaxBytes + 1}
						result, err := mode.read(input, binary)
						if err != nil || len(result) < n {
							b.Fatal("incomplete body", err)
						}
					}
				})
			}
		}

		// Replay only decoded lengths observed in a real batch. No network or saved contents.
		b.Run(mode.name+"/Concurrent", func(b *testing.B) {
			var parts [][]byte
			for _, n := range []int{113760, 113965, 373479, 771317} {
				parts = append(parts, bytes.Repeat([]byte("x"), n))
			}
			b.ReportAllocs()
			for b.Loop() {
				var budget httpBatchBudget
				budget.remaining.Store(httpFetchBatchBudgetBytes)
				var wg sync.WaitGroup
				results := make([]string, len(parts))
				for i, data := range parts {
					wg.Go(func() {
						reader := &batchBodyReader{Reader: bytes.NewReader(data), budget: &budget}
						input := &io.LimitedReader{R: reader, N: httpFetchDefaultMaxBytes + 1}
						var err error
						results[i], err = mode.read(input, false)
						if err != nil || len(results[i]) != len(data) {
							b.Error("incomplete body", err)
						}
					})
				}
				wg.Wait()
				runtime.KeepAlive(results)
			}
		})
	}
}
