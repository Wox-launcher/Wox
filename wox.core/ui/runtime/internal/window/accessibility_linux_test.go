//go:build linux

package window

import "testing"

func TestSelectionIgnoresStaleLinuxFocus(t *testing.T) {
	window := &platformWindow{}
	accessibilityWindows.Store(window, accessibilityWindowState{tree: AccessibilityTree{
		WindowFocused: true,
		Nodes:         []AccessibilityNode{{Focused: true, HasTextSelection: true, Value: "stale", SelectionEnd: 5}},
	}})
	t.Cleanup(func() { accessibilityWindows.Delete(window) })
	if text, handled := SelectedTextFromFocusedWindow(); handled || text != "" {
		t.Fatalf("stale focus blocked OS selection: text=%q handled=%t", text, handled)
	}
}

// TestLinuxAccessibilityStatusPolicy mirrors GTK widgets only when assistive tech is active.
func TestLinuxAccessibilityStatusPolicy(t *testing.T) {
	if testLinuxAccessibilityStatusEnabled(true, false, false, false, false) {
		t.Fatal("idle org.a11y.Bus without IsEnabled or ScreenReaderEnabled must not build GTK mirror widgets")
	}
	if testLinuxAccessibilityStatusEnabled(false, true, true, false, false) {
		t.Fatal("missing org.a11y.Bus must stay disabled")
	}
	if !testLinuxAccessibilityStatusEnabled(true, true, false, false, false) {
		t.Fatal("IsEnabled=true must enable the GTK accessibility mirror")
	}
	if !testLinuxAccessibilityStatusEnabled(true, false, true, false, false) {
		t.Fatal("ScreenReaderEnabled=true must enable the GTK accessibility mirror")
	}
	if !testLinuxAccessibilityStatusEnabled(false, false, false, true, false) {
		t.Fatal("explicit environment enable must override bus probing")
	}
	if testLinuxAccessibilityStatusEnabled(true, true, true, true, true) {
		t.Fatal("NO_AT_BRIDGE disable must take precedence")
	}
}
