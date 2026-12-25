package view

import (
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestRuntimeExecutableSettingUsesAlignedSettingsTextField(t *testing.T) {
	row := runtimeExecutableSettingRow(RuntimeSettingsProps{}, RuntimeSettingRow{ID: "python", Title: "Python"}, 800, translatedLabelHostServices{}).(woxwidget.Gesture)
	target := row.Child.(woxwidget.Container)
	field := target.Child.(woxwidget.Container)
	controls := field.Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
	input := controls.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	if input.TextAlignmentY != 0.5 {
		t.Fatalf("runtime input vertical alignment = %v, want 0.5", input.TextAlignmentY)
	}
}

func TestRuntimeLoadingDoesNotAddStatusText(t *testing.T) {
	for _, statuses := range [][]RuntimeStatus{nil, {{Runtime: "PYTHON"}}} {
		page := buildRuntimeSettingsView(RuntimeSettingsProps{Width: 1000, Height: 700, Loading: true, Statuses: statuses}).(woxwidget.Container)
		content := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
		if len(content.Children) != 5 {
			t.Fatalf("runtime page children while loading = %d, want 5 without a loading message", len(content.Children))
		}
	}
}

// TestRuntimePathEditorSavesOnBlur verifies editing preserves Clear and saves on focus loss.
func TestRuntimePathEditorSavesOnBlur(t *testing.T) {
	saves, clears := 0, 0
	var idleInputWidth float32
	for _, editing := range []bool{false, true} {
		row := runtimeExecutableSettingRow(RuntimeSettingsProps{Labels: RuntimeSettingsLabels{Clear: "Clear"}}, RuntimeSettingRow{
			ID: "node", State: woxui.TextEditingState{Text: "/usr/bin/node"}, Focused: editing, OnSave: func() { saves++ }, OnClear: func() { clears++ },
		}, 800, translatedLabelHostServices{}).(woxwidget.Gesture)
		field := row.Child.(woxwidget.Container).Child.(woxwidget.Container)
		controls := field.Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
		input := controls.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
		if !editing {
			idleInputWidth = input.Width
		} else if input.Width != idleInputWidth {
			t.Fatalf("editing changed input width from %v to %v", idleInputWidth, input.Width)
		}
		button := controls.Children[2].(woxwidget.Semantics)
		expected := "node-clear"
		if button.AutomationID != expected {
			t.Fatalf("action = %s, want %s", button.AutomationID, expected)
		}
		button.Child.(woxwidget.Focusable).OnKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true})
		input.OnFocusChange(true)
		if saves != 0 {
			t.Fatal("focusing the input should not save")
		}
		input.OnFocusChange(false)
	}
	if saves != 1 || clears != 2 {
		t.Fatalf("actions: save=%d clear=%d", saves, clears)
	}
}

// Render in logical units and vary the backing scale independently of UI density.
func renderRuntimeWidget(t *testing.T, child woxwidget.Widget, width, scale float32) *woxwidget.Host {
	t.Helper()
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return child })
	t.Cleanup(host.Dispose)
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{
		Size: woxui.Size{Width: width, Height: 1000}, Scale: scale,
		PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(1000 * scale)},
	})
	return host
}

func TestRuntimeListAlignsRestartActionsAndKeepsBuiltinsCompact(t *testing.T) {
	const width = 876
	props := RuntimeSettingsProps{Labels: RuntimeSettingsLabels{Restart: "Restart", Restarting: "Restarting..."}, Statuses: []RuntimeStatus{
		{Runtime: "NODEJS", DisplayName: "Wox Node.js", Version: "v26.4.0", StatusLabel: "Running", Detail: "/opt/homebrew/bin/node", PluginLabel: "6 plugins", RestartLabel: "Restart", OnRestart: func() {}},
		{Runtime: "PYTHON", DisplayName: "Wox Python", Version: "v3.14.6", StatusLabel: "Not running", Detail: "/opt/homebrew/bin/python3", PluginLabel: "3 plugins", RestartLabel: "Restart", OnRestart: func() {}},
		{Runtime: "SCRIPT", DisplayName: "Wox Script", StatusLabel: "Running", PluginLabel: "1 plugin"},
		{Runtime: "WASM", DisplayName: "Wox WASM", StatusLabel: "Running", PluginLabel: "23 plugins"},
	}}
	host := renderRuntimeWidget(t, runtimeStatusList(props, width, translatedLabelHostServices{}), width, 2)
	var bottom, actionX float32
	for i, status := range props.Statuses {
		row, ok := host.BoundsForKey(woxwidget.Key("runtime-row-" + status.Runtime))
		if !ok || row.Height != 64 || row.Y < bottom || row.Width != width {
			t.Fatalf("%s row = %+v, previous bottom %v", status.Runtime, row, bottom)
		}
		bottom = row.Y + row.Height
		button, found := host.BoundsForKey(woxwidget.Key("runtime-restart-" + status.Runtime))
		if found != (status.OnRestart != nil) {
			t.Fatalf("%s restart present = %v", status.Runtime, found)
		}
		if !found {
			continue
		}
		if i == 0 {
			actionX = button.X
		}
		if button.X != actionX || button.X+button.Width != width-woxcomponent.SettingsFieldInset || button.Y+button.Height/2 != row.Y+row.Height/2 {
			t.Fatalf("%s restart = %+v in row %+v", status.Runtime, button, row)
		}
	}
}

