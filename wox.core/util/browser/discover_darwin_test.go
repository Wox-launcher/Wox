//go:build darwin

package browser

import "testing"

func TestDiscoverPlatformBrowsersDarwinSmoke(t *testing.T) {
	browsers := discoverPlatformBrowsers()
	if len(browsers) == 0 {
		t.Fatal("expected at least one discovered browser on macOS")
	}
	for _, b := range browsers {
		if b.ID == "" || b.Label == "" || b.Executable == "" {
			t.Fatalf("incomplete discovered browser entry: %+v", b)
		}
		if b.ID == "mac:com.googlecode.iterm2" {
			t.Fatalf("non-browser alternate https handler iTerm2 should be excluded: %+v", b)
		}
	}

	defaultTarget, ok := detectDefaultBrowserTarget()
	if !ok {
		t.Fatal("expected macOS default browser target to be detected")
	}
	if defaultTarget.ID == "" || defaultTarget.Executable == "" {
		t.Fatalf("incomplete default browser target: %+v", defaultTarget)
	}
}
