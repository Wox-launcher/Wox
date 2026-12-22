package system

import (
	"context"
	"testing"
	"wox/network"
	"wox/util"
)

func TestClipboardOfflineDoesNotPoisonPreviewOrFaviconCaches(t *testing.T) {
	initClipboardFaviconCache(t)
	previousOffline := network.IsOffline()
	t.Cleanup(func() { network.Default.SetOffline(previousOffline) })

	previousLinkFetch := fetchClipboardLinkPreview
	previousFaviconFetch := prefetchClipboardWebsiteIcons
	t.Cleanup(func() {
		fetchClipboardLinkPreview = previousLinkFetch
		prefetchClipboardWebsiteIcons = previousFaviconFetch
	})

	linkCalls := 0
	fetchClipboardLinkPreview = func(_ context.Context, _ string) (clipboardLinkPreview, error) {
		linkCalls++
		return clipboardLinkPreview{Title: "Example"}, nil
	}
	faviconCalls := 0
	prefetchClipboardWebsiteIcons = func(_ context.Context, _ []string) {
		faviconCalls++
	}

	c := &ClipboardPlugin{
		api:                   &imagePasteFailureAPI{},
		faviconFetchAttempted: util.NewHashMap[string, bool](),
		linkPreviewAttempts:   util.NewHashMap[string, chan struct{}](),
	}
	link := "https://offline-retry.example.com/page"

	network.Default.SetOffline(true)
	if _, ok := c.loadOrFetchLinkPreview(context.Background(), link); ok {
		t.Fatal("expected link preview fetch to skip offline")
	}
	if _, ok := c.fetchMissingLinkFavicon(context.Background(), link); ok {
		t.Fatal("expected favicon fetch to skip offline")
	}
	if linkCalls != 0 || faviconCalls != 0 {
		t.Fatalf("offline fetches called: link=%d favicon=%d", linkCalls, faviconCalls)
	}

	network.Default.SetOffline(false)
	if page, ok := c.loadOrFetchLinkPreview(context.Background(), link); !ok || page.Title != "Example" {
		t.Fatalf("expected link preview retry after going online, got ok=%v page=%+v", ok, page)
	}
	c.fetchMissingLinkFavicon(context.Background(), link)
	if linkCalls != 1 || faviconCalls != 1 {
		t.Fatalf("online retry calls: link=%d favicon=%d, want 1/1", linkCalls, faviconCalls)
	}
}
