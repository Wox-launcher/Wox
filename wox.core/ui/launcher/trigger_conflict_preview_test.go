package launcher

import (
	"encoding/json"
	"testing"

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
				labelContainer, ok := rows[i].Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
				if !ok {
					t.Fatalf("row[%d] label = %T, want Container with leading icon", i, rows[i].Child.(woxwidget.Flex).Children[0])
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
	labelContainer, ok := rows[0].Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	if !ok {
		t.Fatalf("pending icon row label = %T, want Container reserving icon slot", rows[0].Child.(woxwidget.Flex).Children[0])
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
	if _, ok := noIconRows[0].Child.(woxwidget.Flex).Children[0].(woxwidget.TextBlock); !ok {
		t.Fatalf("iconless row label = %T, want plain TextBlock", noIconRows[0].Child.(woxwidget.Flex).Children[0])
	}
}

func triggerConflictRows(t *testing.T, widget woxwidget.Widget) []woxwidget.Container {
	t.Helper()
	column := widget.(woxwidget.Container).Child.(woxwidget.Flex)
	scroll := column.Children[2].(woxwidget.ScrollView)
	flex := scroll.Child.(woxwidget.Flex)
	rows := make([]woxwidget.Container, 0, len(flex.Children))
	for _, child := range flex.Children {
		rows = append(rows, child.(woxwidget.Keyed).Child.(woxwidget.Container))
	}
	return rows
}
