package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestTriggerConflictPreviewDecodesIconsAndPreservesSnapshot(t *testing.T) {
	iconA := woxImage{ImageType: "svg", ImageData: "<svg id='a'/>"}
	iconB := woxImage{ImageType: "emoji", ImageData: "🔄"}
	payload, err := json.Marshal(map[string]any{
		"Keyword": "sync",
		"Title":   "Trigger keyword conflict: sync",
		"Message": "Multiple plugins use sync.",
		"Plugins": []map[string]any{
			{"PluginId": "cloud-sync", "PluginName": "Cloud Sync", "Icon": iconA, "TriggerKeywords": []string{"cloudsync", "sync"}},
			{"PluginId": "setting-sync", "PluginName": "SettingSync", "Icon": iconB, "TriggerKeywords": []string{"sync"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	app := bindTestApp(&App{})
	result := queryResult{QueryID: "q1", ID: "r1"}
	preview := queryPreview{PreviewType: "trigger_keyword_conflict", PreviewData: string(payload)}
	if err := app.conflicts.activateTriggerConflictPreview(result, preview); err != nil {
		t.Fatalf("activateTriggerConflictPreview failed: %v", err)
	}
	snapshot, err := app.conflicts.triggerConflictPreviewSnapshotFor(result, preview)
	if err != nil {
		t.Fatalf("triggerConflictPreviewSnapshotFor failed: %v", err)
	}
	if len(snapshot.pluginIcons) != 2 || snapshot.pluginIcons[0] != iconA || snapshot.pluginIcons[1] != iconB {
		t.Fatalf("snapshot pluginIcons = %#v, want [%#v %#v]", snapshot.pluginIcons, iconA, iconB)
	}
}

func TestTriggerConflictPreviewRendersPluginIconsWithSurfaceAndDPI(t *testing.T) {
	iconA := woxImage{ImageType: "svg", ImageData: "<svg id='a'/>"}
	iconB := woxImage{ImageType: "svg", ImageData: "<svg id='b'/>"}
	imgA := &woxui.Image{Width: 20, Height: 20}
	imgB := &woxui.Image{Width: 20, Height: 20}
	payload, err := json.Marshal(map[string]any{
		"Keyword": "sync",
		"Title":   "Trigger keyword conflict: sync",
		"Message": "Multiple plugins use sync.",
		"Plugins": []map[string]any{
			{"PluginId": "cloud-sync", "PluginName": "Cloud Sync", "Icon": iconA, "TriggerKeywords": []string{"cloudsync", "sync"}},
			{"PluginId": "setting-sync", "PluginName": "SettingSync", "Icon": iconB, "TriggerKeywords": []string{"sync"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result := queryResult{QueryID: "q1", ID: "r1"}
	preview := queryPreview{PreviewType: "trigger_keyword_conflict", PreviewData: string(payload)}
	darkPalette := uiPalette{background: woxui.Color{R: 24, G: 24, B: 28, A: 255}, resultTitle: woxui.Color{R: 240, G: 240, B: 245, A: 255}}
	lightPalette := uiPalette{background: woxui.Color{R: 250, G: 250, B: 252, A: 255}, resultTitle: woxui.Color{R: 20, G: 20, B: 24, A: 255}}

	for _, tc := range []struct {
		name      string
		palette   uiPalette
		scale     float32
		wantSize  int
		wantColor woxui.Color
	}{
		{name: "dark-1x", palette: darkPalette, scale: 1, wantSize: 20, wantColor: darkPalette.background},
		{name: "light-2x", palette: lightPalette, scale: 2, wantSize: 40, wantColor: lightPalette.background},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := bindTestApp(&App{})
			if err := app.conflicts.activateTriggerConflictPreview(result, preview); err != nil {
				t.Fatalf("activateTriggerConflictPreview failed: %v", err)
			}
			type resolveCall struct {
				source woxImage
				size   int
				bg     woxui.Color
			}
			var calls []resolveCall
			app.conflicts.imageForSurface = func(source woxImage, size int, bg woxui.Color) *woxui.Image {
				calls = append(calls, resolveCall{source: source, size: size, bg: bg})
				if source == iconA {
					return imgA
				}
				return imgB
			}

			widget := app.buildTriggerConflictPreview(result, preview, tc.palette, 600, 400, tc.scale)
			if len(calls) != 2 {
				t.Fatalf("imageForSurface called %d times, want 2", len(calls))
			}
			for i, wantSource := range []woxImage{iconA, iconB} {
				if calls[i].source != wantSource || calls[i].size != tc.wantSize || calls[i].bg != tc.wantColor {
					t.Fatalf("call[%d] = %#v, want source %#v size %d bg %#v", i, calls[i], wantSource, tc.wantSize, tc.wantColor)
				}
			}

			rows := triggerConflictRows(t, widget)
			if len(rows) != 2 {
				t.Fatalf("row count = %d, want 2", len(rows))
			}
			for i, wantImg := range []*woxui.Image{imgA, imgB} {
				labelContainer, ok := rows[i].Children[0].(woxwidget.Container)
				if !ok {
					t.Fatalf("row[%d] label = %T, want Container with leading icon", i, rows[i].Children[0])
				}
				img := labelContainer.Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)
				if img.Source != wantImg {
					t.Fatalf("row[%d] image source mismatch", i)
				}
			}
		})
	}
}

func TestTriggerConflictPreviewPlaceholderAndIconlessRows(t *testing.T) {
	iconPayload, err := json.Marshal(map[string]any{
		"Keyword": "sync",
		"Plugins": []map[string]any{
			{"PluginId": "cloud-sync", "PluginName": "Cloud Sync", "Icon": woxImage{ImageType: "svg", ImageData: "<svg/>"}, "TriggerKeywords": []string{"sync"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	app := bindTestApp(&App{})
	result := queryResult{QueryID: "q1", ID: "r1"}
	preview := queryPreview{PreviewType: "trigger_keyword_conflict", PreviewData: string(iconPayload)}
	if err := app.conflicts.activateTriggerConflictPreview(result, preview); err != nil {
		t.Fatal(err)
	}
	app.conflicts.imageForSurface = func(woxImage, int, woxui.Color) *woxui.Image { return nil }
	widget := app.buildTriggerConflictPreview(result, preview, uiPalette{}, 600, 400, 1)
	rows := triggerConflictRows(t, widget)
	labelContainer, ok := rows[0].Children[0].(woxwidget.Container)
	if !ok {
		t.Fatalf("pending icon row label = %T, want Container reserving icon slot", rows[0].Children[0])
	}
	placeholder := labelContainer.Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Painter)
	if placeholder.Width != launcherview.FormFieldLabelIconSize || placeholder.Height != launcherview.FormFieldLabelIconSize {
		t.Fatalf("placeholder size = %.0fx%.0f, want %.0fx%.0f", placeholder.Width, placeholder.Height, launcherview.FormFieldLabelIconSize, launcherview.FormFieldLabelIconSize)
	}

	noIconPayload, err := json.Marshal(map[string]any{
		"Keyword": "sync",
		"Plugins": []map[string]any{
			{"PluginId": "cloud-sync", "PluginName": "Cloud Sync", "TriggerKeywords": []string{"sync"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	noIconPreview := queryPreview{PreviewType: "trigger_keyword_conflict", PreviewData: string(noIconPayload)}
	if err := app.conflicts.activateTriggerConflictPreview(result, noIconPreview); err != nil {
		t.Fatal(err)
	}
	called := false
	app.conflicts.imageForSurface = func(woxImage, int, woxui.Color) *woxui.Image {
		called = true
		return nil
	}
	noIconWidget := app.buildTriggerConflictPreview(result, noIconPreview, uiPalette{}, 600, 400, 1)
	if called {
		t.Fatal("iconless payload should not call imageForSurface")
	}
	noIconRows := triggerConflictRows(t, noIconWidget)
	if _, ok := noIconRows[0].Children[0].(woxwidget.TextBlock); !ok {
		t.Fatalf("iconless row label = %T, want plain TextBlock", noIconRows[0].Children[0])
	}
}

func triggerConflictRows(t *testing.T, widget woxwidget.Widget) []woxwidget.Flex {
	t.Helper()
	column := widget.(woxwidget.Container).Child.(woxwidget.Flex)
	scroll := column.Children[0].(woxwidget.ScrollView)
	flex := scroll.Child.(woxwidget.Flex)
	rows := make([]woxwidget.Flex, 0, len(flex.Children)-1)
	for _, child := range flex.Children[1:] {
		rows = append(rows, child.(woxwidget.Keyed).Child.(woxwidget.Flex))
	}
	return rows
}

// conflictTestPreview supplies a real launcher selection without touching installed plugin settings.
func conflictTestPreview(t *testing.T, fixedOwner bool) (*App, queryResult) {
	t.Helper()
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{
		"plugin_query_requirement_settings_save":              "Save and Continue",
		"plugin_manager_trigger_keyword_conflict_empty":       "Enter a keyword",
		"plugin_manager_trigger_keyword_conflict_save_failed": "Save failed: %s",
		"ui_plugin_trigger_keyword_duplicate_in_plugin":       "Repeated keyword",
		"ui_plugin_trigger_keyword_duplicate_in_other_plugin": "Used by %s",
	}
	payload, err := json.Marshal(triggerConflictPreviewData{
		Keyword: "sync", Title: "Conflict: sync", Message: "Keep one owner.",
		Plugins: []triggerConflictPreviewPlugin{
			{PluginID: "a", PluginName: "Cloud", TriggerKeywords: []string{"*", "sync"}, ReadOnly: fixedOwner},
			{PluginID: "b", PluginName: "Settings", TriggerKeywords: []string{"sync"}},
		},
		ReservedKeywords: map[string]string{"files": "Finder"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := queryResult{QueryID: "query", ID: "conflict", Preview: queryPreview{PreviewType: "trigger_keyword_conflict", PreviewData: string(payload)},
		Actions: []resultAction{{ID: "settings", Name: "Settings", IsSystemAction: true, IsDefault: true, ShowInToolbar: true, Hotkey: "enter"}}}
	app.resultList.results, app.resultList.selected = []queryResult{result}, 0
	if err := app.conflicts.activateTriggerConflictPreview(result, result.Preview); err != nil {
		t.Fatal(err)
	}
	return app, result
}

// The toolbar and standalone button expose the same draft, including after a focus round trip.
func TestTriggerConflictPreviewActionsAndValidation(t *testing.T) {
	app, result := conflictTestPreview(t, false)
	c := &app.conflicts
	state := c.triggerConflict
	height := app.queryFormPreviewHeight(result, defaultPalette(), 620, 540)
	view := func() woxwidget.Widget {
		return app.buildTriggerConflictPreview(result, result.Preview, defaultPalette(), 620, float32(height), 1)
	}
	entries := app.resultActionPanelEntries()
	if len(entries) != 2 || entries[0].ID != localActionConflictEditID || entries[1].IsDefault || entries[1].Hotkey != "" || entries[1].ActionIndex != 0 {
		t.Fatalf("unexpected initial actions: %+v", entries)
	}
	if _, ok := findSemantics(view(), "trigger-conflict-save"); ok {
		t.Fatal("toolbar save was duplicated")
	}
	app.activateSelected()
	if !state.active || state.focused != 0 || !state.validation.duplicates["sync"] || len(snapshotTriggerConflictPreviewLocked(state).fieldErrors) != 0 {
		t.Fatal("first Enter should focus the first field and highlight the conflict without errors")
	}
	if action := app.resultActionPanelEntries()[0]; action.ID != localActionConflictSaveID || !action.Disabled {
		t.Fatalf("initial save = %+v", action)
	}
	if !c.onTriggerConflictPreviewKey(woxui.KeyEvent{Down: true, Key: woxui.KeyTab}) || state.focused != 1 {
		t.Fatal("Tab did not advance one field")
	}
	for _, tc := range []struct {
		input, wantError string
		canSave          bool
	}{
		{" , ", "Enter a keyword", false},
		{"sync, new", "Used by Cloud", false},
		{"files", "Used by Finder", false},
		{"new,new", "Repeated keyword", false},
		{" sync, ", "", false},
		{"*, newsync", "", true},
	} {
		c.setTriggerConflictText(1, tc.input)
		msg, _ := findSemantics(view(), "trigger-conflict-field-1-error")
		if msg.Label != tc.wantError || app.resultActionPanelEntries()[0].Disabled == tc.canSave {
			t.Fatalf("%q: message %q, validation %+v", tc.input, msg.Label, state.validation)
		}
		if got := app.queryFormPreviewHeight(result, defaultPalette(), 620, 540); got != height || got >= 360 {
			t.Fatalf("height = %d, want stable content height %d", got, height)
		}
	}
	app.show.HideToolbar = true
	if button, ok := findSemantics(view(), "trigger-conflict-save"); !ok || button.Disabled || button.Label != "Save and Continue" {
		t.Fatal("valid draft needs an enabled fallback save")
	}
	c.setTriggerConflictText(1, "")
	if button, ok := findSemantics(view(), "trigger-conflict-save"); !ok || !button.Disabled {
		t.Fatal("invalid draft enabled fallback save")
	}
	c.focusTriggerConflictField(0)
	c.onTriggerConflictPreviewKey(woxui.KeyEvent{Down: true, Key: woxui.KeyEnter})
	if state.focused != 1 || state.saving {
		t.Fatal("invalid submission should focus the failing field")
	}
	c.setTriggerConflictText(1, "draft")
	c.onTriggerConflictPreviewKey(woxui.KeyEvent{Down: true, Key: woxui.KeyEscape})
	if state.active || state.values["b"] != "draft" || app.resultActionPanelEntries()[0].ID != localActionConflictEditID {
		t.Fatal("Escape discarded the draft or left save active")
	}
	app.resultList.results[0].Preview = queryPreview{}
	if got := app.resultActionPanelEntries(); len(got) != 1 || !got[0].IsDefault {
		t.Fatalf("conflict leaked into next result: %+v", got)
	}
}

// Highlight offsets are in runes, including after a multi-byte token and leading spaces.
func TestTriggerConflictPreviewFixedOwnerAndHighlights(t *testing.T) {
	app, _ := conflictTestPreview(t, true)
	app.activateSelected()
	c := &app.conflicts
	c.setTriggerConflictText(0, "changed")
	c.onTriggerConflictPreviewKey(woxui.KeyEvent{Down: true, Key: woxui.KeyTab, Modifiers: woxui.KeyModifierShift})
	if c.triggerConflict.focused != 1 || c.triggerConflict.values["a"] != "*, sync" {
		t.Fatal("runtime owner was editable")
	}
	c.setTriggerConflictText(1, "*, 同步, sync, sync2")
	theme := defaultPalette().componentTheme().Controls
	runs := triggerKeywordHighlights(c.triggerConflict.values["b"], c.triggerConflict.validation.duplicates, theme)
	if len(runs) != 1 || runs[0].Start != 7 || runs[0].End != 11 || !runs[0].Underline || runs[0].Color != theme.Text {
		t.Fatalf("unexpected highlight: %+v", runs)
	}
}

type conflictTestWriter struct {
	writes []string
	failID string
}

func (writer *conflictTestWriter) UpdatePluginSettings(_ context.Context, _, id string, updates map[string]string) error {
	writer.writes = append(writer.writes, id+"="+updates["TriggerKeywords"])
	if id == writer.failID {
		return errors.New("offline")
	}
	return nil
}

// A partial failure must not resend successful writes or refresh the query until retry succeeds.
func TestTriggerConflictPreviewSaveAndRetry(t *testing.T) {
	app, _ := conflictTestPreview(t, false)
	writer := &conflictTestWriter{failID: "b"}
	c := &app.conflicts
	c.services, c.lifecycleCtx = writer, t.Context()
	dispatch := make(chan func(), 1)
	c.runOnUI = func(_ string, fn func()) error { dispatch <- fn; return nil }
	refreshed := 0
	c.restartQueryOnUI = func() { refreshed++ }
	app.activateSelected()
	c.setTriggerConflictText(0, "*, cloud ")
	c.setTriggerConflictText(1, " settings, backup ")
	submit := func() {
		t.Helper()
		if !c.onTriggerConflictPreviewKey(woxui.KeyEvent{Down: true, Key: woxui.KeyEnter}) || !c.triggerConflict.saving || !app.resultActionPanelEntries()[0].Disabled {
			t.Fatal("save should disable further submission")
		}
		c.submitTriggerConflictPreview()
		select {
		case apply := <-dispatch:
			apply()
		case <-time.After(3 * time.Second):
			t.Fatal("save did not complete")
		}
	}
	submit()
	if refreshed != 0 || c.triggerConflict.focused != 1 || !c.triggerConflict.active || c.triggerConflict.saveErrors["b"] != "Save failed: offline" {
		t.Fatalf("failed draft: %+v", c.triggerConflict)
	}
	writer.failID = ""
	submit()
	if refreshed != 1 || !slices.Equal(writer.writes, []string{"a=*,cloud", "b=settings,backup", "b=settings,backup"}) {
		t.Fatalf("writes %q, refreshes %d", writer.writes, refreshed)
	}
}

// TestTriggerConflictPreviewHostNavigation uses the shared text editor at fractional scale.
func TestTriggerConflictPreviewHostNavigation(t *testing.T) {
	app, result := conflictTestPreview(t, false)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 420, Height: 190}, PixelSize: woxui.PixelSize{Width: 630, Height: 285}, Scale: 1.5, WindowFocused: true}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.buildTriggerConflictPreview(result, result.Preview, defaultPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	app.host = host
	host.AttachServices(&chatEditorHostServices{})
	defer host.Dispose()
	draw := func() { host.Frame(&woxui.DisplayList{}, frame) }
	draw()
	app.activateSelected()
	draw()
	if !host.HasFocus("trigger-conflict-field-0") {
		t.Fatalf("first field did not receive focus: %s", host.FocusedKey())
	}
	if !host.Key(woxui.KeyEvent{Down: true, Key: woxui.KeyTab}) {
		t.Fatal("Tab was not handled")
	}
	host.Key(woxui.KeyEvent{Key: woxui.KeyTab})
	draw()
	if !host.HasFocus("trigger-conflict-field-1") {
		t.Fatalf("Tab did not focus the second field: %s", host.FocusedKey())
	}
	if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "2"}) {
		t.Fatal("field rejected text input")
	}
	draw()
	if app.resultActionPanelEntries()[0].Disabled || app.conflicts.triggerConflict.values["b"] != "sync2" {
		t.Fatalf("committed value = %q", app.conflicts.triggerConflict.values["b"])
	}
	host.Key(woxui.KeyEvent{Down: true, Key: woxui.KeyBackspace})
	draw()
	if !app.resultActionPanelEntries()[0].Disabled {
		t.Fatal("Backspace restored the conflict but left Save enabled")
	}
	if !host.Key(woxui.KeyEvent{Down: true, Key: woxui.KeyTab, Modifiers: woxui.KeyModifierShift}) || !host.HasFocus("trigger-conflict-field-0") {
		t.Fatal("Shift+Tab did not return to first field")
	}
}
