package woxview

import (
	"fmt"
	"testing"

	ui "wox/ui/runtime"
)

// Only the second activation reaches the producer. Changing targets or disabling
// an action must discard the first activation even when the row stays mounted.
func TestIconButtonInlineConfirmation(t *testing.T) {
	for _, icon := range []string{"control.undo", "control.delete"} {
		t.Run(icon, func(t *testing.T) {
			v := NewView()
			var events []recordedEvent
			host := layoutHost(v, &events)
			defer host.Dispose()
			draw := func() { renderLayout(host, 320, 100, 2) }
			set := func(key string, disabled bool) string {
				v.SetTree(mustParse(t, fmt.Sprintf(`{"version":1,"root":{"type":"row","children":[{"type":"icon-button","key":%q,"props":{"icon":%q,"label":"Action","confirmLabel":"Confirm","disabled":%t,"onPress":{"$handler":"run"}}}]}}`, key, icon, disabled)))
				draw()
				return "woxview/row0/k:" + key + "/icon-button"
			}
			id := set("first", false)
			bounds := automationBounds(t, host, id)
			click := func() { tap(host, bounds); draw() }
			click()
			if automationBounds(t, host, id) != bounds {
				t.Fatal("confirmation moved the button")
			}
			host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 200, Y: 70}})
			draw()
			click()
			set("first", true)
			set("first", false)
			click()
			id = set("second", false)
			click()
			if !host.FocusAutomationID(id) {
				t.Fatal("cannot focus action")
			}
			host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true, Repeat: true})
			if !host.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true}) {
				t.Fatal("Escape did not cancel")
			}
			draw()
			click()
			if len(events) != 0 {
				t.Fatalf("unexpected activation: %+v", events)
			}
			click()
			if len(events) != 1 || events[0].handler != "run" {
				t.Fatalf("confirmed action: %+v", events)
			}
		})
	}
}
