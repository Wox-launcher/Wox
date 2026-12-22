package websearch

import (
	"context"
	"testing"
	"wox/common"
	"wox/network"
)

func TestWebSearchOfflineDoesNotPoisonFailedIcons(t *testing.T) {
	previousOffline := network.IsOffline()
	previousFetch := fetchEmbeddedWebsiteIcon
	t.Cleanup(func() {
		network.Default.SetOffline(previousOffline)
		fetchEmbeddedWebsiteIcon = previousFetch
	})

	calls := 0
	expected := common.NewWoxImageEmoji("🔎")
	fetchEmbeddedWebsiteIcon = func(_ context.Context, _ string) (common.WoxImage, error) {
		calls++
		return expected, nil
	}

	p := &WebSearchPlugin{}
	search := webSearch{Urls: []string{"https://example.org/search?q={wox:parameter?name=query}"}}

	network.Default.SetOffline(true)
	if _, updated := p.indexWebSearchIcon(context.Background(), search); updated || calls != 0 {
		t.Fatalf("offline indexWebSearchIcon updated=%v calls=%d, want false/0", updated, calls)
	}

	network.Default.SetOffline(false)
	img, updated := p.indexWebSearchIcon(context.Background(), search)
	if !updated || img != expected || calls != 1 {
		t.Fatalf("online retry updated=%v img=%+v calls=%d, want true/%+v/1", updated, img, calls, expected)
	}
}
