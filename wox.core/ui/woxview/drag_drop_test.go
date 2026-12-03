package woxview

import (
	"fmt"
	"testing"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Exercise a horizontal tab strip and a vertical task board through normal widget input.
func TestDragDropRoutesWithinDocument(t *testing.T) {
	for _, tt := range []struct {
		layout, source, accepted, positions, want string
		horizontal, cancel                        bool
	}{
		{"row", "tab", "tab", `["before","after"]`, "after", true, false},
		{"column", "task", "task", `["inside"]`, "inside", false, false},
		{"column", "task", "task", `["before","inside","after"]`, "before", false, false},
		{"column", "task", "project", `["inside"]`, "", false, false},
		{"row", "tab", "tab", `["before","after"]`, "", true, true},
	} {
		t.Run(tt.layout+"/"+tt.source+"/"+tt.want, func(t *testing.T) {
			view := NewView()
			view.SetTree(mustParse(t, fmt.Sprintf(`{"version":1,"root":{"type":%q,"children":[
				{"type":"column","key":"issue","props":{"label":"Issue","dragType":%q,"style":{"width":96,"height":40},"tooltip":"Details","onPress":{"$handler":"open"}}},
				{"type":"column","key":"destination","props":{"label":"Destination","style":{"width":96,"height":40},"onPress":{"$handler":"select"},
					"dropTarget":{"accept":[{"type":%q,"positions":%s}],"horizontal":%t,"onDrop":{"$handler":"move"}}}}
			]}}`, tt.layout, tt.source, tt.accepted, tt.positions, tt.horizontal)))
			var events []Event
			host := widget.NewHost(func(f ui.FrameInfo) widget.Widget {
				return view.Build(BuildProps{Width: f.Size.Width, Height: f.Size.Height, OnNodeEvent: func(e Event) { events = append(events, e) }})
			})
			host.AttachServices(fakeServices{})
			defer host.Dispose()
			frame(host)
			source := automationBounds(t, host, "woxview/"+tt.layout+"0/k:issue/column#press")
			target := automationBounds(t, host, "woxview/"+tt.layout+"0/k:destination/column#press")
			tap(host, source)
			if len(events) != 1 || events[0].Handler != "open" {
				t.Fatalf("tap: %+v", events)
			}
			events = nil
			from := ui.Point{X: source.X + 10, Y: source.Y + 10}
			to := ui.Point{X: target.X + target.Width - 4, Y: target.Y + 2}
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: from})
			frame(host)
			host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: to})
			frame(host)
			if tt.cancel {
				host.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true})
			}
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: to})
			if tt.want == "" {
				if len(events) != 0 {
					t.Fatalf("unexpected drop: %+v", events)
				}
			} else if len(events) != 1 || events[0].Handler != "move" || events[0].Key != "destination" || string(events[0].Args) != fmt.Sprintf(`["issue",%q]`, tt.want) {
				t.Fatalf("drop events %+v, expected %s", events, tt.want)
			}
		})
	}
}
