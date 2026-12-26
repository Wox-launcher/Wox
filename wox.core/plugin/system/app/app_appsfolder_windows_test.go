package app

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lxn/win"
)

// Exercise window dispatch and teardown across reindexing without broadcasting
// a change to other Shell clients in the user's desktop session.
func TestAppsFolderWatcherRestart(t *testing.T) {
	t.Run("default", func(t *testing.T) { testAppsFolderWatcherRestart(t, (&WindowsRetriever{}).WatchExtraApps) })
	t.Run("existing MTA", func(t *testing.T) { testAppsFolderWatcherRestart(t, watchAppsFolderFromMTA) })
}

// Force the same STA initialization conflict seen on reused Go threads and
// verify that the listener does not release the caller's COM initialization.
func watchAppsFolderFromMTA(ctx context.Context, changed chan<- struct{}) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr := win.CoInitializeEx(nil, win.COINIT_MULTITHREADED); hr < 0 {
		return fmt.Errorf("initialize test MTA: %#x", uint32(hr))
	}
	defer win.CoUninitialize()
	if err := (&WindowsRetriever{}).WatchExtraApps(ctx, changed); err != nil {
		return err
	}
	hr := win.CoInitializeEx(nil, win.COINIT_MULTITHREADED)
	if hr >= 0 {
		win.CoUninitialize()
	}
	if hr != oleSFalse {
		return fmt.Errorf("caller MTA changed after watcher shutdown: %#x", uint32(hr))
	}
	return nil
}

// Each restart needs a working window and must release it before returning.
func testAppsFolderWatcherRestart(t *testing.T, watch func(context.Context, chan<- struct{}) error) {
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		changed := make(chan struct{}, 1)
		done := make(chan error, 1)
		go func() { done <- watch(ctx, changed) }()

		var hwnd win.HWND
		for hwnd == 0 && ctx.Err() == nil {
			appsFolderListeners.Range(func(window win.HWND, listener chan<- struct{}) bool {
				if listener == changed {
					hwnd = window
				}
				return hwnd == 0
			})
			if hwnd == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
		if hwnd != 0 {
			win.PostMessage(hwnd, appsFolderChanged, 0, 0)
		}
		select {
		case <-changed:
			cancel()
		case err := <-done:
			cancel()
			t.Fatalf("watcher exited before notification: %v", err)
		case <-ctx.Done():
			cancel()
			t.Fatal("no AppsFolder notification")
		}
		select {
		case err := <-done:
			if err != nil || appsFolderListeners.Exist(hwnd) {
				t.Fatalf("failed to release AppsFolder watcher: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("cancellation did not wake the message pump")
		}
	}
}

func TestResolveInboxAppsFolderPath(t *testing.T) {
	systemRoot := getWindowsSystemRoot()
	got := resolveInboxAppsFolderPath(`{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\magnify.exe`)
	want := filepath.Join(systemRoot, "System32", "magnify.exe")
	if !strings.EqualFold(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if resolveInboxAppsFolderPath(`Microsoft.Windows.Explorer`) != "" {
		t.Fatal("expected empty path for shell AUMIDs")
	}
}

func TestListWindowsAppsFolderEntriesIncludesIndexableApps(t *testing.T) {
	entries, err := listWindowsAppsFolderEntries()
	if err != nil {
		t.Fatalf("listWindowsAppsFolderEntries: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected AppsFolder to contain installed apps")
	}

	found := false
	for _, entry := range entries {
		if shouldIndexAppsFolderAppID(entry.AppID) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected at least one packaged Store app or web app in AppsFolder")
	}
}
