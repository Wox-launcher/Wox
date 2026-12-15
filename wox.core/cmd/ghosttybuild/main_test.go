package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTarExecutableForOS(t *testing.T) {
	wantDefault := filepath.Join(`C:\Windows`, "System32", "tar.exe")
	wantCustom := filepath.Join(`D:\Win`, "System32", "tar.exe")

	if got := tarExecutableForOS("windows", `D:\Win`, func(p string) bool { return p == wantCustom }); got != wantCustom {
		t.Fatalf("windows custom SystemRoot = %q, want %q", got, wantCustom)
	}
	if got := tarExecutableForOS("windows", "", func(p string) bool { return p == wantDefault }); got != wantDefault {
		t.Fatalf("windows empty SystemRoot = %q, want %q", got, wantDefault)
	}
	if got := tarExecutableForOS("windows", `C:\Windows`, func(string) bool { return false }); got != "tar" {
		t.Fatalf("windows missing System32 tar.exe = %q, want %q", got, "tar")
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := tarExecutableForOS(goos, `C:\Windows`, func(string) bool { return true }); got != "tar" {
			t.Fatalf("%s = %q, want %q", goos, got, "tar")
		}
	}
}

func TestDownloadSmallRetriesAndErrorContext(t *testing.T) {
	origDelay := downloadRetryBaseDelay
	downloadRetryBaseDelay = time.Millisecond
	t.Cleanup(func() { downloadRetryBaseDelay = origDelay })

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/flaky":
			if attempts.Add(1) < 3 {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte("ok"))
		case "/missing":
			attempts.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := newHTTPClient()
	got, err := downloadSmall(client, srv.URL+"/flaky")
	if err != nil {
		t.Fatalf("downloadSmall flaky failed: %v", err)
	}
	if string(got) != "ok" || attempts.Load() != 3 {
		t.Fatalf("got=%q attempts=%d, want ok / 3", string(got), attempts.Load())
	}

	attempts.Store(0)
	_, err = downloadSmall(client, srv.URL+"/missing")
	if err == nil {
		t.Fatal("expected error for 404")
	}
	if attempts.Load() != 1 {
		t.Fatalf("404 retried %d times, want 1", attempts.Load())
	}
	if !strings.Contains(err.Error(), srv.URL+"/missing") {
		t.Fatalf("error %q missing URL", err)
	}
}

func TestFetchArchiveRetriesTimeoutAndExtracts(t *testing.T) {
	origDelay := downloadRetryBaseDelay
	origTimeout := archiveDownloadTimeout
	downloadRetryBaseDelay = time.Millisecond
	archiveDownloadTimeout = 80 * time.Millisecond
	t.Cleanup(func() {
		downloadRetryBaseDelay = origDelay
		archiveDownloadTimeout = origTimeout
	})

	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	content := []byte("hello ghostty\n")
	if err := tw.WriteHeader(&tar.Header{Name: "notice.txt", Mode: 0644, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	archiveBytes := tarBuf.Bytes()
	sum := fmt.Sprintf("%x", sha256.Sum256(archiveBytes))

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(archiveBytes[:4])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(500 * time.Millisecond):
			}
			return
		}
		_, _ = w.Write(archiveBytes)
	}))
	defer srv.Close()

	work := t.TempDir()
	if err := fetchArchive(newHTTPClient(), work, srv.URL+"/archive.tar", sum); err != nil {
		t.Fatalf("fetchArchive failed: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts=%d, want 2", attempts.Load())
	}
	extracted, err := os.ReadFile(filepath.Join(work, "notice.txt"))
	if err != nil {
		t.Fatalf("read extracted file: %v", err)
	}
	if string(extracted) != string(content) {
		t.Fatalf("extracted=%q, want %q", string(extracted), string(content))
	}
}
