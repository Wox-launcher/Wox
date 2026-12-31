package launcher

import (
	"context"
	"fmt"
	"testing"
	"time"
	"wox/plugin"
	"wox/setting/definition"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

type pageTestServices struct {
	pluginSettingsServices
	opened  chan func(plugin.SettingPageFrame) bool
	stopped chan struct{}
}

func (s *pageTestServices) WatchPluginSettingPage(_ context.Context, _, _, _ string, publish func(plugin.SettingPageFrame) bool) func() {
	s.opened <- publish
	return func() { s.stopped <- struct{}{} }
}

// Opening the page must not save drafts or add a key to the ordinary form.
func TestSettingPagePreservesFormAndRejectsLateTree(t *testing.T) {
	a := newSettingsWindowKeyTestApp()
	a.settingsWindow.tab = "plugins"
	c := a.pluginSettings
	c.lifecycleCtx = context.Background()
	c.runOnUI = func(_ string, f func()) error { f(); return nil }
	service := &pageTestServices{opened: make(chan func(plugin.SettingPageFrame) bool, 1), stopped: make(chan struct{}, 2)}
	c.services = service
	defs := []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "name"}}, {Type: "woxview", Value: formDefinitionValue{Key: "catalog", Label: "Catalog"}}}
	form := &pluginSettingsFormState{formFieldsState: newFormFieldsState(defs, map[string]string{"name": "draft"}, true), pluginID: "fixture"}
	c.SetForm(form)
	defer c.closeSettingPage()
	if _, ok := form.values["catalog"]; ok || len(editableFormKeys(defs)) != 1 || len(service.opened) != 0 {
		t.Fatal("page participated in ordinary form")
	}
	var old func(plugin.SettingPageFrame) bool
	for _, document := range []string{"one", "two"} {
		c.openSettingPage(1)
		var publish func(plugin.SettingPageFrame) bool
		select {
		case publish = <-service.opened:
		case <-time.After(time.Second):
			t.Fatal("page not opened")
		}
		frame := plugin.SettingPageFrame{DocumentID: document, Sequence: 1, Data: `{"version":1,"root":{"type":"text","props":{"text":"Example"}}}`}
		if old != nil && old(frame) {
			t.Fatal("old page updated current visit")
		}
		if !publish(frame) || publish(frame) || c.page.view == nil {
			t.Fatal("wrong frame acknowledgment")
		}
		if !a.onSettingsWindowKey(ui.KeyEvent{Key: ui.KeyEscape, Down: true}) || c.page != nil || c.Form() != form || form.focused != 0 || form.values["name"] != "draft" || form.saving {
			t.Fatal("navigation changed form")
		}
		select {
		case <-service.stopped:
		case <-time.After(time.Second):
			t.Fatal("missing unwatch")
		}
		old = publish
	}
}

// A retained host verifies layout in logical units, including growth while the dialog is open.
func TestSettingDialogGeometry(t *testing.T) {
	for _, test := range []struct {
		size         definition.WoxViewSettingSize
		window, want float32
	}{
		{"", 1200, 640}, {definition.WoxViewSettingSmall, 1200, 440}, {definition.WoxViewSettingMedium, 1200, 640},
		{definition.WoxViewSettingLarge, 1200, 880}, {definition.WoxViewSettingLarge, 650, 610},
	} {
		t.Run(fmt.Sprintf("%s-%.0f", test.size, test.window), func(t *testing.T) {
			a := newSettingsWindowKeyTestApp()
			c := a.pluginSettings
			p := &pluginSettingPage{key: "catalog", title: "Catalog", size: test.size, view: woxview.NewView(), cancel: func() {}}
			c.page = p
			const height = float32(600)
			host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
				return c.buildSettingDialog(settingsPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
			})
			defer host.Dispose()
			host.AttachServices(formTableHostServices{})
			for _, scale := range []float32{1, 2} {
				frame := ui.FrameInfo{Size: ui.Size{Width: test.window, Height: height}, PixelSize: ui.PixelSize{Width: int(scale * test.window), Height: int(scale * height)}, Scale: scale}
				for _, bodyHeight := range []int{60, 900, 120} {
					tree, err := woxview.Parse([]byte(fmt.Sprintf(`{"version":1,"root":{"type":"view","props":{"style":{"height":%d}}}}`, bodyHeight)))
					if err != nil {
						t.Fatal(err)
					}
					p.view.SetTree(tree)
					host.Frame(&ui.DisplayList{}, frame)
					bounds, ok := host.BoundsForKey("plugin-page-catalog")
					wantHeight := min(float32(bodyHeight+84), 0.85*height)
					if !ok || bounds.Width != test.want || bounds.Height != wantHeight || bounds.X != (test.window-test.want)/2 || bounds.Y != (height-wantHeight)/2 {
						t.Fatalf("scale %.0f, content %d: got %+v, want centered %.0f x %.0f", scale, bodyHeight, bounds, test.want, wantHeight)
					}
					if closeButton, ok := host.BoundsForKey("plugin-page-close"); !ok || closeButton.Y != bounds.Y+20 || closeButton.X+closeButton.Width != bounds.X+bounds.Width-20 {
						t.Fatalf("close button %+v outside title bar %+v", closeButton, bounds)
					}
				}
			}
		})
	}
}

