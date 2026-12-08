package woxview

import (
	"testing"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// The same header serves a title-only inspector and a document window with two action slots.
func TestWindowTitleBarPlacementAndActions(t *testing.T) {
	v := NewView()
	inspector := mustParse(t, `{"version":1,"root":{"type":"window-titlebar","props":{"title":"Project inspector"}}}`)
	if inspector.TitleBar() != inspector.Root {
		t.Fatal("standalone inspector title was not docked")
	}
	nested := mustParse(t, `{"version":1,"root":{"type":"row","children":[{"type":"window-titlebar"}]}}`)
	if nested.TitleBar() != nil {
		t.Fatal("nested header claimed native window controls")
	}
	tree := mustParse(t, `{"version":1,"root":{"type":"column","children":[
		{"type":"window-titlebar","key":"head","props":{"title":"Release checklist"},"children":[
			{"type":"icon-button","key":"nav","props":{"label":"Sidebar","icon":"control.sidebar","style":{"width":32}}},
			{"type":"icon-button","key":"menu","props":{"label":"Actions","icon":"control.menu","style":{"width":32},"menuOnPress":true,
				"contextMenu":[{"label":"Export","onPress":{"$handler":"export"}}]}}]},
		{"type":"markdown-editor","props":{"contentPadding":{"horizontal":40},"toolbarAlign":"end","showSourceToggle":false,"edgeFade":24}}
	]}}`)
	if tree.TitleBar() != tree.Root.Children[0] {
		t.Fatal("first child was not docked")
	}
	v.SetTree(tree)
	var events []Event
	caption := &WindowCaption{LeadingInset: 78, TrailingInset: 36}
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		return v.Build(BuildProps{Width: frame.Size.Width, Height: frame.Size.Height, Caption: caption,
			OnNodeEvent: func(e Event) { events = append(events, e) }})
	})
	host.AttachServices(fakeServices{})
	defer host.Dispose()
	const menu = "woxview/column0/k:head/window-titlebar/k:menu/icon-button"
	for _, scale := range []float32{1, 1.5, 2} {
		renderLayout(host, 720, 480, scale)
		left := automationBounds(t, host, "woxview/column0/k:head/window-titlebar/k:nav/icon-button")
		right := automationBounds(t, host, menu)
		if left.X < 78 || right.X+right.Width > 720-36 || left.X+left.Width >= right.X || right.Y+right.Height > component.TitleBarHeight {
			t.Fatalf("overlapping caption controls at scale %v: left=%+v right=%+v", scale, left, right)
		}
	}
	tap(host, automationBounds(t, host, menu))
	renderLayout(host, 720, 480, 2)
	tap(host, automationBounds(t, host, menu+"/context-menu/item:0"))
	if len(events) != 1 || events[0].Key != "menu" || events[0].Handler != "export" {
		t.Fatalf("primary menu action produced %+v", events)
	}
}

// Validate producer mistakes before creating a native window or modifying an existing tree.
func TestWindowTitleBarAndEditorContracts(t *testing.T) {
	for _, node := range []string{
		`{"type":"window-titlebar","children":[{"type":"row"}]}`,
		`{"type":"window-titlebar","children":[{"type":"row"},{"type":"row"},{"type":"row"}]}`,
		`{"type":"icon-button","props":{"icon":"control.menu","menuOnPress":true}}`,
		`{"type":"icon-button","props":{"icon":"control.menu","menuOnPress":true,"onPress":{"$handler":"button"},"contextMenu":[{"label":"One","onPress":{"$handler":"one"}}]}}`,
		`{"type":"markdown-editor","props":{"toolbarAlign":"stretch"}}`,
		`{"type":"markdown-editor","props":{"edgeFade":-1}}`,
	} {
		if _, err := Parse([]byte(`{"version":1,"root":` + node + `}`)); err == nil {
			t.Errorf("accepted invalid node %s", node)
		}
	}
}
