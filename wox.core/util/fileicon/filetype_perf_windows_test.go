//go:build windows && wox_fileicon_perf

package fileicon_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/internal/fileiconperf"
	"wox/util"
	"wox/util/fileicon"

	"github.com/disintegration/imaging"
)

// TestFileTypeIconPerformance measures full cached lookups without query-local
// deduplication. Concurrent batches intentionally expose duplicate cold work.
func TestFileTypeIconPerformance(t *testing.T) {
	fileiconperf.RunMatrix(t, "fileicon", func(t *testing.T, paths []string) func(context.Context) error {
		resolved := util.NewHashMap[string, struct{}]()
		t.Cleanup(func() {
			resolved.Range(func(path string, _ struct{}) bool {
				if _, err := imaging.Open(path); err != nil {
					t.Errorf("invalid cached PNG %s: %v", path, err)
				}
				return true
			})
		})
		return func(ctx context.Context) error {
			for _, path := range paths {
				icon, err := fileicon.GetFileTypeIconWithSize(ctx, filepath.Ext(path), 96)
				if err != nil {
					return err
				}
				resolved.Store(icon, struct{}{})
			}
			return nil
		}
	})
}

// TestShellProbeSizeAndFallback verifies counters against successful, negative
// and size-specific cache hits without using timing thresholds.
func TestShellProbeSizeAndFallback(t *testing.T) {
	fileiconperf.Isolate(t)
	sim := &fileiconperf.Simulator{Failures: map[string]bool{".wox-fail": true}}
	sim.Install(t)
	for _, size := range []int{16, 96} {
		for i := 0; i < 2; i++ {
			path, err := fileicon.GetFileTypeIconWithSize(t.Context(), ".wox-size", size)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := imaging.Open(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	if sim.Count() != 2 {
		t.Fatalf("size cache: got %d extractions, want 2", sim.Count())
	}
	for i := 0; i < 2; i++ {
		path, err := fileicon.GetFileTypeIcon(t.Context(), ".wox-fail")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := imaging.Open(path); err != nil {
			t.Fatal(err)
		}
	}
	if count, _ := sim.Calls.Load(".wox-fail"); count != 1 {
		t.Fatalf("negative cache: %d extractions", count)
	}
}

// TestShellProbeCanceledCacheRetry blocks a native request to verify cancellation
// never publishes generic artwork or prevents a subsequent successful retry.
func TestShellProbeCanceledCacheRetry(t *testing.T) {
	fileiconperf.Isolate(t)
	started, release := make(chan string, 2), make(chan struct{})
	sim := &fileiconperf.Simulator{Started: started, Release: release}
	// Cleanup releases active work before Install's worker shutdown.
	sim.Install(t)
	var released bool
	t.Cleanup(func() {
		if !released {
			close(release)
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := fileicon.GetFileTypeIcon(ctx, ".wox-cancel-retry"); done <- err }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected cancellation: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("canceled request did not return")
	}
	close(release)
	released = true
	path, err := fileicon.GetFileTypeIcon(t.Context(), ".wox-cancel-retry")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if sim.Count() != 2 {
		t.Fatalf("cancellation poisoned cache: %d calls", sim.Count())
	}
}