// The modal must neither consume the form's scroll controller nor expose it to wheel input.
func TestSettingDialogScrollIsolation(t *testing.T) {
	a := newSettingsWindowKeyTestApp()
	c := a.pluginSettings
	tree, err := woxview.Parse([]byte(`{"version":1,"root":{"type":"column","children":[{"type":"button","key":"action","props":{"label":"Apply"}},{"type":"view","props":{"style":{"height":1200}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	const width, height = 1000, 600
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		page := widget.ScrollView{Key: "form-scroll", Width: width, Height: height, Child: widget.Keyed{Key: "parent", Child: widget.Container{Width: width, Height: 1600}}}
		var overlay widget.Widget
		if c.page != nil {
			overlay = c.buildSettingDialog(settingsPalette(), width, height, frame.Scale)
		}
		return view.SettingsWindow(view.SettingsWindowProps{PageID: "plugins", Platform: "darwin", Width: width, Height: height, Page: page, Rail: widget.Container{}, TitleBar: widget.Container{}, Overlay: overlay})
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	draw := func() {
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, PixelSize: ui.PixelSize{Width: width, Height: height}, Scale: 1})
	}
	scroll := func(x float32) {
		host.Pointer(ui.PointerEvent{Kind: ui.PointerScroll, Position: ui.Point{X: x, Y: 250}, Scroll: ui.Point{Y: -140}})
		draw()
	}
	draw()
	scroll(50)
	before, ok := host.BoundsForKey("parent")
	if !ok || before.Y >= 0 {
		t.Fatalf("form did not scroll: %+v", before)
	}
	c.page = &pluginSettingPage{key: "catalog", title: "Catalog", view: woxview.NewView(), cancel: func() {}}
	c.page.view.SetTree(tree)
	draw()
	closeButton, _ := host.BoundsForKey("plugin-page-close")
	visible := func() bool {
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.Label == "Apply" && node.Bounds.Y > 0 {
				return true
			}
		}
		return false
	}
	if !visible() {
		t.Fatal("missing action")
	}
	scroll(500)
	if visible() {
		t.Fatal("modal body did not scroll")
	}
	if after, _ := host.BoundsForKey("plugin-page-close"); after != closeButton {
		t.Fatal("title bar scrolled")
	}
	scroll(50)
	a.settingsWindow.host = host
	if !a.settingsWindow.onKey(ui.KeyEvent{Key: ui.KeyEscape, Down: true}) || c.page != nil {
		t.Fatal("Escape did not close dialog")
	}
	draw()
	if after, ok := host.BoundsForKey("parent"); !ok || after != before {
		t.Fatalf("form moved from %+v to %+v", before, after)
	}
}

// Escape belongs to an armed row action before it belongs to the settings dialog.
func TestSettingDialogCancelInlineAction(t *testing.T) {
	a := newSettingsWindowKeyTestApp()
	c := a.pluginSettings
	tree, err := woxview.Parse([]byte(`{"version":1,"root":{"type":"column","children":[{"type":"icon-button","key":"reset","props":{"icon":"control.undo","label":"Reset","confirmLabel":"Confirm","onPress":{"$handler":"reset"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := &pluginSettingPage{key: "catalog", document: "example", title: "Catalog", view: woxview.NewView(), cancel: func() {}, events: make(chan plugin.SettingPageEvent, 2)}
	p.view.SetTree(tree)
	c.page = p
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		return c.buildSettingDialog(settingsPalette(), 1000, 600, frame.Scale)
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	a.settingsWindow.host = host
	draw := func() {
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 1000, Height: 600}, PixelSize: ui.PixelSize{Width: 2000, Height: 1200}, Scale: 2})
	}
	draw()
	if !host.FocusAutomationID("setting/example/column0/k:reset/icon-button") {
		t.Fatal("missing action")
	}
	key := func(k ui.Key) {
		if !a.settingsWindow.onKey(ui.KeyEvent{Key: k, Down: true}) {
			t.Fatalf("unhandled %v", k)
		}
		if c.page != nil {
			draw()
		}
	}
	key(ui.KeyEnter)
	key(ui.KeyEscape)
	if c.page != p || len(p.events) != 0 {
		t.Fatal("Escape did not cancel just the pending action")
	}
	key(ui.KeyEnter)
	if len(p.events) != 0 {
		t.Fatal("cancelled confirmation survived")
	}
	key(ui.KeyEnter)
	if len(p.events) != 1 || (<-p.events).Handler != "reset" {
		t.Fatal("expected one confirmed event")
	}
	key(ui.KeyEscape)
	if c.page != nil {
		t.Fatal("unconsumed Escape should close the dialog")
	}
}
