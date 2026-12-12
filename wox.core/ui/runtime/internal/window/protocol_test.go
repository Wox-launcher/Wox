package window

import (
	"slices"
	"testing"
)

func TestTakePendingProtocolURLsTransfersLaunchEventsOnce(t *testing.T) {
	SetProtocolURLHandler(nil)
	defer SetProtocolURLHandler(nil)

	launchURLs := []string{"wox://query?q=wpm%20install%20Everything", "wox://install?path=%2Ftmp%2FExample.wox"}
	for _, rawURL := range launchURLs {
		dispatchProtocolURL(rawURL)
	}
	if got := TakePendingProtocolURLs(); !slices.Equal(got, launchURLs) {
		t.Fatalf("launch URLs = %v, want %v", got, launchURLs)
	}

	laterURL := "wox://query?q=later"
	dispatchProtocolURL(laterURL)
	var received []string
	SetProtocolURLHandler(func(rawURL string) {
		received = append(received, rawURL)
	})
	if !slices.Equal(received, []string{laterURL}) {
		t.Fatalf("URLs delivered to the handler = %v, want only %q", received, laterURL)
	}
}

func TestProtocolURLHandlerDrainsURLsReceivedBeforeStartup(t *testing.T) {
	SetProtocolURLHandler(nil)
	defer SetProtocolURLHandler(nil)

	dispatchProtocolURL("wox://query?q=queued")
	var received []string
	SetProtocolURLHandler(func(rawURL string) {
		received = append(received, rawURL)
	})
	dispatchProtocolURL("wox://query?q=ready")

	if len(received) != 2 {
		t.Fatalf("received %d protocol URLs, want 2", len(received))
	}
	if received[0] != "wox://query?q=queued" || received[1] != "wox://query?q=ready" {
		t.Fatalf("received protocol URLs = %v", received)
	}
}
