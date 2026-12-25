package component

import (
	"strings"
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Copying an inline value must not include its translated label or shift the hit target.
func TestInlineCopyButton(t *testing.T) {
	clipboard := &memoryClipboard{}
	previous := currentClipboard()
	SetClipboardProvider(clipboard)
	defer SetClipboardProvider(previous)
	props := CopyButtonProps{ID: "version", Label: "Version 2.5.4", Text: "2.5.4", Size: 24}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return WoxCopyButton(props) })
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 60}, Scale: 1}
	render := func() woxui.AccessibilityNode {
		t.Helper()
		host.Frame(&woxui.DisplayList{}, frame)
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == props.ID {
				return node
			}
		}
		t.Fatal("copy action missing")
		return woxui.AccessibilityNode{}
	}
	idle := render()
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 5, Y: 10}})
	if hover := render(); hover.Bounds != idle.Bounds {
		t.Fatal("copy glyph changed layout")
	}
	if !host.FocusAutomationID(props.ID) || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
		t.Fatal("copy action is not keyboard accessible")
	}
	if copied := render(); clipboard.text != props.Text || copied.Bounds != idle.Bounds || copied.Label == idle.Label || !strings.Contains(copied.Label, props.Label) {
		t.Fatalf("unexpected clipboard or confirmation: %q, %q", clipboard.text, copied.Label)
	}
	props.Text, props.Label = "2.5.5", "Version 2.5.5"
	if changed := render(); changed.Label != strings.Replace(idle.Label, "2.5.4", "2.5.5", 1) {
		t.Fatalf("confirmation outlived the old value: %q", changed.Label)
	}
}
