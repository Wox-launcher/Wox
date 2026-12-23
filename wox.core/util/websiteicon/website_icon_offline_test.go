package websiteicon

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path"
	"testing"
	"wox/network"
	"wox/util"
)

func TestWebsiteIconOfflineUsesCacheAndRejectsRemote(t *testing.T) {
	t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
	t.Setenv(util.TestUserDataDirEnv, t.TempDir())
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}

	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	if _, err := FetchEmbedded(context.Background(), "https://example.com/icon.png"); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("FetchEmbedded offline err = %v, want network.ErrOffline", err)
	}
	if _, err := Fetch(context.Background(), "https://uncached.example.com/path"); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("Fetch uncached offline err = %v, want network.ErrOffline", err)
	}

	cachedURL := "https://cached.example.com"
	cachePath := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("website_icon_%x.png", md5.Sum([]byte(cachedURL))))
	if err := os.MkdirAll(path.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachePath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	img, err := Fetch(context.Background(), cachedURL+"/page")
	if err != nil || img.ImageData != cachePath {
		t.Fatalf("Fetch cached offline got img=%+v err=%v, want %q", img, err, cachePath)
	}
}
