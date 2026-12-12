//go:build linux

package paste

import "testing"

func TestKDEPasteUsesTerminalShortcut(t *testing.T) {
	for _, identity := range []string{"org.kde.konsole.desktop", "Konsole", "org.gnome.Console.desktop", "kgx"} {
		if !kdePasteUsesShift(identity) {
			t.Errorf("%s must paste with Ctrl+Shift+V", identity)
		}
	}
	if kdePasteUsesShift("google-chrome") || kdePasteUsesShift("") {
		t.Fatal("standard paste must use Ctrl+V")
	}
}
