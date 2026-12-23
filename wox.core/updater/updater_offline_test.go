package updater

import (
	"context"
	"errors"
	"testing"
	"wox/database"
	"wox/network"
	"wox/util"
)

func TestCheckForUpdatesWithCallbackOfflinePreservesVersion(t *testing.T) {
	if ManagedUpdateCommand() != "" {
		t.Skip("managed update build skips offline error callback")
	}
	t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
	t.Setenv(util.TestUserDataDirEnv, t.TempDir())
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	if err := database.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	var got UpdateInfo
	CheckForUpdatesWithCallback(context.Background(), func(info UpdateInfo) {
		got = info
	})
	if got.CurrentVersion != CURRENT_VERSION {
		t.Fatalf("CurrentVersion = %q, want %q", got.CurrentVersion, CURRENT_VERSION)
	}
	if got.ReleaseChannel == "" {
		t.Fatal("ReleaseChannel was empty")
	}
	if got.Status != UpdateStatusError || !errors.Is(got.UpdateError, network.ErrOffline) {
		t.Fatalf("offline UpdateInfo = %+v, want UpdateStatusError + ErrOffline", got)
	}
}
