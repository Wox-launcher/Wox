package browser

import (
	"testing"
	"wox/common/icons"
)

func TestIconForBrowserID(t *testing.T) {
	firefoxIcon := IconForBrowserID(BrowserIDFirefox)
	chromeIcon := IconForBrowserID(BrowserIDChrome)
	unknownIcon := IconForBrowserID("unknown")
	if firefoxIcon.Hash() == chromeIcon.Hash() {
		t.Fatal("Firefox and Chrome icons must differ")
	}
	if unknownIcon.Hash() != icons.Get(icons.BrandChrome).Hash() {
		t.Fatal("unknown browser IDs should fall back to Chrome")
	}
}

func TestIsBrowserWindowName(t *testing.T) {
	cases := map[string]bool{
		"":                           false,
		"notepad":                    false,
		"Google Chrome":              true,
		"firefox":                    true,
		"Mozilla Firefox":            true,
		"GitHub - Mozilla Firefox":   true,
		"Microsoft Edge":             true,
		"Some Page — Microsoft Edge": true,
		"chrome.exe":                 true,
		"firefox.exe":                true,
	}

	for name, want := range cases {
		if got := IsBrowserWindowName(name); got != want {
			t.Fatalf("IsBrowserWindowName(%q) = %v, want %v", name, got, want)
		}
	}
}