func TestRuntimeLongPathKeepsLocalizedRestartInsideRow(t *testing.T) {
	for _, width := range []float32{380, 876} {
		props := RuntimeSettingsProps{
			Theme:  woxcomponent.ControlTheme{DensityScale: 1.2},
			Labels: RuntimeSettingsLabels{Restart: "Перезапустить", Restarting: "Перезапускается..."},
			Statuses: []RuntimeStatus{{
				Runtime: "PYTHON", DisplayName: "Wox Python", Version: "v3.14.6",
				Detail:      "/opt/" + strings.Repeat("directory/", 18) + "bin/python3",
				StatusLabel: "Не запущен", PluginLabel: "Плагины: 3", RestartIcon: &woxui.Image{}, OnRestart: func() {},
			}},
		}
		var initial woxui.Rect
		for _, label := range []string{props.Labels.Restart, props.Labels.Restarting} {
			props.Statuses[0].RestartLabel = label
			props.Restarting = label == props.Labels.Restarting
			host := renderRuntimeWidget(t, runtimeStatusList(props, width, translatedLabelHostServices{}), width, 1.5)
			row, _ := host.BoundsForKey("runtime-row-PYTHON")
			button, ok := host.BoundsForKey("runtime-restart-PYTHON")
			if !ok || row.Height <= props.Theme.Scaled(64) || button.X+button.Width > width || button.Y+button.Height > row.Y+row.Height {
				t.Fatalf("width %v: row %+v, restart %+v", width, row, button)
			}
			if props.Restarting && button != initial {
				t.Fatalf("restart moved from %+v to %+v", initial, button)
			}
			initial = button
		}
	}
}

func TestRuntimeRecoveryActionsExpandOnlyTheAffectedRow(t *testing.T) {
	for _, width := range []float32{380, 876} {
		for _, refresh := range []bool{true, false} {
			python := RuntimeStatus{Runtime: "PYTHON", DisplayName: "Python", StatusLabel: "Not installed", Detail: "Not installed\nSelect a Python executable", Actionable: true, InstallLabel: "Install Python", OnInstall: func() {}}
			if refresh {
				python.RefreshLabel = "Refresh"
				python.OnRefresh = func() {}
			}
			props := RuntimeSettingsProps{Statuses: []RuntimeStatus{python, {Runtime: "SCRIPT", DisplayName: "Script", StatusLabel: "Running", PluginLabel: "1 plugin"}}}
			host := renderRuntimeWidget(t, runtimeStatusList(props, width, translatedLabelHostServices{}), width, 1.5)
			row, _ := host.BoundsForKey("runtime-row-PYTHON")
			next, _ := host.BoundsForKey("runtime-row-SCRIPT")
			install, ok := host.BoundsForKey("runtime-install-PYTHON")
			if !ok || row.Height <= next.Height || next.Y < row.Y+row.Height || install.Y+install.Height > row.Y+row.Height || (width == 876 && next.Height != 64) {
				t.Fatalf("row %+v, install %+v, next %+v", row, install, next)
			}
			button, found := host.BoundsForKey("runtime-refresh-PYTHON")
			if found != refresh || found && (button.X < install.X+install.Width || button.Y != install.Y || button.X+button.Width > width) {
				t.Fatalf("refresh enabled %v: install %+v, refresh %+v", refresh, install, button)
			}
		}
	}
}

func TestRuntimeRunningHostOffersRestart(t *testing.T) {
	for _, props := range []RuntimeSettingsProps{{}, {Editing: true}, {Saving: true}, {Restarting: true}, {Refreshing: true}} {
		calls := 0
		props.Statuses = []RuntimeStatus{{Runtime: "NODEJS", DisplayName: "Wox Node.js", RestartLabel: "Restart", OnRestart: func() { calls++ }}}
		host := renderRuntimeWidget(t, runtimeStatusList(props, 800, translatedLabelHostServices{}), 800, 1)
		button, ok := host.BoundsForKey("runtime-restart-NODEJS")
		if !ok {
			t.Fatal("missing restart button")
		}
		pos := woxui.Point{X: button.X + button.Width/2, Y: button.Y + button.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
		busy := props.Editing || props.Saving || props.Restarting || props.Refreshing
		if busy && calls != 0 || !busy && calls != 1 {
			t.Fatalf("busy %v: restart calls %d", busy, calls)
		}
	}
}

func TestRuntimePathControlsAdaptToWidthAndDensity(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{280, 380, 876} {
			clears := 0
			props := RuntimeSettingsProps{Theme: woxcomponent.ControlTheme{DensityScale: density}, Labels: RuntimeSettingsLabels{Browse: "Browse", Clear: "Clear"}}
			row := RuntimeSettingRow{ID: "node", Title: "Node.js Path", Description: "Requires Node.js 20.0.0 or later", Placeholder: "Auto-detect", OnClear: func() { clears++ }}
			host := renderRuntimeWidget(t, runtimeExecutableSettingRow(props, row, width, translatedLabelHostServices{}), width, 1.5)
			input, ok := host.BoundsForKey("node-input")
			browse, b := host.BoundsForKey("node-browse")
			clear, c := host.BoundsForKey("node-clear")
			if !ok || !b || !c || input.Height != props.Theme.Scaled(32) || input.Height != browse.Height || browse.Height != clear.Height ||
				(input.X+input.Width > browse.X && input.Y+input.Height > browse.Y) || browse.X+browse.Width > clear.X || clear.X+clear.Width > width ||
				(width == 876 && (input.Y != browse.Y || clear.X+clear.Width != width-woxcomponent.SettingsFieldInset)) {
				t.Fatalf("width %v density %v: input %+v, browse %+v, clear %+v", width, density, input, browse, clear)
			}
			pos := woxui.Point{X: clear.X + clear.Width/2, Y: clear.Y + clear.Height/2}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
			if clears != 0 {
				t.Fatal("empty automatic path should not be cleared")
			}
		}
	}
}
