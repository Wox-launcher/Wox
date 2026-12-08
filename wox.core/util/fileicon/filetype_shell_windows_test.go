package fileicon

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
	"wox/util"

	"github.com/disintegration/imaging"
	"golang.org/x/sys/windows"
)

// TestShellTypeWorkerOwnsCOMThread verifies concurrent callers execute on the
// same STA thread, rather than depending on the caller's Go scheduler thread.
func TestShellTypeWorkerOwnsCOMThread(t *testing.T) {
	util.GetLogger()
	var threadID atomic.Uint32
	coGetApartmentType := ole32.NewProc("CoGetApartmentType")
	worker := newShellFileTypeIconWorker(func(context.Context, string, int) (image.Image, error) {
		current := windows.GetCurrentThreadId()
		threadID.CompareAndSwap(0, current)
		if threadID.Load() != current {
			return nil, errors.New("worker changed OS threads")
		}
		var apartment, qualifier uint32
		hr, _, _ := coGetApartmentType.Call(uintptr(unsafe.Pointer(&apartment)), uintptr(unsafe.Pointer(&qualifier)))
		if hr != 0 || (apartment != 0 && apartment != 3) {
			return nil, fmt.Errorf("worker has no COM STA: HRESULT=%#x apartment=%d", hr, apartment)
		}
		return image.NewNRGBA(image.Rect(0, 0, 16, 16)), nil
	})
	t.Cleanup(func() { close(worker.requests); <-worker.done })
	var callers sync.WaitGroup
	for i := 0; i < 16; i++ {
		callers.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			icon, err := worker.load(ctx, ".txt", 16)
			if err != nil || icon == nil {
				t.Errorf("worker result: %v", err)
			}
		})
	}
	callers.Wait()
}

// TestShellTypeWorkerCancellation checks both queued and active cancellation;
// a canceled caller must not block delivery of the next result.
func TestShellTypeWorkerCancellation(t *testing.T) {
	util.GetLogger()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	worker := newShellFileTypeIconWorker(func(context.Context, string, int) (image.Image, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return image.NewNRGBA(image.Rect(0, 0, 16, 16)), nil
	})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }); close(worker.requests); <-worker.done })
	activeCtx, cancelActive := context.WithCancel(context.Background())
	defer cancelActive()
	activeDone := make(chan error, 1)
	go func() { _, err := worker.load(activeCtx, ".first", 16); activeDone <- err }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not start")
	}
	queuedCtx, cancelQueued := context.WithCancel(context.Background())
	queuedDone := make(chan error, 1)
	go func() { _, err := worker.load(queuedCtx, ".queued", 16); queuedDone <- err }()
	cancelQueued()
	cancelActive()
	for _, done := range []chan error{queuedDone, activeDone} {
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("cancellation blocked on native work")
		}
	}
	releaseOnce.Do(func() { close(release) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := worker.load(ctx, ".next", 16); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("canceled queued request reached extraction: %d calls", calls.Load())
	}
}

// TestNativeShellTypeIcons covers real desktop, packaged-app and unknown type
// queries without creating documents or changing the user's file associations.
func TestNativeShellTypeIcons(t *testing.T) {
	util.GetLogger()
	for _, ext := range []string{".pdf", ".txt", ".png", ".md", ".wox-shell-unknown"} {
		for _, size := range []int{16, 96} {
			t.Run(fmt.Sprintf("%s/%d", ext, size), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				icon, err := fileTypeIconWorker.load(ctx, ext, size)
				if err != nil || icon == nil {
					t.Fatalf("Shell type icon failed: %v", err)
				}
				if icon.Bounds().Empty() {
					t.Fatal("Shell type icon is empty")
				}
				t.Logf("Shell artwork: %s", icon.Bounds())
			})
		}
	}
	if _, err := fileTypeIconWorker.load(context.Background(), ".invalid\x00", 16); err == nil {
		t.Fatal("invalid extension accepted")
	}
}

