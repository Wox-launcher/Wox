package woxview

import (
	"fmt"
	"testing"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Both ordinary and destructive requests must isolate the background and restore its focus.
func TestConfirmDialogOverWindowContent(t *testing.T) {
	for _, destructive := range []bool{false, true} {
		title := "Publish draft?"
		if destructive {
			title = "Remove group?"
		}
		const page = `{"type":"column","key":"page","props":{"style":{"left":0,"right":0,"top":0,"bottom":0}},"children":[{"type":"window-titlebar"},{"type":"button","key":"trigger","props":{"label":"Open","onPress":{"$handler":"open"}}}]}`
		tree := func(extra string) *Tree {
			return mustParse(t, `{"version":1,"root":{"type":"stack","children":[`+page+extra+`]}}`)
		}
		view := NewView()
		base := tree("")
		if base.TitleBar() != base.Root.Children[0].Children[0] {
			t.Fatal("a full-window page must retain its native title bar")
		}
		view.SetTree(base)
		var events []recordedEvent
		host := layoutHost(view, &events)
		t.Cleanup(host.Dispose)
		render := func() { renderLayout(host, 680, 460, 1.5) }
		render()
		const trigger = "woxview/stack0/k:page/column/k:trigger/button"
		if !host.FocusAutomationID(trigger) {
			t.Fatal("background trigger missing")
		}
		modal := tree(fmt.Sprintf(`,{"type":"confirm-dialog","key":"confirmation","props":{"title":%q,"message":"Choose an action.","confirmLabel":"Continue","cancelLabel":"Cancel","destructive":%t,"onConfirm":{"$handler":"confirm"},"onCancel":{"$handler":"cancel"}}}`, title, destructive))
		const id = "woxview/stack0/k:confirmation/confirm-dialog"
		for _, action := range []string{"escape", "backdrop", "cancel", "confirm", "enter", "tab-confirm"} {
			view.SetTree(modal)
			render()
			render()
			panel := automationBounds(t, host, id)
			if panel.Width <= 0 || panel.Height <= 0 || panel.X*2+panel.Width != 680 || panel.Y*2+panel.Height != 460 || host.FocusedKey() != widget.Key(id+"/cancel") || !host.HasModalScope() {
				t.Fatalf("modal placement or focus: panel %+v, focus %s", panel, host.FocusedKey())
			}
			tap(host, ui.Rect{X: panel.X + 12, Y: panel.Y + 16})
			if len(events) != 0 {
				t.Fatalf("clicking the dialog body dispatched %+v", events)
			}
			switch action {
			case "enter":
				host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true})
			case "tab-confirm":
				host.Key(ui.KeyEvent{Key: ui.KeyTab, Down: true})
				host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true})
			case "escape":
				host.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true})
			case "backdrop":
				tap(host, ui.Rect{X: 8, Y: 8})
			default:
				tap(host, automationBounds(t, host, id+"/"+action))
			}
			want := HandlerID("cancel")
			if action == "confirm" || action == "tab-confirm" {
				want = "confirm"
			}
			if len(events) != 1 || events[0].handler != want {
				t.Fatalf("%s dispatched %+v", action, events)
			}
			events = nil
			view.SetTree(base)
			render()
			if host.HasModalScope() || host.FocusedKey() != widget.Key(trigger) {
				t.Fatalf("dismiss did not restore background focus: %s", host.FocusedKey())
			}
		}
	}
}
