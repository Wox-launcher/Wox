package launcher

import (
	"context"
	"testing"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestBuiltInTextBlurDropsAnUnchangedEdit(t *testing.T) {
	app := bindTestApp(&App{generalSettings: newGeneralControllerForTest()})
	if !app.generalSettings.StartEdit("HttpProxyUrl", "http://localhost:7890", -1) {
		t.Fatal("StartEdit should claim the proxy URL")
	}

	app.generalSettings.blurBuiltInSettingEdit(settingItem{key: "HttpProxyUrl", value: "http://localhost:7890", text: true})

	if app.generalSettings.EditKey() != "" || app.settingsWindow.pendingBuiltInText != nil || app.settingsWindow.saving {
		t.Fatalf("edit = %q pending = %+v saving = %v, want an unchanged blur to only leave the session", app.generalSettings.EditKey(), app.settingsWindow.pendingBuiltInText, app.settingsWindow.saving)
	}
}

func TestBuiltInTextBlurDuringClickKeepsTheSwitchTap(t *testing.T) {
	app := bindTestApp(&App{generalSettings: newGeneralControllerForTest()})
	if !app.generalSettings.StartEdit("HttpProxyUrl", "sdfdf", -1) {
		t.Fatal("StartEdit should claim the proxy URL")
	}
	item := settingItem{key: "HttpProxyUrl", value: "", text: true}
	sawTap := false
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
			woxwidget.Focusable{Key: "url", OnFocusChange: func(focused bool) {
				if !focused {
					app.generalSettings.blurBuiltInSettingEdit(item)
				}
			}, Child: woxwidget.Container{Width: 40, Height: 20}},
			woxwidget.Focusable{Key: "proxy", Child: woxwidget.Gesture{ID: "proxy", OnTap: func() {
				sawTap = true
				if app.generalSettings.EditKey() != "" {
					t.Errorf("EditKey = %q, want the text session ended before the switch click", app.generalSettings.EditKey())
				}
				pending := app.settingsWindow.pendingBuiltInText
				if pending == nil || pending.key != "HttpProxyUrl" || pending.value != "sdfdf" {
					t.Errorf("pending = %+v, want deferred HttpProxyUrl sdfdf", pending)
				}
			}, Child: woxwidget.Container{Width: 40, Height: 20}}},
		}}
	})
	host.AttachServices(formTableHostServices{})
	defer host.Dispose()
	app.settingsWindow.host = host

	frame := woxui.FrameInfo{Size: woxui.Size{Width: 80, Height: 20}, PixelSize: woxui.PixelSize{Width: 80, Height: 20}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	if !host.RequestFocus("url") {
		t.Fatal("RequestFocus should focus the URL field")
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: woxui.Point{X: 50, Y: 10}})
	if app.generalSettings.EditKey() != "" {
		t.Fatal("pointer down should leave the text edit before the click is released")
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: woxui.Point{X: 50, Y: 10}})
	if !sawTap {
		t.Fatal("switch tap was not delivered")
	}
	if app.settingsWindow.pendingBuiltInText == nil {
		t.Fatal("releasing the switch should leave the typed URL pending until that click saves")
	}
}

// The button must apply its delta to the edited value even if the view was
// rebuilt between pointer down (blur) and pointer up (activation).
func TestSettingsStepperCommitsPendingEditOnce(t *testing.T) {
	app := bindTestApp(&App{generalSettings: newGeneralControllerForTest(), lifecycleCtx: context.Background()})
	c := app.generalSettings
	item := developerPortItem(34989)
	saved := make(chan string, 2)
	c.saveSetting = func(item settingItem, choice settingChoice) { saved <- item.key + "=" + choice.value }
	app.settingsWindow.pendingBuiltInText = &pendingBuiltInText{key: item.key, value: "41000"}
	step := c.settingNumberStepper(item, item.value, 1, 65535)
	value, ok := step.Next(1)
	if !ok || value != "41001" {
		t.Fatalf("step returned %q,%v", value, ok)
	}
	step.OnStep(value)
	c.finishSettingsPointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary})
	if app.settingsWindow.pendingBuiltInText != nil || !app.settingsWindow.saving {
		t.Fatal("step left a duplicate save pending")
	}
	select {
	case got := <-saved:
		if got != "DeveloperAPIPort=41001" {
			t.Fatalf("saved %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("step was not saved")
	}
}
