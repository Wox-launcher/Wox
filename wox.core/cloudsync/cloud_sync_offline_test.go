package cloudsync

import (
	"context"
	"errors"
	"testing"
	"wox/network"
)

func TestCloudSyncManagerOfflineSkipsManualOperations(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	manager := &CloudSyncManager{}
	ctx := context.Background()

	// Should return immediately without touching history or recording failures.
	manager.Pull(ctx, "manual")
	manager.PushPending(ctx, "manual")

	if err := manager.PushLocalSnapshot(ctx, "manual"); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("PushLocalSnapshot err = %v, want network.ErrOffline", err)
	}
}