// TestShellTypeWorkerReleasesIcons checks native handle ownership after repeated
// uncached Shell extraction on the long-lived COM thread.
func TestShellTypeWorkerReleasesIcons(t *testing.T) {
	util.GetLogger()
	for i := 0; i < 8; i++ {
		if _, err := fileTypeIconWorker.load(context.Background(), ".txt", 96); err != nil {
			t.Fatal(err)
		}
	}
	resources := user32.NewProc("GetGuiResources")
	beforeGDI, _, _ := resources.Call(^uintptr(0), 0)
	beforeUSER, _, _ := resources.Call(^uintptr(0), 1)
	for i := 0; i < 80; i++ {
		if _, err := fileTypeIconWorker.load(context.Background(), ".txt", 96); err != nil {
			t.Fatal(err)
		}
	}
	afterGDI, _, _ := resources.Call(^uintptr(0), 0)
	afterUSER, _, _ := resources.Call(^uintptr(0), 1)
	t.Logf("80 Shell extractions: GDI %d -> %d; USER %d -> %d", beforeGDI, afterGDI, beforeUSER, afterUSER)
	if afterGDI > beforeGDI+8 || afterUSER > beforeUSER+8 {
		t.Fatal("Shell extraction leaked native handles")
	}
}

// TestConcurrentShellTypeIconCache checks that concurrent callers can immediately
// decode the cached icon even while other requests for the same type complete.
func TestConcurrentShellTypeIconCache(t *testing.T) {
	util.GetLogger()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	checkConcurrentIconReads(t, func(ctx context.Context) (string, error) {
		return GetFileTypeIcon(ctx, ".wox-concurrent-shell")
	})
}

// A same-path cache hit must be decodable while other callers finish extracting that file.
func TestConcurrentPerFileIconCache(t *testing.T) {
	util.GetLogger()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	source, err := filepath.Abs(filepath.Join("..", "..", "resource", "app.ico"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	want := buildPathCachePath(source, util.ResultListIconSize, info.ModTime().UnixNano())
	checkConcurrentIconReads(t, func(ctx context.Context) (string, error) {
		path, err := GetFileIconByPath(ctx, source)
		if err == nil && path != want {
			return "", fmt.Errorf("expected per-file artwork, got %q", path)
		}
		return path, err
	})
}

// Start cold readers together and decode each result before waiting for other writers.
func checkConcurrentIconReads(t *testing.T, load func(context.Context) (string, error)) {
	t.Helper()
	start := make(chan struct{})
	var callers sync.WaitGroup
	for i := 0; i < 16; i++ {
		callers.Go(func() {
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			path, err := load(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := imaging.Open(path); err != nil {
				t.Errorf("concurrent cached icon is incomplete: %v", err)
			}
		})
	}
	close(start)
	callers.Wait()
}

// TestFailedShellQueriesShareFallback retains bounded fallback caching for API
// errors while preventing canceled queries from generating generic cache entries.
func TestFailedShellQueriesShareFallback(t *testing.T) {
	util.GetLogger()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	worker := newShellFileTypeIconWorker(func(_ context.Context, ext string, _ int) (image.Image, error) {
		calls.Add(1)
		if ext == ".wox-shell-canceled" {
			close(started)
			<-release
		}
		return nil, errors.New("simulated Shell failure")
	})
	native := fileTypeIconWorker
	fileTypeIconWorker = worker
	t.Cleanup(func() {
		fileTypeIconWorker = native
		releaseOnce.Do(func() { close(release) })
		close(worker.requests)
		<-worker.done
	})
	want := buildCachePath(".__unknown", util.ResultListIconSize)
	for _, ext := range []string{".wox-shell-failure-a", ".wox-shell-failure-b", ".wox-shell-failure-a"} {
		path, err := GetFileTypeIcon(context.Background(), ext)
		if err != nil || path != want {
			t.Fatalf("fallback path=%q err=%v", path, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("negative cache did not suppress repeated requests: %d", calls.Load())
	}
	if _, err := imaging.Open(want); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := GetFileTypeIcon(canceled, ".wox-shell-canceled"); result <- err }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("query did not reach the worker")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancellation blocked on native work")
	}
	if _, found := fileTypeFallbackCache.Load(buildCachePath(".wox-shell-canceled", util.ResultListIconSize)); found {
		t.Fatal("canceled request poisoned the negative cache")
	}
	releaseOnce.Do(func() { close(release) })
}
