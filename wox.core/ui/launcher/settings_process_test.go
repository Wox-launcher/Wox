package launcher

import (
	"context"
	"net"
	"testing"
	"time"

	"wox/internal/rpc"
)

// Closing the native window must allow an outstanding save to notify the parent before EOF.
func TestSettingsCloseDrainsFinalEdit(t *testing.T) {
	left, right := net.Pipe()
	core, child := rpc.New(left), rpc.New(right)
	defer core.Close()
	defer child.Close()
	seen := make(chan string, 1)
	rpc.Bind(core, "changed", func(_ context.Context, key string) (any, error) {
		seen <- key
		return nil, nil
	})
	go core.Serve()
	go child.Serve()
	app := &App{lifecycleCtx: t.Context(), helper: &managementChild{peer: child}}
	release := make(chan struct{})
	app.settingsWindow.runSave(t.Context(), "test pending save", func() {
		<-release
		app.publishSettingsChanged("MainHotkey")
	})
	done := make(chan struct{})
	go func() {
		app.settingsWindow.pendingSaves.Wait()
		child.Close()
		close(done)
	}()
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session never closed")
	}
	select {
	case key := <-seen:
		if key != "MainHotkey" {
			t.Fatal(key)
		}
	default:
		t.Fatal("session closed before publishing final edit")
	}
}
